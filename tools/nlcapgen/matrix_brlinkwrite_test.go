package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// TestBrLinkWriteSpace pins the bridge port write rows (gobridge 26C):
// every brlink_modify and mst_set keyword, every lead and kernel note of
// upstream/iproute2-bridge-write.md, a readback on each accepted write and
// none on a refusal.
//
// go test ./tools/nlcapgen/ -run TestBrLinkWriteSpace
func TestBrLinkWriteSpace(t *testing.T) {
	rows, err := matrixRows(families["brlinkwrite"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 141 {
		t.Errorf("%d rows, want 141 (92 accepted, 49 refused)", len(rows))
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "brlinkwrite/") {
			t.Errorf("%s: not in brlinkwrite/", r.ID)
		}
		if r.InitNS || r.Serial || r.Proto != "route" {
			t.Errorf("%s: initns %t serial %t proto %q", r.ID, r.InitNS, r.Serial, r.Proto)
		}
		// Every row writes in its own namespace's br0, d1, d2 or the missing
		// nosuch.
		if strings.Contains(r.Cmd, "dev lo") || strings.Contains(r.Cmd, "-netns") || strings.Contains(r.Cmd, "-n ") {
			t.Errorf("%s: writes outside its namespace: %q", r.ID, r.Cmd)
		}
		for _, p := range r.Pre {
			if strings.Contains(p.Cmd, "dev lo") || strings.Contains(p.Cmd, "netns") {
				t.Errorf("%s: a pre step leaves the namespace: %q", r.ID, p.Cmd)
			}
		}
		accepted := r.Expect.RefusedBy == refNone
		switch {
		case accepted && len(r.Readback) != 1:
			t.Errorf("%s: an accepted write with %d readbacks, want 1", r.ID, len(r.Readback))
		case !accepted && len(r.Readback) != 0:
			t.Errorf("%s: a refusal with a readback", r.ID)
		case accepted && (r.Axes["fix"] == "brmst") != (r.Readback[0].Cmd == "bridge mst show dev d1"):
			t.Errorf("%s: readback %q for %q", r.ID, r.Readback[0].Cmd, r.Cmd)
		}
		k := r.Cmd + "|" + r.Axes["fix"] + "|" + r.Axes["batch"]
		if seen[k] {
			t.Errorf("%s: %q twice", r.ID, k)
		}
		seen[k] = true
	}
	// find is the first row whose command holds sub, in fixture fix, or
	// with fix "batch:NAME", the batch of that name.
	find := func(sub, fix string) (row, bool) {
		for _, r := range rows {
			if b, isBatch := strings.CutPrefix(fix, "batch:"); isBatch {
				if r.Axes["batch"] == b {
					return r, true
				}
				continue
			}
			if strings.Contains(r.Cmd, sub) && (fix == "" || r.Axes["fix"] == fix) {
				return r, true
			}
		}
		return row{}, false
	}

	// Every keyword is in an accepted row.
	for _, w := range brLinkWriteKeywords {
		ok := false
		for _, r := range rows {
			if r.Expect.RefusedBy == refNone && strings.HasPrefix(r.Cmd, "bridge link ") &&
				slices.Contains(strings.Fields(r.Cmd), w) {
				ok = true
				break
			}
		}
		if !ok && w != "self" && w != "hwmode" { // self and hwmode are refused on a dummy port (K18)
			t.Errorf("keyword %q: no accepted link set row", w)
		}
	}

	type want struct {
		found  bool
		rc     int
		refBy  refuser
		errno  string
		reads  int // readbacks
		inPre  string
		inFile string // a batch's b.txt holds it
	}
	tests := []struct {
		description string
		sub, fix    string
		expected    want
	}{
		// Positive: accepted writes and their readbacks.
		{"positive: an on/off word", "link set dev d1 hairpin on", "brl", want{found: true, refBy: refNone, reads: 1}},
		{"positive: mab with locked and learning", "locked on learning on mab on", "", want{found: true, refBy: refNone, reads: 1}},
		{"positive: a state by name", "state forwarding", "brl", want{found: true, refBy: refNone, reads: 1}},
		{"positive: mst by name", "mst set dev d1 msti 5 state forwarding", "", want{found: true, refBy: refNone, reads: 1}},
		{"positive: change is set", "link change dev d1", "", want{found: true, refBy: refNone, reads: 1}},
		{"positive: the MST fixture maps vid 10", "msti 5 state 0", "brmst", want{found: true, refBy: refNone, reads: 1,
			inPre: "vlan global set dev br0 vid 10 msti 5"}},
		// Leads: each pinned by a row.
		{"lead: B77 atoi 0 is sent", "mcast_router abc", "", want{found: true, refBy: refNone, reads: 1}},
		{"lead: B77 a wrap the kernel refuses", "mcast_router 300", "", want{found: true, rc: 255, refBy: refKernel, errno: "EINVAL"}},
		{"lead: B78 cost 0 is not sent", "link set dev d1 cost 0", "", want{found: true, refBy: refNone, reads: 1}},
		{"lead: B79 a wrap that is dropped", "priority 40000", "", want{found: true, refBy: refNone, reads: 1}},
		{"lead: B80 state 300 is 44", "state 300", "", want{found: true, rc: 255, refBy: refKernel, errno: "EINVAL"}},
		{"lead: B81 hwmode wipes master", "master hwmode vepa", "", want{found: true, rc: 255, refBy: refKernel, errno: "ENOTSUP"}},
		{"lead: B83 a negative is dropped", "mcast_max_groups -1", "", want{found: true, refBy: refNone, reads: 1}},
		{"lead: B84 on/off returns 234", "link set dev d1 hairpin maybe", "", want{found: true, rc: 234, refBy: refAckThenFail}},
		{"lead: B85 an unknown word is usage", "link set dev d1 bogus on", "", want{found: true, rc: 255, refBy: refAckThenFail}},
		{"lead: B86 an empty MSTI", `msti "" state 3`, "", want{found: true, rc: 255, refBy: refKernel, errno: "ERANGE"}},
		{"lead: B86 an empty state", `msti 5 state ""`, "", want{found: true, rc: 255, refBy: refAckThenFail}},
		{"lead: B87 MSTI wraps", "msti 70000", "", want{found: true, rc: 255, refBy: refKernel, errno: "ERANGE"}},
		{"lead: B88 mst s is set", "mst s dev d1", "", want{found: true, refBy: refNone, reads: 1}},
		{"lead: B89 the port's text", "link set dev nosuch", "", want{found: true, rc: 255, refBy: refKernel, errno: "ENODEV"}},
		{"lead: B89 nodev's text", "mst set dev nosuch", "", want{found: true, rc: 255, refBy: refKernel, errno: "ENODEV"}},
		{"lead: B90 dev is checked last", "link set cost 5 hairpin maybe", "", want{found: true, rc: 234, refBy: refAckThenFail}},
		{"lead: K18 self on a dummy", "link set dev d1 self", "", want{found: true, rc: 255, refBy: refKernel, errno: "ENOTSUP"}},
		{"lead: K19 MAB alone", "link set dev d1 mab on", "", want{found: true, rc: 255, refBy: refKernel, errno: "EINVAL"}},
		{"lead: K20 MST off", "mst set", "brmstoff", want{found: true, rc: 255, refBy: refKernel, errno: "EBUSY"}},
		{"lead: K21 kernel STP", "state forwarding", "brlstp", want{found: true, rc: 255, refBy: refKernel, errno: "EBUSY",
			inPre: "stp_state 1"}},
		{"lead: K21 a port that is down", "state forwarding", "brldown", want{found: true, rc: 255, refBy: refKernel, errno: "ENETDOWN",
			inPre: "ip link set d1 down"}},
		{"lead: K22 cost above the range", "cost 65536", "", want{found: true, rc: 255, refBy: refKernel, errno: "ERANGE"}},
		{"lead: K23 the bridge itself", "link set dev br0 cost", "", want{found: true, rc: 255, refBy: refKernel, errno: "ENOTSUP"}},
		{"lead: K24 an unmapped MSTI", "msti 4094", "", want{found: true, refBy: refNone, reads: 1}},
		// Negative: nothing reads by itself, and nothing outside the scope.
		{"negative: no bare show is captured", "bridge link show", "", want{}},
		{"negative: no vlan write", "bridge vlan add", "", want{}},
		// Boundary: the numeric edges.
		{"boundary: cost at its top", "link set dev d1 cost 65535", "", want{found: true, refBy: refNone, reads: 1}},
		{"boundary: priority at its top", "link set dev d1 priority 63", "", want{found: true, refBy: refNone, reads: 1}},
		{"boundary: priority past it", "link set dev d1 priority 64", "", want{found: true, rc: 255, refBy: refKernel, errno: "ERANGE"}},
		{"boundary: MSTI 1", "msti 1 state 3", "", want{found: true, refBy: refNone, reads: 1}},
		{"boundary: state 256 is bridge's", "msti 5 state 256", "", want{found: true, rc: 255, refBy: refAckThenFail}},
		// Corner: batches carry state, and B82's empty PROTINFO.
		{"corner: a -force batch carries on past rc 234", "", "batch:onoff-force", want{found: true, rc: 1,
			refBy: refAckThenFail, inFile: "hairpin maybe"}},
		{"corner: usage ends a -force batch", "", "batch:usage-force", want{found: true, rc: 255,
			refBy: refAckThenFail, inFile: "bogus on"}},
		{"corner: a NAK after the flags applied, then a show", "", "batch:partial-force", want{found: true, rc: 1,
			refBy: refKernel, errno: "ERANGE", inFile: "hairpin on cost 70000"}},
		{"corner: a set then a show in one batch", "", "batch:set-show", want{found: true, refBy: refNone, reads: 1,
			inFile: "link show dev d1"}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := find(tc.sub, tc.fix)
			if ok != tc.expected.found {
				t.Fatalf("a row with %q (fix %q): %t, want %t", tc.sub, tc.fix, ok, tc.expected.found)
			}
			if !ok {
				return
			}
			got := want{found: true, rc: *r.Expect.RC, refBy: r.Expect.RefusedBy, errno: r.Expect.Errno, reads: len(r.Readback),
				inPre: tc.expected.inPre, inFile: tc.expected.inFile}
			pre := ""
			for _, p := range r.Pre {
				pre += p.Cmd + "\n"
			}
			if tc.expected.inPre != "" && !strings.Contains(pre, tc.expected.inPre) {
				got.inPre = ""
			}
			if tc.expected.inFile != "" && !strings.Contains(pre, tc.expected.inFile) {
				got.inFile = ""
			}
			if got != tc.expected {
				t.Errorf("%s %q\n got  %+v\n want %+v", r.ID, r.Cmd, got, tc.expected)
			}
		})
	}

	// B82: `link set dev d1` alone, accepted.
	b82 := false
	for _, r := range rows {
		if r.Cmd == "bridge link set dev d1" && r.Expect.RefusedBy == refNone {
			b82 = true
		}
	}
	if !b82 {
		t.Error("B82: no accepted `bridge link set dev d1` row")
	}

	// Generation is deterministic.
	var a, b bytes.Buffer
	for i, buf := range []*bytes.Buffer{&a, &b} {
		rs, err := matrixRows(families["brlinkwrite"](), matrixOpts{Seed: 1})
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
