package main

import (
	"github.com/randomizedcoder/xtcp2/tools/nfsrpc"
	"github.com/randomizedcoder/xtcp2/tools/nfsxdr"
)

// The mutations, by name. A field-level change takes one value the walker
// found and alters what it says about itself or what it holds; a byte-level
// one alters bytes without regard to structure, the cheap second stage.
const (
	opTruncate = "truncate" // cut the arguments at a value's end
	opCountUp  = "count+1"  // a count one past what the bytes hold
	opCountMax = "count-max"
	opWordMax  = "word-max"
	opWordZero = "word-zero"
	opWordUp   = "word+1"
	opWordBit  = "word-bit" // one bit of a word, a bitmap's or an enum's
	opByteBit  = "byte-bit"
	opSwap     = "byte-swap"
	opExtend   = "extend" // four zero bytes at the end
)

// countMax is what a count is set to by count-max: large, and positive as
// a signed word, so a decoder that reads it as signed does not treat it as
// an error before it reads it as a length.
const countMax = 0x7fffffff

// byteOps are the byte-level changes.
var byteOps = []string{opByteBit, opSwap, opExtend}

// mutation is one request changed in one place, and the name of the change.
type mutation struct {
	call nfsrpc.WireCall
	op   string
}

// mutate changes CALL in one place, chosen by the generator. Its arguments
// are changed by a field of their structure when the walker can read them
// and the generator chooses to — three times in four — and by a byte
// otherwise.
func mutate(r *rng, schemas *nfsxdr.Schemas, call nfsrpc.WireCall) mutation {
	m := mutation{call: call}
	m.call.Args = append([]byte(nil), call.Args...)
	tree := walkArgs(schemas, call)
	fields, ops := mutableFields(tree, len(m.call.Args))
	if len(fields) > 0 && r.nextN(4) != 0 {
		i := r.nextN(uint64(len(fields)))
		m.op = ops[i][r.nextN(uint64(len(ops[i])))]
		m.call.Args = applyFieldOp(r, m.op, fields[i], m.call.Args)
		return m
	}
	m.op = byteOps[r.nextN(uint64(len(byteOps)))]
	m.call.Args = applyByteOp(r, m.op, m.call.Args)
	return m
}

// walkArgs reads CALL's arguments by the definition of their type, and
// returns nil when there is none to read them by or they do not fit it.
func walkArgs(schemas *nfsxdr.Schemas, call nfsrpc.WireCall) *nfsxdr.Field {
	p, err := schemas.Procedure(call.Program, call.Version, call.Proc)
	if err != nil || p.Spec == nil || p.Args == "void" {
		return nil
	}
	f, err := p.Spec.Walk(p.Args, call.Args)
	if err != nil {
		return nil
	}
	return f
}

// flatten lists TREE's values, itself first, then its parts in order.
func flatten(tree *nfsxdr.Field) []*nfsxdr.Field {
	out := make([]*nfsxdr.Field, 0, len(tree.Kids)+1)
	out = append(out, tree)
	for _, k := range tree.Kids {
		out = append(out, flatten(k)...)
	}
	return out
}

// mutableFields lists the values of TREE a change takes, with the changes
// each takes.
func mutableFields(tree *nfsxdr.Field, argsLen int) ([]*nfsxdr.Field, [][]string) {
	if tree == nil {
		return nil, nil
	}
	var fields []*nfsxdr.Field
	var ops [][]string
	for _, f := range flatten(tree) {
		if o := opsFor(f, argsLen); len(o) > 0 {
			fields = append(fields, f)
			ops = append(ops, o)
		}
	}
	return fields, ops
}

// opsFor names the changes that take F, a value of ARGS.
func opsFor(f *nfsxdr.Field, argsLen int) []string {
	var ops []string
	if f.Off+f.Len < argsLen && f.Len > 0 {
		ops = append(ops, opTruncate)
	}
	switch f.Kind {
	case nfsxdr.KindVarArray, nfsxdr.KindVarOpaque:
		ops = append(ops, opCountUp, opCountMax)
	case nfsxdr.KindInt, nfsxdr.KindEnum, nfsxdr.KindBool, nfsxdr.KindFloat:
		ops = append(ops, opWordMax, opWordZero, opWordUp, opWordBit)
	default:
		// a value of any other kind takes no field-level change
	}
	return ops
}

// applyFieldOp changes ARGS's value F the way OP says, and returns the
// arguments: shorter, for a truncation.
func applyFieldOp(r *rng, op string, f *nfsxdr.Field, args []byte) []byte {
	if op == opTruncate {
		return args[:f.Off+f.Len]
	}
	switch op {
	case opCountUp, opCountMax:
		if op == opCountUp {
			put32(args[f.Off:], be32(args[f.Off:])+1)
		} else {
			put32(args[f.Off:], countMax)
		}
	case opWordMax:
		put32(args[f.Off:], 0xffffffff)
	case opWordZero:
		put32(args[f.Off:], 0)
	case opWordUp:
		put32(args[f.Off:], be32(args[f.Off:])+1)
	case opWordBit:
		put32(args[f.Off:], be32(args[f.Off:])^uint32(1)<<r.nextN(32))
	}
	return args
}

// applyByteOp changes ARGS the byte-level way OP says, and returns the
// arguments: longer, for an extension.
func applyByteOp(r *rng, op string, args []byte) []byte {
	switch op {
	case opByteBit:
		if len(args) == 0 {
			return args
		}
		args[r.nextN(uint64(len(args)))] ^= byte(1) << r.nextN(8)
	case opSwap:
		if len(args) < 2 {
			return args
		}
		i, j := r.nextN(uint64(len(args))), r.nextN(uint64(len(args)))
		args[i], args[j] = args[j], args[i]
	case opExtend:
		args = append(args, 0, 0, 0, 0)
	}
	return args
}
