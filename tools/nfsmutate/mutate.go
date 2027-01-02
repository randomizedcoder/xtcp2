package nfsmutate

import "github.com/randomizedcoder/xtcp2/tools/nfsxdr"

// The changes, by name. A field-level change takes one value the walker
// found and alters what it says about itself or what it holds; a byte-level
// one alters bytes without regard to structure, the cheap second stage.
const (
	OpTruncate = "truncate" // cut the payload at a value's end
	OpCountUp  = "count+1"  // a count one past what the bytes hold
	OpCountMax = "count-max"
	OpWordMax  = "word-max"
	OpWordZero = "word-zero"
	OpWordUp   = "word+1"
	OpWordBit  = "word-bit" // one bit of a word, a bitmap's or an enum's
	OpByteBit  = "byte-bit"
	OpSwap     = "byte-swap"
	OpExtend   = "extend" // four zero bytes at the end
)

// countMax is what a count is set to by count-max: large, and positive as
// a signed word, so a decoder that reads it as signed does not treat it as
// an error before it reads it as a length.
const countMax = 0x7fffffff

// ByteOps are the byte-level changes.
var ByteOps = []string{OpByteBit, OpSwap, OpExtend}

// Target is an RPC message's payload and the definition that reads it: the
// arguments of a call, or the results of a reply, to the procedure PROC of
// RPC program PROGRAM version VERSION.
type Target struct {
	Program uint32
	Version uint32
	Proc    uint32
	// Results says the bytes are a reply's; else they are a call's.
	Results bool
	Bytes   []byte
}

// Mutation is one payload changed in one place, and the name of the change.
type Mutation struct {
	Bytes []byte
	Op    string
}

// Mutate changes T in one place, chosen by the generator. Its bytes are
// changed by a field of their structure when the walker can read them and
// the generator chooses to — three times in four — and by a byte otherwise.
// The bytes given are not written to.
func Mutate(r *Rng, schemas *nfsxdr.Schemas, t Target) Mutation {
	m := Mutation{}
	tree := Walk(schemas, t)
	fields, ops := MutableFields(tree, len(t.Bytes))
	if len(fields) > 0 && r.NextN(4) != 0 {
		i := r.NextN(uint64(len(fields)))
		m.Op = ops[i][r.NextN(uint64(len(ops[i])))]
		m.Bytes = ApplyField(r, m.Op, fields[i], t.Bytes)
		return m
	}
	m.Op = ByteOps[r.NextN(uint64(len(ByteOps)))]
	m.Bytes = ApplyByte(r, m.Op, t.Bytes)
	return m
}

// Walk reads T's bytes by the definition of the procedure they belong to:
// its arguments' type for a call, its results' for a reply. It returns nil
// when there is none to read them by, or they do not fit it.
func Walk(schemas *nfsxdr.Schemas, t Target) *nfsxdr.Field {
	p, err := schemas.Procedure(t.Program, t.Version, t.Proc)
	if err != nil || p.Spec == nil {
		return nil
	}
	name := p.Args
	if t.Results {
		name = p.Results
	}
	if name == "void" {
		return nil
	}
	f, err := p.Spec.Walk(name, t.Bytes)
	if err != nil {
		return nil
	}
	return f
}

// Flatten lists TREE's values, itself first, then its parts in order.
func Flatten(tree *nfsxdr.Field) []*nfsxdr.Field {
	if tree == nil {
		return nil
	}
	out := make([]*nfsxdr.Field, 0, len(tree.Kids)+1)
	out = append(out, tree)
	for _, k := range tree.Kids {
		out = append(out, Flatten(k)...)
	}
	return out
}

// MutableFields lists the values of TREE a change takes, with the changes
// each takes, for a payload of LEN bytes.
func MutableFields(tree *nfsxdr.Field, length int) ([]*nfsxdr.Field, [][]string) {
	fields := Flatten(tree)
	var changeable []*nfsxdr.Field
	var ops [][]string
	for _, f := range fields {
		if o := OpsFor(f, length); len(o) > 0 {
			changeable = append(changeable, f)
			ops = append(ops, o)
		}
	}
	return changeable, ops
}

// OpsFor names the changes that take F, a value of a payload of LEN bytes.
func OpsFor(f *nfsxdr.Field, length int) []string {
	var ops []string
	if f.Off+f.Len < length && f.Len > 0 {
		ops = append(ops, OpTruncate)
	}
	switch f.Kind {
	case nfsxdr.KindVarArray, nfsxdr.KindVarOpaque:
		ops = append(ops, OpCountUp, OpCountMax)
	case nfsxdr.KindInt, nfsxdr.KindEnum, nfsxdr.KindBool, nfsxdr.KindFloat:
		ops = append(ops, OpWordMax, OpWordZero, OpWordUp, OpWordBit)
	default:
		// a value of any other kind takes no field-level change
	}
	return ops
}

// ApplyField changes the value F of BUF the way OP says, and returns the
// payload: shorter, for a truncation. The buffer given is not written to.
func ApplyField(r *Rng, op string, f *nfsxdr.Field, buf []byte) []byte {
	out := append([]byte(nil), buf...)
	if op == OpTruncate {
		return out[:f.Off+f.Len]
	}
	switch op {
	case OpCountUp, OpCountMax:
		if op == OpCountUp {
			put32(out[f.Off:], be32(out[f.Off:])+1)
		} else {
			put32(out[f.Off:], countMax)
		}
	case OpWordMax:
		put32(out[f.Off:], 0xffffffff)
	case OpWordZero:
		put32(out[f.Off:], 0)
	case OpWordUp:
		put32(out[f.Off:], be32(out[f.Off:])+1)
	case OpWordBit:
		put32(out[f.Off:], be32(out[f.Off:])^uint32(1)<<r.NextN(32))
	}
	return out
}

// ApplyByte changes BUF the byte-level way OP says, and returns the
// payload: longer, for an extension. The buffer given is not written to.
func ApplyByte(r *Rng, op string, buf []byte) []byte {
	out := append([]byte(nil), buf...)
	switch op {
	case OpByteBit:
		if len(out) == 0 {
			return out
		}
		out[r.NextN(uint64(len(out)))] ^= byte(1) << r.NextN(8)
	case OpSwap:
		if len(out) < 2 {
			return out
		}
		i, j := r.NextN(uint64(len(out))), r.NextN(uint64(len(out)))
		out[i], out[j] = out[j], out[i]
	case OpExtend:
		out = append(out, 0, 0, 0, 0)
	}
	return out
}

func be32(b []byte) uint32 {
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

func put32(b []byte, v uint32) {
	b[0], b[1], b[2], b[3] = byte(v>>24), byte(v>>16), byte(v>>8), byte(v)
}
