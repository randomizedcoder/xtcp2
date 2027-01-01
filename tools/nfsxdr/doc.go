// Package nfsxdr reads type definitions written in the RPC language of
// RFC 4506 section 6, as the NFS specifications are written in it, and
// decodes XDR bytes by them.
//
// xdr.go reads the language into a Spec, a namespace of types and
// constants. walk.go decodes bytes as a value of one of its types into
// a tree of Fields, each saying where a value lies and how long it is,
// or an error naming where the bytes stopped matching the type.
// schemas.go holds the definitions of the programs on the wire in the
// capture corpus, under xdr/, and maps each procedure to the types of
// its arguments and its results.
package nfsxdr
