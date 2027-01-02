// Package nfsmutate changes an RPC message's payload in one place: the
// arguments of a call or the results of a reply, read by the XDR walker
// (tools/nfsxdr) through the definition of the procedure they belong to.
//
// A change is made either to a field the walker found — a count put one
// past what the bytes hold, a word at its largest, a bit flipped, a value
// cut off — or, without regard to structure, to a byte. Which change, and
// where, is chosen by a seeded generator, so a run is repeated by its seed
// alone: the server side's runner (tools/nfsfuzz) and the reply side's
// proxy (nfsreplay serve) both change bytes through this package.
package nfsmutate
