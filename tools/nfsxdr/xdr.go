// tools/nfsxdr/xdr.go
//
// The RPC language of RFC 4506 section 6, read into type definitions. A
// Spec is one set of definitions, a namespace: each program's file is its
// own, so that definitions which share a name across protocols do not
// collide. Types may be used before they are defined; references are
// resolved when the last definition is in.

package nfsxdr

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Kind is the sort of an XDR type: what decides the shape of its values.
type Kind int

const (
	// KindVoid is no value at all: a NULL procedure's, or a union arm's
	// that carries none.
	KindVoid Kind = iota
	// KindInt is a 32-bit integer, signed or unsigned; KindEnum is one
	// too, with its values named.
	KindInt
	KindEnum
	KindHyper
	KindFloat
	KindDouble
	KindBool
	// KindFixedOpaque is a fixed number of bytes. KindVarOpaque is a
	// length, then that many bytes, padded to a multiple of four: an
	// opaque or a string.
	KindFixedOpaque
	KindVarOpaque
	// KindFixedArray and KindVarArray are elements in a row, the
	// variable one behind its count. KindOptional is a boolean, then the
	// value only if it is true.
	KindFixedArray
	KindVarArray
	KindOptional
	// KindStruct is its members in a row. KindUnion is a discriminant,
	// then the one member it selects.
	KindStruct
	KindUnion
	// KindRef is a use of a type by name, before the type is resolved.
	KindRef
)

// String names the kind as a field reports it.
func (k Kind) String() string {
	switch k {
	case KindVoid:
		return "void"
	case KindInt:
		return "int"
	case KindEnum:
		return "enum"
	case KindHyper:
		return "hyper"
	case KindFloat:
		return "float"
	case KindDouble:
		return "double"
	case KindBool:
		return "bool"
	case KindFixedOpaque:
		return "opaque"
	case KindVarOpaque:
		return "string"
	case KindFixedArray:
		return "array"
	case KindVarArray:
		return "list"
	case KindOptional:
		return "optional"
	case KindStruct:
		return "struct"
	case KindUnion:
		return "union"
	case KindRef:
		return "reference"
	}
	return fmt.Sprintf("kind %d", int(k))
}

// Type is one definition: a member of a struct or a union's discriminant
// is a Decl, a type with a name.
type Type struct {
	// Name is the type's own name, when it has one.
	Name string
	Kind Kind
	// KindInt and KindHyper: whether the integer is unsigned.
	Unsigned bool
	// KindEnum: the values' names, in order, and the values.
	Names  []string
	Values []int64
	// Arrays and optionals: the element type; the bound of a variable
	// one (-1 for none); the size of a fixed one.
	Elem  *Type
	Max   int
	Fixed int
	// KindStruct: the members.
	Members []Decl
	// KindUnion: the discriminant, the arms, and the default arm (nil
	// when there is none).
	Disc    Decl
	Arms    []Arm
	Default *Decl
	// KindRef: the name of the type used.
	Ref string
}

// Decl is a member: a type under a name.
type Decl struct {
	Name string
	Type *Type
}

// Arm is a union's case: the values of the discriminant that select it,
// and what follows the discriminant for them.
type Arm struct {
	Values []int64
	Decl   Decl
}

// Spec is one namespace of definitions.
type Spec struct {
	Name   string
	Types  map[string]*Type
	Consts map[string]int64
	// unresolved are the uses of a type by name that were not defined
	// yet when parsed; they are resolved at the end of a parse.
	unresolved []*Type
}

// NewSpec makes an empty namespace, holding the language's own types
// under their names: a value of one of them can be walked without a
// document defining anything. XDR defines bool as the enum FALSE, TRUE.
func NewSpec(name string) *Spec {
	s := &Spec{Name: name, Types: map[string]*Type{}, Consts: map[string]int64{"FALSE": 0, "TRUE": 1}}
	builtIn := func(kind Kind, unsigned bool, names ...string) {
		for _, n := range names {
			s.Types[n] = &Type{Name: n, Kind: kind, Unsigned: unsigned}
		}
	}
	s.Types["void"] = &Type{Name: "void", Kind: KindVoid}
	builtIn(KindInt, false, "int")
	builtIn(KindInt, true, "unsigned int")
	builtIn(KindHyper, false, "hyper")
	builtIn(KindHyper, true, "unsigned hyper")
	s.Types["bool"] = &Type{Name: "bool", Kind: KindBool}
	builtIn(KindFloat, false, "float")
	builtIn(KindDouble, false, "double")
	return s
}

// Parse adds the definitions of SRC, a document in the RPC language, to
// the spec.
func (s *Spec) Parse(src string) error {
	p := &parser{spec: s, toks: lex(src)}
	if err := p.definitions(); err != nil {
		return err
	}
	for _, t := range s.unresolved {
		def, ok := s.Types[t.Ref]
		if !ok {
			return fmt.Errorf("no definition of type %s", t.Ref)
		}
		// a typedef's name is kept over the type it names
		name := t.Name
		*t = *def
		t.Name = name
	}
	s.unresolved = nil
	return nil
}

// Lookup is the type of that name.
func (s *Spec) Lookup(name string) (*Type, error) {
	t, ok := s.Types[name]
	if !ok {
		return nil, fmt.Errorf("no type %s in %s", name, s.Name)
	}
	return t, nil
}

// passThrough matches a line of C passed through to a generator: it
// begins with %.
var passThrough = regexp.MustCompile(`(?m)^[ \t]*%[^\n]*\n?`)

// token is one word of the language: an identifier or keyword, a number,
// or a mark.
type token struct {
	text string
	line int
}

func lex(src string) []token {
	var toks []token
	// A line beginning with % passes C through to a generator; it is
	// not part of the language.
	src = passThrough.ReplaceAllString(src, "")
	line := 1
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\n':
			line++
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			i++
		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				i = len(src)
				break
			}
			line += strings.Count(src[i:i+2+end+2], "\n")
			i += 2 + end + 2
		case c == '/' && i+1 < len(src) && src[i+1] == '/':
			if n := strings.IndexByte(src[i:], '\n'); n >= 0 {
				i += n
			} else {
				i = len(src)
			}
		case isIdent(c):
			j := i + 1
			for j < len(src) && (isIdent(src[j]) || isDigit(src[j])) {
				j++
			}
			toks = append(toks, token{src[i:j], line})
			i = j
		case isDigit(c):
			j := i + 1
			for j < len(src) && (isIdent(src[j]) || isDigit(src[j])) {
				j++
			}
			toks = append(toks, token{src[i:j], line})
			i = j
		default:
			toks = append(toks, token{string(c), line})
			i++
		}
	}
	return toks
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isIdent(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

type parser struct {
	spec *Spec
	toks []token
	pos  int
}

func (p *parser) peek() token {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}
	return token{"", 0}
}

// take consumes the next token, which must be TEXT.
func (p *parser) take(text string) error {
	if p.peek().text != text {
		return p.errorf("expected %q, found %q", text, p.peek().text)
	}
	p.pos++
	return nil
}

func (p *parser) errorf(format string, args ...any) error {
	return fmt.Errorf("line %d: %s", p.peek().line, fmt.Sprintf(format, args...))
}

func (p *parser) definitions() error {
	for p.pos < len(p.toks) {
		switch p.peek().text {
		case "const":
			p.pos++
			name := p.peek().text
			p.pos++
			if err := p.take("="); err != nil {
				return err
			}
			v, err := p.constant()
			if err != nil {
				return err
			}
			if err := p.take(";"); err != nil {
				return err
			}
			// FALSE and TRUE come defined; a definition that agrees is
			// the same one
			if old, dup := p.spec.Consts[name]; dup && old != v {
				return fmt.Errorf("const %s defined twice, as %d and %d", name, old, v)
			}
			p.spec.Consts[name] = v
		case "typedef":
			p.pos++
			t, name, err := p.declaration()
			if err != nil {
				return err
			}
			if err := p.take(";"); err != nil {
				return err
			}
			if err := p.define(name, t); err != nil {
				return err
			}
		case "enum":
			if err := p.enum(); err != nil {
				return err
			}
		case "struct":
			if err := p.structDef(); err != nil {
				return err
			}
		case "union":
			if err := p.union(); err != nil {
				return err
			}
		case "program":
			if err := p.skipProgram(); err != nil {
				return err
			}
		case "pragma":
			// a generator's directive, to the next semicolon
			for p.peek().text != ";" && p.peek().text != "" {
				p.pos++
			}
			if err := p.take(";"); err != nil {
				return err
			}
		case "":
			return p.errorf("unexpected end of definitions")
		default:
			return p.errorf("expected a definition, found %q", p.peek().text)
		}
	}
	return nil
}

// define names T, unless the name is taken.
func (p *parser) define(name string, t *Type) error {
	if name == "" {
		return nil
	}
	if _, dup := p.spec.Types[name]; dup {
		return fmt.Errorf("type %s defined twice", name)
	}
	if t.Name != "" && t.Name != name {
		// a typedef of a named type: a type of its own, that shares
		// everything but the name
		copied := *t
		t = &copied
	}
	t.Name = name
	p.spec.Types[name] = t
	return nil
}

// constant is an integer: a number in decimal or hexadecimal, negative
// with a minus, or the name of a constant or an enum member.
func (p *parser) constant() (int64, error) {
	neg := false
	if p.peek().text == "-" {
		neg = true
		p.pos++
	}
	tok := p.peek()
	p.pos++
	if tok.text == "" {
		return 0, fmt.Errorf("expected a number, found the end of the definitions")
	}
	v, err := strconv.ParseUint(tok.text, 0, 64)
	if err == nil {
		if neg {
			return -int64(v), nil
		}
		return int64(v), nil
	}
	if neg || !isIdent(tok.text[0]) {
		return 0, fmt.Errorf("line %d: %q is not a number", tok.line, tok.text)
	}
	if c, ok := p.spec.Consts[tok.text]; ok {
		return c, nil
	}
	// the member of an enum: the RFCs' members are unique across theirs
	for _, t := range p.spec.Types {
		if t.Kind != KindEnum {
			continue
		}
		for i, n := range t.Names {
			if n == tok.text {
				return t.Values[i], nil
			}
		}
	}
	return 0, fmt.Errorf("line %d: %s is not defined", tok.line, tok.text)
}

// enum parses "enum NAME { A = 1, B = 2 };".
func (p *parser) enum() error {
	p.pos++
	name := p.peek().text
	p.pos++
	t := &Type{Kind: KindEnum}
	if err := p.take("{"); err != nil {
		return err
	}
	seen := map[int64]bool{}
	for {
		member := p.peek().text
		p.pos++
		if err := p.take("="); err != nil {
			return err
		}
		v, err := p.constant()
		if err != nil {
			return err
		}
		if seen[v] {
			return p.errorf("%s: two members with the value %d", name, v)
		}
		seen[v] = true
		t.Names = append(t.Names, member)
		t.Values = append(t.Values, v)
		switch p.peek().text {
		case ",":
			p.pos++
		case "}":
			p.pos++
			if err := p.take(";"); err != nil {
				return err
			}
			return p.define(name, t)
		default:
			return p.errorf("in enum %s: expected , or }, found %q", name, p.peek().text)
		}
	}
}

// structDef parses "struct NAME { type name; ... };".
func (p *parser) structDef() error {
	p.pos++
	name := p.peek().text
	p.pos++
	if err := p.take("{"); err != nil {
		return err
	}
	t := &Type{Kind: KindStruct}
	if err := p.take("}"); err == nil {
		return p.errorf("struct %s has no members", name)
	}
	for p.peek().text != "}" {
		mt, mn, err := p.declaration()
		if err != nil {
			return err
		}
		if mt.Kind == KindVoid {
			return p.errorf("struct %s: a member cannot be void", name)
		}
		if err := p.take(";"); err != nil {
			return err
		}
		t.Members = append(t.Members, Decl{mn, mt})
	}
	p.pos++
	if err := p.take(";"); err != nil {
		return err
	}
	return p.define(name, t)
}

// union parses "union NAME switch (type name) { case V: ...; default: ...;
// };".
func (p *parser) union() error {
	p.pos++
	name := p.peek().text
	p.pos++
	if err := p.take("switch"); err != nil {
		return err
	}
	if err := p.take("("); err != nil {
		return err
	}
	dt, dn, err := p.declaration()
	if err != nil {
		return err
	}
	if err := p.take(")"); err != nil {
		return err
	}
	if err := p.take("{"); err != nil {
		return err
	}
	t := &Type{Kind: KindUnion, Disc: Decl{dn, dt}}
	seen := map[int64]bool{}
	for p.peek().text == "case" || p.peek().text == "default" {
		if p.take("case") == nil {
			var arm Arm
			for {
				v, err := p.constant()
				if err != nil {
					return err
				}
				if seen[v] {
					return p.errorf("union %s: two arms for the value %d", name, v)
				}
				seen[v] = true
				arm.Values = append(arm.Values, v)
				if err := p.take(":"); err != nil {
					return err
				}
				if p.peek().text != "case" {
					break
				}
				p.pos++
			}
			at, an, err := p.declaration()
			if err != nil {
				return err
			}
			arm.Decl = Decl{an, at}
			if err := p.take(";"); err != nil {
				return err
			}
			t.Arms = append(t.Arms, arm)
			continue
		}
		p.pos++
		if t.Default != nil {
			return p.errorf("union %s: two default arms", name)
		}
		if err := p.take(":"); err != nil {
			return err
		}
		at, an, err := p.declaration()
		if err != nil {
			return err
		}
		t.Default = &Decl{an, at}
		if err := p.take(";"); err != nil {
			return err
		}
	}
	if len(t.Arms) == 0 {
		return p.errorf("union %s has no cases", name)
	}
	if err := p.take("}"); err != nil {
		return err
	}
	if err := p.take(";"); err != nil {
		return err
	}
	return p.define(name, t)
}

// skipProgram passes over a program definition: the procedures' numbers
// are kept in schemas.go instead.
func (p *parser) skipProgram() error {
	p.pos++
	p.pos++ // the program's name
	if err := p.take("{"); err != nil {
		return err
	}
	for depth := 1; depth > 0; {
		switch p.peek().text {
		case "{":
			depth++
		case "}":
			depth--
		case "":
			return p.errorf("program is not closed")
		}
		p.pos++
	}
	if err := p.take("="); err != nil {
		return err
	}
	if _, err := p.constant(); err != nil {
		return err
	}
	return p.take(";")
}

// declaration parses one member: "type name", with an array bound, as an
// optional, or "void".
func (p *parser) declaration() (*Type, string, error) {
	if p.peek().text == "void" {
		p.pos++
		return &Type{Kind: KindVoid}, "", nil
	}
	t, err := p.typeSpecifier()
	if err != nil {
		return nil, "", err
	}
	if p.peek().text == "*" {
		p.pos++
		t = &Type{Kind: KindOptional, Elem: t}
	}
	name := p.peek().text
	if name == "" || !isIdent(name[0]) || isKeyword(name) {
		return nil, "", p.errorf("expected a member's name, found %q", name)
	}
	p.pos++
	t, err = p.bound(t)
	if err != nil {
		return nil, "", err
	}
	return t, name, nil
}

func isKeyword(s string) bool {
	switch s {
	case "const", "typedef", "enum", "struct", "union", "program", "switch", "case", "default", "void", "unsigned", "int", "hyper", "float", "double", "quadruple", "bool", "opaque", "string":
		return true
	}
	return false
}

// typeSpecifier parses the type of a member before its name.
func (p *parser) typeSpecifier() (*Type, error) {
	switch p.peek().text {
	case "unsigned":
		p.pos++
		switch p.peek().text {
		case "int":
			p.pos++
			return &Type{Kind: KindInt, Unsigned: true}, nil
		case "hyper":
			p.pos++
			return &Type{Kind: KindHyper, Unsigned: true}, nil
		case "long":
			// XDR's older spelling of int
			p.pos++
			return &Type{Kind: KindInt, Unsigned: true}, nil
		}
		// "unsigned" on its own is an unsigned int
		return &Type{Kind: KindInt, Unsigned: true}, nil
	case "int", "long":
		p.pos++
		return &Type{Kind: KindInt}, nil
	case "hyper":
		p.pos++
		return &Type{Kind: KindHyper}, nil
	case "float":
		p.pos++
		return &Type{Kind: KindFloat}, nil
	case "double":
		p.pos++
		return &Type{Kind: KindDouble}, nil
	case "bool":
		p.pos++
		return &Type{Kind: KindBool}, nil
	case "opaque":
		p.pos++
		return &Type{Kind: KindFixedOpaque, Fixed: -1}, nil
	case "string":
		p.pos++
		return &Type{Kind: KindVarOpaque, Max: -1}, nil
	case "struct":
		// "struct NAME" is a use of the type by name.
		p.pos++
		name := p.peek().text
		p.pos++
		if name == "" || isKeyword(name) {
			return nil, p.errorf("expected a struct's name, found %q", name)
		}
		return p.ref(name), nil
	case "":
		return nil, p.errorf("expected a type, found the end of the definitions")
	}
	name := p.peek().text
	if !isIdent(name[0]) {
		return nil, p.errorf("expected a type, found %q", name)
	}
	p.pos++
	return p.ref(name), nil
}

// ref is a use of a type by name: the type if it is defined already,
// otherwise a reference resolved at the end of the parse.
func (p *parser) ref(name string) *Type {
	if t, ok := p.spec.Types[name]; ok {
		return t
	}
	// the type carries the name it was used by, so that once resolved
	// it is still reported by it
	t := &Type{Name: name, Kind: KindRef, Ref: name}
	p.spec.unresolved = append(p.spec.unresolved, t)
	return t
}

// bound parses an array bound after a member's name: "<N>", "<>" or
// "[N]"; nothing, for a single value.
func (p *parser) bound(t *Type) (*Type, error) {
	switch p.peek().text {
	case "<":
		p.pos++
		most := -1
		if p.peek().text != ">" {
			m, err := p.constant()
			if err != nil {
				return nil, err
			}
			if m < 0 {
				return nil, p.errorf("an array's bound cannot be negative: %d", m)
			}
			most = int(m)
		}
		if err := p.take(">"); err != nil {
			return nil, err
		}
		switch {
		case t.Kind == KindFixedOpaque && t.Fixed < 0:
			return &Type{Kind: KindVarOpaque, Max: most}, nil
		case t.Kind == KindVarOpaque && t.Max < 0:
			t.Max = most
			return t, nil
		}
		return &Type{Kind: KindVarArray, Elem: t, Max: most}, nil
	case "[":
		p.pos++
		n, err := p.constant()
		if err != nil {
			return nil, err
		}
		if n < 0 {
			return nil, p.errorf("an array's size cannot be negative: %d", n)
		}
		if err := p.take("]"); err != nil {
			return nil, err
		}
		switch {
		case t.Kind == KindFixedOpaque && t.Fixed < 0:
			return &Type{Kind: KindFixedOpaque, Fixed: int(n)}, nil
		case t.Kind == KindVarOpaque:
			return nil, p.errorf("a string has a bound, not a size")
		}
		return &Type{Kind: KindFixedArray, Elem: t, Fixed: int(n)}, nil
	}
	if t.Kind == KindFixedOpaque && t.Fixed < 0 {
		return nil, p.errorf("opaque needs a size or a bound")
	}
	if t.Kind == KindVarOpaque && t.Max < 0 {
		// a string with no bound, as "typedef utf8string utf8str_cis;"
		return t, nil
	}
	return t, nil
}
