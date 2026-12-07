//go:build gobridge_write

package gobridge

import (
	"net/netip"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// The vni writes at iproute2 v7.2.0 (bridge/vni.c): vni add (RTM_NEWTUNNEL)
// and vni del/delete (RTM_DELTUNNEL), both vni_modify (82-147) with
// parse_vni_filter (43-80). The leads are in
// upstream/iproute2-bridge-write.md, increment 28:
//   - keywords are exact (strcmp): dev, vni, group, remote, help; any other
//     word is skipped (B113). A second vni, or a second group/remote, is
//     duparg ("vni", "destination", B113). dev may repeat, the last winning.
//   - group and remote both send ENTRY_GROUP/GROUP6; group must be multicast
//     (invarg "invalid group address"), remote need not be (B111). The
//     address is get_addr(AF_UNSPEC): default/all/any are AF_UNSPEC and send
//     an attribute of type 0 (B111); a bad address exits 1 (B112).
//   - vni is atoi into a __u32 with no client check (B107); a comma list and
//     ranges are undocumented (B108, B109); END is sent only when non-zero.
//   - the request buffer disagrees with itself: the nest is bounded by
//     sizeof(req) (1048) but its children by 1024, so a long list drops
//     children (B110) and, from the item whose nest header no longer fits,
//     overflows req on the stack and aborts bridge (SIGABRT, rc 134).
//     gobridge lays out exactly the bytes bridge sends and prints the same
//     bound lines; at the overflow it does not corrupt memory but reproduces
//     bridge's abort (the stack-smashing line and rc 134).

// The words vni_modify parses beyond dev, vni and help.
const (
	wordGroup  = "group"
	wordRemote = "remote"
)

// vniReqMaxCst is sizeof(req): the nlmsghdr, a tunnel_msg and char buf[1024],
// the bound addattr_nest passes. vniChildMaxCst is the bare 1024 every child
// passes (vni.c:68-75, the B110 disagreement). vniBoundMsg is addattr_l's.
const (
	vniReqMaxCst   = xtcpnl.NlMsgHdrSizeCst + xtcpnl.TunnelMsgSizeCst + xtcpnl.BrVniWriteBufCst
	vniChildMaxCst = 1024
	vniBoundMsg    = "addattr_l ERROR: message exceeded bound of %d\n"
)

// vniAddr is get_addr(dst, s, AF_UNSPEC)'s inet_prefix, trimmed to what
// parse_vni_filter reads: the family (AF_UNSPEC for default/all/any, else
// AF_INET or AF_INET6) and the address bytes (none for AF_UNSPEC).
type vniAddr struct {
	family uint8
	data   []byte
}

// vniModify is vni_modify; word is do_vni's sub-command (add, del or delete,
// matched exactly there), args what follows it.
func (r *runner) vniModify(word string, args []string) error {
	cmd := uint16(unix.RTM_DELTUNNEL)
	if word == "add" { // do_vni's strcmp
		cmd = unix.RTM_NEWTUNNEL
	}
	var (
		dev      string
		vni      string
		haveVni  bool
		daddr    vniAddr
		haveAddr bool
	)
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case wordDev:
			i++ // NEXT_ARG
			if i >= len(args) {
				return r.incomplete()
			}
			dev = args[i]
		case wordVni:
			i++
			if i >= len(args) {
				return r.incomplete()
			}
			if haveVni {
				return r.duparg("vni", args[i])
			}
			vni, haveVni = args[i], true
		case wordGroup, wordRemote:
			group := args[i] == wordGroup
			i++
			if i >= len(args) {
				return r.incomplete()
			}
			if haveAddr {
				return r.duparg("destination", args[i])
			}
			a, ok := r.getVniAddr(args[i])
			if !ok {
				return r.badAddr(args[i])
			}
			if group && !isInetMulti(a) {
				return r.invarg("invalid group address", args[i])
			}
			daddr, haveAddr = a, true
		default:
			if args[i] == helpWord {
				return r.vniUsage()
			}
		}
	}
	if dev == "" || !haveVni { // the required check (B113: it follows the address parse)
		r.errf("Device and VNI ID are required arguments.\n")
		return retCode(-1)
	}
	m, overflow := r.parseVniFilter(vni, daddr, haveAddr)
	idx, err := r.nameToIndex(dev)
	if err != nil {
		return err
	}
	if idx == 0 {
		r.errf("Cannot find vxlan device \"%s\"\n", dev)
		if overflow {
			return r.vniAbort()
		}
		return retCode(-1)
	}
	m.Ifindex = idx
	sendErr := r.deliverWrite(xtcpnl.BuildBrVniWriteRequest(m, cmd, r.nextSeq()))
	if overflow {
		// The stack canary aborts at vni_modify's return whatever the body
		// did, so the request is sent (and acked) first (B110).
		return r.vniAbort()
	}
	return sendErr
}

// parseVniFilter is parse_vni_filter: a strtok(",") split, the first '-' a
// range, atoi into a __u32 (END only when non-zero), and the group in every
// nest, under GROUP/GROUP6 or, for an AF_UNSPEC address, type 0 (B111). It
// mirrors libnetlink's two bounds (B110): a child past 1024 prints the bound
// line and is dropped, each child tried on its own, so a 4-byte type-0 group
// can follow a refused START; a nest header past 1048 overflows the request —
// overflow is true, and the entry is not laid out.
func (r *runner) parseVniFilter(vniList string, group vniAddr, haveGroup bool) (m *xtcpnl.BrVniModify, overflow bool) {
	groupType := uint16(unix.AF_UNSPEC) // 0 for a non-inet address (B111)
	if haveGroup && isInet(group) {
		groupType = xtcpnl.VxlanVnifilterEntryGroup
		if group.family == unix.AF_INET6 {
			groupType = xtcpnl.VxlanVnifilterEntryGroup6
		}
	}
	m = &xtcpnl.BrVniModify{}
	length := xtcpnl.NlMsgHdrSizeCst + xtcpnl.TunnelMsgSizeCst // NLMSG_LENGTH(tunnel_msg)
	for _, item := range splitComma(vniList) {
		var start, end uint32
		if lo, hi, isRange := strings.Cut(item, "-"); isRange {
			start = uint32(atoi(lo))
			end = uint32(atoi(hi))
		} else {
			start = uint32(atoi(item))
		}
		if length+rtaSpace(0) > vniReqMaxCst { // addattr_nest's header does not fit
			r.errf(vniBoundMsg, vniReqMaxCst)
			r.errf(vniBoundMsg, vniChildMaxCst) // START, then the kernel never sees it
			if end != 0 {
				r.errf(vniBoundMsg, vniChildMaxCst)
			}
			if haveGroup {
				r.errf(vniBoundMsg, vniChildMaxCst)
			}
			overflow = true
			continue
		}
		length += rtaSpace(0) // the nest header
		// Each child is tried on its own against 1024 (vni.c:70-74), so a
		// refused START still leaves END and the group their own try.
		e := xtcpnl.BrVniEntry{Start: start}
		if length+rtaSpace(4) > vniChildMaxCst { // START
			r.errf(vniBoundMsg, vniChildMaxCst)
			e.NoStart = true
		} else {
			length += rtaSpace(4)
		}
		if end != 0 { // END only when non-zero (B108)
			if length+rtaSpace(4) > vniChildMaxCst {
				r.errf(vniBoundMsg, vniChildMaxCst)
			} else {
				e.End, e.HasEnd = end, true
				length += rtaSpace(4)
			}
		}
		if haveGroup { // the group goes into every nest (B113)
			if length+rtaSpace(len(group.data)) > vniChildMaxCst {
				r.errf(vniBoundMsg, vniChildMaxCst)
			} else {
				e.GroupType, e.Group, e.HasGroup = groupType, group.data, true
				length += rtaSpace(len(group.data))
			}
		}
		m.Entries = append(m.Entries, e)
	}
	return m, overflow
}

// vniAbort is bridge's stack-protector failure at vni_modify's return (B110):
// the line glibc prints, and exit 134 (SIGABRT), which also ends a batch.
func (r *runner) vniAbort() error {
	r.errf("*** stack smashing detected ***: terminated\n")
	return exitCode(134)
}

// badAddr is get_addr's failure for AF_UNSPEC: lib/utils.c:738-746 prints
// this and exits 1 (B112), a third rc beside duparg's and the required
// check's.
func (r *runner) badAddr(s string) error { return r.badAddrFamily(s, unix.AF_UNSPEC) }

// badAddrFamily is get_addr's failure for any family: family_name_verbose
// (utils.c:731-736) names it, "any valid" for AF_UNSPEC (B121).
func (r *runner) badAddrFamily(s string, family uint8) error {
	name := "???"
	switch family {
	case unix.AF_UNSPEC:
		name = "any valid"
	case unix.AF_INET:
		name = "inet"
	case unix.AF_INET6:
		name = "inet6"
	}
	r.errf("Error: %s address is expected rather than \"%s\".\n", name, s)
	return exitCode(1)
}

// getVniAddr is get_addr(dst, s, AF_UNSPEC), vni_modify's call.
func (r *runner) getVniAddr(s string) (vniAddr, bool) { return getAddr(s, unix.AF_UNSPEC) }

// getAddr is get_addr(dst, s, family) for bridge's three families
// (__get_addr_1, utils.c): default is the family with af_byte_len zero
// bytes (none for AF_UNSPEC, 4 for inet, 16 for inet6), all and any the
// family with no bytes (B111, B121); an address with a ':' is IPv6
// (inet_pton) and anything else IPv4 by get_addr_ipv4's inet_aton rules,
// each refused when the family asks for the other. ok is false when
// get_addr would exit 1.
func getAddr(s string, family uint8) (vniAddr, bool) {
	switch s {
	case "default":
		n := 0
		switch family {
		case unix.AF_INET:
			n = 4
		case unix.AF_INET6:
			n = 16
		}
		return vniAddr{family: family, data: make([]byte, n)}, true
	case wordAll, "any":
		return vniAddr{family: family}, true
	}
	if strings.IndexByte(s, ':') >= 0 {
		if family != unix.AF_UNSPEC && family != unix.AF_INET6 {
			return vniAddr{}, false
		}
		a, ok := getVniAddrIPv6(s)
		if !ok {
			return vniAddr{}, false
		}
		b := a.As16()
		return vniAddr{family: unix.AF_INET6, data: b[:]}, true
	}
	if family != unix.AF_UNSPEC && family != unix.AF_INET {
		return vniAddr{}, false
	}
	b, ok := getVniAddrIPv4(s)
	if !ok {
		return vniAddr{}, false
	}
	return vniAddr{family: unix.AF_INET, data: b[:]}, true
}

// getVniAddrIPv4 is get_addr_ipv4: up to four strtoul (base 0) parts of at
// most 255, '.'-separated, nothing after. mdb.go's getAddrIPv4 is the same
// walk but keeps no bytes, which vni_modify needs.
func getVniAddrIPv4(s string) ([4]byte, bool) {
	var b [4]byte
	for i := 0; i < 4; i++ {
		v, rest, ok := strtoul(s, 0)
		if !ok || v > 255 {
			return [4]byte{}, false
		}
		b[i] = byte(v)
		if rest == "" {
			return b, true
		}
		if i == 3 || rest[0] != '.' {
			return [4]byte{}, false
		}
		s = rest[1:]
	}
	return [4]byte{}, false
}

// getVniAddrIPv6 is get_addr_1(AF_INET6): inet_pton, no zone, a real v6.
func getVniAddrIPv6(s string) (netip.Addr, bool) {
	a, err := netip.ParseAddr(s)
	if err != nil || a.Zone() != "" || !a.Is6() {
		return netip.Addr{}, false
	}
	return a, true
}

// isInet is is_addrtype_inet: a parsed INET or INET6 address.
func isInet(a vniAddr) bool { return a.family == unix.AF_INET || a.family == unix.AF_INET6 }

// isInetMulti is is_addrtype_inet_multi: inet and a multicast address (v4
// 224.0.0.0/4, v6 ff00::/8).
func isInetMulti(a vniAddr) bool {
	switch a.family {
	case unix.AF_INET:
		return len(a.data) == 4 && a.data[0] >= 224 && a.data[0] <= 239
	case unix.AF_INET6:
		return len(a.data) == 16 && a.data[0] == 0xff
	}
	return false
}

// splitComma is strtok(s, ","): the non-empty comma-separated fields, so
// leading, repeated and trailing commas are skipped (B109).
func splitComma(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' })
}

// rtaSpace is RTA_SPACE(payload) = RTA_ALIGN(RTA_LENGTH(payload)), the bytes
// an attribute of that payload adds to nlmsg_len.
func rtaSpace(payload int) int { return (4 + payload + 3) &^ 3 }
