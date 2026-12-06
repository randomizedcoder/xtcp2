//go:build gobridge_write

package gobridge

import (
	"math"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// The vlan writes at iproute2 v7.2.0 (bridge/vlan.c): vlan add and del
// (vlan_modify, 156-264), vlan set (vlan_option_set, 266-401) and vlan
// global set (vlan_global_option_set, 403-575). The values are kept as the
// C keeps them (upstream/iproute2-bridge-write.md, increment 27): vid and
// vid_end are atoi into a short, -1 meaning "not given" (B91-B95); add's
// range state survives a second vid (B96) and global set's vid_end its
// keyword (B97); tunnel_info replaces VLAN_INFO (B98) and its errors name
// the start token (B99); help is a prefix match in add, del and set that
// swallows the next word (B100); unknown words are ignored (B101); state is
// strtol into a u8 (B102); on/off returns -EINVAL where get_u* is invarg
// (B103); every number is base 0 (B104) and takes a sign (B105). set and
// global set look the device up as the loop reads it (B89's fifth text),
// and an attribute past addattr_l's bound is dropped with its message, the
// request sent without it (B106).

// The words the vlan writes parse.
const (
	wordVid        = "vid"
	wordPvid       = "pvid"
	wordUntagged   = "untagged"
	wordTunnelInfo = "tunnel_info"
)

// vlanReqHdrCst is NLMSG_LENGTH(sizeof(struct br_vlan_msg)), where
// vlan_option_set and vlan_global_option_set start, and vlanReqMaxCst is
// sizeof(req), the bound their addattr calls pass: the header, the
// br_vlan_msg and char buf[1024]. vlan_global_option_set passes a bare
// 1024 for every option but the vid (vlanGlobalOptMaxCst).
const (
	vlanReqHdrCst       = xtcpnl.NlMsgHdrSizeCst + xtcpnl.BrVlanMsgSizeCst
	vlanReqMaxCst       = vlanReqHdrCst + xtcpnl.BrVlanWriteBufCst
	vlanGlobalOptMaxCst = 1024
)

// vlanModify is vlan_modify; word is do_vlan's sub-command (a prefix of add
// or delete), args what follows it.
func (r *runner) vlanModify(word string, args []string) error {
	cmd := uint16(unix.RTM_DELLINK)
	if matches(word, "add") { // do_vlan tests add first
		cmd = unix.RTM_SETLINK
	}
	var (
		dev              string
		haveDev          bool
		vid, vidEnd      int16 = -1, -1
		vflags, flags    uint16
		tunnelSet        bool
		tunStart, tunEnd uint32
	)
	for i := 0; i < len(args); i++ {
		switch w := args[i]; w {
		case wordDev, wordVid:
			i++ // NEXT_ARG
			if i >= len(args) {
				return r.incomplete()
			}
			if w == wordDev {
				dev, haveDev = args[i], true
				continue
			}
			lo, hi, isRange := strings.Cut(args[i], "-")
			vid = cint.IntToShort(atoi(lo))
			if isRange {
				vidEnd = cint.IntToShort(atoi(hi))
				vflags |= xtcpnl.BridgeVlanInfoRangeBegin
			}
		case wordSelf:
			flags |= bridgeFlagsSelf
		case wordMaster:
			flags |= bridgeFlagsMaster
		case wordPvid:
			vflags |= xtcpnl.BridgeVlanInfoPvid
		case wordUntagged:
			vflags |= xtcpnl.BridgeVlanInfoUntagged
		case wordTunnelInfo:
			var err error
			if i, tunStart, tunEnd, err = r.parseTunnelInfo(args, i, tunEnd); err != nil {
				return err
			}
			tunnelSet = true
		default:
			if matches(w, helpWord) { // B100
				i++
				if i >= len(args) {
					return r.incomplete()
				}
			}
		}
	}
	if !haveDev || vid == -1 { // B92
		r.errf("Device and VLAN ID are required arguments.\n")
		return retCode(-1)
	}
	idx, err := r.nameToIndex(dev)
	if err != nil {
		return err
	}
	if idx == 0 {
		r.errf("Cannot find bridge device \"%s\"\n", dev)
		return retCode(-1)
	}
	if vid >= 4096 { // a negative short passes (B93)
		r.errf("Invalid VLAN ID \"%d\"\n", cint.ShortBits(vid))
		return retCode(-1)
	}
	if vflags&xtcpnl.BridgeVlanInfoRangeBegin != 0 {
		if vidEnd == -1 || vidEnd >= 4096 || vid >= vidEnd {
			r.errf("Invalid VLAN range \"%d-%d\"\n", cint.ShortBits(vid), cint.ShortBits(vidEnd))
			return retCode(-1)
		}
		if vflags&xtcpnl.BridgeVlanInfoPvid != 0 { // read before tunnel_info replaces VLAN_INFO (B98)
			r.errf("pvid cannot be configured for a vlan range\n")
			return retCode(-1)
		}
	}
	m := xtcpnl.BrVlanModify{Ifindex: cint.Int(idx), Flags: flags}
	start, end := cint.ShortBits(vid), cint.ShortBits(vidEnd)
	switch {
	case tunnelSet && vidEnd != -1 && int(vidEnd)-int(start) > 0: // add_tunnel_info_range
		m.Tunnels = []xtcpnl.BrVlanTunnel{
			{ID: tunStart, Vid: start, Flags: xtcpnl.BridgeVlanInfoRangeBegin},
			{ID: tunEnd, Vid: end, Flags: xtcpnl.BridgeVlanInfoRangeEnd},
		}
	case tunnelSet: // one vid: the end id is dropped (B98)
		m.Tunnels = []xtcpnl.BrVlanTunnel{{ID: tunStart, Vid: start}}
	case vidEnd != -1: // add_vlan_info_range
		m.Vlans = []xtcpnl.BrVlanVinfo{
			{Flags: vflags, Vid: start},
			{Flags: vflags&^xtcpnl.BridgeVlanInfoRangeBegin | xtcpnl.BridgeVlanInfoRangeEnd, Vid: end},
		}
	default:
		m.Vlans = []xtcpnl.BrVlanVinfo{{Flags: vflags, Vid: start}}
	}
	return r.deliverWrite(xtcpnl.BuildBrVlanModifyRequest(&m, cmd, r.nextSeq()))
}

// parseTunnelInfo is parse_tunnel_info, at args[i] == "tunnel_info": the
// index of the last word read, and the start and end ids. Like the C, which
// writes *tun_id_end only for a range, a single id keeps prevEnd, the end a
// repeated tunnel_info left.
func (r *runner) parseTunnelInfo(args []string, i int, prevEnd uint32) (next int, start, end uint32, err error) {
	end = prevEnd
	i++ // NEXT_ARG
	if i >= len(args) {
		return i, 0, 0, r.incomplete()
	}
	if !matches(args[i], "id") {
		return i, 0, 0, r.invarg("tunnel id expected", args[i])
	}
	i++
	if i >= len(args) {
		return i, 0, 0, r.incomplete()
	}
	lo, hi, isRange := strings.Cut(args[i], "-")
	// strchr's '\0' over the '-' leaves *argv the start: both halves' errors
	// name it (B99).
	start, ok := getU32(lo)
	if !ok || start >= 1<<24 {
		return i, 0, 0, r.invarg("invalid tun id", lo)
	}
	if isRange {
		if end, ok = getU32(hi); !ok || end >= 1<<24 {
			return i, 0, 0, r.invarg("invalid tun id", lo)
		}
	}
	return i, start, end, nil
}

// vlanOpts is the nest vlan_option_set and vlan_global_option_set build:
// its options, and the request's length as addattr_l tests it.
type vlanOpts struct {
	r    *runner
	opts []xtcpnl.BrVlanOpt
	n    int // nlmsg_len
}

func newVlanOpts(r *runner) *vlanOpts {
	return &vlanOpts{r: r, n: vlanReqHdrCst + xtcpnl.RTAttrSizeCst} // the header, then addattr_nest
}

// add is addattr_l: past maxlen the attribute is dropped with the message,
// and the C, which ignores the -1, carries on (B106).
func (v *vlanOpts) add(o xtcpnl.BrVlanOpt, maxlen int) {
	if v.n+o.RTAttrLen() > maxlen {
		v.r.errf("addattr_l ERROR: message exceeded bound of %d\n", maxlen)
		return
	}
	v.n += o.RTAttrLen()
	v.opts = append(v.opts, o)
}

// vlanDev is set's and global set's inline ll_name_to_index.
func (r *runner) vlanDev(dev string) (uint32, error) {
	idx, err := r.nameToIndex(dev)
	if err != nil {
		return 0, err
	}
	if idx == 0 {
		r.errf("Cannot find network device \"%s\"\n", dev) // B89
		return 0, retCode(-1)
	}
	return idx, nil
}

// vlanOptVid is set's and global set's vid arm: the vid, the range end or
// -1, and whether the word was a range, which assigns vid_end even when the
// end is the -1 a narrowed 65535 makes. Their checks, unlike vlan_modify's,
// are in the loop.
func (r *runner) vlanOptVid(s string) (vid, vidEnd int16, isRange bool, err error) {
	vidEnd = -1
	lo, hi, isRange := strings.Cut(s, "-")
	vid = cint.IntToShort(atoi(lo))
	if isRange {
		vidEnd = cint.IntToShort(atoi(hi))
		if vid >= vidEnd || vidEnd >= 4096 {
			r.errf("Invalid VLAN range \"%d-%d\"\n", cint.ShortBits(vid), cint.ShortBits(vidEnd))
			return 0, 0, false, retCode(-1)
		}
	}
	if vid >= 4096 {
		r.errf("Invalid VLAN ID \"%d\"\n", cint.ShortBits(vid))
		return 0, 0, false, retCode(-1)
	}
	return vid, vidEnd, isRange, nil
}

// vlanSet is vlan_option_set; args follow `set`.
func (r *runner) vlanSet(args []string) error {
	o := newVlanOpts(r)
	var ifindex uint32
	haveDev, vid := false, int16(-1)
	for i := 0; i < len(args); i++ {
		w := args[i]
		switch w {
		case wordDev, wordVid, wordState, wordMcastRouter, wordMcastMaxGroups, wordNeighSuppress, wordNeighForwardGrat:
		default:
			if matches(w, helpWord) { // B100
				i++
				if i >= len(args) {
					return r.incomplete()
				}
			}
			continue // B101
		}
		i++ // NEXT_ARG
		if i >= len(args) {
			return r.incomplete()
		}
		v := args[i]
		switch w {
		case wordDev:
			idx, err := r.vlanDev(v)
			if err != nil {
				return err
			}
			ifindex, haveDev = idx, true
		case wordVid:
			var end int16
			var err error
			if vid, end, _, err = r.vlanOptVid(v); err != nil {
				return err
			}
			o.add(xtcpnl.BrVlanOptInfo(xtcpnl.BrVlanVinfo{Flags: xtcpnl.BridgeVlanInfoOnlyOpts, Vid: cint.ShortBits(vid)}), vlanReqMaxCst)
			if end != -1 {
				o.add(xtcpnl.BrVlanOptU16(xtcpnl.BridgeVlandbEntryRange, cint.ShortBits(end)), vlanReqMaxCst)
			}
		case wordState:
			n, end, _ := strtol(v, 10)
			state := cint.LongToInt(n) // int state = strtol(...)
			if v == "" || end != len(v) {
				state = int32(parseStpState(v))
			}
			if state == -1 { // B102
				r.errf("Error: invalid STP state\n")
				return retCode(-1)
			}
			o.add(xtcpnl.BrVlanOptU8(xtcpnl.BridgeVlandbEntryState, cint.SCharBits(cint.IntToSChar(state))), vlanReqMaxCst)
		case wordMcastRouter:
			n, ok := getUnsigned(v, math.MaxUint8)
			if !ok {
				return r.invarg("invalid mcast_router", v) // B103
			}
			o.add(vlanGlobalValue(vlanGlobalOpt{xtcpnl.BridgeVlandbEntryMcastRouter, 1}, n), vlanReqMaxCst)
		case wordMcastMaxGroups:
			n, ok := getUnsigned(v, math.MaxUint32)
			if !ok {
				return r.invarg("invalid mcast_max_groups", v)
			}
			o.add(vlanGlobalValue(vlanGlobalOpt{xtcpnl.BridgeVlandbEntryMcastMaxGroups, 4}, n), vlanReqMaxCst)
		default: // neigh_suppress, neigh_forward_grat
			on, err := r.parseOnOff(w, v)
			if err != nil {
				return err // -EINVAL: rc 234 (B103)
			}
			t := uint16(xtcpnl.BridgeVlandbEntryNeighSuppress)
			if w == wordNeighForwardGrat {
				t = xtcpnl.BridgeVlandbEntryNeighForwardGrat
			}
			o.add(xtcpnl.BrVlanOptU8(t, on), vlanReqMaxCst)
		}
	}
	if !haveDev || vid == -1 { // after the loop (B101), and B92's sentinel
		r.errf("Device and VLAN ID are required arguments.\n")
		return retCode(-1)
	}
	req := xtcpnl.BrVlanOpts{Ifindex: ifindex, Opts: o.opts}
	return r.deliverWrite(xtcpnl.BuildBrVlanOptsRequest(&req, r.nextSeq()))
}

// vlanGlobalOpt is one of vlan_global_option_set's option words: its
// attribute and width (1, 2, 4 or 8 bytes).
type vlanGlobalOpt struct {
	typ   uint16
	width int
}

// vlanGlobalOpts are vlan_global_option_set's options (vlan.c:465-557).
var vlanGlobalOpts = map[string]vlanGlobalOpt{
	"mcast_snooping":                {xtcpnl.BridgeVlandbGoptsMcastSnooping, 1},
	"mcast_querier":                 {xtcpnl.BridgeVlandbGoptsMcastQuerier, 1},
	"mcast_igmp_version":            {xtcpnl.BridgeVlandbGoptsMcastIgmpVersion, 1},
	"mcast_mld_version":             {xtcpnl.BridgeVlandbGoptsMcastMldVersion, 1},
	"mcast_last_member_count":       {xtcpnl.BridgeVlandbGoptsMcastLastMemberCnt, 4},
	"mcast_startup_query_count":     {xtcpnl.BridgeVlandbGoptsMcastStartupQueryCnt, 4},
	"mcast_last_member_interval":    {xtcpnl.BridgeVlandbGoptsMcastLastMemberIntvl, 8},
	"mcast_membership_interval":     {xtcpnl.BridgeVlandbGoptsMcastMembershipIntvl, 8},
	"mcast_querier_interval":        {xtcpnl.BridgeVlandbGoptsMcastQuerierIntvl, 8},
	"mcast_query_interval":          {xtcpnl.BridgeVlandbGoptsMcastQueryIntvl, 8},
	"mcast_query_response_interval": {xtcpnl.BridgeVlandbGoptsMcastQueryResponseIntvl, 8},
	"mcast_startup_query_interval":  {xtcpnl.BridgeVlandbGoptsMcastStartupQueryIntvl, 8},
	"msti":                          {xtcpnl.BridgeVlandbGoptsMsti, 2},
}

// vlanGlobalSet is vlan_global_option_set; args follow `global set`.
func (r *runner) vlanGlobalSet(args []string) error {
	o := newVlanOpts(r)
	var ifindex uint32
	haveDev, vid, vidEnd := false, int16(-1), int16(-1) // vid_end is the function's (B97)
	for i := 0; i < len(args); i++ {
		w := args[i]
		opt, isOpt := vlanGlobalOpts[w]
		if w != wordDev && w != wordVid && !isOpt {
			if w == helpWord { // strcmp here (B100)
				i++
				if i >= len(args) {
					return r.incomplete()
				}
			}
			continue // B101
		}
		i++ // NEXT_ARG
		if i >= len(args) {
			return r.incomplete()
		}
		v := args[i]
		switch w {
		case wordDev:
			idx, err := r.vlanDev(v)
			if err != nil {
				return err
			}
			ifindex, haveDev = idx, true
		case wordVid:
			var end int16
			var isRange bool
			var err error
			if vid, end, isRange, err = r.vlanOptVid(v); err != nil {
				return err
			}
			if isRange {
				vidEnd = end
			}
			o.add(xtcpnl.BrVlanOptU16(xtcpnl.BridgeVlandbGoptsID, cint.ShortBits(vid)), vlanReqMaxCst)
			if vidEnd != -1 {
				o.add(xtcpnl.BrVlanOptU16(xtcpnl.BridgeVlandbGoptsRange, cint.ShortBits(vidEnd)), vlanReqMaxCst)
			}
		default:
			n, ok := getUnsigned(v, math.MaxUint64>>(64-8*opt.width))
			if !ok {
				return r.invarg("invalid "+w, v) // B103
			}
			o.add(vlanGlobalValue(opt, n), vlanGlobalOptMaxCst)
		}
	}
	if !haveDev || vid == -1 {
		r.errf("Device and VLAN ID are required arguments.\n")
		return retCode(-1)
	}
	req := xtcpnl.BrVlanOpts{Ifindex: ifindex, Global: true, Opts: o.opts}
	return r.deliverWrite(xtcpnl.BuildBrVlanOptsRequest(&req, r.nextSeq()))
}

// vlanGlobalValue lays n out at opt's width, for global set's options and
// set's two numbers; getUnsigned has bounded it.
func vlanGlobalValue(opt vlanGlobalOpt, n uint64) xtcpnl.BrVlanOpt {
	switch opt.width {
	case 1:
		v, _ := cint.U8From64(n)
		return xtcpnl.BrVlanOptU8(opt.typ, v)
	case 2:
		v, _ := cint.U16From64(n)
		return xtcpnl.BrVlanOptU16(opt.typ, v)
	case 4:
		v, _ := cint.U32From64(n)
		return xtcpnl.BrVlanOptU32(opt.typ, v)
	}
	return xtcpnl.BrVlanOptU64(opt.typ, n)
}
