// tools/nfsxdr/walk.go
//
// The walker: a value on the wire, decoded by its type. Every value it
// finds is a Field naming where it is and how long it is, and what holds
// it; an error says where the bytes stopped matching the type.

package nfsxdr

import (
	"fmt"
	"strings"
)

// maxDepth bounds how far a value can nest: a type that holds an optional
// of itself (a linked list) can nest as deeply as four bytes allow.
const maxDepth = 1 << 14

// Field is one value on the wire.
type Field struct {
	// Name is the member's name, an array's or a union's element's name
	// with its index in brackets, or empty for the value walked.
	Name string
	// Type is the type's name as it was declared, or its kind's word.
	Type string
	Kind Kind
	// Off and Len place the value in the bytes walked.
	Off, Len int
	// Value is an integer's value, an array's or a string's length, an
	// optional's boolean, or a union's discriminant. Label is the name
	// of an enum member whose value it is, when there is one.
	Value uint64
	Label string
	// Bytes is an opaque's or a string's bytes, without the padding.
	Bytes []byte
	// Kids are the parts of a composite value, in order: a struct's
	// members, an array's elements, an optional's value (when there is
	// one), a union's discriminant and its chosen arm.
	Kids []*Field
}

// WalkError says where a value stopped matching its type: the path of
// members down to it, the byte it begins at, and what is wrong there.
type WalkError struct {
	Path string
	Off  int
	Msg  string
}

func (e *WalkError) Error() string {
	if e.Path == "" {
		return fmt.Sprintf("byte %d: %s", e.Off, e.Msg)
	}
	return fmt.Sprintf("%s: byte %d: %s", e.Path, e.Off, e.Msg)
}

// Walk decodes BUF as one value of the type NAME: from its first byte to
// its last. A byte left over is an error, as is one missing. With an
// error, the Field is what was walked up to it: its parts are complete
// values, its own length is not.
func (s *Spec) Walk(name string, buf []byte) (*Field, error) {
	t, err := s.Lookup(name)
	if err != nil {
		return nil, err
	}
	w := &walker{buf: buf}
	f, err := w.value(t, "", name)
	if err != nil {
		return f, err
	}
	if f.Len != len(buf) {
		return f, &WalkError{Off: f.Len, Msg: fmt.Sprintf("%d bytes follow the value", len(buf)-f.Len)}
	}
	return f, nil
}

// WalkAt decodes one value of the type NAME at byte OFF of BUF, and says
// how long it is: for walking a stream of values one at a time. With an
// error, the Field is what was walked up to it.
func (s *Spec) WalkAt(name string, buf []byte, off int) (*Field, error) {
	t, err := s.Lookup(name)
	if err != nil {
		return nil, err
	}
	if off < 0 || off > len(buf) {
		return nil, &WalkError{Off: off, Msg: "not within the bytes"}
	}
	return (&walker{buf: buf, offs: []int{off}}).value(t, "", name)
}

type walker struct {
	buf []byte
	// path names the members walked down to the value being read; offs
	// is where the next value begins at each level of the path.
	path  []string
	offs  []int
	depth int
}

func be32(b []byte) uint32 {
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

func (w *walker) fail(off int, format string, args ...any) error {
	return &WalkError{Path: joinPath(w.path), Off: off, Msg: fmt.Sprintf(format, args...)}
}

func joinPath(parts []string) string {
	out := ""
	for _, p := range parts {
		if out != "" && p != "" && p[0] != '[' {
			out += "."
		}
		out += p
	}
	// a linked list nested to its limit names every link: keep the ends
	// of such a path, which say where the value is and how it is nested
	if len(out) <= pathLimit {
		return out
	}
	// cut at the ends of names, not inside one
	half := pathLimit / 2
	head := strings.LastIndex(out[:half], ".")
	tail := strings.Index(out[len(out)-half:], ".")
	return out[:head] + "..." + out[len(out)-half+tail+1:]
}

// pathLimit is the longest path an error names in full.
const pathLimit = 160

// named is the type's name as a field reports it.
func named(t *Type) string {
	if t.Name != "" {
		return t.Name
	}
	switch t.Kind {
	case KindInt, KindEnum, KindBool, KindHyper, KindFloat, KindDouble, KindFixedOpaque, KindVarOpaque, KindFixedArray, KindVarArray, KindOptional, KindStruct, KindUnion, KindVoid, KindRef:
		return t.Kind.String()
	}
	return "type"
}

// value decodes one value of T at OFF. NAME is the member's name. Each
// kind of type reads itself in a method of its own.
func (w *walker) value(t *Type, name, typeName string) (*Field, error) {
	f := &Field{Name: name, Type: typeName, Kind: t.Kind}
	off := w.where()
	f.Off = off
	w.depth++
	defer func() { w.depth-- }()
	if w.depth > maxDepth {
		return f, w.fail(off, "nested more than %d deep", maxDepth)
	}
	// once read, the value advances the cursor of the level that holds
	// it; that level is below the value's own, so this is deferred first,
	// to run after the pop
	defer func() { w.advance(f.Len) }()
	w.push(name)
	defer w.pop()
	var err error
	switch t.Kind {
	case KindVoid:
	case KindRef:
		return f, w.fail(off, "type %s was never resolved", t.Ref)
	case KindInt, KindEnum, KindBool, KindFloat:
		err = w.read32(f, t)
	case KindHyper, KindDouble:
		err = w.read64(f)
	case KindFixedOpaque:
		err = w.readFixedOpaque(f, t)
	case KindVarOpaque:
		err = w.readVarOpaque(f, t)
	case KindFixedArray:
		err = w.readArray(f, t.Elem, t.Fixed)
	case KindVarArray:
		err = w.readVarArray(f, t)
	case KindOptional:
		err = w.readOptional(f, t)
	case KindStruct:
		err = w.readStruct(f, t)
	case KindUnion:
		err = w.readUnion(f, t)
	default:
		return f, w.fail(off, "a type of kind %d cannot be walked", t.Kind)
	}
	return f, err
}

// read32 reads four bytes as an integer: an int, a bool, a float's bits,
// or an enum's value, with the name of the member it is.
func (w *walker) read32(f *Field, t *Type) error {
	v, err := w.u32(f.Off)
	if err != nil {
		return err
	}
	f.Len, f.Value = 4, uint64(v)
	if t.Kind == KindEnum {
		for i, n := range t.Names {
			if t.Values[i] == int64(v) {
				f.Label = n
				break
			}
		}
	}
	return nil
}

// read64 reads eight bytes as one integer: a hyper, or a double's bits.
func (w *walker) read64(f *Field) error {
	hi, err := w.u32(f.Off)
	if err != nil {
		return err
	}
	lo, err := w.u32(f.Off + 4)
	if err != nil {
		return err
	}
	f.Len, f.Value = 8, uint64(hi)<<32|uint64(lo)
	return nil
}

// readFixedOpaque reads the type's fixed number of bytes.
func (w *walker) readFixedOpaque(f *Field, t *Type) error {
	if f.Off+t.Fixed > len(w.buf) {
		return w.fail(f.Off, "truncated: %d bytes wanted, %d left", t.Fixed, len(w.buf)-f.Off)
	}
	f.Len, f.Bytes = t.Fixed, w.buf[f.Off:f.Off+t.Fixed]
	return nil
}

// readVarOpaque reads a length and that many bytes, padded to a word.
func (w *walker) readVarOpaque(f *Field, t *Type) error {
	n, err := w.u32(f.Off)
	if err != nil {
		return err
	}
	if t.Max >= 0 && int(n) > t.Max {
		return w.fail(f.Off, "%d bytes, more than the %d allowed", n, t.Max)
	}
	if int64(4)+int64(pad4(int(n))) > int64(len(w.buf))-int64(f.Off) {
		return w.fail(f.Off, "truncated: %d bytes wanted, %d left", n, len(w.buf)-f.Off-4)
	}
	f.Len, f.Value = 4+pad4(int(n)), uint64(n)
	f.Bytes = w.buf[f.Off+4 : f.Off+4+int(n)]
	return nil
}

// readArray reads N elements of ELEM, named by their index.
func (w *walker) readArray(f *Field, elem *Type, n int) error {
	if least := n * minSize(elem); f.Off+least > len(w.buf) {
		return w.fail(f.Off, "truncated: %d elements of at least %d bytes, %d left", n, minSize(elem), len(w.buf)-f.Off)
	}
	return w.readElements(f, elem, n)
}

// readElements reads N elements of ELEM into F, and makes F as long as
// they are.
func (w *walker) readElements(f *Field, elem *Type, n int) error {
	for i := range n {
		kid, err := w.value(elem, fmt.Sprintf("%s[%d]", f.Name, i), named(elem))
		if kid != nil {
			f.Kids = append(f.Kids, kid)
		}
		if err != nil {
			return err
		}
	}
	f.Len = sumLen(f.Kids)
	return nil
}

// readVarArray reads a count and that many elements of the type's
// element type.
func (w *walker) readVarArray(f *Field, t *Type) error {
	n, err := w.u32(f.Off)
	if err != nil {
		return err
	}
	f.Value = uint64(n)
	w.advance(4) // the count, before the first element
	if t.Max >= 0 && int(n) > t.Max {
		return w.fail(f.Off, "%d elements, more than the %d allowed", n, t.Max)
	}
	// the count is not theirs: what is left for the elements is after it
	if least := int64(n) * int64(minSize(t.Elem)); least > int64(len(w.buf)-f.Off-4) {
		return w.fail(f.Off, "truncated: %d elements of at least %d bytes, %d left", n, minSize(t.Elem), len(w.buf)-f.Off-4)
	}
	if err := w.readElements(f, t.Elem, int(n)); err != nil {
		return err
	}
	f.Len = 4 + sumLen(f.Kids)
	return nil
}

// readOptional reads a boolean, and the value of the type's element type
// when it is set.
func (w *walker) readOptional(f *Field, t *Type) error {
	yes, err := w.u32(f.Off)
	if err != nil {
		return err
	}
	f.Len, f.Value = 4, uint64(yes)
	w.advance(4) // the boolean, before the value if there is one
	if yes == 0 {
		return nil
	}
	// the value has no name of its own: it is the optional's content, so
	// an error in it is named by the member alone
	kid, err := w.value(t.Elem, "", named(t.Elem))
	f.Kids = append(f.Kids, kid)
	if err != nil {
		return err
	}
	f.Len += kid.Len
	return nil
}

// readStruct reads the members of the type end to end.
func (w *walker) readStruct(f *Field, t *Type) error {
	for _, m := range t.Members {
		if err := w.member(f, m); err != nil {
			return err
		}
	}
	f.Len = sumLen(f.Kids)
	return nil
}

// member reads one member of the composite value F and adds it to F's
// parts, whole or as far as it got.
func (w *walker) member(f *Field, m Decl) error {
	kid, err := w.value(m.Type, m.Name, named(m.Type))
	if kid != nil {
		f.Kids = append(f.Kids, kid)
	}
	return err
}

// readUnion reads the discriminant, then the arm it selects.
func (w *walker) readUnion(f *Field, t *Type) error {
	if err := w.member(f, t.Disc); err != nil {
		return err
	}
	d := f.Kids[0]
	f.Value, f.Label = d.Value, d.Label
	v := int64(d.Value)
	if t.Disc.Type.Kind == KindInt && !t.Disc.Type.Unsigned {
		v = int64(int32(d.Value))
	}
	arm := t.arm(v)
	if arm == nil {
		return w.fail(d.Off, "%d selects no arm and there is no default", v)
	}
	// an arm of void is nothing on the wire: the discriminant stands alone
	if arm.Type.Kind == KindVoid {
		f.Len = d.Len
		return nil
	}
	if err := w.member(f, *arm); err != nil {
		return err
	}
	f.Len = d.Len + f.Kids[1].Len
	return nil
}

// arm is the union's arm that the discriminant's value V selects, or its
// default arm, or nil when it has neither.
func (t *Type) arm(v int64) *Decl {
	arm := t.Default
	for i := range t.Arms {
		for _, a := range t.Arms[i].Values {
			if a == v {
				arm = &t.Arms[i].Decl
			}
		}
	}
	return arm
}

func sumLen(kids []*Field) int {
	n := 0
	for _, k := range kids {
		n += k.Len
	}
	return n
}

// where is the byte the next value begins at: after the last one walked
// at this level.
func (w *walker) where() int {
	if len(w.offs) == 0 {
		return 0
	}
	return w.offs[len(w.offs)-1]
}

func (w *walker) advance(n int) {
	// the root value has no level above it to advance
	if len(w.offs) > 0 {
		w.offs[len(w.offs)-1] += n
	}
}

func (w *walker) push(name string) {
	w.path = append(w.path, name)
	w.offs = append(w.offs, w.where())
}

func (w *walker) pop() {
	w.path = w.path[:len(w.path)-1]
	w.offs = w.offs[:len(w.offs)-1]
}

func (w *walker) u32(off int) (uint32, error) {
	if off < 0 || off+4 > len(w.buf) {
		return 0, w.fail(off, "truncated: 4 bytes wanted, %d left", len(w.buf)-max(off, 0))
	}
	return be32(w.buf[off : off+4]), nil
}

// minSize is the fewest bytes a value of T can take.
func minSize(t *Type) int {
	switch t.Kind {
	case KindVoid:
		return 0
	case KindVarOpaque, KindVarArray, KindOptional, KindUnion:
		n := 4
		if t.Kind == KindUnion {
			least := -1
			for _, a := range t.Arms {
				if s := minSize(a.Decl.Type); least < 0 || s < least {
					least = s
				}
			}
			if t.Default != nil {
				if s := minSize(t.Default.Type); least < 0 || s < least {
					least = s
				}
			}
			n += max(least, 0)
		}
		return n
	case KindFixedOpaque, KindFixedArray:
		if t.Kind == KindFixedOpaque {
			return t.Fixed
		}
		return t.Fixed * minSize(t.Elem)
	case KindStruct:
		n := 0
		for _, m := range t.Members {
			n += minSize(m.Type)
		}
		return n
	case KindInt, KindEnum, KindHyper, KindFloat, KindDouble, KindBool, KindRef:
		return 4
	}
	return 4
}

func pad4(n int) int { return (n + 3) &^ 3 }
