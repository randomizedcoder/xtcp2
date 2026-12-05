package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// TestBrVlanWriteSpace pins the bridge vlan write rows (gobridge 27C):
// every vlan_modify, vlan_option_set and vlan_global_option_set keyword,
// every lead and kernel note of upstream/iproute2-bridge-write.md's
// increment 27, a readback of the right kind on each accepted write and
// none on a refusal.
//
// go test ./tools/nlcapgen/ -run TestBrVlanWriteSpace
func TestBrVlanWriteSpace(t *testing.T) {
	rows, err := matrixRows(families["brvlanwrite"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 230 {
		t.Errorf("%d rows, want 230 (124 accepted, 106 refused)", len(rows))
	}
	seen := map[string]bool{}
	accepted := 0
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "brvlanwrite/") {
			t.Errorf("%s: not in brvlanwrite/", r.ID)
		}
		if r.InitNS || r.Serial || r.Proto != "route" {
			t.Errorf("%s: initns %t serial %t proto %q", r.ID, r.InitNS, r.Serial, r.Proto)
		}
		// Every row writes in its own namespace.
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
		case ok && r.Axes["batch"] == "":
			if want := brVlanReadbackFor(strings.TrimPrefix(r.Cmd, "bridge ")); r.Readback[0] != want[0] {
				t.Errorf("%s: readback %q for %q, want %q", r.ID, r.Readback[0].Cmd, r.Cmd, want[0].Cmd)
			}
		}
		if ok {
			accepted++
		}
		k := r.Cmd + "|" + r.Axes["fix"] + "|" + r.Axes["batch"]
		if seen[k] {
			t.Errorf("%s: %q twice", r.ID, k)
		}
		seen[k] = true
	}
	if accepted != 124 {
		t.Errorf("%d accepted, want 124", accepted)
	}

	// Every keyword is in an accepted row of its command.
	for _, c := range []struct {
		prefix   string
		keywords []string
	}{
		{"bridge vlan a", brVlanModifyKeywords},
		{"bridge vlan se", brVlanSetKeywords},
		{"bridge vlan global set", brVlanGlobalKeywords},
	} {
		for _, w := range c.keywords {
			found := false
			for _, r := range rows {
				if r.Expect.RefusedBy == refNone && strings.HasPrefix(r.Cmd, c.prefix) &&
					slices.Contains(strings.Fields(r.Cmd), w) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s: keyword %q in no accepted row", c.prefix, w)
			}
		}
	}

	// find is the row whose command is cmd (or, with "batch:NAME", the
	// batch of that name), in fixture fix.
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
		reads  string // the readback's name
	}
	acc := func(reads string) want { return want{found: true, refBy: refNone, reads: reads} }
	ack := want{found: true, rc: 255, refBy: refAckThenFail}
	onoff := want{found: true, rc: 234, refBy: refAckThenFail}
	kern := func(errno, extack string) want {
		return want{found: true, rc: 255, refBy: refKernel, errno: errno, extack: extack}
	}
	tests := []struct {
		description string
		cmd, fix    string
		expected    want
	}{
		// Positive: accepted writes and their readbacks.
		{"positive: add one vid", "vlan add dev d1 vid 50", "brv", acc("vlan")},
		{"positive: delete a range", "vlan del dev d1 vid 30-40", "brv", acc("vlan")},
		{"positive: the bridge itself with self", "vlan add dev br0 vid 50 self", "brv", acc("vlan")},
		{"positive: a tunnel range", "vlan add dev vx0 vid 10-12 tunnel_info id 1010-1012", "brvtun", acc("tunnel")},
		{"positive: a state by name", "vlan set dev d1 vid 10 state forwarding", "brv", acc("opts")},
		{"positive: a global option", "vlan global set dev br0 vid 10 mcast_querier 1", "brvmc", acc("global")},
		{"positive: an MSTI", "vlan global set dev br0 vid 20 msti 5", "brvmst", acc("global")},
		// Leads.
		{"lead: B91 70000 is 4464", "vlan add dev d1 vid 70000", "brv", ack},
		{"lead: B91 65536 is 0", "vlan add dev d1 vid 65536", "brv", kern("EINVAL", "Vlan id is invalid")},
		{"lead: B92 the sentinel", "vlan add dev d1 vid 65535", "brv", ack},
		{"lead: B93 a negative short", "vlan add dev d1 vid 40000", "brv", kern("EINVAL", "Vlan id is invalid")},
		{"lead: B94 a leading dash", "vlan add dev d1 vid -5", "brv", kern("EINVAL", "Vlan id is invalid")},
		{"lead: B95 atoi stops at letters", "vlan add dev d1 vid 50abc", "brv", acc("vlan")},
		{"lead: B96 the range survives", "vlan add dev d1 vid 5-8 vid 3", "brv", acc("vlan")},
		{"lead: B96 the range survives into an error", "vlan add dev d1 vid 50-58 vid 60", "brv", ack},
		{"lead: B97 global's vid_end", "vlan global set dev br0 vid 5-10 vid 20 mcast_snooping 0", "brv",
			kern("EINVAL", "End vlan id is less than or equal to start vlan id")},
		{"lead: B97 set sends two entries", "vlan set dev d1 vid 10 vid 20 state 1", "brv", acc("opts")},
		{"lead: B106 set's state past 1048 is dropped", "vlan set dev d1 vid 10" + strings.Repeat(" neigh_suppress on", 126) + " state 2",
			"brv", acc("opts")},
		{"lead: B106 global set's option past 1024 is dropped", "vlan global set dev br0 vid 10" + strings.Repeat(" mcast_querier 1", 123) +
			" mcast_snooping 0", "brv", acc("global")},
		{"lead: B105 a negative wraps to 1", "vlan set dev d1 vid 10 mcast_max_groups -18446744073709551615", "brvmc", acc("opts")},
		{"lead: B98 tunnel flags dropped", "vlan add dev vx0 vid 10 tunnel_info id 1010 pvid untagged", "brvtun", acc("tunnel")},
		{"lead: B98 end id 0", "vlan add dev vx0 vid 10-12 tunnel_info id 1010", "brvtun", kern("EINVAL", "")},
		{"lead: B99 the start token named", "vlan add dev vx0 vid 10 tunnel_info id 5-abc", "brvtun", ack},
		{"lead: B100 help swallows dev", "vlan add help dev d1 vid 50", "brv", ack},
		{"lead: B100 h swallows untagged", "vlan add dev d1 vid 50 h untagged", "brv", acc("vlan")},
		{"lead: B101 nothing to set", "vlan set dev d1 vid 10", "brv", acc("opts")},
		{"lead: B102 256 is 0", "vlan set dev d1 vid 10 state 256", "brv", acc("opts")},
		{"lead: B102 -2 is 254", "vlan set dev d1 vid 10 state -2", "brv", kern("EINVAL", "Invalid vlan state")},
		{"lead: B103 on/off is 234", "vlan set dev d1 vid 10 neigh_suppress yes", "brv", onoff},
		{"lead: B103 get_u8 is invarg", "vlan set dev d1 vid 10 mcast_router 300", "brv", ack},
		{"lead: B104 base 0", "vlan global set dev br0 vid 20 msti 0x10", "brvmst", acc("global")},
		{"lead: B89 the network device text", "vlan set dev nosuch vid 10 state 3", "brv", kern("ENODEV", "")},
		{"lead: B21 global se", "vlan global se dev br0 vid 10", "brv", ack},
		{"lead: K29 del drops the extack", "vlan del dev d1 vid 4095", "brv", kern("EINVAL", "")},
		{"lead: K30 a missing vid is acked", "vlan del dev d1 vid 50", "brv", acc("vlan")},
		{"lead: K31 br0 without self", "vlan add dev br0 vid 50", "brv", kern("ENOTSUP", "")},
		{"lead: K32 filtering off", "vlan add dev d1 vid 50", "brvoff", acc("vlan")},
		{"lead: K33 ERANGE on the tunnel path", "vlan add dev vx0 vid 4095 tunnel_info id 1010", "brvtun", kern("ERANGE", "")},
		{"lead: K33 a mapped vid", "vlan add dev vx0 vid 10 tunnel_info id 2020", "brvtunmap", kern("EEXIST", "")},
		{"lead: K34 a missing vid", "vlan set dev d1 vid 50 state 3", "brv",
			kern("ENOENT", "Vlan range start doesn't exist, can't process options")},
		{"lead: K35 kernel STP", "vlan set dev d1 vid 10 state 3", "brvstp",
			kern("EBUSY", "Can't modify vlan state when using kernel STP")},
		{"lead: K35 MST", "vlan set dev d1 vid 10 state 3", "brvmst",
			kern("EBUSY", "Can't modify vlan state directly when MST is enabled")},
		{"lead: K37 temp on the bridge", "vlan set dev br0 vid 10 mcast_router 3", "brvmc", kern("EINVAL", "")},
		{"lead: K38 snooping off", "vlan set dev d1 vid 10 mcast_max_groups 9", "brv",
			kern("EINVAL", "Multicast snooping disabled on this VLAN")},
		{"lead: K40 a port", "vlan global set dev d1 vid 10 mcast_snooping 1", "brv",
			kern("EINVAL", "Global vlan options can only be set on bridge device")},
		{"lead: K41 MST off", "vlan global set dev br0 vid 10 msti 5", "brv", acc("global")},
		{"lead: K41 the policy", "vlan global set dev br0 vid 20 msti 4096", "brvmst", kern("ERANGE", "integer out of range")},
		{"lead: K42 snooping off", "vlan global set dev br0 vid 10 mcast_snooping 0", "brv", acc("global")},
		{"lead: K43 a clamped interval", "vlan global set dev br0 vid 10 mcast_query_interval 0", "brvmc", acc("global")},
		// Negative: nothing outside the scope.
		{"negative: no bare show is captured", "vlan show", "brv", want{}},
		{"negative: no link write", "link set dev d1 cost 5", "brv", want{}},
		// Boundary: the numeric edges.
		{"boundary: vid 4094", "vlan add dev d1 vid 4094", "brv", acc("vlan")},
		{"boundary: vid 4096", "vlan add dev d1 vid 4096", "brv", ack},
		{"boundary: tunnel id 2^24-1", "vlan add dev vx0 vid 10 tunnel_info id 16777215", "brvtun", acc("tunnel")},
		{"boundary: tunnel id 2^24", "vlan add dev vx0 vid 10 tunnel_info id 16777216", "brvtun", ack},
		{"boundary: max_groups at u32 max", "vlan set dev d1 vid 10 mcast_max_groups 4294967295", "brvmc", acc("opts")},
		{"boundary: max_groups past it", "vlan set dev d1 vid 10 mcast_max_groups 4294967296", "brv", ack},
		{"boundary: a u64 interval with a sign", "vlan global set dev br0 vid 10 mcast_membership_interval -1", "brvmc", acc("global")},
		// Corner: batches carry on, or stop, and partial applies.
		{"corner: -force carries on past 234", "batch:onoff-force", "brv",
			want{found: true, rc: 1, refBy: refAckThenFail}},
		{"corner: invarg ends a -force batch", "batch:invarg-force", "brv", ack},
		{"corner: master applied before self fails", "batch:master-self-force", "brv",
			want{found: true, rc: 1, refBy: refKernel, errno: "ENOTSUP"}},
		{"corner: a hole after vids applied", "batch:hole-force", "brvhole",
			want{found: true, rc: 1, refBy: refKernel, errno: "ENOENT"}},
		{"corner: a delete of a missing vid, then a show", "batch:del-missing-show", "brv", acc("vlan")},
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
				got.reads = r.Readback[0].Name
			}
			if got != tc.expected {
				t.Errorf("%s %q\n got  %+v\n want %+v", r.ID, r.Cmd, got, tc.expected)
			}
		})
	}

	// Each batch has two lines, and the partial-apply ones run -force.
	for _, r := range rows {
		b := r.Axes["batch"]
		if b == "" {
			continue
		}
		file := r.Pre[len(r.Pre)-1].Cmd
		if !strings.HasSuffix(file, "> b.txt") || strings.Count(file, "' '") != 2 { // the format, then each line
			t.Errorf("%s: batch file %q, want two lines", r.ID, file)
		}
		if strings.HasSuffix(b, "-force") != strings.Contains(r.Cmd, "-force") {
			t.Errorf("%s: batch %q, cmd %q", r.ID, b, r.Cmd)
		}
	}

	// Generation is deterministic.
	var a, b bytes.Buffer
	for i, buf := range []*bytes.Buffer{&a, &b} {
		rs, err := matrixRows(families["brvlanwrite"](), matrixOpts{Seed: 1})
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
