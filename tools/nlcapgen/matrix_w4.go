package main

// The tunnel objects (workbench breadth W4): ip l2tp (ip/ipl2tp.c), ip fou's
// writes (ip/ipfou.c; the fou family holds the shows) and ip ila
// (ip/ipila.c), all generic netlink. Named families, as in
// matrix_rtcfg.go. The ila family is ilaobj: ws/ila holds the route
// encapsulation rows (matrix_lwtx.go).
//
// The leads each row settles are in docs/netlink/upstream/iproute2-l2tp.md
// (L2), iproute2-ipfou-print-path.md (FO, extended in increment WS) and
// iproute2-ila-seg6-ioam6.md (IL), and the kernel notes
// kernel-ila-add-requires-nothing.md (IL4) and
// kernel-l2tp-duplicate-session-in-tunnel.md (L2-6).

const (
	l2tpLo     = "ip link set lo up"
	l2tpTunnel = "ip l2tp add tunnel tunnel_id 1 peer_tunnel_id 1 encap udp local 127.0.0.1 remote 127.0.0.1 udp_sport 5000 udp_dport 5000"
	l2tpSess1  = "ip l2tp add session tunnel_id 1 session_id 1 peer_session_id 1 cookie 0102030405060708 peer_cookie 11121314"
	l2tpSess2  = "ip l2tp add session tunnel_id 1 session_id 2 peer_session_id 2"
)

// genlRow is a generic netlink row of family fam with modules.
func genlRow(fam string, modules []string, id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
	r := mrtRow(fam, id, desc, cmd, pre, exp, rb...)
	r.Proto, r.Modules = "generic", modules
	return r
}

// genlRouteRow is a genlRow that also captures NETLINK_ROUTE, row and
// readbacks: ip resolves a device (ila's and fou's dev, ila list's device
// column) with an rtnetlink lookup, which goip's replay must find.
func genlRouteRow(fam string, modules []string, id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
	r := genlRow(fam, modules, id, desc, cmd, pre, exp, rb...)
	r.Proto = "generic+route"
	for i := range r.Readback {
		r.Readback[i].Proto = "generic+route"
	}
	return r
}

func l2tpFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	mods := []string{"l2tp_core", "l2tp_netlink", "l2tp_eth", "l2tp_ip", "l2tp_ip6"}
	tun := readback{Name: "tunnels", Cmd: "ip l2tp show tunnel", Proto: "generic"}
	sess := readback{Name: "sessions", Cmd: "ip l2tp show session", Proto: "generic"}
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		return genlRow("l2tp", mods, id, desc, cmd, append([]string{l2tpLo}, pre...), exp, rb...)
	}
	both := []string{l2tpTunnel + " && " + l2tpSess1 + " && " + l2tpSess2}
	ip255 := expect{RC: intp(255)}
	return []row{
		// positive
		r("add-tunnel", "positive: a UDP tunnel on lo", l2tpTunnel, nil, ok, tun),
		r("add-tunnel-ip", "positive: an IP-encapsulated tunnel", "ip l2tp add tunnel tunnel_id 2 peer_tunnel_id 2 encap ip local 127.0.0.1 remote 127.0.0.1",
			nil, ok, tun),
		r("add-tunnel-6", "positive: a UDP tunnel over IPv6", "ip l2tp add tunnel tunnel_id 3 peer_tunnel_id 3 encap udp local ::1 remote ::1 udp_sport 5001 udp_dport 5001",
			nil, ok, tun),
		r("add-tunnel-csum", "positive: udp_csum on", "ip l2tp add tunnel tunnel_id 4 peer_tunnel_id 4 encap udp local 127.0.0.1 remote 127.0.0.1 udp_sport 5002 udp_dport 5002 udp_csum on",
			nil, ok, tun),
		r("add-session", "positive: a session with cookies", l2tpSess1, []string{l2tpTunnel}, ok, sess),
		r("add-session-plain", "positive: a session with no cookie", l2tpSess2, []string{l2tpTunnel}, ok, sess),
		r("add-session-seq", "positive: a session with seq both", "ip l2tp add session tunnel_id 1 session_id 5 peer_session_id 5 seq both",
			[]string{l2tpTunnel}, ok, sess),
		r("add-session-l2spec", "positive: l2spec_type none", "ip l2tp add session tunnel_id 1 session_id 6 peer_session_id 6 l2spec_type none",
			[]string{l2tpTunnel}, ok, sess),
		r("add-session-name", "positive: a session with an interface name", "ip l2tp add session name l2e9 tunnel_id 1 session_id 7 peer_session_id 7",
			[]string{l2tpTunnel}, ok, sess),
		r("show-tunnel", "positive: show tunnel", "ip l2tp show tunnel", both, ok),
		r("show-session", "positive: show session", "ip l2tp show session", both, ok),
		r("show-json", "positive: -j show tunnel", "ip -j l2tp show tunnel", both, ok),
		r("show-stats", "positive: -s show session", "ip -s l2tp show session", both, ok),
		r("del-session", "positive: del a session", "ip l2tp del session tunnel_id 1 session_id 2", both, ok, sess),
		r("del-tunnel", "positive: del a tunnel takes its sessions", "ip l2tp del tunnel tunnel_id 1", both, ok, tun, sess),
		// negative
		r("err-dup-tunnel", "negative: the same tunnel twice is EEXIST", l2tpTunnel, []string{l2tpTunnel},
			expect{RC: intp(2), Errno: "EEXIST", RefusedBy: refKernel}, tun),
		r("err-dup-session-ip", "negative: the same session twice in an IP tunnel is EEXIST",
			"ip l2tp add session tunnel_id 2 session_id 5 peer_session_id 5",
			[]string{"ip l2tp add tunnel tunnel_id 2 peer_tunnel_id 2 encap ip local 127.0.0.1 remote 127.0.0.1 && " +
				"ip l2tp add session tunnel_id 2 session_id 5 peer_session_id 5"},
			expect{RC: intp(2), Errno: "EEXIST", RefusedBy: refKernel}, sess),
		r("err-cookie-len", "negative: a 5-byte cookie is refused before the wire (L2-5)",
			"ip l2tp add session tunnel_id 1 session_id 3 peer_session_id 3 cookie 0102030405", []string{l2tpTunnel}, ip255),
		r("err-session-notunnel", "negative: a session in a tunnel that isn't there", "ip l2tp add session tunnel_id 9 session_id 1 peer_session_id 1",
			nil, expect{RC: intp(2), RefusedBy: refKernel}),
		r("err-no-tunnel-id", "negative: add tunnel with no tunnel_id", "ip l2tp add tunnel peer_tunnel_id 1 encap udp local 127.0.0.1 remote 127.0.0.1",
			nil, ip255),
		r("err-del-missing", "negative: del of a tunnel that isn't there", "ip l2tp del tunnel tunnel_id 9", nil, expect{RC: intp(2), RefusedBy: refKernel}),
		r("err-encap", "negative: an unknown encap", "ip l2tp add tunnel tunnel_id 1 peer_tunnel_id 1 encap frob local 127.0.0.1 remote 127.0.0.1",
			nil, ip255),
		r("err-verb", "negative: an unknown verb", "ip l2tp frob", nil, ip255),
		// boundary
		r("tunnel-id-max", "boundary: tunnel_id 4294967295", "ip l2tp add tunnel tunnel_id 4294967295 peer_tunnel_id 1 encap ip local 127.0.0.1 remote 127.0.0.1",
			nil, ok, tun),
		r("cookie-4", "boundary: a 4-byte cookie", "ip l2tp add session tunnel_id 1 session_id 8 peer_session_id 8 cookie 01020304",
			[]string{l2tpTunnel}, ok, sess),
		r("session-id-max", "boundary: session_id 4294967295", "ip l2tp add session tunnel_id 1 session_id 4294967295 peer_session_id 1",
			[]string{l2tpTunnel}, ok, sess),
		r("show-empty", "boundary: no tunnels", "ip l2tp show tunnel", nil, ok),
		// corner
		r("show-filter", "corner: show session filters do nothing (L2-1)", "ip l2tp show session session_id 2 tunnel_id 1", both, ok),
		r("cookie-carry", "corner: session 2 prints session 1's cookie (L2-2)", "ip l2tp show session", both, ok),
		r("cookie-carry-json", "corner: the carried cookie in JSON (L2-2)", "ip -j l2tp show session", both, ok),
		r("dup-session-udp", "corner: the same session twice in a UDP tunnel is acked, and the dump shows one (L2-6, kernel)",
			l2tpSess2, []string{l2tpTunnel, l2tpSess2}, ok, sess),
		r("del-tunnel-session", "corner: del tunnel with session_id deletes the session (L2-3)", "ip l2tp del tunnel tunnel_id 1 session_id 2",
			both, ok, tun, sess),
		r("help", "corner: help", "ip l2tp help", nil, ip255),
	}
}

func fouwriteFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	mods := []string{"fou", "fou6"}
	show := readback{Name: "show", Cmd: "ip fou show", Proto: "generic"}
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		return genlRouteRow("fouwrite", mods, id, desc, cmd, pre, exp, rb...)
	}
	addr := []string{"ip link add d0 type dummy && ip link set d0 up && ip addr add 10.1.1.1/24 dev d0 && ip addr add 2001:db8::1/64 dev d0 nodad"}
	return []row{
		// positive
		r("add-ipip", "positive: add with ipproto 4", "ip fou add port 5555 ipproto 4", nil, ok, show),
		r("add-gre", "positive: add with ipproto 47", "ip fou add port 5556 ipproto 47", nil, ok, show),
		r("add-gue", "positive: add gue", "ip fou add port 5557 gue", nil, ok, show),
		r("add-6", "positive: -6 add", "ip -6 fou add port 5558 ipproto 41", nil, ok, show),
		r("add-name", "positive: ipproto by name", "ip fou add port 5559 ipproto gre", nil, ok, show),
		r("add-local", "positive: a local address", "ip fou add port 5560 ipproto 4 local 10.1.1.1", addr, ok, show),
		r("add-peer", "positive: local and peer with peer_port", "ip fou add port 5561 ipproto 4 local 10.1.1.1 peer 10.1.1.2 peer_port 6000",
			addr, ok, show),
		r("add-dev", "positive: bound to a device, with a local address", "ip fou add port 5562 ipproto 4 local 10.1.1.1 dev d0", addr, ok, show),
		r("err-dev-nolocal", "negative: a device with no local address is EINVAL", "ip fou add port 5571 ipproto 4 dev d0", addr,
			expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}),
		r("add-local-6", "positive: an IPv6 local address", "ip -6 fou add port 5563 ipproto 41 local 2001:db8::1", addr, ok, show),
		r("del", "positive: del a port", "ip fou del port 5555", []string{"ip fou add port 5555 ipproto 4"}, ok, show),
		r("del-6", "positive: -6 del", "ip -6 fou del port 5558", []string{"ip -6 fou add port 5558 ipproto 41"}, ok, show),
		// negative
		r("err-dup", "negative: the same port twice", "ip fou add port 5555 ipproto 4", []string{"ip fou add port 5555 ipproto 4"},
			expect{RC: intp(2), Errno: "EADDRINUSE", RefusedBy: refKernel}, show),
		r("err-del-missing", "negative: del of a port that isn't there is EINVAL", "ip fou del port 9999", nil,
			expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}),
		r("err-local-unbound", "negative: a local address no device has", "ip fou add port 5564 ipproto 4 local 10.9.9.9", nil,
			expect{RC: intp(2), Errno: "EADDRNOTAVAIL", RefusedBy: refKernel}),
		r("err-no-proto", "negative: add with neither ipproto nor gue prints an error and still sends (FO6)", "ip fou add port 5565", nil,
			expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}),
		r("err-no-port", "negative: add with no port prints an error and still sends (FO6)", "ip fou add ipproto 4", nil,
			expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}),
		r("err-ipproto-0", "negative: ipproto 0", "ip fou add port 5566 ipproto 0", nil, expect{RC: intp(255)}),
		r("err-dev", "negative: a device that isn't there", "ip fou add port 5567 ipproto 4 dev nosuch", nil, expect{RC: intp(1)}),
		// boundary
		r("port-1", "boundary: port 1", "ip fou add port 1 ipproto 47", nil, ok, show),
		r("port-max", "boundary: port 65535", "ip fou add port 65535 ipproto 47", nil, ok, show),
		r("ipproto-255", "boundary: ipproto 255", "ip fou add port 5568 ipproto 255", nil, ok, show),
		r("err-port-0", "boundary: port 0", "ip fou add port 0 ipproto 4", nil, expect{RC: intp(255)}),
		// corner
		r("ipproto-ip", "corner: ipproto ip is refused here: the guest has no protocols entry for ip (FO4)", "ip fou add port 5569 ipproto ip", nil,
			expect{RC: intp(255)}, show),
		r("del-gue", "corner: del of a gue port names no type", "ip fou del port 5557", []string{"ip fou add port 5557 gue"}, ok, show),
		r("gue-and-proto", "corner: gue and ipproto together print an error and still send (FO6)", "ip fou add port 5570 gue ipproto 4", nil,
			expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}, show),
	}
}

func ilaobjFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	mods := []string{"ila"}
	list := readback{Name: "list", Cmd: "ip ila list", Proto: "generic"}
	dev := []string{"ip link add d0 type dummy && ip link set d0 up"}
	add := "ip ila add loc_match 2001:db8:1:2 loc 2001:db8:3:4 dev d0"
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		return genlRouteRow("ilaobj", mods, id, desc, cmd, append(append([]string(nil), dev...), pre...), exp, rb...)
	}
	return []row{
		// positive
		r("add", "positive: add with a device", add, nil, ok, list),
		r("add-nodev", "positive: add with no device", "ip ila add loc_match 2001:db8:1:3 loc 2001:db8:3:5", nil, ok, list),
		r("add-csum-adj", "positive: csum-mode adj-transport", "ip ila add loc_match 2001:db8:1:4 loc 2001:db8:3:6 csum-mode adj-transport", nil, ok, list),
		r("add-csum-map", "positive: csum-mode neutral-map", "ip ila add loc_match 2001:db8:1:5 loc 2001:db8:3:7 csum-mode neutral-map", nil, ok, list),
		r("add-csum-auto", "positive: csum-mode neutral-map-auto", "ip ila add loc_match 2001:db8:1:6 loc 2001:db8:3:8 csum-mode neutral-map-auto", nil, ok, list),
		r("add-ident-luid", "positive: ident-type luid", "ip ila add loc_match 2001:db8:1:7 loc 2001:db8:3:9 ident-type luid", nil, ok, list),
		r("list", "positive: list prints the columns run together (IL1)", "ip ila list", []string{add}, ok),
		r("list-json", "positive: -j list", "ip -j ila list", []string{add}, ok),
		r("del", "positive: del", "ip ila del loc_match 2001:db8:1:2 loc 2001:db8:3:4 dev d0", []string{add}, ok, list),
		// negative
		r("err-dup", "negative: the same mapping twice is EEXIST", add, []string{add}, expect{RC: intp(2), Errno: "EEXIST", RefusedBy: refKernel}, list),
		r("err-no-loc", "negative: no loc prints missing locator and still sends the add (IL3)", "ip ila add loc_match 2001:db8:1:9",
			nil, expect{RC: intp(0)}, list),
		r("err-no-loc-match", "negative: no loc_match prints locator0match and still sends the add (IL2, IL3)", "ip ila add loc 2001:db8:3:4",
			nil, expect{RC: intp(0)}, list),
		r("err-csum-mode", "negative: a bad csum-mode prints an error and still sends the add (IL3)",
			"ip ila add loc_match 2001:db8:1:a loc 2001:db8:3:a csum-mode frob", nil, expect{RC: intp(0)}, list),
		r("err-ident", "negative: a bad ident-type (IL3)", "ip ila add loc_match 2001:db8:1:b loc 2001:db8:3:b ident-type frob", nil, expect{RC: intp(0)}, list),
		r("err-loc-word", "negative: a locator that is not 64 bits of hex prints an error and still sends (IL3)", "ip ila add loc_match foo loc 2001:db8:3:4", nil, expect{RC: intp(0)}, list),
		r("err-word", "negative: an unknown word prints the usage", "ip ila add loc_match 2001:db8:1:c loc 2001:db8:3:c frob", nil, expect{RC: intp(255)}),
		// boundary
		r("ones", "boundary: an all-ones locator and match", "ip ila add loc_match ffff:ffff:ffff:ffff loc ffff:ffff:ffff:ffff", nil, ok, list),
		r("zeros", "boundary: an all-zero locator", "ip ila add loc_match 0:0:0:1 loc 0:0:0:0", nil, ok, list),
		r("list-empty", "boundary: nothing to list", "ip ila list", nil, ok),
		// corner
		r("del-missing", "corner: every ila del exits 0", "ip ila del loc_match 2001:db8:9:9", nil, expect{RC: intp(0)}),
		r("del-match-only", "corner: del by loc_match alone", "ip ila del loc_match 2001:db8:1:2", []string{add}, ok, list),
		r("hook-type", "corner: hook-type is not in ip 7.2.0's grammar", "ip ila add loc_match 2001:db8:1:d loc 2001:db8:3:d hook-type output",
			nil, expect{RC: intp(255)}),
	}
}
