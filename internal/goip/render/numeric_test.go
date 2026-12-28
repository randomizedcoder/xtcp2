package render

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// TestNumericLookups checks each n2a function's number format under -N, and
// that the name still prints without it.
//
//	go test ./internal/goip/render/ -run TestNumericLookups
func TestNumericLookups(t *testing.T) {
	link := func(typ uint16) func(Numeric) string {
		return func(n Numeric) string { return n.linkTypeName(&xtcpnl.LinkInfo{Type: typ}) }
	}
	tests := []struct {
		description     string
		lookup          func(Numeric) string
		expected        string // under -N
		expectedWithout string // without it
	}{
		{"positive: scope link", func(n Numeric) string { return n.scopeName(253) }, "253", "link"},
		{"boundary: scope 0", func(n Numeric) string { return n.scopeName(0) }, "0", "global"},
		{"boundary: scope 255", func(n Numeric) string { return n.scopeName(255) }, "255", "nowhere"},
		{"positive: route proto static", func(n Numeric) string { return n.routeProtoName(4) }, "4", "static"},
		{"boundary: route proto 0", func(n Numeric) string { return n.routeProtoName(0) }, "0", "unspec"},
		{"negative: a route proto with no name is its number either way", func(n Numeric) string { return n.routeProtoName(250) }, "250", "250"},
		{"positive: route type blackhole", func(n Numeric) string { return n.routeTypeName(6) }, "6", "blackhole"},
		{"boundary: route type 0", func(n Numeric) string { return n.routeTypeName(0) }, "0", "none"},
		{"positive: table main", func(n Numeric) string { return n.routeTableName(254) }, "254", "main"},
		{"boundary: table 0", func(n Numeric) string { return n.routeTableName(0) }, "0", "0"},
		{"boundary: table 255", func(n Numeric) string { return n.routeTableName(255) }, "255", "local"},
		{"boundary: table 256", func(n Numeric) string { return n.routeTableName(256) }, "256", "256"},
		{"boundary: table max u32", func(n Numeric) string { return n.routeTableName(math.MaxUint32) }, "4294967295", "4294967295"},
		{"positive: address proto is hex", func(n Numeric) string { return n.addrProtoName(3) }, "0x3", "kernel_ll"},
		{"corner: address proto 0 has no 0x, as C's %#x", func(n Numeric) string { return n.addrProtoName(0) }, "0", "unspec"},
		{"boundary: address proto 255", func(n Numeric) string { return n.addrProtoName(255) }, "0xff", "0xff"},
		{"positive: group default", func(n Numeric) string { return n.groupName(0) }, "0", "default"},
		{"boundary: group max u32 is an int in ip, so negative (NF3)", func(n Numeric) string { return n.groupName(math.MaxUint32) }, "-1", "-1"},
		{"boundary: group 2147483647, the largest ip prints as itself", func(n Numeric) string { return n.groupName(math.MaxInt32) }, "2147483647", "2147483647"},
		{"positive: inet proto keeps its prefix", func(n Numeric) string { return n.inetProtoName(6) }, "ipproto-6", "tcp"},
		{"boundary: inet proto 255", func(n Numeric) string { return n.inetProtoName(255) }, "ipproto-255", "ipproto-255"},
		{"positive: vlan protocol", func(n Numeric) string { return n.llProtoName(0x8100) }, "[33024]", "802.1Q"},
		{"boundary: ethertype 0", func(n Numeric) string { return n.llProtoName(0) }, "[0]", "[0]"},
		{"boundary: ethertype 0xffff", func(n Numeric) string { return n.llProtoName(math.MaxUint16) }, "[65535]", "[65535]"},
		{"positive: link type loopback", link(unix.ARPHRD_LOOPBACK), "[772]", "loopback"},
		{"boundary: link type 0", link(0), "[0]", "netrom"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := tc.lookup(true); got != tc.expected {
				t.Errorf("under -N: %q, want %q", got, tc.expected)
			}
			if got := tc.lookup(false); got != tc.expectedWithout {
				t.Errorf("without -N: %q, want %q", got, tc.expectedWithout)
			}
		})
	}
}

// TestNumericTables checks -N on the two tables that load on first use: it
// neither reads nor loads them.
//
//	go test ./internal/goip/render/ -run TestNumericTables
func TestNumericTables(t *testing.T) {
	tests := []struct {
		description string
		got         func(d *Dsfield, r *Realms) string
		loaded      bool
		expected    string
	}{
		{description: "positive: a named DS field is hex", got: func(d *Dsfield, _ *Realms) string { return d.N2A(0xb8) }, expected: "0xb8"},
		{description: "corner: DS field 0 before a load", got: func(d *Dsfield, _ *Realms) string { return d.N2A(0) }, expected: "0x00"},
		{description: "corner: DS field 0 after a load", got: func(d *Dsfield, _ *Realms) string { return d.N2A(0) }, loaded: true, expected: "0x00"},
		{description: "boundary: DS field 255", got: func(d *Dsfield, _ *Realms) string { return d.N2A(255) }, expected: "0xff"},
		{description: "positive: a named DSCP is decimal", got: func(d *Dsfield, _ *Realms) string { return d.DscpN2A(46) }, expected: "46"},
		{description: "boundary: DSCP 0", got: func(d *Dsfield, _ *Realms) string { return d.DscpN2A(0) }, loaded: true, expected: "0"},
		{description: "boundary: DSCP 63", got: func(d *Dsfield, _ *Realms) string { return d.DscpN2A(63) }, expected: "63"},
		{description: "positive: realm 0 has no name", got: func(_ *Dsfield, r *Realms) string { return r.N2A(0) }, expected: "0"},
		{description: "corner: nor once the file is loaded", got: func(_ *Dsfield, r *Realms) string { return r.N2A(0) }, loaded: true, expected: "0"},
		{description: "boundary: realm 256, past the table", got: func(_ *Dsfield, r *Realms) string { return r.N2A(256) }, expected: "256"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			d, r := Dsfield{Numeric: true, loaded: tc.loaded}, Realms{Numeric: true, loaded: tc.loaded}
			if got := tc.got(&d, &r); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
			if d.loaded != tc.loaded || r.loaded != tc.loaded {
				t.Errorf("a numeric lookup loaded a table: dsfield %v, realms %v", d.loaded, r.loaded)
			}
		})
	}
}

// TestNumericAddrProto checks which addresses print a proto: the test is on
// the number, whose rendered name depends on -N.
//
//	go test ./internal/goip/render/ -run TestNumericAddrProto
func TestNumericAddrProto(t *testing.T) {
	addr := func(proto uint8, has bool) xtcpnl.AddrInfo {
		return xtcpnl.AddrInfo{Index: 1, Family: unix.AF_INET, Prefixlen: 8, Scope: unix.RT_SCOPE_HOST,
			Address: []byte{127, 0, 0, 1}, Local: []byte{127, 0, 0, 1}, Label: "lo",
			Flags: unix.IFA_F_PERMANENT, Proto: proto, HasProto: has}
	}
	tests := []struct {
		description string
		ai          xtcpnl.AddrInfo
		numeric     Numeric
		expected    string // the text's proto token, "" for none
		wantJSON    string // the "protocol" member, "" for none
	}{
		{description: "positive: kernel_lo by name", ai: addr(1, true), expected: "proto kernel_lo ", wantJSON: "kernel_lo"},
		{description: "positive: and by number", ai: addr(1, true), numeric: true, expected: "proto 0x1 ", wantJSON: "0x1"},
		{description: "corner: proto 0 is only in JSON", ai: addr(0, true), wantJSON: "unspec"},
		{description: "corner: also under -N, where its name is 0", ai: addr(0, true), numeric: true, wantJSON: "0"},
		{description: "negative: no IFA_PROTO", ai: addr(0, false), numeric: true},
		{description: "boundary: proto 255", ai: addr(255, true), numeric: true, expected: "proto 0xff ", wantJSON: "0xff"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			v := AddrViewOf(tc.ai, tc.numeric)
			scope := tc.numeric.scopeName(unix.RT_SCOPE_HOST)
			want := "    inet 127.0.0.1/8 scope " + scope + " " + tc.expected + "lo\n"
			if got := v.Text(); len(got) < len(want) || got[:len(want)] != want {
				t.Errorf("text %q, want it to start %q", got, want)
			}
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			var m struct {
				Protocol string `json:"protocol"`
			}
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
			if m.Protocol != tc.wantJSON {
				t.Errorf("JSON protocol %q, want %q: %s", m.Protocol, tc.wantJSON, b)
			}
		})
	}
}

// TestNumericNameTab checks a view that reads -N from its NameTab.
//
//	go test ./internal/goip/render/ -run TestNumericNameTab
func TestNumericNameTab(t *testing.T) {
	names := fakeNames{2: {name: "d0"}}
	ri := xtcpnl.RouteInfo{Family: unix.AF_INET, Type: unix.RTN_UNICAST, Table: 254, Protocol: 4, Scope: 253, Dst: []byte{10, 0, 0, 0}, DstLen: 8, Oif: 2}
	tests := []struct {
		description string
		tab         NameTab
		expected    string
	}{
		{"negative: a plain table keeps the names", names, "unicast 10.0.0.0/8 dev d0 table main proto static scope link \n"},
		{"positive: -N prints every number, and the device by name", numericNames{names}, "1 10.0.0.0/8 dev d0 table 254 proto 4 scope 253 \n"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			v := RouteViewOf(ri, tc.tab, RouteShowFilter{Details: true, Table: 0})
			if got := v.Text(); got != tc.expected {
				t.Errorf("got  %q\nwant %q", got, tc.expected)
			}
		})
	}
}
