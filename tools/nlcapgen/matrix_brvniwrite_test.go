package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// TestBrVniWriteSpace pins the bridge vni write rows (gobridge 28C): every
// vni_modify keyword, every lead and kernel note of
// upstream/iproute2-bridge-write.md's increment 28, one readback on each
// accepted write and none on a refusal, and no row that could start the
// kernel's unbounded vni loop (K45, K52).
//
// go test ./tools/nlcapgen/ -run TestBrVniWriteSpace
func TestBrVniWriteSpace(t *testing.T) {
	rows, err := matrixRows(families["brvniwrite"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	const wantRows, wantAccepted = 107, 54
	if len(rows) != wantRows {
		t.Errorf("%d rows, want %d", len(rows), wantRows)
	}
	seen := map[string]bool{}
	accepted := 0
	words := map[string]bool{}
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "brvniwrite/") {
			t.Errorf("%s: not in brvniwrite/", r.ID)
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
			if f := strings.Fields(r.Cmd); len(f) > 2 {
				words[f[2]] = true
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
	for _, w := range []string{"add", "del", "delete"} {
		if !words[w] {
			t.Errorf("vni %s in no accepted row", w)
		}
	}
	for _, w := range brVniModifyKeywords {
		found := false
		for _, r := range rows {
			if r.Expect.RefusedBy == refNone && slices.Contains(strings.Fields(r.Cmd), w) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("keyword %q in no accepted row", w)
		}
	}

	// Safety: every vni_modify line, pre steps and batches included, is
	// checked with parse_vni_filter's model. An add never sends a range
	// ending above brVniMaxEnd or wider than brVniMaxWidth, nor a lone
	// 4294967295; a delete never sends an END of 4294967295.
	for _, r := range rows {
		lines := []string{strings.TrimPrefix(r.Cmd, "bridge ")}
		if r.Axes["batch"] != "" {
			lines = batchLines(r.Pre[len(r.Pre)-1].Cmd)
		}
		for _, p := range r.Pre {
			lines = append(lines, strings.Split(p.Cmd, " && ")...)
		}
		for _, l := range lines {
			l = strings.TrimPrefix(l, "bridge ")
			if !strings.HasPrefix(l, "vni ") {
				continue
			}
			isAdd := strings.HasPrefix(l, "vni add")
			for _, it := range brVniItems(l) {
				switch {
				case isAdd && it.end == 0 && it.start == 0xffffffff:
					t.Errorf("%s: %q adds a lone 4294967295: the loop never ends", r.ID, l)
				case isAdd && it.end != 0 && (it.end > brVniMaxEnd || (it.end >= it.start && it.end-it.start >= brVniMaxWidth)):
					t.Errorf("%s: %q sends %d-%d, past the safety limits", r.ID, l, it.start, it.end)
				case !isAdd && it.end == 0xffffffff:
					t.Errorf("%s: %q deletes up to 4294967295: the loop never ends", r.ID, l)
				}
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
	acc := func(reads string) want { return want{found: true, refBy: refNone, reads: reads} }
	vx0, vx1, fdb := "bridge vni show dev vx0", "bridge vni show dev vx1", "bridge fdb show dev vx1"
	// do_vni dumps links first (vni.c:388): bridge's refusals are ack-then-fail.
	tool := want{found: true, rc: 255, refBy: refAckThenFail}
	tool1 := want{found: true, rc: 1, refBy: refAckThenFail}
	kern := func(errno, extack string) want {
		return want{found: true, rc: 255, refBy: refKernel, errno: errno, extack: extack}
	}
	noVni := "vni start nor end found in vni entry"
	mcast := "Local interface required for multicast remote group"
	tests := []struct {
		description string
		cmd, fix    string
		expected    want
	}{
		// Positive: accepted writes and their readbacks.
		{"positive: add one vni", "vni add dev vx0 vni 10", "vnf", acc(vx0)},
		{"positive: a range", "vni add dev vx0 vni 10-20", "vnf", acc(vx0)},
		{"positive: an IPv6 remote", "vni add dev vx0 vni 10 remote 2001:db8::2", "vnf", acc(vx0)},
		{"positive: a group over a lower device", "vni add dev vx1 vni 50 group 239.1.1.50", "vnfdev", acc(vx1)},
		{"positive: an IPv6 group", "vni add dev vx1 vni 50 group ff05::50", "vnfdev", acc(vx1)},
		{"positive: delete a range", "vni del dev vx1 vni 20-22", "vnfpop", acc(vx1)},
		{"positive: the delete word", "vni delete dev vx1 vni 30", "vnfpop", acc(vx1)},
		{"positive: dev last", "vni add vni 10 remote 10.0.0.2 dev vx0", "vnf", acc(vx0)},
		// Leads.
		{"lead: B107 atoi stops at letters", "vni add dev vx0 vni 10abc", "vnf", acc(vx0)},
		{"lead: B107 garbage is START 0", "vni add dev vx0 vni abc", "vnf", kern("EINVAL", noVni)},
		{"lead: B107 2^32 is 0", "vni add dev vx0 vni 4294967296", "vnf", kern("EINVAL", noVni)},
		{"lead: B107 a leading dash", "vni add dev vx0 vni -5", "vnf", acc(vx0)},
		{"lead: B108 END 0 not sent", "vni add dev vx0 vni 10-0", "vnf", acc(vx0)},
		{"lead: B108 a reversed range", "vni add dev vx0 vni 20-10", "vnf", acc(vx0)},
		{"lead: B108 a second dash", "vni add dev vx0 vni 10-20-30", "vnf", acc(vx0)},
		{"lead: B109 a list", "vni add dev vx0 vni 10,20-22,30", "vnf", acc(vx0)},
		{"lead: B109 no items", "vni add dev vx0 vni ,", "vnf", kern("EINVAL", "No vnis found to process")},
		{"lead: B109 empty items skipped", "vni add dev vx0 vni 10,,20", "vnf", acc(vx0)},
		{"lead: B110 83 items fit", "vni add dev vx0 vni " + brVniList(100, 83), "vnf", acc(vx0)},
		{"lead: B110 the 84th nest is empty", "vni add dev vx0 vni " + brVniList(100, 84), "vnf", kern("EINVAL", noVni)},
		{"lead: B110 the 91st aborts", "vni add dev vx0 vni " + brVniList(100, 91), "vnf",
			want{found: true, rc: 134, refBy: refKernel, errno: "EINVAL", extack: noVni}},
		{"lead: B111 remote any is type 0", "vni add dev vx0 vni 10 remote any", "vnf", kern("EINVAL", "Unknown attribute type")},
		{"lead: B111 a multicast remote", "vni add dev vx1 vni 60 remote 239.1.1.60", "vnfdev", acc(vx1)},
		{"lead: B111 group any", "vni add dev vx0 vni 10 group any", "vnf", tool},
		{"lead: B112 get_addr exits 1", "vni add dev vx0 vni 10 remote foo", "vnf", tool1},
		{"lead: B113 the address before the required check", "vni add group foo", "vnf", tool1},
		{"lead: B113 an unknown word", "vni add dev vx0 vni 10 grup 239.1.1.1", "vnf", acc(vx0)},
		{"lead: B113 duparg vni", "vni add dev vx0 vni 10 vni 20", "vnf", tool},
		{"lead: B113 duparg destination", "vni add dev vx0 vni 10 group 239.1.1.1 remote 10.0.0.2", "vnf", tool},
		{"lead: B89 the vxlan device text", "vni add dev nosuch vni 10", "vnf", kern("ENODEV", "")},
		{"lead: B21 no prefixes", "vni a dev vx0 vni 10", "vnf", tool},
		{"lead: K45 2^24 accepted", "vni add dev vx0 vni 16777216", "vnf", acc(vx0)},
		{"lead: K46 START 0 with an END", "vni add dev vx0 vni 0-5", "vnf", acc(vx0)},
		{"lead: K47 VNI in use", "vni add dev vx0 vni 15", "vnftwo", kern("EEXIST", "VNI in use")},
		{"lead: K47 a missing vni", "vni del dev vx0 vni 10", "vnf", kern("ENOENT", "")},
		{"lead: K48 a re-add clears the group", "vni add dev vx1 vni 30", "vnfpop", acc(vx1)},
		{"lead: K49 no lower device", "vni add dev vx0 vni 10 group 239.1.1.1", "vnf", kern("EINVAL", mcast)},
		{"lead: K49 on delete", "vni del dev vx0 vni 10 group 239.1.1.1", "vnf", kern("EINVAL", mcast)},
		{"lead: K50 no vnifilter", "vni add dev vx0 vni 10", "vnfoff", kern("ENOTSUP", "")},
		{"lead: K50 not a vxlan", "vni add dev d1 vni 10", "vnfdummy", kern("EINVAL", "The device is not a vxlan device")},
		{"lead: K51 the default fdb entry", "vni add dev vx1 vni 50 remote 10.0.0.50", "vnfdev", acc(fdb)},
		{"lead: K52 4294967295 only where ENOENT stops it", "vni del dev vx0 vni 4294967295", "vnf", kern("ENOENT", "")},
		// Negative: nothing outside the scope, nothing unsafe.
		{"negative: no bare show", "vni show", "vnf", want{}},
		{"negative: no add of 4294967295 (K52)", "vni add dev vx0 vni 4294967295", "vnf", want{}},
		// Boundary: the numeric edges.
		{"boundary: vni 1", "vni add dev vx0 vni 1", "vnf", acc(vx0)},
		{"boundary: vni 2^24-1", "vni add dev vx0 vni 16777215", "vnf", acc(vx0)},
		{"boundary: vni 0", "vni add dev vx0 vni 0", "vnf", kern("EINVAL", noVni)},
		{"boundary: INT_MIN", "vni add dev vx0 vni 2147483648", "vnf", acc(vx0)},
		{"boundary: 90 items, exactly 1048 bytes", "vni add dev vx0 vni " + brVniList(100, 90), "vnf", kern("EINVAL", noVni)},
		// Corner: batches carry on, or stop, and partial applies.
		{"corner: -force carries on past -1", "batch:required-force", "vnf",
			want{found: true, rc: 1, refBy: refAckThenFail}},
		{"corner: get_addr ends a -force batch", "batch:getaddr-force", "vnf", tool1},
		{"corner: duparg ends a -force batch", "batch:duparg-force", "vnf", tool},
		{"corner: vnis added before VNI in use", "batch:inuse-force", "vnftwo",
			want{found: true, rc: 1, refBy: refKernel, errno: "EEXIST"}},
		{"corner: an add, then a show", "batch:add-show", "vnf", acc(vx0)},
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

	// Each batch has two lines, and the -force ones run -force.
	for _, r := range rows {
		b := r.Axes["batch"]
		if b == "" {
			continue
		}
		file := r.Pre[len(r.Pre)-1].Cmd
		if !strings.HasSuffix(file, "> b.txt") || strings.Count(file, "' '") != 2 {
			t.Errorf("%s: batch file %q, want two lines", r.ID, file)
		}
		if strings.HasSuffix(b, "-force") != strings.Contains(r.Cmd, "-force") {
			t.Errorf("%s: batch %q, cmd %q", r.ID, b, r.Cmd)
		}
	}

	// Generation is deterministic.
	var a, b bytes.Buffer
	for i, buf := range []*bytes.Buffer{&a, &b} {
		rs, err := matrixRows(families["brvniwrite"](), matrixOpts{Seed: 1})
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

// TestBrVniItems pins parse_vni_filter's model, which the safety check
// rests on.
func TestBrVniItems(t *testing.T) {
	tests := []struct {
		description string
		words       string
		expected    []brVniItem
	}{
		{"positive: one vni", "vni add dev vx0 vni 10", []brVniItem{{10, 0}}},
		{"positive: a range and a list", "vni add vni 10,20-22", []brVniItem{{10, 0}, {20, 22}}},
		{"positive: the last vni word", "vni add vni 1 vni 2", []brVniItem{{2, 0}}},
		{"negative: no vni word", "vni add dev vx0", nil},
		{"negative: garbage is 0", "vni add vni abc", []brVniItem{{0, 0}}},
		{"boundary: 2^32 truncates to 0", "vni add vni 4294967296", []brVniItem{{0, 0}}},
		{"boundary: 2^32-1", "vni del vni 4294967295", []brVniItem{{0xffffffff, 0}}},
		{"boundary: INT_MIN", "vni add vni 2147483648", []brVniItem{{0x80000000, 0}}},
		{"boundary: past LONG_MAX clamps to its low bits", "vni add vni 99999999999999999999", []brVniItem{{0xffffffff, 0}}},
		{"corner: a leading dash", "vni add vni -5", []brVniItem{{0, 5}}},
		{"corner: a second dash", "vni add vni 10-20-30", []brVniItem{{10, 20}}},
		{"corner: empty items", "vni add vni ,10,,20,", []brVniItem{{10, 0}, {20, 0}}},
		{"corner: a sign", "vni add vni +10", []brVniItem{{10, 0}}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := brVniItems(tc.words); !slices.Equal(got, tc.expected) {
				t.Errorf("brVniItems(%q) = %v, want %v", tc.words, got, tc.expected)
			}
		})
	}
}

// batchLines is batchFile's lines back, for lines without a single quote.
func batchLines(file string) []string {
	body := strings.TrimSuffix(strings.TrimPrefix(file, `printf '%s\n' `), " > b.txt")
	return strings.Split(strings.Trim(body, "'"), "' '")
}
