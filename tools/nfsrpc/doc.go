// Package nfsrpc is a raw ONC RPC client: it sends a call's bytes to a
// server and returns the reply's, over UDP or TCP, and knows nothing of what
// a program's procedures mean. It is the server side of the NFS fuzzing
// (docs/nfs/analysis-plan.md, N6): the requests the kernel's nfsd answers
// are built here and sent to it.
//
// The message forms are RFC 5531 section 9's, the AUTH_SYS credential RFC
// 1831 Appendix A's, and the stream record marking RFC 5531 section 11's.
// The statuses are named as the kernel names them (include/linux/sunrpc/
// msg_prot.h), which are the RFC's numbers.
package nfsrpc
