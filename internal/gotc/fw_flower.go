//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"math/bits"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// tc/f_flower.c flower_parse_opt at iproute2 v7.2.0 (lines 1640-2333),
// with its helpers in fw_flower_l2.go, fw_flower_l3.go, fw_flower_enc.go
// and fw_flower_ct.go. `tc chain add ... flower` templates come here too,
// through filterModify. The leads are W321-W410 and K90-K112
// (docs/netlink/upstream/iproute2-tc-flower-write.md).
//
// The keyword chain is tc's, in tc's order, with its strcmp and matches()
// split (flowerKeywords): `i`, `ip` and `ip_` are ip_flags (W321), `skip`
// is skip_hw (W322), `t` is tcp_flags (W323), `a` is arp_tip (W324) and
// `d` dst_mac (W325). Nothing is checked for repeats: each is appended and
// the kernel keeps the last (W346-W349). Within the loop an addattr past
// MAX_MSG prints its error and is dropped, and the request is still sent
// (W341); after it, one ends the parse with -1.

// flowerState is flower_parse_opt's locals. The ethertypes are host order:
// tc keeps them as __be16 and compares them with htons'd constants.
type flowerState struct {
	tcProto     uint16 // TC_H_MIN(tcm_info), never changed
	ethType     uint16 // moved by vlan_ethtype, cvlan_ethtype and ppp_proto
	vlanEthtype uint16
	numOfVlans  uint8
	ipProto     uint8
	flags       uint32 // TCA_FLOWER_FLAGS: verbose, skip_hw, skip_sw
	// mtf and dstFlags with their masks are the ip_flags and enc_flags
	// words, ORed across repeats (W352).
	mtf, mtfMask, dstFlags, dstFlagsMask uint32
	mplsOld, mplsNew                     bool
	// refusal is the first refusal by name that waits for the parse to
	// succeed (W370, W372).
	refusal error
}

// flowerArm is one link of the keyword chain: handled false passes the
// word to the next link; rest is the words left after it.
type flowerArm func(r *runner, m *fmod, st *flowerState, args []string) (rest []string, handled bool, err error)

// flowerArms is the keyword chain in tc's order, in four links so that no
// one switch outgrows gocyclo: meta (classid to indev), L2 (num_of_vlans to
// ip_proto's neighbors), L3 (ip_proto to ppp_proto) and enc (enc_dst_ip to
// cfm).
var flowerArms = []flowerArm{flowerMetaArm, flowerL2Arm, flowerL3Arm, flowerEncArm}

// parseFlowerFopt is flower_parse_opt. TCA_OPTIONS is always added, as an
// addattr_l of no data whose length is patched at the end, so it has no
// NLA_F_NESTED (W340); then the loop's attributes in argv order, FLAGS
// always, KEY_FLAGS and its mask only for a non-zero mask, ENC_FLAGS
// likewise, and ETH_TYPE last unless the protocol is all.
func parseFlowerFopt(r *runner, m *fmod) error {
	if m.a.hasHandle {
		h, ok := getU32(m.handle, 0)
		if !ok {
			r.errf("Illegal \"handle\"\n")
			return errKindParse
		}
		m.w.Handle = h
	}
	tcProto := bits.ReverseBytes16(uint16(m.w.Info)) // TC_H_MIN(tcm_info), ntohs'd
	st := &flowerState{tcProto: tcProto, ethType: tcProto, ipProto: 0xff}
	tail := m.ops.begin(maxMsg, xtcpnl.TcaOptions)
	args := m.rest
	for len(args) > 0 {
		rest, err := r.flowerWord(m, st, args)
		if err != nil {
			return err
		}
		args = rest
	}
	if !st.done(m) {
		return errKindParse
	}
	m.ops.end(tail)
	return st.refusal
}

// flowerWord runs one word through the chain; a word no link takes is
// "What is" (unless it is help) and explain(), -1.
func (r *runner) flowerWord(m *fmod, st *flowerState, args []string) ([]string, error) {
	for _, arm := range flowerArms {
		rest, handled, err := arm(r, m, st, args)
		if err != nil {
			return nil, err
		}
		if handled {
			return rest, nil
		}
	}
	if args[0] != helpWord {
		r.errf("What is \"%s\"?\n", args[0])
	}
	r.errf("%s", flowerUsage)
	return nil, errKindParse
}

// done is parse_done: each addattr32 here returns -1 past MAX_MSG, which
// ends the parse (rc 1), unlike the loop's.
func (st *flowerState) done(m *fmod) bool {
	if !flowerPut32(&m.ops, xtcpnl.TcaFlowerFlags, binary.LittleEndian.AppendUint32(nil, st.flags)) {
		return false
	}
	if st.mtfMask != 0 {
		if !flowerPut32(&m.ops, xtcpnl.TcaFlowerKeyFlags, binary.BigEndian.AppendUint32(nil, st.mtf)) ||
			!flowerPut32(&m.ops, xtcpnl.TcaFlowerKeyFlagsMask, binary.BigEndian.AppendUint32(nil, st.mtfMask)) {
			return false
		}
	}
	if st.dstFlagsMask != 0 {
		if !flowerPut32(&m.ops, xtcpnl.TcaFlowerKeyEncFlags, binary.BigEndian.AppendUint32(nil, st.dstFlags)) ||
			!flowerPut32(&m.ops, xtcpnl.TcaFlowerKeyEncFlagsMask, binary.BigEndian.AppendUint32(nil, st.dstFlagsMask)) {
			return false
		}
	}
	if st.tcProto != unix.ETH_P_ALL {
		if !flowerPut32(&m.ops, xtcpnl.TcaFlowerKeyEthType, binary.BigEndian.AppendUint16(nil, st.tcProto)) {
			return false
		}
	}
	return true
}

// flowerPut32 is an addattr whose -1 the caller checks: it reports whether
// the attribute fitted.
func flowerPut32(ops *fops, t uint16, b []byte) bool {
	n := len(ops.ops)
	ops.put(maxMsg, t, b)
	return len(ops.ops) > n
}

// flowerVal is an arm's NEXT_ARG, then parse on the words from the value
// on; a false is `Illegal "name"` and -1 (name "" prints nothing: the
// helper printed its own). It returns the words after the value.
func (r *runner) flowerVal(args []string, name string, parse func(v []string) (bool, error)) ([]string, bool, error) {
	v, err := r.nextArg(args)
	if err != nil {
		return nil, true, err
	}
	ok, err := parse(v)
	if err != nil {
		return nil, true, err
	}
	if !ok {
		if name != "" {
			r.errf("Illegal \"%s\"\n", name)
		}
		return nil, true, errKindParse
	}
	return v[1:], true, nil
}

// flowerSetFlag sets a FLAGS bit: no value, nothing else.
func flowerSetFlag(st *flowerState, f uint32, args []string) ([]string, bool, error) {
	st.flags |= f
	return args[1:], true, nil
}

// flowerMetaArm is the chain from classid to indev.
func flowerMetaArm(r *runner, m *fmod, st *flowerState, args []string) ([]string, bool, error) {
	a := args[0]
	switch {
	case matches(a, wordClassid) || matches(a, wordFlowid):
		return r.flowerVal(args, wordClassid, func(v []string) (bool, error) {
			c, ok := tcClassid(v[0])
			if ok {
				m.ops.u32(maxMsg, xtcpnl.TcaFlowerClassid, c)
			}
			return ok, nil
		})
	case matches(a, "hw_tc"):
		return r.flowerHwTc(m, args)
	case matches(a, "ip_flags"):
		return r.flowerVal(args, "ip_flags", func(v []string) (bool, error) {
			return r.flowerParseFlags(v, false, &st.mtf, &st.mtfMask), nil
		})
	case a == "l2_miss":
		return r.flowerVal(args, "l2_miss", func(v []string) (bool, error) {
			return putU8(&m.ops, v[0], 10, xtcpnl.TcaFlowerL2Miss), nil
		})
	case matches(a, "verbose"):
		return flowerSetFlag(st, xtcpnl.TcaClsFlagsVerbose, args)
	case matches(a, wordSkipHw):
		return flowerSetFlag(st, xtcpnl.TcaClsFlagsSkipHw, args)
	case matches(a, wordSkipSw):
		return flowerSetFlag(st, xtcpnl.TcaClsFlagsSkipSw, args)
	}
	return flowerCtArm(r, m, st, args)
}

// flowerHwTc is hw_tc: strtoul base 0 into a __u32 (so 4294967297 is 1,
// W345, and "" is 0), anything left "Illegal TC index", 16 or more "TC
// index exceeds max range"; CLASSID is the parent's major with minor
// tc+0xFFE0.
func (r *runner) flowerHwTc(m *fmod, args []string) ([]string, bool, error) {
	v, err := r.nextArg(args)
	if err != nil {
		return nil, true, err
	}
	n, rest, _ := strtoul(v[0], 0)
	tc := cint.Low32(n) // __u32 tc = strtoul(...)
	if rest != "" {
		r.errf("Illegal TC index\n")
		return nil, true, errKindParse
	}
	if tc >= tcQoptMaxQueue {
		r.errf("TC index exceeds max range\n")
		return nil, true, errKindParse
	}
	classid := m.w.Parent&0xffff0000 | (tc+tcHMinPriority)&0xffff
	m.ops.u32(maxMsg, xtcpnl.TcaFlowerClassid, classid)
	return v[1:], true, nil
}
