package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// TestBrMonitorSpace pins the bridge monitor rows (gobridge 25C): `bridge
// monitor` live under xtcp2-nl-brmon-ws over five fixtures, `bridge
// monitor file` over the live rows' own notifications, batches that carry
// monitor's statics, and the refusals. Rows are keyed by their cmd value's
// name.
//
// go test ./tools/nlcapgen/ -run TestBrMonitorSpace
func TestBrMonitorSpace(t *testing.T) {
	rows, err := matrixRows(families["brmonitor"](), matrixOpts{Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRows(rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 44 {
		t.Errorf("%d rows, want 44 (18 live, 12 offline and batch, 14 negatives)", len(rows))
	}
	byName := map[string]row{}
	for _, r := range rows {
		if !strings.HasPrefix(r.ID, "brmonitor/") {
			t.Errorf("%s: not in brmonitor/", r.ID)
		}
		if r.InitNS || r.Serial || r.Proto != "route" || strings.Join(r.Modules, ",") != strings.Join(bridgeModules, ",") {
			t.Errorf("%s: initns %t serial %t proto %q modules %v", r.ID, r.InitNS, r.Serial, r.Proto, r.Modules)
		}
		_, name, _ := strings.Cut(r.Desc, "cmd=")
		name, _, _ = strings.Cut(name, ": ")
		if _, dup := byName[name]; dup {
			t.Errorf("%s: name %q twice", r.ID, name)
		}
		byName[name] = r
	}

	tests := []struct {
		description string
		name        string // the cmd value
		expected    string // kind rc refused-by | mode | until count
	}{
		// Positive: each selector live, with a NEW and a DEL of its kind.
		{"positive: link, a port's add and delete (K11)", "link:live:monitor_link", "positive 0 none | live | 1"},
		{"positive: fdb, add, replace, delete and an AF_INET neighbour (K15, K16)", "fdb:live:monitor_fdb", "positive 0 none | live | 1"},
		{"positive: fdb, a vxlan remote", "fdbvx:live:monitor_fdb", "positive 0 none | live | 1"},
		{"positive: mdb, IPv4, IPv6 and L2 groups and a router port (K14)", "mdb:live:monitor_mdb", "positive 0 none | live | 1"},
		{"positive: vlan, a range and vlan global (K10, K12, B70)", "vlan:live:monitor_vlan", "positive 0 none | live | 1"},
		{"positive: vni, a range (K13)", "vni:live:monitor_vni", "positive 0 none | live | 1"},
		{"positive: two selectors", "fdbvlan:live:monitor_fdb_vlan", "positive 0 none | live | 1"},
		{"positive: -d", "details:live:-d_monitor_link", "positive 0 none | live | 1"},
		{"positive: -s", "stats:live:-s_monitor_vlan", "positive 0 none | live | 1"},
		{"positive: a file of every NEW and DEL type", "file:monitor_file_m.bin", "positive 0 none | file | 0"},
		{"positive: -d -s over the file", "file:-d_-s_monitor_file_m.bin", "positive 0 none | file | 0"},
		// Negative.
		{"negative: help (B72)", "ng:bare:monitor_help", "negative 255 iproute2 | file | 0"},
		{"negative: h is help (B59)", "ng:bare:monitor_h", "negative 255 iproute2 | file | 0"},
		{"negative: f is file (B59)", "ng:bare:monitor_f", "negative 255 iproute2 | file | 0"},
		{"negative: an unknown word", "ng:bare:monitor_fdbx", "negative 255 iproute2 | file | 0"},
		{"negative: a is no prefix of all (B59)", "ng:bare:monitor_a", "negative 255 iproute2 | file | 0"},
		{"negative: vn is no prefix of vni (B59)", "ng:bare:monitor_vn", "negative 255 iproute2 | file | 0"},
		{"negative: file with no value (B72)", "ng:bare:monitor_file", "negative 255 iproute2 | file | 0"},
		{"negative: no such file", "ng:bare:monitor_file_/nonexistent", "negative 255 iproute2 | file | 0"},
		{"negative: a truncated record", "ng:trunc:monitor_file_m.bin", "negative 255 iproute2 | file | 0"},
		{"negative: a malformed record", "ng:malformed:monitor_file_m.bin", "negative 255 iproute2 | file | 0"},
		{"negative: a record's ifindex the host lacks, ENODEV ignored (B66)", "ng:missing:monitor_file_m.bin", "negative 0 kernel-ignored | file | 0"},
		{"negative: a show after monitor fails on the closed rth (B63)", "ng:file:batch:file-then-show", "negative 1 ack-then-fail | file | 0"},
		{"negative: the banner cannot reach a show (B62, B63)", "ng:file:batch:all-then-show", "negative 1 ack-then-fail | file | 0"},
		{"negative: Cannot fopen ends a -force batch", "ng:file:batch:missing-then-show", "negative 255 iproute2 | file | 0"},
		// Boundary.
		{"boundary: a file of one record", "one:monitor_file_m.bin", "boundary 0 none | file | 0"},
		{"boundary: an empty file", "empty:monitor_file_m.bin", "boundary 0 none | file | 0"},
		// Corner.
		{"corner: bare joins neither BRVLAN nor TUNNEL (B58)", "bare:live:monitor", "corner 0 none | live | 1"},
		{"corner: all, with banners (B58)", "all:live:monitor_all", "corner 0 none | live | 1"},
		{"corner: all then link (B60)", "alllink:live:monitor_all_link", "corner 0 none | live | 1"},
		{"corner: link then all (B60)", "linkall:live:monitor_link_all", "corner 0 none | live | 1"},
		{"corner: v is vlan (B59)", "prefix:live:monitor_v", "corner 0 none | live | 1"},
		{"corner: fd is fdb (B59)", "prefix:live:monitor_fd", "corner 0 none | live | 1"},
		{"corner: a plain dummy's changes print (B67)", "netdev:live:monitor_link", "corner 0 none | live | 1"},
		{"corner: -t", "stamp:live:-t_monitor_fdb", "corner 0 none | live | 1"},
		{"corner: -j is text (B61)", "json:live:-j_monitor_fdb", "corner 0 none | live | 1"},
		{"corner: file mode ignores the selector (B65)", "file:monitor_file_m.bin_link", "corner 0 none | file | 0"},
		{"corner: file mode with all's banners", "file:monitor_file_m.bin_all", "corner 0 none | file | 0"},
		{"corner: -t stamps every record, and the TSTAMP prints (B75)", "file:-t_monitor_file_m.bin", "corner 0 none | file | 0"},
		{"corner: -j over the file (B61)", "file:-j_monitor_file_m.bin", "corner 0 none | file | 0"},
		{"corner: a show's filter outlives its line (B69)", "file:batch:filter-then-file", "corner 0 none | file | 0"},
		{"corner: all's banner outlives its line (B62)", "file:batch:all-then-file", "corner 0 none | file | 0"},
		{"corner: a show zeroes -t (B64)", "file:batch:show-then-stamped-file", "corner 0 none | file | 0"},
		{"corner: a file needs no rth", "file:batch:file-then-file", "corner 0 none | file | 0"},
	}
	if len(tests) != len(rows) {
		t.Errorf("%d cases for %d rows", len(tests), len(rows))
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byName[tc.name]
			if !ok {
				t.Fatalf("no row %q", tc.name)
			}
			kind, _, _ := strings.Cut(r.Desc, ":")
			until := 0
			if u := r.Axes["until"]; u != "" {
				until = len(strings.Split(u, "\n"))
			}
			got := fmt.Sprintf("%s %d %s | %s | %d", kind, *r.Expect.RC, r.Expect.RefusedBy, r.Axes["mode"], until)
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}

	all := new(strings.Builder)
	for _, r := range rows {
		live := r.Axes["mode"] == "live"
		// A live monitor runs only under the helper, which stops it with
		// SIGTERM; no negative row starts one.
		if live != strings.HasPrefix(r.Cmd, "xtcp2-nl-brmon-ws ") {
			t.Errorf("%s: mode %q but cmd %q", r.ID, r.Axes["mode"], r.Cmd)
		}
		if live && strings.HasPrefix(r.ID, "brmonitor/ng-") {
			t.Errorf("%s: a negative row starts a listener", r.ID)
		}
		if !live && !strings.HasPrefix(r.Cmd, "bridge ") {
			t.Errorf("%s: an offline row's cmd is not bridge: %q", r.ID, r.Cmd)
		}
		if live && (r.Axes["trigger"] == "" || r.Axes["until"] == "") {
			t.Errorf("%s: a live row with no trigger or ERE", r.ID)
		}
		// Each batch is two lines or more.
		if b := r.Axes["batch"]; b != "" {
			for _, p := range r.Pre {
				if strings.HasSuffix(p.Cmd, "> b.txt") && strings.Count(p.Cmd, "' '") < 1 {
					t.Errorf("%s: batch %s of one line", r.ID, b)
				}
			}
		}
		text := r.Cmd + "\n" + r.Axes["trigger"] + "\n"
		for _, p := range r.Pre {
			text += p.Cmd + "\n"
		}
		// Nothing leaves the row's netns.
		for _, bad := range []string{"-netns", "dev lo ", " eth0", "/sys/class/net"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s: %q", r.ID, bad)
			}
		}
		all.WriteString(text)
	}
	// Each selector's NEW and DEL among the triggers.
	for _, s := range []string{"ip link set d3 master br0", "ip link set d3 nomaster", "bridge fdb add", "bridge fdb replace",
		"bridge fdb del", "bridge mdb add", "bridge mdb replace", "bridge mdb del", "mcast_router 2", "bridge vlan add",
		"bridge vlan del", "vlan global set", "bridge vni add", "bridge vni del", "ip neigh add", "vid 30-32", "vni 600-602"} {
		if !strings.Contains(all.String(), s) {
			t.Errorf("no row, trigger or fixture has %q", s)
		}
	}

	// The record files: each is written by a row, each record's
	// attributes end where the record does (a body cut short when it was
	// copied from a capture would not), and the event file holds 19
	// records of every NEW and DEL type.
	types := map[uint16]int{}
	for _, f := range []struct {
		description string
		data        []byte
		n           int
	}{
		{"the event file", brmEvents(), 19},
		{"the one-record file", brmOne(), 1},
	} {
		if got := countRecs(f.data); got != f.n {
			t.Errorf("%s: %d records, want %d", f.description, got, f.n)
		}
		if !strings.Contains(all.String(), base64.StdEncoding.EncodeToString(f.data)) {
			t.Errorf("%s: no row writes it", f.description)
		}
		for b := f.data; len(b) >= 16; {
			l := int(binary.LittleEndian.Uint32(b))
			typ := binary.LittleEndian.Uint16(b[4:])
			types[typ]++
			if err := brmAttrsEnd(typ, b[16:l]); err != nil {
				t.Errorf("%s: type %d: %v", f.description, typ, err)
			}
			b = b[(l+3)&^3:]
		}
	}
	for _, typ := range []uint16{unix.RTM_NEWLINK, unix.RTM_DELLINK, unix.RTM_NEWNEIGH, unix.RTM_DELNEIGH, unix.RTM_NEWMDB,
		unix.RTM_DELMDB, unix.RTM_NEWVLAN, unix.RTM_DELVLAN, unix.RTM_NEWTUNNEL, unix.RTM_DELTUNNEL, brmTstampCst, unix.RTM_NEWROUTE} {
		if types[typ] == 0 {
			t.Errorf("no record of type %d", typ)
		}
	}

	// Determinism: the same seed writes the same bytes.
	var a, b bytes.Buffer
	for _, buf := range []*bytes.Buffer{&a, &b} {
		rows, err := matrixRows(families["brmonitor"](), matrixOpts{Seed: 1})
		if err != nil {
			t.Fatal(err)
		}
		if err := writeRows(buf, nil, rows); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("two runs with seed 1 differ")
	}
}

// brmAttrsEnd walks a record body's top-level attributes past its family
// header and fails unless the last one ends at the body's end.
func brmAttrsEnd(typ uint16, body []byte) error {
	hdr := map[uint16]int{
		unix.RTM_NEWLINK: 16, unix.RTM_DELLINK: 16, // ifinfomsg
		unix.RTM_NEWNEIGH: 12, unix.RTM_DELNEIGH: 12, // ndmsg
		unix.RTM_NEWMDB: 8, unix.RTM_DELMDB: 8, // br_port_msg
		unix.RTM_NEWVLAN: 8, unix.RTM_DELVLAN: 8, // br_vlan_msg
		unix.RTM_NEWTUNNEL: 8, unix.RTM_DELTUNNEL: 8, // tunnel_msg
	}
	h, ok := hdr[typ]
	if !ok {
		return nil
	}
	if len(body) < h {
		return fmt.Errorf("body of %d bytes, header %d", len(body), h)
	}
	b := body[h:]
	for len(b) >= 4 {
		l := int(binary.LittleEndian.Uint16(b))
		if l < 4 || l > len(b) {
			return fmt.Errorf("attribute of %d bytes with %d left", l, len(b))
		}
		b = b[min((l+3)&^3, len(b)):]
	}
	if len(b) != 0 {
		return fmt.Errorf("%d bytes after the last attribute", len(b))
	}
	return nil
}
