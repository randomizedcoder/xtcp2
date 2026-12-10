package main

import "strings"

// The IPv6 extension-header objects (workbench breadth W6): ip sr
// (ip/ipseg6.c, generic netlink "SEG6") and ip ioam (ip/ipioam6.c, generic
// netlink "IOAM6"). Named families, as in matrix_rtcfg.go.
//
// `ip sr hmac set` reads the secret from stdin (getpass with no tty), so
// each such row's pre step writes the secret to a file named by the row id
// and the command reads it with `<`: parallel rows never share a file. The
// leads each row settles are SR1-SR3 and IO1-IO2 in
// docs/netlink/upstream/iproute2-ila-seg6-ioam6.md.

// srSecretFile is the per-row secret file.
func srSecretFile(id string) string { return "/tmp/nlcap-sr-" + id + ".txt" }

func srFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	show := readback{Name: "show", Cmd: "ip sr hmac show", Proto: "generic"}
	tun := readback{Name: "tunsrc", Cmd: "ip sr tunsrc show", Proto: "generic"}
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		return genlRow("sr", nil, id, desc, cmd, pre, exp, rb...)
	}
	// set is an hmac set row whose stdin holds secret (a printf format).
	set := func(id, desc, keyAlg, secret string, more []string, exp expect) row {
		pre := append([]string{"printf '" + secret + "\\n' > " + srSecretFile(id)}, more...)
		return r(id, desc, "ip sr hmac set "+keyAlg+" < "+srSecretFile(id), pre, exp, show)
	}
	key1 := "printf 'secret1\\n' | ip sr hmac set 1 sha1"
	long := func(n int) string { return strings.Repeat("7", n) }
	return []row{
		// positive
		set("hmac-set", "positive: set key 1 with sha1", "1 sha1", "secret1", nil, ok),
		set("hmac-set-256", "positive: sha256", "2 sha256", "secret2", nil, ok),
		r("hmac-show", "positive: show", "ip sr hmac show", []string{key1}, ok),
		r("hmac-show-json", "positive: -j show", "ip -j sr hmac show", []string{key1}, ok),
		r("hmac-show-empty", "positive: show with no key", "ip sr hmac show", nil, ok),
		r("tunsrc-set", "positive: tunsrc set", "ip sr tunsrc set 2001:db8::1", nil, ok, tun),
		r("tunsrc-show", "positive: tunsrc show", "ip sr tunsrc show", []string{"ip sr tunsrc set 2001:db8::1"}, ok),
		r("tunsrc-show-json", "positive: -j tunsrc show", "ip -j sr tunsrc show", []string{"ip sr tunsrc set 2001:db8::1"}, ok),
		set("hmac-delete", "positive: a blank secret deletes the key", "1 sha1", "", []string{key1}, ok),
		// negative
		set("err-alg", "negative: an algorithm ip doesn't know", "5 md5", "x", nil, expect{RC: intp(255)}),
		r("err-set-noalg", "negative: set with no algorithm", "ip sr hmac set 6", nil, expect{RC: intp(255)}),
		set("err-delete-missing", "negative: a blank secret for a key that isn't there", "9 sha1", "", nil, expect{RC: intp(1)}),
		r("err-tunsrc", "negative: a tunsrc that is not an address", "ip sr tunsrc set foo", nil, expect{RC: intp(1)}),
		r("err-verb", "negative: an unknown verb", "ip sr frob", nil, expect{RC: intp(255)}),
		// boundary
		set("secret-1", "boundary: a 1-byte secret", "3 sha1", "x", nil, ok),
		set("secret-63", "boundary: a 63-byte secret", "3 sha1", long(63), nil, ok),
		set("secret-64", "boundary: a 64-byte secret, shown truncated to 63 with a warning (SR2)", "3 sha256", long(64), nil, ok),
		set("key-max", "boundary: key id 4294967295", "4294967295 sha1", "x", nil, ok),
		// corner
		set("secret-256", "corner: a 256-byte secret sends SECRETLEN 0, so the kernel deletes key 3 (SR1)", "3 sha1", long(256),
			[]string{"printf 'secret3\\n' | ip sr hmac set 3 sha1"}, ok),
		set("secret-300", "corner: a 300-byte secret is truncated to 44 (SR1)", "4 sha1", long(300), nil, ok),
		r("show-junk", "corner: a word after show is ignored (SR3)", "ip sr hmac show junk", []string{key1}, ok),
		r("tunsrc-junk", "corner: a word after tunsrc set is ignored (SR3)", "ip sr tunsrc set ::1 junk", nil, ok, tun),
		r("help", "corner: help", "ip sr help", nil, expect{RC: intp(255)}),
	}
}

func ioamFamily() []row {
	ok := expect{RC: intp(0), RefusedBy: refNone}
	ns := readback{Name: "namespaces", Cmd: "ip ioam namespace show", Proto: "generic"}
	sch := readback{Name: "schemas", Cmd: "ip ioam schema show", Proto: "generic"}
	r := func(id, desc, cmd string, pre []string, exp expect, rb ...readback) row {
		return genlRow("ioam", nil, id, desc, cmd, pre, exp, rb...)
	}
	ns1 := "ip ioam namespace add 1 data 0xdeadbeef wide 0x1122334455667788"
	sc7 := "ip ioam schema add 7 abcd"
	return []row{
		// positive
		r("ns-add", "positive: a namespace with data and wide", ns1, nil, ok, ns),
		r("ns-add-bare", "positive: a namespace with neither", "ip ioam namespace add 2", nil, ok, ns),
		r("ns-show", "positive: namespace show", "ip ioam namespace show", []string{ns1}, ok),
		r("ns-show-json", "positive: -j namespace show", "ip -j ioam namespace show", []string{ns1}, ok),
		r("ns-del", "positive: namespace del", "ip ioam namespace del 1", []string{ns1}, ok, ns),
		r("schema-add", "positive: a schema", sc7, nil, ok, sch),
		r("schema-show", "positive: schema show", "ip ioam schema show", []string{sc7}, ok),
		r("schema-show-json", "positive: -j schema show", "ip -j ioam schema show", []string{sc7}, ok),
		r("schema-del", "positive: schema del", "ip ioam schema del 7", []string{sc7}, ok, sch),
		r("ns-set-schema", "positive: attach a schema to a namespace", "ip ioam namespace set 1 schema 7", []string{ns1 + " && " + sc7}, ok, ns),
		r("ns-set-none", "positive: detach it", "ip ioam namespace set 1 schema none", []string{ns1 + " && " + sc7 + " && ip ioam namespace set 1 schema 7"}, ok, ns),
		// negative
		r("err-ns-dup", "negative: the same namespace twice", ns1, []string{ns1}, expect{RC: intp(1), RefusedBy: refKernel}, ns),
		r("err-ns-del", "negative: del of a namespace that isn't there", "ip ioam namespace del 9", nil, expect{RC: intp(1), RefusedBy: refKernel}),
		r("err-set-noschema", "negative: set a schema that isn't there", "ip ioam namespace set 1 schema 9", []string{ns1}, expect{RC: intp(1), RefusedBy: refKernel}),
		r("err-ns-id", "negative: namespace 65536", "ip ioam namespace add 65536", nil, expect{RC: intp(255)}),
		r("err-verb", "negative: an unknown verb", "ip ioam frob", nil, expect{RC: intp(255)}),
		// boundary
		r("ns-0", "boundary: namespace 0", "ip ioam namespace add 0", nil, ok, ns),
		r("ns-max", "boundary: namespace 65535", "ip ioam namespace add 65535", nil, ok, ns),
		r("wide-max", "boundary: wide 0xffffffffffffffff is hidden by the kernel", "ip ioam namespace add 4 wide 0xffffffffffffffff", nil, ok, ns),
		r("data-max", "boundary: data 0xffffffff is hidden by the kernel", "ip ioam namespace add 3 data 0xffffffff", nil, ok, ns),
		// corner
		r("wide-hex", "corner: wide 10 is parsed as hex, 0x10 (IO2)", "ip ioam namespace add 5 wide 10", nil, ok, ns),
		r("data-dec", "corner: data 10 is parsed in base 0, so 10 (IO2)", "ip ioam namespace add 6 data 10", nil, ok, ns),
		r("del-junk", "corner: a word after del is ignored (IO1)", "ip ioam namespace del 1 junk", []string{ns1}, ok, ns),
		r("schema-ascii", "corner: schema data is the word's bytes, not hex", "ip ioam schema add 8 0xabcd", nil, ok, sch),
		r("help", "corner: help", "ip ioam help", nil, expect{RC: intp(255)}),
	}
}
