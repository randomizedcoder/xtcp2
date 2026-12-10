package main

// The transport objects (workbench breadth W7): ip tcp_metrics
// (ip/tcp_metrics.c, generic netlink "tcp_metrics") and ip mptcp's writes
// (ip/ipmptcp.c; the mptcp family holds the shows). Named families, as in
// matrix_rtcfg.go.
//
// tcp_metrics: the kernel saves metrics when a connection closes, so each
// row's pre step makes real connections over lo: to 127.0.0.2, 127.0.0.3
// and ::2, which the step adds. Determinism: each entry's age and RTT, and
// the entries' order (a salted hash), differ between runs, so the two-boot
// comparison masks the values and sorts the lines.
//
// The leads each row settles are in docs/netlink/upstream/
// iproute2-tcp-metrics.md (TM) and iproute2-mptcp-show-paths.md (MP8,
// MP9, extended in increment WS).

// tcpmConns adds the addresses and makes one closed connection to each.
const tcpmConns = `ip link set lo up && ip addr add 127.0.0.2/8 dev lo && ip addr add 127.0.0.3/8 dev lo && ip addr add ::2/128 dev lo nodad && ` +
	`python3 -c 'import socket
for f,a in ((socket.AF_INET,"127.0.0.2"),(socket.AF_INET,"127.0.0.3"),(socket.AF_INET6,"::2")):
    l=socket.socket(f); l.bind((a,7000)); l.listen(1)
    c=socket.socket(f); c.connect((a,7000)); s,_=l.accept(); c.send(b"x"*1000); s.recv(2000); c.close(); s.close(); l.close()'`

func tcpmFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	show := readback{Name: "show", Cmd: "ip tcp_metrics show", Proto: "generic"}
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		return genlRow("tcpm", nil, id, desc, cmd, pre, exp, rb...)
	}
	c := []string{tcpmConns}
	return []row{
		// positive
		r("show", "positive: every entry", "ip tcp_metrics show", c, ok),
		r("show-json", "positive: -j show", "ip -j tcp_metrics show", c, ok),
		r("show-addr", "positive: show one address", "ip tcp_metrics show 127.0.0.2", c, ok),
		r("show-prefix", "positive: show a prefix", "ip tcp_metrics show 127.0.0.0/8", c, ok),
		r("show-6", "positive: -6 show", "ip -6 tcp_metrics show", c, ok),
		r("delete", "positive: delete one address", "ip tcp_metrics delete 127.0.0.3", c, ok, show),
		r("flush", "positive: flush everything", "ip tcp_metrics flush", c, ok, show),
		r("flush-prefix", "positive: flush a prefix", "ip tcp_metrics flush 127.0.0.0/8", c, ok, show),
		r("flush-6", "positive: -6 flush", "ip -6 tcp_metrics flush", c, ok, show),
		r("alias", "positive: tcpmetrics is tcp_metrics", "ip tcpmetrics show", c, ok),
		// negative
		r("err-miss", "negative: an address with no entry is ESRCH, rc 2 (TM4)", "ip tcp_metrics show 10.9.9.9", c,
			expect{RC: intp(2), Errno: "ESRCH", RefusedBy: refKernel}),
		r("err-delete-miss", "negative: delete of an address with no entry", "ip tcp_metrics delete 10.9.9.9", c,
			expect{RC: intp(2), RefusedBy: refKernel}),
		r("err-delete-noaddr", "negative: delete with no address", "ip tcp_metrics delete", c, expect{RC: intp(255)}),
		r("err-word", "negative: a word that is not an address: get_prefix exits 1", "ip tcp_metrics show foo", c, expect{RC: intp(1), RefusedBy: refIproute2}),
		r("err-verb", "negative: an unknown verb", "ip tcp_metrics frob", nil, expect{RC: intp(255)}),
		// boundary
		r("show-empty", "boundary: no entries", "ip tcp_metrics show", nil, ok),
		r("flush-0", "boundary: flush 0.0.0.0/0", "ip tcp_metrics flush 0.0.0.0/0", c, ok, show),
		r("show-32", "boundary: a /32", "ip tcp_metrics show 127.0.0.2/32", c, ok),
		// corner
		r("json-addr", "corner: -j show ADDR prints text (TM1)", "ip -j tcp_metrics show 127.0.0.2", c, ok),
		r("prefix-miss", "corner: a prefix with no entry exits 0 (TM4)", "ip tcp_metrics show 10.0.0.0/8", c, ok),
		r("source", "corner: show by source", "ip tcp_metrics show src 127.0.0.1", c, ok),
		r("help", "corner: help", "ip tcp_metrics help", nil, expect{RC: intp(255)}),
	}
}

func mptcpwriteFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	eps := readback{Name: "endpoints", Cmd: "ip mptcp endpoint show", Proto: "generic"}
	lim := readback{Name: "limits", Cmd: "ip mptcp limits show", Proto: "generic"}
	dev := []string{"ip link add d0 type dummy && ip link set d0 up && ip addr add 10.0.0.1/24 dev d0 && ip addr add 10.0.0.2/24 dev d0"}
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		// generic+route, readbacks too: an endpoint's dev is an rtnetlink
		// lookup, and goip's show maps every ifindex from a link dump.
		row := genlRow("mptcpwrite", nil, id, desc, cmd, append(append([]string(nil), dev...), pre...), exp, rb...)
		row.Proto = "generic+route"
		for i := range row.Readback {
			row.Readback[i].Proto = "generic+route"
		}
		return row
	}
	ep1 := "ip mptcp endpoint add 10.0.0.1 id 1 subflow backup fullmesh"
	return []row{
		// positive
		r("add-signal", "positive: a signal endpoint", "ip mptcp endpoint add 10.0.0.1 id 1 signal", nil, ok, eps),
		r("add-subflow", "positive: a subflow endpoint with backup and fullmesh", ep1, nil, ok, eps),
		r("add-port", "positive: a signal endpoint with a port", "ip mptcp endpoint add 10.0.0.2 id 2 signal port 8000", nil, ok, eps),
		r("add-noid", "positive: an endpoint with no id takes the next", "ip mptcp endpoint add 10.0.0.2 signal", nil, ok, eps),
		r("del", "positive: del by id", "ip mptcp endpoint delete id 1", []string{ep1}, ok, eps),
		r("flush", "positive: flush", "ip mptcp endpoint flush", []string{ep1}, ok, eps),
		r("change-backup", "positive: change to backup", "ip mptcp endpoint change id 2 backup",
			[]string{"ip mptcp endpoint add 10.0.0.2 id 2 subflow"}, ok, eps),
		r("limits-set", "positive: set both limits", "ip mptcp limits set subflow 4 add_addr_accepted 3", nil, ok, lim),
		r("limits-show", "positive: limits show", "ip mptcp limits show", []string{"ip mptcp limits set subflow 4 add_addr_accepted 3"}, ok),
		// negative
		r("err-dup-id", "negative: the same id twice", "ip mptcp endpoint add 10.0.0.2 id 1 signal", []string{ep1},
			expect{RC: intp(2), RefusedBy: refKernel}, eps),
		r("err-del-missing", "negative: del of an id that isn't there", "ip mptcp endpoint delete id 9", nil,
			expect{RC: intp(2), RefusedBy: refKernel}),
		r("err-id-256", "negative: id 256 is refused before the wire", "ip mptcp endpoint add 10.0.0.1 id 256", nil, expect{RC: intp(255)}),
		r("err-flags", "negative: signal and fullmesh together are refused before the wire", "ip mptcp endpoint add 10.0.0.1 id 3 signal fullmesh", nil,
			expect{RC: intp(255)}),
		r("err-verb", "negative: an unknown verb", "ip mptcp endpoint frob", nil, expect{RC: intp(255)}),
		// boundary
		r("id-1", "boundary: id 1", "ip mptcp endpoint add 10.0.0.1 id 1 signal", nil, ok, eps),
		r("id-255", "boundary: id 255", "ip mptcp endpoint add 10.0.0.1 id 255 signal", nil, ok, eps),
		r("limits-8", "boundary: limits 8", "ip mptcp limits set subflow 8 add_addr_accepted 8", nil, ok, lim),
		r("limits-9", "boundary: limits 9: the kernel's maximum is above 8 now", "ip mptcp limits set subflow 9 add_addr_accepted 9", nil, ok, lim),
		r("limits-0", "boundary: limits 0", "ip mptcp limits set subflow 0 add_addr_accepted 0", nil, ok, lim),
		// corner
		r("change-nofullmesh", "corner: change nofullmesh also clears backup (MP8)", "ip mptcp endpoint change id 1 nofullmesh",
			[]string{ep1}, ok, eps),
		r("change-nobackup", "corner: change nobackup (MP8)", "ip mptcp endpoint change id 1 nobackup", []string{ep1}, ok, eps),
		r("flush-junk", "corner: flush ignores a word (MP9)", "ip mptcp endpoint flush junk", []string{ep1}, ok, eps),
		r("limits-empty", "corner: limits set with nothing sends an empty request (MP9)", "ip mptcp limits set", nil, ok, lim),
		r("dev", "corner: an endpoint bound to a device", "ip mptcp endpoint add 10.0.0.2 id 4 subflow dev d0", nil, ok, eps),
	}
}
