package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// Seeds for the server side of the fuzzing (docs/nfs/analysis-plan.md,
// N6-T02): the corpus's NFS calls, each written to a file as the client
// sent it, for the raw RPC runner to send to the kernel's nfsd again.

// isSeed says whether M can be sent to an nfsd again as it is: a call of
// the NFS program whose credentials are AUTH_SYS's or nobody's. A call
// under RPCSEC_GSS carries the handle of a context that existed only
// between the capture's client and server, and is no seed without it.
func isSeed(m *message) bool {
	return m.rpc.call && m.rpc.prog == progNFS && m.rpc.wrapped == "" &&
		len(m.raw) >= 28 && be32(m.raw[24:28]) != rpcGSS
}

// seedName is a seed's file name: the capture, the message's place in it,
// and the NFS version. The frame carrying the message's first byte does
// not do: on TCP, one frame can end one message and start the next.
func seedName(c *capture, ordinal int, m *message) string {
	return fmt.Sprintf("%s-%06d-v%d.rpc", c.name, ordinal, m.rpc.vers)
}

// writeSeeds writes every seed of CAPTURES to DIR, and says how many.
func writeSeeds(captures []*capture, dir string) (int, error) {
	n := 0
	for _, c := range captures {
		for i, m := range c.messages {
			if !isSeed(m) {
				continue
			}
			if err := os.WriteFile(filepath.Join(dir, seedName(c, i, m)), m.raw, 0o600); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}
