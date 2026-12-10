package main

// IPsec state and policy objects (workbench breadth W5): ip xfrm state and
// ip xfrm policy (ip/xfrm_state.c, ip/xfrm_policy.c, ip/ipxfrm.c), over
// NETLINK_XFRM. A named family, xfrmobj (ws/xfrm holds the route encap
// rows). Each row runs in its own namespace, whose SAD and SPD start empty.
//
// Determinism: `-s` prints each SA's add time as a wall-clock date, so -s
// is kept out of every readback but the XS1 rows', and the two-boot
// comparison masks that line. The keys are fixed test values.
//
// The leads each row settles are XS1-XS6, numbered X23 onwards in
// docs/netlink/upstream/iproute2-xfrm-objects.md, which continues the
// numbering of the crafted-reply sweep's X1-X22.

const (
	xfKey  = "0x0123456789abcdef0123456789abcdef"
	xfAuth = "0x0123456789abcdef0123456789abcdef01234567"
	xfSD   = "src 192.0.2.1 dst 192.0.2.2"
	xfSD6  = "src 2001:db8::1 dst 2001:db8::2"
	xfEnc  = `enc "cbc(aes)" ` + xfKey
	xfESP  = "ip xfrm state add " + xfSD + " proto esp spi 0x100 reqid 1 mode tunnel " + xfEnc + ` auth "hmac(sha1)" ` + xfAuth
	xfPol  = "ip xfrm policy add src 10.0.0.0/24 dst 10.0.1.0/24 dir out tmpl " + xfSD + " proto esp reqid 1 mode tunnel"
)

func xfrmobjFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	ip255 := expect{RC: intp(255), RefusedBy: refIproute2}
	states := readback{Name: "states", Cmd: "ip xfrm state list", Proto: "xfrm"}
	statesS := readback{Name: "states", Cmd: "ip -s xfrm state list", Proto: "xfrm"}
	pols := readback{Name: "policies", Cmd: "ip xfrm policy list", Proto: "xfrm"}
	defs := readback{Name: "defaults", Cmd: "ip xfrm policy getdefault", Proto: "xfrm"}
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		row := mrtRow("xfrmobj", id, desc, cmd, pre, exp, rb...)
		row.Proto, row.Modules = "xfrm", []string{"xfrm_user", "esp4", "esp6", "ah4", "ah6"}
		return row
	}
	sa := func(spi, more string) string {
		return "ip xfrm state add " + xfSD + " proto esp spi " + spi + " " + more
	}
	pol := func(more string) string {
		return "ip xfrm policy add src 10.0.0.0/24 dst 10.0.1.0/24 " + more
	}
	twoGRE := []string{pol("proto gre key 0x10005 dir in") + " && " + pol("proto gre key 0x20005 dir in")}
	return []row{
		// positive: states
		r("state-add", "positive: an ESP SA in tunnel mode, cbc(aes) and hmac(sha1)", xfESP, nil, ok, states),
		r("state-add-aead", "positive: rfc4106(gcm(aes))", sa("0x101", `aead "rfc4106(gcm(aes))" 0x0123456789abcdef0123456789abcdef01234567 128`), nil, ok, states),
		r("state-add-ah", "positive: an AH SA", "ip xfrm state add "+xfSD+` proto ah spi 0x102 auth "hmac(sha256)" `+xfKey+xfKey[2:], nil, ok, states),
		r("state-add-transport", "positive: transport mode", sa("0x103", "mode transport "+xfEnc), nil, ok, states),
		r("state-add-6", "positive: an IPv6 SA", "ip xfrm state add "+xfSD6+" proto esp spi 0x104 "+xfEnc, nil, ok, states),
		r("state-add-flags", "positive: flag noecn and replay-window 32", sa("0x105", "replay-window 32 flag noecn "+xfEnc), nil, ok, states),
		r("state-add-encap", "positive: espinudp encapsulation", sa("0x106", xfEnc+" encap espinudp 4500 4500 0.0.0.0"), nil, ok, states),
		r("state-add-mark", "positive: mark and output-mark", sa("0x107", "mark 7 mask 0xff output-mark 9 "+xfEnc), nil, ok, states),
		r("state-add-sel", "positive: a selector", sa("0x108", xfEnc+" sel src 10.0.0.0/24 dst 10.0.1.0/24"), nil, ok, states),
		r("state-update", "positive: update the SA's reqid", "ip xfrm state update "+xfSD+" proto esp spi 0x100 reqid 2 mode tunnel "+xfEnc+` auth "hmac(sha1)" `+xfAuth,
			[]string{xfESP}, ok, states),
		r("state-get", "positive: get one SA", "ip xfrm state get "+xfSD+" proto esp spi 0x100", []string{xfESP}, ok),
		r("state-del", "positive: delete one SA", "ip xfrm state delete "+xfSD+" proto esp spi 0x100", []string{xfESP}, ok, states),
		r("state-list", "positive: list", "ip xfrm state list", []string{xfESP}, ok),
		r("state-list-json", "positive: -j list", "ip -j xfrm state list", []string{xfESP}, ok),
		r("state-list-filter", "positive: list with a filter", "ip xfrm state list spi 0x100", []string{xfESP}, ok),
		r("state-count", "positive: count", "ip xfrm state count", []string{xfESP}, ok),
		r("state-flush", "positive: flush", "ip xfrm state flush", []string{xfESP}, ok, states),
		r("state-flush-proto", "positive: flush proto ah keeps the ESP SA", "ip xfrm state flush proto ah", []string{xfESP}, ok, states),
		// positive: policies
		r("policy-add", "positive: an out policy with a template", xfPol, nil, ok, pols),
		r("policy-add-in", "positive: an in policy", pol("dir in action block"), nil, ok, pols),
		r("policy-add-fwd", "positive: a fwd policy with priority", pol("dir fwd priority 10"), nil, ok, pols),
		r("policy-add-mark", "positive: a policy with a mark", pol("dir out mark 5 mask 0xf"), nil, ok, pols),
		r("err-policy-sub", "negative: ptype sub needs CONFIG_XFRM_SUB_POLICY, which the workbench kernel lacks", pol("dir out ptype sub"), nil,
			expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}),
		r("policy-update", "positive: update the priority", "ip xfrm policy update src 10.0.0.0/24 dst 10.0.1.0/24 dir out priority 7",
			[]string{xfPol}, ok, pols),
		r("policy-get", "positive: get one policy", "ip xfrm policy get src 10.0.0.0/24 dst 10.0.1.0/24 dir out", []string{xfPol}, ok),
		r("policy-del", "positive: delete one policy", "ip xfrm policy delete src 10.0.0.0/24 dst 10.0.1.0/24 dir out", []string{xfPol}, ok, pols),
		r("policy-list", "positive: list", "ip xfrm policy list", []string{xfPol}, ok),
		r("policy-list-json", "positive: -j list", "ip -j xfrm policy list", []string{xfPol}, ok),
		r("policy-count", "positive: count", "ip xfrm policy count", []string{xfPol}, ok),
		r("policy-flush", "positive: flush", "ip xfrm policy flush", []string{xfPol}, ok, pols),
		r("getdefault", "positive: getdefault", "ip xfrm policy getdefault", nil, ok),
		r("setdefault", "positive: setdefault", "ip xfrm policy setdefault in block fwd block out accept", nil, ok, defs),
		// negative
		r("err-state-dup", "negative: the same SA twice is EEXIST", xfESP, []string{xfESP}, expect{RC: intp(2), Errno: "EEXIST", RefusedBy: refKernel}, states),
		r("err-state-key", "negative: a 2-byte cbc(aes) key", sa("0x110", `enc "cbc(aes)" 0x0123`), nil, expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}),
		r("err-state-algo", "negative: an algorithm the kernel lacks", sa("0x111", `enc "frob" `+xfKey), nil, expect{RC: intp(2), RefusedBy: refKernel}),
		r("err-state-get", "negative: get of an SA that isn't there", "ip xfrm state get "+xfSD+" proto esp spi 0x999", nil, expect{RC: intp(2), RefusedBy: refKernel}),
		r("err-state-del", "negative: delete of an SA that isn't there", "ip xfrm state delete "+xfSD+" proto esp spi 0x999", nil, expect{RC: intp(2), RefusedBy: refKernel}),
		r("err-flag", "negative: an unknown flag (XS6)", sa("0x112", "flag bogus "+xfEnc), nil, ip255),
		r("err-policy-nodir", "negative: a policy with no dir", pol(""), nil, expect{RC: intp(1)}),
		r("err-policy-dup", "negative: the same policy twice is EEXIST", xfPol, []string{xfPol}, expect{RC: intp(2), Errno: "EEXIST", RefusedBy: refKernel}, pols),
		r("err-policy-del", "negative: delete of a policy that isn't there", "ip xfrm policy delete src 10.9.0.0/24 dst 10.9.1.0/24 dir out", nil,
			expect{RC: intp(2), RefusedBy: refKernel}),
		r("err-verb", "negative: an unknown verb", "ip xfrm state frob", nil, ip255),
		r("err-proto", "negative: an unknown proto", "ip xfrm state add "+xfSD+" proto frob spi 0x113 "+xfEnc, nil, expect{RC: intp(255)}),
		// boundary
		r("spi-1", "boundary: spi 1", sa("0x1", xfEnc), nil, ok, states),
		r("spi-max", "boundary: spi 0xffffffff", sa("0xffffffff", xfEnc), nil, ok, states),
		r("replay-0", "boundary: replay-window 0", sa("0x120", "replay-window 0 "+xfEnc), nil, ok, states),
		r("prio-max", "boundary: priority 4294967295", pol("dir out priority 4294967295"), nil, ok, pols),
		r("sel-0", "boundary: a /0 selector", "ip xfrm policy add src 0.0.0.0/0 dst 0.0.0.0/0 dir out", nil, ok, pols),
		r("sel-128", "boundary: a /128 selector", "ip xfrm policy add src 2001:db8::1/128 dst 2001:db8::2/128 dir out", nil, ok, pols),
		r("state-list-empty", "boundary: an empty SAD", "ip xfrm state list", nil, ok),
		r("state-count-empty", "boundary: count of an empty SAD", "ip xfrm state count", nil, ok),
		// corner
		r("err-encap-nonike", "negative: espinudp-nonike is not an ESP encapsulation the kernel takes", sa("0x133", xfEnc+" encap espinudp-nonike 4500 4501 0.0.0.0"),
			nil, expect{RC: intp(2), Errno: "EINVAL", RefusedBy: refKernel}),
		r("seq-1", "corner: seq 1 is sent in network order, and -s prints it as 0x16777216 (XS1, X29)", sa("0x130", "seq 1 "+xfEnc), nil, ok, statesS),
		r("output-mark-0", "corner: output-mark 0 with a mask (XS2)", sa("0x131", "output-mark 0 mask 0xff "+xfEnc), nil, ok, states),
		r("encap-pad", "corner: the encap template's pad bytes, in the request (XS3)", sa("0x132", xfEnc+" encap espinudp 4500 4501 0.0.0.0"), nil, ok, states),
		r("count-bogus", "corner: count ignores what follows (XS4)", "ip xfrm state count bogus", []string{xfESP}, ok),
		r("policy-count-bogus", "corner: policy count ignores what follows (XS4)", "ip xfrm policy count bogus", []string{xfPol}, ok),
		r("gre-key-filter", "corner: list proto gre key matches on the low 16 bits, so both policies show (XS5)",
			"ip xfrm policy list proto gre key 0x10005", twoGRE, ok),
		r("deleteall", "corner: deleteall with a filter", "ip xfrm state deleteall proto esp", []string{xfESP}, ok, states),
		r("help", "corner: help", "ip xfrm state help", nil, ip255),
		r("monitor-help", "corner: xfrm with no object prints the usage", "ip xfrm", nil, ip255),
	}
}
