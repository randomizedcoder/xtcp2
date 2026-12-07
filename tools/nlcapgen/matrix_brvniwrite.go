package main

import (
	"strconv"
	"strings"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
)

// The bridge vni write space (gobridge 28C): `bridge vni add`, `del` and
// `delete`, in one corpus directory, ws/brvniwrite.
//
// bridge's side is bridge/vni.c: vni_modify (RTM_NEWTUNNEL or
// RTM_DELTUNNEL, a tunnel_msg and one VXLAN_VNIFILTER_ENTRY nest per comma
// item) and parse_vni_filter, with lib/utils.c's get_addr and
// lib/libnetlink.c's addattr_l bounds. The kernel's side is
// drivers/net/vxlan/vxlan_vnifilter.c's vxlan_vnifilter_process,
// vxlan_process_vni_filter, vxlan_vni_add_del, vxlan_vni_add and
// vxlan_vni_del, and vxlan_core.c's vxlan_vni_in_use.
//
// Each write is the captured command; its setup is in Pre, and one readback
// records what the kernel kept: `bridge vni show dev <the vxlan>`, or
// `bridge fdb show dev vx1` for the default fdb entry a remote installs
// (K51). The rows pin the leads of docs/netlink/upstream/
// iproute2-bridge-write.md, increment 28 (B107-B113, K45-K52).
//
// Safety (K45, K52): the kernel adds every vni from START to END under RTNL,
// with an int counter, so an END of 4294967295 (or a lone START of it) never
// ends the loop. No add row has a range wider than brVniMaxWidth or ending
// above brVniMaxEnd, or a lone 4294967295; a lone START above 2^24 runs the
// loop once. 4294967295 appears only on a delete of a vni the fixture lacks,
// which ENOENT stops at once. TestBrVniWriteSpace checks every row with
// brVniItems, parse_vni_filter's model.
//
// Writes are plain only. Determinism: fixed MACs, addrgenmode none before
// up, IPv6 addresses nodad, no packets.

// brVniWriteModules are the modules the rows use.
var brVniWriteModules = []string{"vxlan"}

// The add rows' limits: no item wider than brVniMaxWidth vnis, and none
// ending above brVniMaxEnd (2^24+1, K45's edge).
const (
	brVniMaxWidth = 64
	brVniMaxEnd   = 16777217
)

// vnfVx0 is vx0, an external vxlan with VNI filtering and no lower device,
// up. vnfOffVx0 is the same without vnifilter (K50).
const (
	vnfVx0 = "ip link add vx0 address 02:00:00:00:01:10 type vxlan dstport 4789 external vnifilter" +
		" && ip link set vx0 addrgenmode none && ip link set vx0 up"
	vnfOffVx0 = "ip link add vx0 address 02:00:00:00:01:10 type vxlan dstport 4789 external" +
		" && ip link set vx0 addrgenmode none && ip link set vx0 up"
)

// vnfFix is vx0 alone (A and D without a lower device; K49 refuses a
// multicast group).
var vnfFix = []string{vnfVx0}

// vnfDevFix is vnifFix's d9 and vx1 (dstport 4790 over d9), d9 addressed
// and both up: a multicast group joins on d9 (K49, K51). Rows name vx1.
var vnfDevFix = append(clonePre(vnifFix[:2]),
	"ip addr add 10.0.0.1/24 dev d9 && ip addr add 2001:db8::1/64 dev d9 nodad",
	"ip link set vx1 up")

// vnfPopFix is vnfDevFix with vnis 10, 20-22, 30 (group 239.1.1.30) and 40
// (remote 10.0.0.40), for the delete rows and K48's re-add.
var vnfPopFix = append(clonePre(vnfDevFix),
	"bridge vni add dev vx1 vni 10 && bridge vni add dev vx1 vni 20-22"+
		" && bridge vni add dev vx1 vni 30 group 239.1.1.30 && bridge vni add dev vx1 vni 40 remote 10.0.0.40")

// vnfTwoFix is vnfFix plus vx1, a second vnifilter vxlan on vx0's port
// holding vni 15: vx0 cannot take 15 (K47's EEXIST).
var vnfTwoFix = []string{vnfVx0,
	"ip link add vx1 address 02:00:00:00:01:11 type vxlan dstport 4789 external vnifilter" +
		" && ip link set vx1 addrgenmode none && ip link set vx1 up",
	"bridge vni add dev vx1 vni 15"}

// vnfOffFix is vx0 without vnifilter (K50's EOPNOTSUPP, which Go names ENOTSUP).
var vnfOffFix = []string{vnfOffVx0}

// vnfDummyFix is d1, a dummy: not a vxlan (K50).
var vnfDummyFix = []string{
	"ip link add d1 address 02:00:00:00:01:01 type dummy && ip link set d1 addrgenmode none && ip link set d1 up"}

// brVniWriteFixes are the fixtures by name.
var brVniWriteFixes = map[string][]string{
	"vnf": vnfFix, "vnfdev": vnfDevFix, "vnfpop": vnfPopFix, "vnftwo": vnfTwoFix,
	"vnfoff": vnfOffFix, "vnfdummy": vnfDummyFix,
}

// brVniModifyKeywords are the words vni_modify's loop tests, for the space
// test.
var brVniModifyKeywords = []string{"dev", "vni", "group", "remote"}

// brVniFdbReadback is K51's: the default fdb entry a remote installs.
var brVniFdbReadback = []readback{{Name: "fdb", Cmd: "bridge fdb show dev vx1"}}

// brVniReadbackFor is the readback an accepted write gets: the vni table of
// the last device the words name, as vni_modify keeps the last `dev`.
func brVniReadbackFor(words string) []readback {
	dev := "vx0"
	f := strings.Fields(words)
	for i := 0; i+1 < len(f); i++ {
		if f[i] == "dev" {
			dev = f[i+1]
		}
	}
	return []readback{{Name: "vni", Cmd: "bridge vni show dev " + dev}}
}

// brVniList is n single vnis from first, comma-separated (B110's lists).
func brVniList(first, n int) string {
	items := make([]string, 0, n)
	for i := range n {
		items = append(items, strconv.Itoa(first+i))
	}
	return strings.Join(items, ",")
}

// brVniItem is one parse_vni_filter item: the START and END it sends (END 0
// is not sent).
type brVniItem struct{ start, end uint32 }

// brVniItems models parse_vni_filter (vni.c:45-80) on the words' last
// `vni` value: strtok(",") skips empty items, the first '-' splits a range,
// and each side is atoi into int, then __u32.
func brVniItems(words string) []brVniItem {
	f := strings.Fields(words)
	val := ""
	first := 0
	if len(f) > 1 && f[0] == "vni" {
		first = 2 // `vni add`: the subcommand, not the keyword
	}
	for i := first; i+1 < len(f); i++ {
		if f[i] == "vni" {
			val = f[i+1]
		}
	}
	var items []brVniItem
	for _, s := range strings.Split(val, ",") {
		if s == "" {
			continue
		}
		lo, hi, isRange := strings.Cut(s, "-")
		it := brVniItem{start: brVniAtoi(lo)}
		if isRange {
			it.end = brVniAtoi(hi)
		}
		items = append(items, it)
	}
	return items
}

// brVniAtoi is glibc's atoi into a __u32: strtol's leading digits (with an
// optional sign), clamped to LONG_MAX or LONG_MIN, then the low 32 bits.
func brVniAtoi(s string) uint32 {
	s = strings.TrimLeft(s, " \t\n\v\f\r")
	neg := false
	if s != "" && (s[0] == '-' || s[0] == '+') {
		neg = s[0] == '-'
		s = s[1:]
	}
	const over = 1<<63 + 1 // past either clamp
	var mag uint64
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		if mag < over {
			mag = min(mag*10+uint64(c-'0'), over)
		}
	}
	if neg {
		return cint.Low32(-min(mag, 1<<63)) // LONG_MIN's magnitude
	}
	return cint.Low32(min(mag, 1<<63-1))
}

// brvniwriteSpace: bridge vni add, del and delete.
func brvniwriteSpace() *space {
	var cmds []value
	rb := map[string][]readback{}
	addRb := func(kind brKind, fix, words string, r []readback) {
		val := bc(kind, fix, words, brVniWriteFixes[fix])
		cmds = append(cmds, val)
		rb[val.Name] = r
	}
	add := func(kind brKind, fix, words string) { addRb(kind, fix, words, brVniReadbackFor(words)) }

	// vni add on vx0: one vni, a range, a list, a remote, keyword orders.
	for _, w := range []string{
		"vni add dev vx0 vni 10", "vni add dev vx0 vni 10-20", "vni add dev vx0 vni 10,20-22,30", // B109
		"vni add dev vx0 vni 10 remote 10.0.0.2", "vni add dev vx0 vni 10 remote 2001:db8::2",
		"vni add dev vx0 vni 10-12 remote 10.0.0.2", "vni add dev vx0 vni 10,20 remote 10.0.0.2", // B113: in every nest
		"vni add vni 10 remote 10.0.0.2 dev vx0", "vni add remote 10.0.0.2 dev vx0 vni 10",
	} {
		add(brPos, "vnf", w)
	}
	// vni add on vx1 over d9: multicast groups.
	for _, w := range []string{
		"vni add dev vx1 vni 50 group 239.1.1.50", "vni add dev vx1 vni 50 group ff05::50",
		"vni add dev vx1 vni 50-52 group 239.1.1.50", "vni add group 239.1.1.50 vni 50 dev vx1",
		"vni add dev vx1 vni 60 remote 239.1.1.60", // B111: remote takes a multicast address
	} {
		add(brPos, "vnfdev", w)
	}
	addRb(brPos, "vnfdev", "vni add dev vx1 vni 50 remote 10.0.0.50", brVniFdbReadback) // K51: the default entry
	// vni del and delete on vx1's populated table.
	for _, w := range []string{
		"vni del dev vx1 vni 10", "vni del dev vx1 vni 20-22", "vni delete dev vx1 vni 30",
		"vni del dev vx1 vni 10,30", "vni del dev vx1 vni 21",
		"vni del dev vx1 vni 30 group 239.1.1.99", // delete ignores the group, with a lower device (K49)
		"vni add dev vx1 vni 30",                  // K48: re-adding with no group clears it
		"vni add dev vx1 vni 30 group 239.1.1.31", // a new group replaces the old
		"vni add dev vx1 vni 10",                  // the same again: acked, unchanged
		"vni add dev vx1 vni 10-12",               // 10 is kept, 11-12 added
	} {
		add(brPos, "vnfpop", w)
	}
	addRb(brPos, "vnfpop", "vni del dev vx1 vni 40", brVniFdbReadback)                  // K51: the entry goes
	addRb(brPos, "vnfpop", "vni add dev vx1 vni 40 remote 10.0.0.41", brVniFdbReadback) // K51: the entry moves

	// Boundaries: the numeric edges (B107, B108, K45, K46).
	for _, w := range []string{
		"vni add dev vx0 vni 1", "vni add dev vx0 vni 16777215",
		"vni add dev vx0 vni 16777216",          // K45: 2^24 is accepted
		"vni add dev vx0 vni 16777215-16777217", // K45: across the edge
		"vni add dev vx0 vni 2147483648",        // atoi: INT_MIN, sent as 0x80000000
		"vni add dev vx0 vni 10abc",             // B107: atoi stops at the letters
		"vni add dev vx0 vni 10-0",              // B108: END 0 is not sent
		"vni add dev vx0 vni 10-",               // B108: atoi("") is 0
		"vni add dev vx0 vni 10-10",             // END equal to START
		"vni add dev vx0 vni 20-10",             // B108, K46: reversed, acked, nothing added
		"vni add dev vx0 vni 10-20-30",          // B108: END is atoi("20-30")
		"vni add dev vx0 vni -5",                // B107, K46: START 0 END 5 adds vni 0
		"vni add dev vx0 vni 0-5",               // K46: START 0 with an END adds vni 0
		"vni add dev vx0 vni +10",               // atoi takes a sign
		"vni add dev vx0 vni 10,,20",            // B109: strtok skips the empty item
		"vni add dev vx0 vni ,10,",              // B109: and the edges
		"vni add dev vx0 vni " + brVniList(100, 83),
	} {
		add(brBoundary, "vnf", w)
	}
	// Corners.
	for _, w := range []string{
		"vni add dev vx0 vni 10 grup 239.1.1.1",   // B113: an unknown word and its value are skipped
		"vni add dev vx0 vni 10 remote 0.0.0.0",   // B111: GROUP 0.0.0.0, no group kept
		"vni add dev vx0 vni 10 remote ::",        // B111: GROUP6 ::
		"vni add dev vx0 vni 10 remote 10.2",      // get_addr_ipv4: 10.2.0.0
		"vni add dev vx0 vni 10 remote 010.0.0.1", // get_addr_ipv4 is base 0: 8.0.0.1
		"vni add dev vx0 vni 10 h",                // help is exact: h is skipped
	} {
		add(brCorner, "vnf", w)
	}
	add(brCorner, "vnftwo", "vni add dev vx1 vni 70 dev vx0") // the last dev wins
	add(brCorner, "vnftwo", "vni add dev vx0 vni 14")         // another vxlan's 15 does not block 14

	// Batches.
	type batch struct {
		kind       brKind
		fix, name  string
		opts       string
		lines      []string
		readbacked []readback
	}
	for _, b := range []batch{
		{brPos, "vnf", "add-show", "", []string{"vni add dev vx0 vni 10", "vni show dev vx0"},
			brVniReadbackFor("dev vx0")},
		{brPos, "vnfpop", "del-show", "", []string{"vni del dev vx1 vni 20-22", "vni show dev vx1"},
			brVniReadbackFor("dev vx1")},
	} {
		val := bb(b.kind, b.fix, b.name, b.opts, false, batchFile(b.lines...), brVniWriteFixes[b.fix])
		cmds = append(cmds, val)
		rb[val.Name] = b.readbacked
	}

	// do_vni runs ll_init_map (vni.c:388) before it reads a word, so
	// every vni command dumps links first and acks it: bridge's own
	// refusals are ack-then-fail, never iproute2 (no request sent).
	tool := expect{RC: intp(255), RefusedBy: refAckThenFail}
	tool1 := expect{RC: intp(1), RefusedBy: refAckThenFail}
	kern := func(errno, extack string) expect {
		return expect{RC: intp(255), Errno: errno, Extack: extack, RefusedBy: refKernel}
	}
	bad := func(fix, words string, exp expect, why string) badValue {
		return brBad(fix, words, brVniWriteFixes[fix], exp, why)
	}
	noVni := "vni start nor end found in vni entry"
	mcast := "Local interface required for multicast remote group"
	bads := []badValue{
		// The kernel's refusals.
		bad("vnf", "vni add dev vx0 vni 0", kern("EINVAL", noVni), "START 0 alone"),
		bad("vnf", "vni add dev vx0 vni abc", kern("EINVAL", noVni), "atoi garbage is START 0 (B107)"),
		bad("vnf", "vni add dev vx0 vni 4294967296", kern("EINVAL", noVni), "atoi truncates 2^32 to 0 (B107)"),
		bad("vnf", "vni add dev vx0 vni 0-0", kern("EINVAL", noVni), "START 0, END 0 not sent"),
		bad("vnf", "vni add dev vx0 vni ,", kern("EINVAL", "No vnis found to process"), "no items: no nests (B109, K50)"),
		bad("vnf", "vni add dev vx0 vni 10 remote any", kern("EINVAL", "Unknown attribute type"),
			"AF_UNSPEC is attribute type 0 (B111)"),
		bad("vnf", "vni add dev vx0 vni 10 remote all", kern("EINVAL", "Unknown attribute type"), "as any (B111)"),
		bad("vnf", "vni add dev vx0 vni 10 remote default", kern("EINVAL", "Unknown attribute type"),
			"default's bytelen is 0 for AF_UNSPEC (B111)"),
		bad("vnf", "vni add dev vx0 vni 10 group 239.1.1.1", kern("EINVAL", mcast), "no lower device (K49)"),
		bad("vnf", "vni add dev vx0 vni 10 group ff05::1", kern("EINVAL", mcast), "no lower device, IPv6 (K49)"),
		bad("vnf", "vni add dev vx0 vni 10 remote 239.1.1.1", kern("EINVAL", mcast), "a multicast remote too (B111, K49)"),
		bad("vnf", "vni del dev vx0 vni 10 group 239.1.1.1", kern("EINVAL", mcast), "checked on delete too (K49)"),
		bad("vnf", "vni del dev vx0 vni 10", kern("ENOENT", ""), "a missing vni: ENOENT (K47; contrast K30)"),
		bad("vnf", "vni del dev vx0 vni 4294967295", kern("ENOENT", ""),
			"0xffffffff is missing, so the first pass stops the loop (K52)"),
		bad("vnf", "vni del dev vx0 vni 2147483648", kern("ENOENT", ""), "INT_MIN as a u32"),
		bad("vnftwo", "vni add dev vx0 vni 15", kern("EEXIST", "VNI in use"), "vx1 holds 15 on the same port (K47)"),
		bad("vnftwo", "vni add dev vx0 vni 10-20", kern("EEXIST", "VNI in use"), "10-14 added, then 15 (K47)"),
		bad("vnfpop", "vni del dev vx1 vni 20-25", kern("ENOENT", ""), "20-22 deleted, then 23 (K47)"),
		bad("vnfoff", "vni add dev vx0 vni 10", kern("ENOTSUP", ""), "no vnifilter (K50)"),
		bad("vnfoff", "vni del dev vx0 vni 10", kern("ENOTSUP", ""), "no vnifilter (K50)"),
		bad("vnfdummy", "vni add dev d1 vni 10", kern("EINVAL", "The device is not a vxlan device"),
			"the client never checks the type (B89, K50)"),
		bad("vnf", "vni add dev nosuch vni 10", expBridgeENODEV, "Cannot find vxlan device (B89)"),
		bad("vnf", "vni add dev vx0 vni "+brVniList(100, 84), kern("EINVAL", noVni),
			"the 84th nest is empty: 83 vnis added, then refused (B110, K47)"),
		bad("vnf", "vni add dev vx0 vni "+brVniList(100, 90), kern("EINVAL", noVni),
			"nests 84-90 empty, the request exactly 1048 bytes (B110)"),
		bad("vnf", "vni add dev vx0 vni "+brVniList(100, 91),
			expect{RC: intp(134), Errno: "EINVAL", Extack: noVni, RefusedBy: refKernel},
			"the 91st nest's end writes 2 bytes past req: sent, refused, then __stack_chk_fail aborts (B110)"),
		// bridge's own refusals, before any request.
		bad("vnf", "vni add dev vx0", tool, "no vni: required arguments"),
		bad("vnf", "vni add vni 10", tool, "no dev: required arguments"),
		bad("vnf", "vni add", tool, "nothing: required arguments"),
		bad("vnf", "vni del dev vx0", tool, "no vni on delete"),
		bad("vnf", "vni add dev vx0 vni", tool, "vni with no value: NEXT_ARG"),
		bad("vnf", "vni add dev vx0 vni 10 group", tool, "group with no value: NEXT_ARG"),
		bad("vnf", "vni add dev vx0 vni 10 group 10.0.0.1", tool, "invalid group address: not multicast"),
		bad("vnf", "vni add dev vx0 vni 10 group any", tool, "invalid group address: AF_UNSPEC (B111)"),
		bad("vnf", "vni add dev vx0 vni 10 group 0.0.0.0", tool, "invalid group address: unspecified"),
		bad("vnf", "vni add dev vx0 vni 10 remote foo", tool1, "get_addr exits 1 (B112)"),
		bad("vnf", "vni add dev vx0 vni 10 group foo", tool1, "get_addr before the multicast check (B112)"),
		bad("vnf", "vni add group foo", tool1, "the address error comes before the required check (B113)"),
		bad("vnf", "vni add dev vx0 vni 10 remote 10.0.0.1/24", tool1, "get_addr takes no prefix (B112)"),
		bad("vnf", "vni add dev vx0 vni 10 remote 2001:db8::zz", tool1, "a bad IPv6 address (B112)"),
		bad("vnf", "vni add dev vx0 vni 10 remote 256.0.0.1", tool1, "get_addr_ipv4: a part above 255"),
		bad("vnf", "vni add dev vx0 vni 10 vni 20", tool, "duparg vni (B113)"),
		bad("vnf", "vni add dev vx0 vni 10 group 239.1.1.1 remote 10.0.0.2", tool, "duparg destination (B113)"),
		bad("vnf", "vni add dev vx0 vni 10 remote 10.0.0.2 remote 10.0.0.3", tool, "duparg destination (B113)"),
		bad("vnf", "vni add dev vx0 vni 10 help", tool, "help is usage"),
		bad("vnf", "vni add help dev vx0 vni 10", tool, "help before the required check"),
		bad("vnf", "vni a dev vx0 vni 10", tool, "do_vni's strcmp: unknown command (B21)"),
		bad("vnf", "vni delet dev vx0 vni 10", tool, "no prefixes (B21)"),
		// Batches.
		bbBad("vnf", "required-force", "-force", false, batchFile(
			"vni add dev vx0",
			"vni add dev vx0 vni 10"), vnfFix, expect{RC: intp(1), RefusedBy: refAckThenFail},
			"the required check returns -1: -force carries on and the second line is sent"),
		bbBad("vnf", "getaddr-force", "-force", false, batchFile(
			"vni add dev vx0 vni 10 remote foo",
			"vni add dev vx0 vni 20"), vnfFix, tool1,
			"get_addr exits 1: the batch ends at the first line (B112)"),
		bbBad("vnf", "duparg-force", "-force", false, batchFile(
			"vni add dev vx0 vni 10 vni 20",
			"vni add dev vx0 vni 30"), vnfFix, tool,
			"duparg exits 255: the batch ends (B113)"),
		bbBad("vnftwo", "inuse-force", "-force", false, batchFile(
			"vni add dev vx0 vni 10-20",
			"vni show dev vx0"), vnfTwoFix, expect{RC: intp(1), Errno: "EEXIST", RefusedBy: refKernel},
			"10-14 are added before 15 is refused (K47)"),
		bbBad("vnfpop", "missing-force", "-force", false, batchFile(
			"vni del dev vx1 vni 20-25",
			"vni show dev vx1"), vnfPopFix, expect{RC: intp(1), Errno: "ENOENT", RefusedBy: refKernel},
			"20-22 are deleted before 23 is missing (K47)"),
		bbBad("vnf", "bound-force", "-force", false, batchFile(
			"vni add dev vx0 vni "+brVniList(100, 84),
			"vni show dev vx0"), vnfFix, expect{RC: intp(1), Errno: "EINVAL", RefusedBy: refKernel},
			"83 vnis are added before the empty 84th nest is refused (B110, K47)"),
	}

	sp := &space{
		Name: "brvniwrite",
		Axes: []axis{{Name: "opt", Values: []value{v("plain", "", f("json", "0"))}}, {Name: "cmd", Values: cmds}},
		Bad:  bads,
	}
	sp.NegBase = func([]value) bool { return true }
	sp.Build = func(vals []value) row {
		var pre []string
		for _, val := range vals {
			pre = append(pre, val.Pre...)
		}
		r := row{
			Cmd:      strings.TrimSpace("bridge " + vals[len(vals)-1].Arg),
			Proto:    "route",
			Modules:  brVniWriteModules,
			Expect:   expect{RC: intp(0), RefusedBy: refNone},
			Axes:     mergeFacts(vals),
			Readback: rb[vals[len(vals)-1].Name],
		}
		for _, p := range pre {
			r.Pre = append(r.Pre, preStep{Cmd: p})
		}
		return r
	}
	return sp
}
