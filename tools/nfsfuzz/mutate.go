package main

import (
	"github.com/randomizedcoder/xtcp2/tools/nfsmutate"
	"github.com/randomizedcoder/xtcp2/tools/nfsrpc"
	"github.com/randomizedcoder/xtcp2/tools/nfsxdr"
)

// mutation is one request changed in one place, and the name of the change.
type mutation struct {
	call nfsrpc.WireCall
	op   string
}

// mutate changes CALL's arguments in one place, chosen by the generator,
// by the definition of its procedure's arguments.
func mutate(r *nfsmutate.Rng, schemas *nfsxdr.Schemas, call nfsrpc.WireCall) mutation {
	m := nfsmutate.Mutate(r, schemas, nfsmutate.Target{
		Program: call.Program, Version: call.Version, Proc: call.Proc, Bytes: call.Args,
	})
	call.Args = m.Bytes
	return mutation{call: call, op: m.Op}
}
