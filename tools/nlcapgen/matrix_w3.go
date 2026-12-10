package main

import "strings"

// The link-layer objects (workbench breadth W3): ip macsec (ip/ipmacsec.c,
// generic netlink "macsec" for SAs and SCs, rtnetlink for the link) and
// ip vrf (ip/ipvrf.c). Named families, as in matrix_rtcfg.go.
//
// macsec: every row adds its own macsec link on a dummy with a fixed MAC,
// so the SCI (the MAC and the port) is the same on every boot. A row that
// writes reads back `ip macsec show` (generic) and `ip -d link show`
// (route). The keys are fixed test values. The leads each row settles are
// in docs/netlink/upstream/iproute2-macsec.md (MS) and iproute2-vrf.md
// (MV).

const (
	msParent = "ip link add d0 address 02:00:00:00:00:10 type dummy && ip link set d0 addrgenmode none && ip link set d0 up"
	msKey128 = "81818181818181818181818181818181"
	msKey256 = msKey128 + msKey128
	msSalt   = "838383838383838383838383"
)

// msLink adds macsec link name on d0 with opts.
func msLink(name, opts string) string {
	return "ip link add link d0 " + name + " type macsec " + opts
}

// msPre is the parent, the link ms0 (port 1 with opts) and more steps,
// joined into one step so the row has two at most. The kernel refuses to
// delete an active SA (EBUSY), so a del row sets its SA off first.
func msPre(opts string, more ...string) []string {
	return []string{msParent, strings.Join(append([]string{msLink("ms0", "port 1 "+opts)}, more...), " && ")}
}

func macsecFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	// ip resolves the macsec family (an acknowledged CTRL_CMD_GETFAMILY)
	// before it refuses an argument, and looks d0 up before it refuses a
	// link option.
	ip255 := expect{RC: intp(255), RefusedBy: refAckThenFail}
	show := readback{Name: "show", Cmd: "ip macsec show ms0", Proto: "generic"}
	link := readback{Name: "link", Cmd: "ip -d link show ms0"}
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		row := mrtRow("macsec", id, desc, cmd, pre, exp, rb...)
		row.Proto, row.Modules = "generic+route", []string{"macsec"}
		return row
	}
	// la is a link add row: ms0 with opts, read back both ways.
	la := func(id, desc, opts string, exp expect) row {
		return r(id, desc, msLink("ms0", opts), []string{msParent}, exp, show, link)
	}
	txsa := "ip macsec add ms0 tx sa 0 pn 1 on key 01 " + msKey128
	rxsc := "ip macsec add ms0 rx port 1 address 02:00:00:00:00:01"
	rxsa := "ip macsec add ms0 rx port 1 address 02:00:00:00:00:01 sa 0 pn 1 on key 02 " + msKey128
	full := msPre("encrypt on", txsa, rxsc, rxsa)
	return []row{
		// positive: links
		la("link-add", "positive: a macsec link with port 1", "port 1", ok),
		la("link-add-encrypt", "positive: encrypt on, gcm-aes-128, icvlen 16", "port 1 encrypt on cipher gcm-aes-128 icvlen 16", ok),
		la("link-add-256", "positive: gcm-aes-256", "port 1 cipher gcm-aes-256", ok),
		la("link-add-xpn", "positive: gcm-aes-xpn-128", "port 1 cipher gcm-aes-xpn-128", ok),
		la("link-add-xpn256", "positive: gcm-aes-xpn-256", "port 1 cipher gcm-aes-xpn-256", ok),
		la("link-add-replay", "positive: replay on window 32", "port 1 replay on window 32", ok),
		la("link-add-validate", "positive: validate check", "port 1 validate check", ok),
		la("link-add-flags", "positive: send_sci off, end_station on, scb off", "port 1 send_sci off end_station on scb off", ok),
		la("link-add-sci", "positive: an explicit sci", "sci 0200000000100005", ok),
		la("link-add-protect-off", "positive: protect off", "port 1 protect off", ok),
		la("link-add-encodingsa", "positive: encodingsa 2", "port 1 encodingsa 2", ok),
		la("link-add-offload", "positive: offload off", "port 1 offload off", ok),
		// positive: SAs and SCs
		r("tx-sa-add", "positive: add a tx SA", txsa, msPre(""), ok, show),
		r("tx-sa-add-256", "positive: a 256-bit key", "ip macsec add ms0 tx sa 0 pn 1 on key 01 "+msKey256,
			msPre("cipher gcm-aes-256"), ok, show),
		r("tx-sa-xpn", "positive: an XPN tx SA with salt and ssci", "ip macsec add ms0 tx sa 0 xpn 4294967296 on key 01 "+msKey128+
			" salt "+msSalt+" ssci 1", msPre("cipher gcm-aes-xpn-128"), ok, show),
		r("rx-sc-add", "positive: add an rx SC by port and address", rxsc, msPre(""), ok, show),
		r("rx-sc-sci", "positive: add an rx SC by sci", "ip macsec add ms0 rx sci 0200000000010001", msPre(""), ok, show),
		r("rx-sa-add", "positive: add an rx SA", rxsa, msPre("", rxsc), ok, show),
		r("tx-sa-set", "positive: set a tx SA off", "ip macsec set ms0 tx sa 0 off", msPre("", txsa), ok, show),
		r("rx-sc-set", "positive: set an rx SC off", "ip macsec set ms0 rx port 1 address 02:00:00:00:00:01 off",
			msPre("", rxsc), ok, show),
		r("tx-sa-del", "positive: del a tx SA set off first (an active SA is EBUSY)", "ip macsec del ms0 tx sa 1",
			msPre("", "ip macsec add ms0 tx sa 1 pn 1 on key 03 "+msKey128, "ip macsec set ms0 tx sa 1 off"), ok, show),
		r("rx-sa-del", "positive: del an rx SA set off first", "ip macsec del ms0 rx port 1 address 02:00:00:00:00:01 sa 0",
			msPre("encrypt on", txsa, rxsc, rxsa, "ip macsec set ms0 rx port 1 address 02:00:00:00:00:01 sa 0 off"), ok, show),
		r("err-del-active", "negative: del of an active tx SA is EBUSY", "ip macsec del ms0 tx sa 1",
			msPre("", "ip macsec add ms0 tx sa 1 pn 1 on key 03 "+msKey128), expect{RC: intp(2), Errno: "EBUSY", RefusedBy: refKernel}, show),
		r("rx-sc-del", "positive: del an rx SC", "ip macsec del ms0 rx port 1 address 02:00:00:00:00:01", msPre("", rxsc), ok, show),
		r("show", "positive: every macsec device", "ip macsec show", full, ok),
		r("bare", "corner: no verb prints the usage and exits 255, where other objects show", "ip macsec", full,
			expect{RC: intp(255), RefusedBy: refIproute2}),
		r("show-dev", "positive: one device", "ip macsec show ms0", full, ok),
		r("show-json", "positive: -j", "ip -j macsec show", full, ok),
		r("show-stats", "positive: -s adds the counters", "ip -s macsec show", full, ok),
		r("show-json-stats", "positive: -j -s", "ip -j -s macsec show", full, ok),
		r("offload-off", "positive: offload off", "ip macsec offload ms0 off", msPre(""), ok, show),
		// negative
		r("err-dup-tx-sa", "negative: the same tx SA twice is EBUSY", txsa, msPre("", txsa), expect{RC: intp(2), Errno: "EBUSY", RefusedBy: refKernel}, show),
		r("err-key-len", "negative: a 2-byte key for gcm-aes-128", "ip macsec add ms0 tx sa 1 pn 1 on key 01 8181", msPre(""),
			expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}, show),
		r("err-sa-4", "negative: sa 4 is out of { 0..3 }", "ip macsec add ms0 tx sa 4 pn 1 on key 01 "+msKey128, msPre(""), ip255),
		r("err-pn-0", "negative: pn 0", "ip macsec add ms0 tx sa 0 pn 0 on key 01 "+msKey128, msPre(""), ip255),
		r("err-key-odd", "negative: a key of odd hex length", "ip macsec add ms0 tx sa 0 pn 1 on key 01 818", msPre(""), expect{RC: intp(255)}),
		r("err-del-missing", "negative: del of a tx SA that isn't there", "ip macsec del ms0 tx sa 2", msPre(""), expect{RC: intp(2), RefusedBy: refKernel}),
		r("err-rx-sa-nosc", "negative: an rx SA with no rx SC", rxsa, msPre(""), expect{RC: intp(2), RefusedBy: refKernel}),
		r("err-show-dev", "negative: show of a device that isn't there", "ip macsec show nosuch", msPre(""), expect{RC: intp(1)}),
		r("err-cipher", "negative: an unknown cipher", msLink("ms0", "port 1 cipher frob"), []string{msParent}, ip255),
		r("err-end-station", "negative: end_station on with send_sci on", msLink("ms0", "port 1 end_station on send_sci on"),
			[]string{msParent}, expect{RC: intp(1)}),
		r("err-verb", "negative: an unknown verb", "ip macsec frob", nil, ip255),
		// boundary
		r("sa-3", "boundary: sa 3", "ip macsec add ms0 tx sa 3 pn 1 on key 01 "+msKey128, msPre(""), ok, show),
		r("pn-max", "boundary: pn 4294967295", "ip macsec add ms0 tx sa 0 pn 4294967295 on key 01 "+msKey128, msPre(""), ok, show),
		r("xpn-max", "boundary: xpn 18446744073709551615", "ip macsec add ms0 tx sa 0 xpn 18446744073709551615 on key 01 "+msKey128+
			" salt "+msSalt+" ssci 1", msPre("cipher gcm-aes-xpn-128"), ok, show),
		la("window-0", "boundary: replay on window 0", "port 1 replay on window 0", ok),
		la("window-max", "boundary: window 4294967295 is ip's no-window value, so ip refuses it (MS3)", "port 1 replay on window 4294967295", expect{RC: intp(1)}),
		la("icvlen-8", "boundary: icvlen 8", "port 1 icvlen 8", ok),
		la("port-max", "boundary: port 65535", "port 65535", ok),
		// corner
		la("address-noport", "corner: address without port is dropped, port 0 is sent (MS2)", "address 02:00:00:00:00:09", ok),
		la("replay-off-window", "corner: replay off window 32 (MS3)", "port 1 replay off window 32", ok),
		la("window-big", "corner: window 2147483648; -d link show prints it with %d (MS4)", "port 1 replay on window 2147483648", ok),
		r("err-key-id-odd", "negative: a key id of odd hex length", "ip macsec add ms0 tx sa 0 pn 1 on key 1 "+msKey128,
			msPre(""), ip255, show),
		r("key-id-short", "corner: a 2-byte key id is zero-padded to 16 (MS5)", "ip macsec add ms0 tx sa 0 pn 1 on key 0102 "+msKey128,
			msPre(""), ok, show),
		r("salt-short", "corner: a short salt is accepted; the SA prints PN and SSCI run together (MS5, MS6)",
			"ip macsec add ms0 tx sa 0 xpn 1 on key 01 "+msKey128+" salt 8383 ssci 1",
			msPre("cipher gcm-aes-xpn-128"), ok, show),
		r("del-junk", "corner: a word after the SA is ignored (MS5)", "ip macsec del ms0 tx sa 1 junk",
			msPre("", "ip macsec add ms0 tx sa 1 pn 1 on key 03 "+msKey128, "ip macsec set ms0 tx sa 1 off"), ok, show),
		r("rxsc-active", "corner: the rx SC's active flag, a u8 in the kernel (MS1)", "ip -j macsec show ms0", full, ok),
		r("help", "corner: help prints the usage", "ip macsec help", nil, expect{RC: intp(255), RefusedBy: refIproute2}),
	}
}

func vrfFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	three := []string{"ip link add vrf0 type vrf table 10 && ip link add vrf1 type vrf table 4294967295 && " +
		"ip link add vrf2 type vrf table 1 && ip link add d0 type dummy && ip link set d0 master vrf0"}
	r := func(id, desc, cmd string, pre []string, exp expect) row {
		row := mrtRow("vrf", id, desc, cmd, pre, exp)
		row.Modules = []string{"vrf"}
		return row
	}
	return []row{
		// positive
		r("show", "positive: three VRFs", "ip vrf show", three, ok),
		r("bare", "positive: no verb shows", "ip vrf", three, ok),
		r("list", "positive: list", "ip vrf list", three, ok),
		r("json", "positive: -j", "ip -j vrf show", three, ok),
		r("show-name", "positive: one VRF by name", "ip vrf show vrf0", three, ok),
		r("one", "positive: a single VRF", "ip vrf show", []string{"ip link add vrf0 type vrf table 10"}, ok),
		r("identify", "positive: identify, in no VRF", "ip vrf identify", three, ok),
		r("pids", "positive: pids of a VRF with none", "ip vrf pids vrf0", three, ok),
		// negative
		r("err-two-names", "negative: two names exit through the usage (MV2)", "ip vrf show vrf0 vrf1", three,
			expect{RC: intp(255), RefusedBy: refIproute2}),
		r("err-nosuch", "negative: a name that isn't a device", "ip vrf show nosuch", three, expect{RC: intp(255)}),
		r("err-notvrf", "negative: a device that isn't a VRF", "ip vrf show d0", three, expect{RC: intp(255)}),
		r("err-verb", "negative: an unknown verb", "ip vrf frob", nil, expect{RC: intp(255), RefusedBy: refIproute2}),
		// boundary
		r("empty", "boundary: no VRF", "ip vrf show", nil, ok),
		r("table-max", "boundary: table 4294967295", "ip vrf show vrf1", three, ok),
		r("table-1", "boundary: table 1", "ip vrf show vrf2", three, ok),
		// corner
		r("json-name", "corner: -j with a name prints text (MV1)", "ip -j vrf show vrf0", three, ok),
		r("default", "corner: default is not a device: ip's lookup gets ENODEV, then it prints table 254", "ip vrf show default", three,
			expect{RC: intp(0), Errno: "ENODEV", RefusedBy: refKernelIgnored}),
		r("json-empty", "corner: -j with no VRF", "ip -j vrf show", nil, ok),
		r("help", "corner: help", "ip vrf help", nil, expect{RC: intp(255), RefusedBy: refIproute2}),
	}
}
