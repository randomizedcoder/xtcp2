//go:build gotc_write

package gotc

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// The bpf action and filter write tests (23W). A row names a tcact2write
// capture: gotc runs its cmd against the capture's ip.pcap, every request
// is held to tc's byte for byte, and stdout, stderr and rc must be tc's,
// which the row's expected also pins. A row with no capture runs its words
// against a fake kernel (d0 at ifindex 2, then ACKs) and checks the first
// request's bpf attributes.

// bwExpected is a row's outcome.
type bwExpected struct {
	rc     int
	stderr string // exact, unless has is set
	has    string // a substring stderr holds
	reqs   int    // fake rows: the requests sent
	// check reads the last request sent (fake rows); nil skips.
	check func(t *testing.T, req []byte)
}

// bwCase is one row of a bpf write table.
type bwCase struct {
	description string
	row         string   // a tcact2write capture
	args        []string // else: the words after `tc`
	file        string   // fake rows: bpf.txt in the working directory
	expected    bwExpected
}

// runBwCases runs a table.
func runBwCases(t *testing.T, cases []bwCase) {
	t.Helper()
	for i := range cases {
		tc := &cases[i]
		t.Run(tc.description, func(t *testing.T) {
			var got result
			var reqs [][]byte
			if tc.row != "" {
				got = bwReplayRow(t, tc.row)
			} else {
				if tc.file != "" {
					t.Chdir(t.TempDir())
					if err := os.WriteFile("bpf.txt", []byte(tc.file), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				src := &fakeSource{replies: []Reply{rep(linkMsg(2, "d0")), rep(ack()), rep(ack())}}
				if tc.args[0] == "actions" {
					src.replies = src.replies[1:]
				}
				var out, errb bytes.Buffer
				rc := run(config{src: src, stdin: strings.NewReader(""), sys: emptySys(t)}, tc.args, &out, &errb)
				got = result{stdout: out.String(), stderr: errb.String(), rc: rc}
				reqs = src.reqs
				if len(reqs) != tc.expected.reqs {
					t.Errorf("%d requests sent, want %d", len(reqs), tc.expected.reqs)
				}
			}
			e := tc.expected
			if got.rc != e.rc {
				t.Errorf("rc %d, want %d (stderr %q)", got.rc, e.rc, got.stderr)
			}
			switch {
			case e.has != "" && !strings.Contains(got.stderr, e.has):
				t.Errorf("stderr %q, want it to hold %q", got.stderr, e.has)
			case e.has == "" && got.stderr != e.stderr:
				t.Errorf("stderr\n got  %q\n want %q", got.stderr, e.stderr)
			}
			if e.check != nil && len(reqs) > 0 {
				e.check(t, reqs[len(reqs)-1])
			}
		})
	}
}

// bwReplayRow runs a tcact2write row's cmd against its capture and holds
// all of its outcome to tc's.
func bwReplayRow(t *testing.T, id string) result {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join(tcact2writeDir, id))
	if err != nil {
		t.Fatal(err)
	}
	c := readCmdJSON(t, dir)
	pschedContent = readFile(t, pschedRow)
	got, want := corpusRow(t, dir, c)
	if got != want {
		t.Errorf("%s\n got  %#v\n want %#v", c.Cmd, got, want)
	}
	return got
}

// bpfFilterOpts is a filter request's TCA_OPTIONS attributes.
func bpfFilterOpts(t *testing.T, req []byte) map[uint16][]byte {
	t.Helper()
	o, ok := rtAttrs(req[nlHeaderLen+xtcpnl.TcMsgSizeCst:])[xtcpnl.TcaOptions]
	if !ok {
		t.Fatalf("no TCA_OPTIONS in % x", req)
	}
	return rtAttrs(o)
}

// bpfOpsCheck checks a request's OPS_LEN and OPS (absent when ops is
// nil), from the action's options or the filter's.
func bpfOpsCheck(filter bool, n uint16, ops []byte) func(*testing.T, []byte) {
	return func(t *testing.T, req []byte) {
		t.Helper()
		lenT, opsT := xtcpnl.TcaActBpfOpsLen, xtcpnl.TcaActBpfOps
		var m map[uint16][]byte
		if filter {
			lenT, opsT = xtcpnl.TcaBpfOpsLen, xtcpnl.TcaBpfOps
			m = bpfFilterOpts(t, req)
		} else {
			m = firstActOpts(t, req)
		}
		if got := m[lenT]; !bytes.Equal(got, le16b(n)) {
			t.Errorf("OPS_LEN % x, want % x", got, le16b(n))
		}
		got, has := m[opsT]
		switch {
		case ops == nil && has:
			t.Errorf("OPS sent (%d bytes), want none", len(got))
		case ops != nil && !bytes.Equal(got, ops):
			t.Errorf("OPS % x, want % x", got, ops)
		}
	}
}

// all2 runs each request check.
func all2(checks ...func(*testing.T, []byte)) func(*testing.T, []byte) {
	return func(t *testing.T, req []byte) {
		t.Helper()
		for _, c := range checks {
			c(t, req)
		}
	}
}

// insns is n struct sock_filter.
func insns(xs ...xtcpnl.TcBpfInsn) []byte {
	b := []byte{}
	for _, x := range xs {
		b = x.Append(b)
	}
	return b
}

// bpfProgText is "n,6 0 0 0,…" with n return-0 instructions.
func bpfProgText(n int) string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(n))
	for range n {
		b.WriteString(",6 0 0 0")
	}
	return b.String()
}

const bpfActParse = "bad action parsing\nparse_action: bad value (5:bpf)!\nIllegal \"action\"\n"

// TestGotcBpfWrite is aw_bpf.go and fw_bpf.go.
//
// go test -tags gotc_write ./internal/gotc/ -run TestGotcBpfWrite
func TestGotcBpfWrite(t *testing.T) {
	ret0 := xtcpnl.TcBpfInsn{Code: 6}
	act := func(words ...string) []string {
		return append([]string{"actions", "add", "action", "bpf"}, words...)
	}
	flt := func(words ...string) []string {
		return append([]string{"filter", "add", "dev", "d0", "ingress", "pref", "1", "protocol", "ip", "handle", "1", "bpf"}, words...)
	}
	runBwCases(t, []bwCase{
		{"positive: bytecode sends OPS_LEN, OPS and PARMS (ec-213)", "ec-213", nil, "", bwExpected{}},
		{"positive: bytecode's OPS is each sock_filter in host order", "", act("bytecode", "4,40 0 0 12,21 0 1 2048,6 0 0 262144,6 0 0 0", "index", "1"), "",
			bwExpected{reqs: 1, check: bpfOpsCheck(false, 4, insns(
				xtcpnl.TcBpfInsn{Code: 40, K: 12}, xtcpnl.TcBpfInsn{Code: 21, Jf: 1, K: 2048},
				xtcpnl.TcBpfInsn{Code: 6, K: 262144}, ret0))}},
		{"positive: bytecode-file, newlines become commas (ec-218)", "ec-218", nil, "", bwExpected{}},
		{"positive: bytecode-file collapses blanks and a blank line (ec-220)", "ec-220", nil, "", bwExpected{}},
		{"positive: bytecode-file reads the working directory", "", act("bytecode-file", "bpf.txt", "index", "1"), "2,\t6  0 0 0\n\n6 0 0 1\n",
			bwExpected{reqs: 1, check: bpfOpsCheck(false, 2, insns(ret0, xtcpnl.TcBpfInsn{Code: 6, K: 1}))}},
		{"positive: filter with classid, da and an action, in tc's order (ec-253, W317)", "ec-253", nil, "", bwExpected{}},
		{"positive: filter with police (ec-242)", "ec-242", nil, "", bwExpected{}},
		{"positive: filter da skip_hw sends FLAGS_GEN then FLAGS after OPS (ec-240)", "ec-240", nil, "", bwExpected{}},
		{"positive: filter's program loads after the loop: OPS follows CLASSID", "", flt("bytecode", "1,6 0 0 0", "classid", "1:1"), "",
			bwExpected{reqs: 2, check: func(t *testing.T, req []byte) {
				t.Helper()
				o := rtAttrs(req[nlHeaderLen+xtcpnl.TcMsgSizeCst:])[xtcpnl.TcaOptions]
				if len(o) < 4 || binary.LittleEndian.Uint16(o[2:4]) != xtcpnl.TcaBpfClassid {
					t.Errorf("first option % x, want CLASSID", o)
				}
				bpfOpsCheck(true, 1, insns(ret0))(t, req)
			}}},
		{"negative: an object file is refused by name", "", act("object-file", "x.o", "index", "1"), "",
			bwExpected{rc: 255, stderr: "gotc: not implemented: eBPF program via bpf(2)\n"}},
		{"negative: a pinned program (`p`) is refused by name", "", act("p", "/sys/fs/bpf/x", "index", "1"), "",
			bwExpected{rc: 255, stderr: "gotc: not implemented: eBPF program via bpf(2)\n"}},
		{"negative: a filter's object file is refused after the loop, so a bad classid comes first", "", flt("object-file", "x.o", "classid", "zz"), "",
			bwExpected{rc: 1, reqs: 1, stderr: "Illegal \"classid\"\n"}},
		{"negative: an eBPF option that is incomplete exits before bpf(2)", "", act("obj", "x.o", "section"), "",
			bwExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: every eBPF option word is read before the refusal", "", act("object-file", "x.o", "section", "s", "program", "p", "export", "u", "verbose", "index", "1"), "",
			bwExpected{rc: 255, stderr: "gotc: not implemented: eBPF program via bpf(2)\n"}},
		{"negative: a pinned program's incomplete program word exits before bpf(2)", "", act("pinned", "x", "program"), "",
			bwExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"negative: a blank before the header's comma fails with no message (ng-124, W308)", "ng-124", nil, "",
			bwExpected{rc: 255, stderr: bpfActParse}},
		{"negative: a trailing comma and blank is one instruction too many (ng-127, W310)", "ng-127", nil, "",
			bwExpected{rc: 255, stderr: "Real program length exceeds encoded length parameter!\n" + bpfActParse}},
		{"negative: a hex code is no %hu (ng-126, W309)", "ng-126", nil, "",
			bwExpected{rc: 255, stderr: "Error at instruction 0!\n" + bpfActParse}},
		{"negative: a missing file is fopen's perror", "", act("bytecode-file", "nosuch.txt", "index", "1"), "",
			bwExpected{rc: 255, stderr: "Cannot fopen: No such file or directory\n" + bpfActParse}},
		{"negative: a directory reads as E2BIG, with no message (ng-131, W311)", "ng-131", nil, "",
			bwExpected{rc: 255, stderr: bpfActParse}},
		{"negative: a filter's bad text is Unable to parse", "", flt("bytecode", "1,6 0 0"), "",
			bwExpected{rc: 1, reqs: 1, stderr: "Error at instruction 0!\nUnable to parse bpf command line\n"}},
		{"negative: a filter's second program word is What is", "", flt("bc", "1,6 0 0 0", "bc", "1,6 0 0 0"), "",
			bwExpected{rc: 1, reqs: 1, has: "What is \"bc\"?\nUsage: ... bpf ...\n"}},
		{"negative: a second run is duparg", "", act("run", "bc", "1,6 0 0 0", "run", "bc", "x"), "",
			bwExpected{rc: 255, stderr: "Error: duplicate \"run\": \"bc\" is the second value.\n"}},
		{"boundary: 2038 instructions fit a standalone action (ec-222)", "ec-222", nil, "", bwExpected{}},
		{"boundary: at 2039 PARMS is past 16384 and dropped (ng-120, W307)", "ng-120", nil, "",
			bwExpected{rc: 255, has: "addattr_l ERROR: message exceeded bound of 16384\nRTNETLINK answers: Invalid argument\n"}},
		{"boundary: 2041 still sends OPS and drops PARMS (ng-121)", "ng-121", nil, "",
			bwExpected{rc: 255, has: "addattr_l ERROR: message exceeded bound of 16384\n"}},
		{"boundary: at 2042 OPS is dropped: OPS_LEN without OPS (ng-122, W307)", "ng-122", nil, "",
			bwExpected{rc: 255, has: "addattr_l ERROR: message exceeded bound of 16384\n"}},
		{"boundary: 2039 instructions send OPS whole and no PARMS", "", act("bytecode", bpfProgText(2039), "index", "1"), "",
			bwExpected{reqs: 1, stderr: "addattr_l ERROR: message exceeded bound of 16384\n", check: all2(
				bpfOpsCheck(false, 2039, bytes.Repeat(insns(xtcpnl.TcBpfInsn{Code: 6}), 2039)),
				func(t *testing.T, req []byte) {
					t.Helper()
					if _, has := firstActOpts(t, req)[xtcpnl.TcaActBpfParms]; has {
						t.Error("PARMS sent, want none")
					}
				})}},
		{"boundary: 2042 instructions send OPS_LEN 2042 and no OPS", "", act("bytecode", bpfProgText(2042), "index", "1"), "",
			bwExpected{reqs: 1, stderr: "addattr_l ERROR: message exceeded bound of 16384\n", check: bpfOpsCheck(false, 2042, nil)}},
		{"boundary: 4097 instructions pass BPF_MAXINSNS, with no message (ng-123)", "ng-123", nil, "",
			bwExpected{rc: 255, stderr: bpfActParse}},
		{"boundary: 65537 in the header wraps to 1 (ec-223, W308)", "ec-223", nil, "", bwExpected{}},
		{"boundary: 65537 sends a one-instruction program", "", act("bytecode", "65537,6 0 0 0", "index", "1"), "",
			bwExpected{reqs: 1, check: bpfOpsCheck(false, 1, insns(ret0))}},
		{"corner: junk after k is never read (ec-224, W309)", "ec-224", nil, "", bwExpected{}},
		{"corner: 0xffff after k is k 0", "", act("bytecode", "1,6 0 0 0xffff", "index", "1"), "",
			bwExpected{reqs: 1, check: bpfOpsCheck(false, 1, insns(ret0))}},
		{"corner: each field wraps to its width (ec-225)", "ec-225", nil, "", bwExpected{}},
		{"corner: no program word sends OPS_LEN 0 and an empty OPS (ng-145, W315)", "ng-145", nil, "",
			bwExpected{rc: 2, stderr: "RTNETLINK answers: Invalid argument\n" + talkErr}},
		{"corner: no program word, as attributes", "", flt("classid", "1:1"), "",
			bwExpected{reqs: 2, check: bpfOpsCheck(true, 0, []byte{})}},
		{"corner: a bare filter kind sends no OPTIONS (ng-146, W316)", "ng-146", nil, "",
			bwExpected{rc: 2, stderr: "RTNETLINK answers: Invalid argument\n" + talkErr}},
		{"corner: index first sends PARMS alone (ng-135, W312)", "ng-135", nil, "",
			bwExpected{rc: 255, stderr: "RTNETLINK answers: Invalid argument\n" + talkErr}},
		{"corner: `s` is skip_hw and `f` flowid in a filter (ec-254, W318)", "ec-254", nil, "", bwExpected{}},
		{"corner: a control after the program ends the loop (ec-216)", "ec-216", nil, "", bwExpected{}},
		{"corner: `bpf drop` is a mode word (ng-134, W312)", "ng-134", nil, "",
			bwExpected{rc: 255, stderr: "What mode is \"drop\"?\nbad action parsing\nparse_action: bad value (2:bpf)!\nIllegal \"action\"\n"}},
		{"corner: a bare kind is incomplete (ng-136, W313)", "ng-136", nil, "",
			bwExpected{rc: 255, stderr: "Command line is not complete. Try option \"help\"\n"}},
		{"corner: a bytecode-file batch (ec-258)", "ec-258", nil, "", bwExpected{}},
	})
}

// TestCbpfParseOps is bpf_ops_parse and bpf_parse_string.
//
// go test -tags gotc_write ./internal/gotc/ -run TestCbpfParseOps
func TestCbpfParseOps(t *testing.T) {
	type expected struct {
		n      int               // instructions; -1 for failure
		first  xtcpnl.TcBpfInsn  // the first, when n > 0
		last   *xtcpnl.TcBpfInsn // the last, when set
		stderr string
	}
	ret0 := xtcpnl.TcBpfInsn{Code: 6}
	k1 := xtcpnl.TcBpfInsn{Code: 6, K: 1}
	tests := []struct {
		description string
		arg         string
		file        *string // fromFile: the file's content (nil: text)
		expected    expected
	}{
		{"positive: one instruction", "1,6 0 0 0", nil, expected{n: 1, first: ret0}},
		{"positive: four fields each", "2,40 1 2 12,6 0 0 1", nil, expected{n: 2, first: xtcpnl.TcBpfInsn{Code: 40, Jt: 1, Jf: 2, K: 12}, last: &k1}},
		{"positive: a trailing comma ends the program", "1,6 0 0 0,", nil, expected{n: 1, first: ret0}},
		{"positive: a file's newlines and blanks", "bpf.txt", ptr("2\n6\t\t0 0 0\n\n6 0  0 1\n"), expected{n: 2, first: ret0, last: &k1}},
		{"negative: a blank before the header's comma", "4 ,6 0 0 0", nil, expected{n: -1}},
		{"negative: no header comma", "1", nil, expected{n: -1}},
		{"negative: one instruction too many", "1,6 0 0 0,6 0 0 0", nil, expected{n: -1, stderr: "Real program length exceeds encoded length parameter!\n"}},
		{"negative: a trailing comma and blank", "1,6 0 0 0, ", nil, expected{n: -1, stderr: "Real program length exceeds encoded length parameter!\n"}},
		{"negative: too few", "2,6 0 0 0", nil, expected{n: -1, stderr: "Parsed program length is less than encoded length parameter!\n"}},
		{"negative: three fields", "1,6 0 0", nil, expected{n: -1, stderr: "Error at instruction 0!\n"}},
		{"negative: a hex code", "1,0x6 0 0 0", nil, expected{n: -1, stderr: "Error at instruction 0!\n"}},
		{"negative: a missing file", "nosuch.txt", nil, expected{n: -1}},
		{"negative: a leading blank line", "bpf.txt", ptr("\n1\n6 0 0 0\n"), expected{n: -1}},
		{"negative: CRLF", "bpf.txt", ptr("1\r\n6 0 0 0\r\n"), expected{n: -1}},
		{"boundary: a zero length", "0,6 0 0 0", nil, expected{n: -1}},
		{"boundary: BPF_MAXINSNS", bpfProgText(4096), nil, expected{n: 4096, first: ret0}},
		{"boundary: past BPF_MAXINSNS", bpfProgText(4097), nil, expected{n: -1}},
		{"boundary: 65536 wraps to 0", "65536,6 0 0 0", nil, expected{n: -1}},
		{"boundary: 65537 wraps to 1", "65537,6 0 0 0", nil, expected{n: 1, first: ret0}},
		{"corner: junk after k", "1,6 0 0 0xffff", nil, expected{n: 1, first: ret0}},
		{"corner: each field wraps", "1,65542 256 257 4294967297", nil, expected{n: 1, first: xtcpnl.TcBpfInsn{Code: 6, Jf: 1, K: 1}}},
		{"corner: a minus negates modulo the width", "1,-1 -1 0 -1", nil, expected{n: 1, first: xtcpnl.TcBpfInsn{Code: 0xffff, Jt: 0xff, K: 0xffffffff}}},
		{"corner: a NUL in a file ends the text", "bpf.txt", ptr("1,6 0 0 0\x00,6 0 0 0\n"), expected{n: 1, first: ret0}},
		{"corner: a file that fills the buffer is E2BIG", "bpf.txt", ptr(strings.Repeat("x", bpfFileBuf)), expected{n: -1}},
	}
	for i := range tests {
		tc := &tests[i]
		t.Run(tc.description, func(t *testing.T) {
			fromFile := tc.file != nil || tc.arg == "nosuch.txt"
			if fromFile {
				t.Chdir(t.TempDir())
			}
			if tc.file != nil {
				if err := os.WriteFile(tc.arg, []byte(*tc.file), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var errb bytes.Buffer
			r := &runner{stderr: &errb}
			got, ok := r.bpfOpsParse(tc.arg, fromFile)
			e := tc.expected
			stderr := e.stderr
			if tc.arg == "nosuch.txt" {
				stderr = "Cannot fopen: No such file or directory\n"
			}
			n := len(got)
			if !ok {
				n = -1
			}
			if n != e.n || errb.String() != stderr {
				t.Fatalf("got %d insns, stderr %q; want %d, %q", n, errb.String(), e.n, stderr)
			}
			if n > 0 && got[0] != e.first {
				t.Errorf("first %+v, want %+v", got[0], e.first)
			}
			if e.last != nil && got[n-1] != *e.last {
				t.Errorf("last %+v, want %+v", got[n-1], *e.last)
			}
		})
	}
}

// FuzzCbpfParseOps drives bpf_ops_parse with text, or (fromFile) a file of
// it. A parse must not panic, a program must hold 1 to BPF_MAXINSNS
// instructions, its own message is at most one line, and a file's text
// reduced without a newline or blank run parses as the text does.
//
// go test -tags gotc_write ./internal/gotc/ -run '^$' -fuzz FuzzCbpfParseOps -fuzztime 60s
func FuzzCbpfParseOps(f *testing.F) {
	for _, s := range []string{
		"1,6 0 0 0", "4,40 0 0 12,21 0 1 2048,6 0 0 262144,6 0 0 0", "1,6 0 0 0,", "1,6 0 0 0, ",
		"65537,6 0 0 0", "1,6 0 0 0xffff", "4 ,6 0 0 0", "2,6 0 0 0", "1,0x6 0 0 0", "0,", "1,-1 +2 3 4",
		"2\n6 0 0 0\n6 0 0 1\n", "\n1\n6 0 0 0", "1\r\n6 0 0 0\r\n", "1,6\t0  0 0",
	} {
		f.Add(s, false)
		f.Add(s, true)
	}
	dir := f.TempDir()
	f.Fuzz(func(t *testing.T, s string, fromFile bool) {
		if len(s) > 2*bpfFileBuf {
			t.Skip()
		}
		arg := s
		if fromFile {
			arg = filepath.Join(dir, "bpf.txt")
			if err := os.WriteFile(arg, []byte(s), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var errb bytes.Buffer
		r := &runner{stderr: &errb}
		got, ok := r.bpfOpsParse(arg, fromFile)
		if ok && (len(got) == 0 || len(got) > bpfMaxInsns) {
			t.Fatalf("%q: %d instructions", s, len(got))
		}
		if strings.Count(errb.String(), "\n") > 1 {
			t.Fatalf("%q: stderr %q", s, errb.String())
		}
		if fromFile && !strings.ContainsAny(s, "\n\x00") && !strings.Contains(s, "  ") && !strings.ContainsAny(s, "\t") {
			var e2 bytes.Buffer
			r2 := &runner{stderr: &e2}
			want, wok := r2.bpfOpsParse(s, false)
			if len(s) < bpfFileBuf && (wok != ok || len(want) != len(got) || e2.String() != errb.String()) {
				t.Fatalf("%q: file %v %d %q, text %v %d %q", s, ok, len(got), errb.String(), wok, len(want), e2.String())
			}
		}
	})
}
