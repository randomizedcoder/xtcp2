package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// TestBrFdbWriteSpace pins the bridge fdb write rows (gobridge 29C): every
// fdb_modify and fdb_flush keyword, every lead and kernel note of
// upstream/iproute2-bridge-write.md's increment 29, one readback on each
// accepted write and none on a refusal, and no row that leaves its
// namespace.
//
// go test ./tools/nlcapgen/ -run TestBrFdbWriteSpace
func TestBrFdbWriteSpace(t *testing.T) {
	rows, err := matrixRows(families["brfdbwrite"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	const wantRows, wantAccepted = 241, 143
	if len(rows) != wantRows {
		t.Errorf("%d rows, want %d", len(rows), wantRows)
	}
	seen := map[string]bool{}
	accepted := 0
	verbs := map[string]bool{}
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "brfdbwrite/") {
			t.Errorf("%s: not in brfdbwrite/", r.ID)
		}
		if r.InitNS || r.Serial || r.Proto != "route" {
			t.Errorf("%s: initns %t serial %t proto %q", r.ID, r.InitNS, r.Serial, r.Proto)
		}
		if strings.Contains(r.Cmd, "dev lo") || strings.Contains(r.Cmd, "-netns") || strings.Contains(r.Cmd, "-n ") {
			t.Errorf("%s: writes outside its namespace: %q", r.ID, r.Cmd)
		}
		for _, p := range r.Pre {
			if strings.Contains(p.Cmd, "dev lo") || strings.Contains(p.Cmd, "netns") {
				t.Errorf("%s: a pre step leaves the namespace: %q", r.ID, p.Cmd)
			}
		}
		ok := r.Expect.RefusedBy == refNone
		switch {
		case ok && len(r.Readback) != 1:
			t.Errorf("%s: an accepted write with %d readbacks, want 1", r.ID, len(r.Readback))
		case !ok && len(r.Readback) != 0:
			t.Errorf("%s: a refusal with a readback", r.ID)
		}
		if ok {
			accepted++
			f := strings.Fields(r.Cmd)
			if i := slices.Index(f, "fdb"); i >= 0 && i+1 < len(f) {
				verbs[f[i+1]] = true
			}
		}
		k := r.Cmd + "|" + r.Axes["fix"] + "|" + r.Axes["batch"]
		if seen[k] {
			t.Errorf("%s: %q twice", r.ID, k)
		}
		seen[k] = true
	}
	if accepted != wantAccepted {
		t.Errorf("%d accepted, want %d", accepted, wantAccepted)
	}
	for _, w := range []string{"add", "append", "replace", "del", "delete", "flush", "a", "ap", "r", "d"} {
		if !verbs[w] {
			t.Errorf("fdb %s in no accepted row", w)
		}
	}
	// Every keyword in an accepted row of its own path.
	for _, kw := range []struct {
		path  string
		words []string
	}{{"modify", brFdbModifyKeywords}, {"flush", brFdbFlushKeywords}} {
		for _, w := range kw.words {
			found := false
			for _, r := range rows {
				f := strings.Fields(r.Cmd)
				if r.Expect.RefusedBy != refNone || slices.Contains(f, "flush") != (kw.path == "flush") {
					continue
				}
				if slices.Contains(f, w) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s keyword %q in no accepted row", kw.path, w)
			}
		}
	}

	find := func(cmd, fix string) (row, bool) {
		for _, r := range rows {
			if b, isBatch := strings.CutPrefix(cmd, "batch:"); isBatch {
				if r.Axes["batch"] == b && r.Axes["fix"] == fix {
					return r, true
				}
				continue
			}
			if r.Cmd == "bridge "+cmd && r.Axes["fix"] == fix {
				return r, true
			}
		}
		return row{}, false
	}

	type want struct {
		found  bool
		rc     int
		refBy  refuser
		errno  string
		extack string
		reads  string // the readback's command
	}
	br, vx, dum := "bridge -d fdb show br br0", "bridge -d fdb show dev vx0", "bridge -d fdb show dev d1"
	acc := func(reads string) want { return want{found: true, refBy: refNone, reads: reads} }
	// do_fdb dumps links first (fdb.c:948): bridge's refusals are ack-then-fail.
	tool := want{found: true, rc: 255, refBy: refAckThenFail}
	tool1 := want{found: true, rc: 1, refBy: refAckThenFail}
	kern := func(errno, extack string) want {
		return want{found: true, rc: 255, refBy: refKernel, errno: errno, extack: extack}
	}
	mac := "02:00:00:00:0c:70"
	tests := []struct {
		description string
		cmd, fix    string
		expected    want
	}{
		// Positive: accepted writes and their readbacks.
		{"positive: a static bridge entry", "fdb add 02:00:00:00:0c:01 dev d1 master static vlan 10", "fbr", acc(br)},
		{"positive: append", "fdb append 02:00:00:00:0c:11 dev d1 master static vlan 10", "fbr", acc(br)},
		{"positive: replace creates", "fdb replace 02:00:00:00:0c:12 dev d1 master static vlan 10", "fbr", acc(br)},
		{"positive: delete", "fdb delete 02:00:00:00:0a:03 dev d2 master", "fbr", acc(br)},
		{"positive: a vxlan entry", "fdb add 02:00:00:00:0d:03 dev vx0 dst 192.0.2.5 port 4790 vni 200 src_vni 100 via d5", "fvx", acc(vx)},
		{"positive: a dummy's default handler", "fdb add 02:00:00:00:0e:01 dev d1", "fdum", acc(dum)},
		{"positive: a flush", "fdb flush dev br0 static", "fbr", acc(br)},
		{"positive: a vxlan flush", "fdb flush dev vx0 vni 200", "fvx", acc(vx)},
		// Leads.
		{"lead: B114 vlan 65535 sends none", "fdb add 02:00:00:00:0c:21 dev d1 master static vlan 65535", "fbr", acc(br)},
		{"lead: B114 duparg2 vlan", "fdb add " + mac + " dev d1 master vlan 10 vlan 20", "fbr", tool},
		{"lead: B115 32768 widens the flush", "fdb flush dev br0 brport pa static", "fbig", acc(br)},
		{"lead: B115 65536 is 0", "fdb flush dev br0 brport pb static", "fbig", tool},
		{"lead: B116 a negative vlan flushes every vlan", "fdb flush dev br0 vlan 40000 static", "fbr", acc(br)},
		{"lead: B116 Invalid VLAN ID 4464", "fdb flush dev br0 vlan 70000", "fbr", tool},
		{"lead: B117 help swallows", "fdb flush dev br0 help permanent", "fbr", acc(br)},
		{"lead: B118 permanent dynamic", "fdb flush dev br0 permanent dynamic", "fbr", acc(br)},
		{"lead: B119 port vxlan", "fdb add 02:00:00:00:0d:15 dev vx0 dst 192.0.2.5 port vxlan", "fvx", acc(vx)},
		{"lead: B119 port 4789x", "fdb add " + mac + " dev vx0 dst 192.0.2.5 port 4789x", "fvx", tool},
		{"lead: B120 the exclusion", "fdb add " + mac + " dev vx0 nhid 10 dst 192.0.2.5", "fvx", tool},
		{"lead: B121 get_addr exits 1", "fdb add " + mac + " dev vx0 dst foo", "fvx", tool1},
		{"lead: B121 inet6 expected", "-6 fdb add " + mac + " dev vx0 dst 192.0.2.5", "fvx", tool1},
		{"lead: B121 4 zero bytes", "-4 fdb add 02:00:00:00:0d:0c dev vx0 dst default", "fvx", acc(vx)},
		{"lead: B122 dev nosuch", "fdb add " + mac + " dev nosuch master static", "fbr", kern("ENODEV", "")},
		{"lead: B123 trailing text", "fdb add 02:00:00:00:0c:40:99 dev d1 master static vlan 10", "fbr", acc(br)},
		{"lead: B123 the typo is the address", "fdb add dev d1 slef " + mac, "fbr", tool},
		{"lead: B124 local dynamic", "fdb add 02:00:00:00:0c:1d dev d1 master local dynamic vlan 10", "fbr", acc(br)},
		{"lead: B125 the last vni", "fdb add 02:00:00:00:0d:09 dev vx0 dst 192.0.2.5 vni 300 vni 400", "fvx", acc(vx)},
		{"lead: B126 norefresh alone", "fdb add 02:00:00:00:0c:08 dev d1 master static vlan 10 norefresh", "fbr", acc(br)},
		{"lead: B127 unknown flush word", "fdb flush dev br0 bogus", "fbr", tool},
		{"lead: K54 master then self", "batch:selfpartial-force", "fbr", want{found: true, rc: 1, refBy: refKernel, errno: "EINVAL"}},
		{"lead: K55 vid 0 then EEXIST", "batch:vid0excl-force", "fbr", want{found: true, rc: 1, refBy: refKernel, errno: "EEXIST"}},
		{"lead: K56 append moves", "fdb append 02:00:00:00:0a:01 dev d2 master static vlan 10", "fbr", acc(br)},
		{"lead: K57 replace clears notify", "fdb replace 02:00:00:00:0a:06 dev d1 master static", "fbr", acc(br)},
		{"lead: K58 use", "fdb add 02:00:00:00:0c:0b dev d1 master use vlan 10", "fbr", acc(br)},
		{"lead: K59 a vid-0 delete", "fdb del 02:00:00:00:0a:01 dev d1 master", "fbr", acc(br)},
		{"lead: K60 norouter flushes all", "fdb flush dev br0 norouter", "fbr", acc(br)},
		{"lead: K61 the partial flush", "batch:flushpartial-force", "fvxbr", want{found: true, rc: 1, refBy: refKernel, errno: "EINVAL"}},
		{"lead: K62 no matching remote", "fdb del 00:00:00:00:00:00 dev vx0 dst 192.0.2.2", "fvx", acc(vx)},
		{"lead: K63 append ignored", "batch:k63-append", "fvx", acc(vx)},
		{"lead: K69 append hits the stuck entry", "fdb append 02:00:00:00:0b:01 dev vx0 dst 192.0.2.7 src_vni 300", "fvx", kern("EEXIST", "")},
		{"lead: K64 flags echoed", "fdb add 02:00:00:00:0d:06 dev vx0 dst 192.0.2.5 sticky router", "fvx", acc(vx)},
		{"lead: K65 static on a dummy", "fdb add 02:00:00:00:0e:04 dev d1 static", "fdum", kern("EINVAL", "")},
		{"lead: K66 the zero MAC", "fdb add 00:00:00:00:00:00 dev d1 master static vlan 10", "fbr", kern("EINVAL", "")},
		{"lead: K68 broadcast accepted", "fdb add ff:ff:ff:ff:ff:ff dev d1 master static vlan 10", "fbr", acc(br)},
		{"lead: K69 EXCL misses the src_vni entry", "fdb add 02:00:00:00:0b:01 dev vx0 dst 192.0.2.3", "fvx", acc(vx)},
		{"lead: K69 del without src_vni", "fdb del 02:00:00:00:0b:01 dev vx0", "fvx", kern("ENOENT", "")},
		{"lead: K64 v6 DST on a v4 vxlan", "fdb add " + mac + " dev vx0 dst 2001:db8::5", "fvx", kern("EAFNOSUPPORT", "")},
		// Negative: nothing outside the scope.
		{"negative: no show row", "fdb show", "fbr", want{}},
		{"negative: no get row", "fdb get 02:00:00:00:0a:01 br br0", "fbr", want{}},
		// Boundary: the numeric edges.
		{"boundary: vlan 1", "fdb add 02:00:00:00:0c:20 dev d1 master static vlan 1", "fbr", acc(br)},
		{"boundary: vlan 0", "fdb add " + mac + " dev d1 master static vlan 0", "fbr", kern("EINVAL", "invalid vlan id")},
		{"boundary: flush vlan 4094", "fdb flush dev br0 vlan 4094", "fbr", acc(br)},
		{"boundary: flush vlan 4096", "fdb flush dev br0 vlan 4096", "fbr", tool},
		{"boundary: port 65535", "fdb add 02:00:00:00:0d:12 dev vx0 dst 192.0.2.5 port 65535", "fvx", acc(vx)},
		{"boundary: port 65536", "fdb add " + mac + " dev vx0 dst 192.0.2.5 port 65536", "fvx", tool},
		{"boundary: vni 16777215", "fdb add 02:00:00:00:0d:21 dev vx0 dst 192.0.2.5 vni 16777215", "fvx", acc(vx)},
		{"boundary: vni 16777216", "fdb add " + mac + " dev vx0 dst 192.0.2.5 vni 16777216", "fvx", tool},
		// Corner: batches carry on, or stop.
		{"corner: return nodev carries on", "batch:nodev-force", "fbr", want{found: true, rc: 1, refBy: refKernel, errno: "ENODEV"}},
		{"corner: exit(nodev) ends the batch", "batch:via-force", "fbr", kern("ENODEV", "")},
		{"corner: get_addr ends the batch", "batch:getaddr-force", "fvx", tool1},
		{"corner: an add, a flush, a show", "batch:add-flush-show", "fbr", acc(br)},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := find(tc.cmd, tc.fix)
			if ok != tc.expected.found {
				t.Fatalf("a row %q in %q: %t, want %t", tc.cmd, tc.fix, ok, tc.expected.found)
			}
			if !ok {
				return
			}
			got := want{found: true, rc: *r.Expect.RC, refBy: r.Expect.RefusedBy, errno: r.Expect.Errno, extack: r.Expect.Extack}
			if len(r.Readback) == 1 {
				got.reads = r.Readback[0].Cmd
			}
			if got != tc.expected {
				t.Errorf("%s %q\n got  %+v\n want %+v", r.ID, r.Cmd, got, tc.expected)
			}
		})
	}

	// Each batch has two or three lines, and the -force ones run -force.
	for _, r := range rows {
		b := r.Axes["batch"]
		if b == "" {
			continue
		}
		file := r.Pre[len(r.Pre)-1].Cmd
		if n := strings.Count(file, "' '"); !strings.HasSuffix(file, "> b.txt") || n < 2 || n > 3 {
			t.Errorf("%s: batch file %q, want two or three lines", r.ID, file)
		}
		if strings.HasSuffix(b, "-force") != strings.Contains(r.Cmd, "-force") {
			t.Errorf("%s: batch %q, cmd %q", r.ID, b, r.Cmd)
		}
	}

	// Generation is deterministic.
	var a, b bytes.Buffer
	for i, buf := range []*bytes.Buffer{&a, &b} {
		rs, err := matrixRows(families["brfdbwrite"](), matrixOpts{Seed: 1})
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if err := writeRows(buf, nil, rs); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("two generations differ")
	}
}
