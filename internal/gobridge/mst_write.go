//go:build gobridge_write

package gobridge

import (
	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// bridge/mst.c mst_set (164-242) at iproute2 v7.2.0: `bridge mst set dev
// DEV msti MSTI state STATE`, one RTM_SETLINK whose IFLA_AF_SPEC holds
// IFLA_BRIDGE_MST > IFLA_BRIDGE_MST_ENTRY. Unknown words are ignored, bar a
// prefix of help (B85's contrast). The MSTI check tests the state's first
// byte, not the MSTI's (B86), and the MSTI is strtol narrowed to __u16
// (B87). `mst s` reaches here: do_mst matches set before show (B88).

// mstWrite is mst_set; args follow `set`.
func (r *runner) mstWrite(args []string) error {
	var dev, msti, state *string
	for i := 0; i < len(args); i++ {
		var dst **string
		switch args[i] {
		case wordDev:
			dst = &dev
		case "msti":
			dst = &msti
		case wordState:
			dst = &state
		default:
			if matches(args[i], helpWord) {
				return r.mstUsage()
			}
			continue
		}
		i++ // NEXT_ARG
		if i >= len(args) {
			return r.incomplete()
		}
		*dst = &args[i]
	}
	if dev == nil || msti == nil || state == nil {
		r.errf("Device, MSTI and state are required arguments.\n")
		return retCode(-1)
	}
	idx, err := r.nameToIndex(*dev)
	if err != nil {
		return err
	}
	if idx == 0 {
		return r.nodev(*dev)
	}

	m, mEnd, _ := strtol(*msti, 10)
	// mst.c:208 tests *s, the state, where *m was meant (B86).
	if *state == "" || mEnd != len(*msti) {
		r.errf("Error: invalid MSTI\n")
		return retCode(-1)
	}
	n, sEnd, _ := strtol(*state, 10)
	st := cint.LongToInt(n) // int state = strtol(...)
	if *state == "" || sEnd != len(*state) {
		st = int32(parseStpState(*state))
	}
	st8, ok := cint.U8(int(st))
	if !ok {
		r.errf("Error: invalid STP port state\n")
		return retCode(-1)
	}
	w := xtcpnl.BrLinkWrite{Ifindex: cint.Int(idx), Mst: &xtcpnl.BrMstEntry{Msti: cint.LongToU16(m), State: st8}}
	return r.deliverWrite(xtcpnl.BuildBrLinkWriteRequest(&w, r.nextSeq()))
}
