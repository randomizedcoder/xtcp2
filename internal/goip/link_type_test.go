package goip

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/internal/goip/req"
	"github.com/randomizedcoder/xtcp2/internal/goip/service"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// linkShowTestLookups knows br0 (5), a bridge, red (6), a vrf, and lo (1).
func linkShowTestLookups(calls *[]string) addrLookups {
	return addrLookups{
		index: func(name string) (int32, error) {
			*calls = append(*calls, name)
			return map[string]int32{"lo": 1, "br0": 5, "red": 6}[name], nil
		},
		isVRF: func(name string) (bool, error) { return name == "red", nil },
	}
}

// TestParseLinkShowArgs pins the shared selector loop under AF_PACKET, as
// ipaddr_list_link enters it (ip/ipaddress.c).
//
// go test ./internal/goip/ -run TestParseLinkShowArgs
func TestParseLinkShowArgs(t *testing.T) {
	// base is the filter with nothing set.
	base := func(edit func(f *addrFilter)) addrFilter {
		f := addrFilter{family: unix.AF_PACKET, group: -1, vfinfo: true}
		edit(&f)
		return f
	}
	type want struct {
		filter addrFilter
		calls  string // the names looked up, in order
		err    error
		errHas string
	}
	tests := []struct {
		description string
		args        []string
		expected    want
	}{
		{"positive: no words", nil, want{filter: base(func(*addrFilter) {})}},
		{"positive: `type vxlan` is the kind", []string{"type", "vxlan"},
			want{filter: base(func(f *addrFilter) { f.kind, f.haveKind = "vxlan", true })}},
		{"positive: `type bond_slave` is the slave kind bond", []string{"type", "bond_slave"},
			want{filter: base(func(f *addrFilter) { f.slaveKind, f.haveSlaveKind = "bond", true })}},
		{"positive: a bare name is the device, looked up last", []string{"lo", "master", "br0"},
			want{filter: base(func(f *addrFilter) { f.dev, f.ifindex, f.master = "lo", 1, 5 }), calls: "br0 lo"}},
		{"positive: up", []string{"up"}, want{filter: base(func(f *addrFilter) { f.up = true })}},
		{"positive: vrf is a master", []string{"vrf", "red"},
			want{filter: base(func(f *addrFilter) { f.master = 6 }), calls: "red"}},
		{"positive: novf", []string{"novf"}, want{filter: base(func(f *addrFilter) { f.vfinfo = false })}},
		{"boundary: `type _slave` is an empty slave kind", []string{"type", "_slave"},
			want{filter: base(func(f *addrFilter) { f.haveSlaveKind = true })}},
		{"boundary: a word shorter than `_slave` is a kind", []string{"type", "slave"},
			want{filter: base(func(f *addrFilter) { f.kind, f.haveKind = "slave", true })}},
		{"boundary: group 0 is a filter, not none", []string{"group", "0"},
			want{filter: base(func(f *addrFilter) { f.group = 0 })}},
		{"boundary: the largest group", []string{"group", "2147483647"},
			want{filter: base(func(f *addrFilter) { f.group = 2147483647 })}},
		{"boundary: a negative group", []string{"group", "-1"},
			want{err: ErrInvalidArgument, errHas: `Invalid "group" value`}},
		{"corner: up and down both hold, so nothing matches", []string{"up", "down"},
			want{filter: base(func(f *addrFilter) { f.up, f.down = true, true })}},
		{"corner: a second kind overwrites the first", []string{"type", "veth", "type", "dummy"},
			want{filter: base(func(f *addrFilter) { f.kind, f.haveKind = "dummy", true })}},
		{"corner: `_slave` leaves the kind alone", []string{"type", "veth", "type", "bridge_slave"},
			want{filter: base(func(f *addrFilter) {
				f.kind, f.haveKind, f.slaveKind, f.haveSlaveKind = "veth", true, "bridge", true
			})}},
		{"corner: nomaster after master wins, and the lookup is still made", []string{"master", "br0", "nomaster"},
			want{filter: base(func(f *addrFilter) { f.master = -1 }), calls: "br0"}},
		{"corner: `dev up` is a device named up, which is missing", []string{"dev", "up"},
			want{calls: "up", err: ErrInvalidArgument, errHas: `"up" does not exist`}},
		{"corner: `type up` is the kind up", []string{"type", "up"},
			want{filter: base(func(f *addrFilter) { f.kind, f.haveKind = "up", true })}},
		{"negative: `type` with no value", []string{"type"}, want{err: ErrInvalidArgument, errHas: "Command line is not complete"}},
		{"negative: `dev` with no value", []string{"dev"}, want{err: ErrInvalidArgument, errHas: "Command line is not complete"}},
		{"negative: `typ` is no abbreviation, so vxlan is a second device", []string{"typ", "vxlan"},
			want{err: ErrInvalidArgument, errHas: `"dev" is duplicate, or "vxlan"`}},
		{"negative: a missing master", []string{"master", "nope"},
			want{calls: "nope", err: ErrInvalidArgument, errHas: "Device does not exist"}},
		{"negative: a bridge is no vrf", []string{"vrf", "br0"},
			want{calls: "br0", err: ErrInvalidArgument, errHas: "Not a valid VRF name"}},
		{"negative: AF_PACKET allows no prefix", []string{"to", "10.0.0.0/8"},
			want{err: ErrInvalidArgument, errHas: "not allowed in this context"}},
		{"negative: `he` is help, which goip does not print", []string{"he"}, want{err: ErrNotImplemented, errHas: "help"}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var calls []string
			f, err := parseAddrShowArgs(tc.args, unix.AF_PACKET, linkShowTestLookups(&calls))
			if got := strings.Join(calls, " "); got != tc.expected.calls {
				t.Errorf("looked up %q, expected %q", got, tc.expected.calls)
			}
			if tc.expected.err != nil {
				if !errors.Is(err, tc.expected.err) || !strings.Contains(err.Error(), tc.expected.errHas) {
					t.Fatalf("err = %v, expected %v containing %q", err, tc.expected.err, tc.expected.errHas)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(f, tc.expected.filter) {
				t.Errorf("got %+v, expected %+v", f, tc.expected.filter)
			}
		})
	}
}

// TestLinkShowSelectors runs the selectors goip's link show gained in W17 over
// the 7_1_8 dump: which links print, and how many leave a `{}` under -j.
//
// go test ./internal/goip/ -run TestLinkShowSelectors
func TestLinkShowSelectors(t *testing.T) {
	dump, err := service.New(openReplay(t, linkDumpPcap), func() uint32 { return 0 }).Links(req.ExtMaskShow)
	if err != nil {
		t.Fatal(err)
	}
	names := func(keep func(li xtcpnl.LinkInfo) bool) []string {
		var out []string
		for i := range dump {
			if keep(xtcpnl.LinkInfo(dump[i])) {
				out = append(out, dump[i].Name)
			}
		}
		return out
	}
	isUp := func(li xtcpnl.LinkInfo) bool { return li.Flags&unix.IFF_UP != 0 }
	bridged := func(li xtcpnl.LinkInfo) bool { return li.SlaveKind == "bridge" }
	all := func(xtcpnl.LinkInfo) bool { return true }
	none := func(xtcpnl.LinkInfo) bool { return false }

	tests := []struct {
		description string
		args        []string
		keep        func(li xtcpnl.LinkInfo) bool
		expected    int // objects under -j, `{}` included
	}{
		{"positive: up", []string{"up"}, isUp, wantLinkStanzas},
		{"positive: down", []string{"down"}, func(li xtcpnl.LinkInfo) bool { return !isUp(li) }, wantLinkStanzas},
		{"positive: master", []string{"master", "br-3a5828b2963a"}, bridged, wantLinkStanzas},
		{"boundary: group 0 keeps the default group", []string{"group", "0"}, all, wantLinkStanzas},
		{"negative: a group no link has leaves no object", []string{"group", "7"}, none, 0},
		{"negative: label returns before the header, a match or not", []string{"label", "*"}, none, wantLinkStanzas},
		{"corner: up and down", []string{"up", "down"}, none, wantLinkStanzas},
		{"corner: nomaster is the kernel's filter alone, which a replay lacks", []string{"nomaster"}, all, wantLinkStanzas},
		{"corner: scope and proto test addresses, which link show has none of", []string{"scope", "link", "proto", "3"}, all, wantLinkStanzas},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var out bytes.Buffer
			c := &runCtx{src: openReplay(t, linkDumpPcap), lltab: NewLLTab(), out: &out, errOut: &bytes.Buffer{}, json: true}
			if err := linkShow(c, tc.args); err != nil {
				t.Fatal(err)
			}
			var arr []map[string]any
			if err := json.Unmarshal(out.Bytes(), &arr); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, o := range arr {
				if n, ok := o["ifname"].(string); ok {
					got = append(got, n)
				}
			}
			if want := names(tc.keep); !reflect.DeepEqual(got, want) {
				t.Errorf("printed %q, expected %q", got, want)
			}
			if len(arr) != tc.expected {
				t.Errorf("%d objects, expected %d", len(arr), tc.expected)
			}
		})
	}
}

// TestLinkShowType runs `link show type` over the 7_1_8 dump, which holds
// three bridges, three veths (one a bridge port) and five links of other
// kinds or none. The replay answers the kind-carrying dump with every link,
// as a kernel without the kind's module does, so the client-side test is
// what the output shows.
//
// go test ./internal/goip/ -run TestLinkShowType
func TestLinkShowType(t *testing.T) {
	run := func(t *testing.T, args []string, asJSON bool) (string, *recordingSource) {
		t.Helper()
		src := &recordingSource{inner: openReplay(t, linkDumpPcap)}
		var out bytes.Buffer
		c := &runCtx{src: src, lltab: NewLLTab(), out: &out, errOut: &bytes.Buffer{}, json: asJSON}
		if err := linkShow(c, args); err != nil {
			t.Fatalf("linkShow(%q): %v", args, err)
		}
		return out.String(), src
	}
	plain, _ := run(t, nil, false)
	stanzas := map[string]string{}
	for _, s := range linkStanzas(plain) {
		stanzas[linkStanzaName(s)] = s
	}

	tests := []struct {
		name, category, description string
		args                        []string
		expected                    []string // the printed links, in order
		wantKindOnWire              string   // "" for a dump with no IFLA_LINKINFO
	}{
		{"bridge", "positive", "the three bridges", []string{"type", "bridge"},
			[]string{"virbr0", "docker0", "br-3a5828b2963a"}, "bridge"},
		{"veth", "positive", "the three veths", []string{"type", "veth"},
			[]string{"ve-nfb-vpn", "ve-nordlayepDd-", "veth179a698"}, "veth"},
		{"slave", "positive", "the one bridge port; the slave kind is not sent", []string{"type", "bridge_slave"},
			[]string{"veth179a698"}, ""},
		{"none", "negative", "a kind no link has prints nothing", []string{"type", "dummy"}, nil, "dummy"},
		{"empty", "boundary", "`type \"\"` matches no link here: each nest has a kind", []string{"type", ""}, nil, ""},
		{"kind_and_slave", "corner", "both tests: a veth that is a bridge port", []string{"type", "veth", "type", "bridge_slave"},
			[]string{"veth179a698"}, "veth"},
	}
	for _, tc := range tests {
		t.Run(tc.category+"/"+tc.name, func(t *testing.T) {
			text, src := run(t, tc.args, false)
			var want strings.Builder
			for _, n := range tc.expected {
				want.WriteString(stanzas[n])
			}
			if text != want.String() {
				t.Errorf("%s: text\n%s\nwant the unfiltered show's stanzas\n%s", tc.description, text, want.String())
			}

			if len(src.requests) != 1 {
				t.Fatalf("%s: %d requests, want 1", tc.description, len(src.requests))
			}
			wantReq, err := req.LinkShowDump(req.ExtMaskShow, 0)
			if f, _ := parseAddrShowArgs(tc.args, unix.AF_PACKET, addrLookups{}); f.haveKind {
				wantReq, err = req.LinkShowDumpFilter(req.ExtMaskShow, f.linkFilter(), 0)
			}
			if err != nil {
				t.Fatal(err)
			}
			got := append([]byte(nil), src.requests[0]...)
			copy(got[8:12], make([]byte, 4)) // the sequence number
			if !bytes.Equal(got, wantReq) {
				t.Errorf("%s: request\n got  %x\n want %x", tc.description, got, wantReq)
			}
			if tc.wantKindOnWire != "" && !bytes.Contains(got, []byte(tc.wantKindOnWire)) {
				t.Errorf("%s: request does not carry %q", tc.description, tc.wantKindOnWire)
			}

			js, _ := run(t, tc.args, true)
			var arr []map[string]any
			if err := json.Unmarshal([]byte(js), &arr); err != nil {
				t.Fatalf("%s: JSON %q: %v", tc.description, js, err)
			}
			if len(arr) != wantLinkStanzas {
				t.Errorf("%s: %d JSON objects, want one per reply (%d)", tc.description, len(arr), wantLinkStanzas)
			}
			var names []string
			for _, o := range arr {
				if len(o) == 0 {
					continue
				}
				names = append(names, o["ifname"].(string))
			}
			if strings.Join(names, ",") != strings.Join(tc.expected, ",") {
				t.Errorf("%s: JSON links %q, want %q, the rest `{}`", tc.description, names, tc.expected)
			}
		})
	}
}

// TestLinkShowDevType is `link show dev NAME type T`: the same two gets as
// `dev NAME`, then print_linkinfo's kind test on the reply.
//
// go test ./internal/goip/ -run TestLinkShowDevType
func TestLinkShowDevType(t *testing.T) {
	run := func(args ...string) (int, string) {
		t.Setenv("GOIP_REPLAY", guestDumpsDir+"netlink_route_getlink_dev.pcap")
		var stdout, stderr bytes.Buffer
		code := Run(args, &stdout, &stderr)
		return code, stdout.String() + stderr.String()
	}
	_, dev := run("link", "show", "dev", "goip0")
	tests := []struct {
		name, category, description string
		args                        []string
		expected                    string // "dev" is the `dev goip0` output
	}{
		{"match", "positive", "goip0 is a dummy", []string{"link", "show", "dev", "goip0", "type", "dummy"}, "dev"},
		{"bare_match", "positive", "with the bare name, type first", []string{"link", "show", "type", "dummy", "goip0"}, "dev"},
		{"miss", "negative", "a veth filter prints nothing", []string{"link", "show", "dev", "goip0", "type", "veth"}, ""},
		{"miss_json", "corner", "under -j the dropped link is still an object", []string{"-j", "link", "show", "goip0", "type", "veth"}, "[{}]\n"},
		{"slave_miss", "boundary", "goip0 has no master, so no slave kind", []string{"link", "show", "goip0", "type", "dummy_slave"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.category+"/"+tc.name, func(t *testing.T) {
			code, out := run(tc.args...)
			want := tc.expected
			if want == "dev" {
				want = dev
			}
			if code != ExitOK || out != want {
				t.Errorf("%s: Run(%q) = %d %q, want 0 %q", tc.description, tc.args, code, out, want)
			}
		})
	}
}

// linkStanzas splits `link show` text into stanzas, each from its
// `N: name:` line up to the next.
func linkStanzas(text string) []string {
	var out []string
	for _, line := range strings.SplitAfter(text, "\n") {
		if line == "" {
			continue
		}
		if line[0] >= '0' && line[0] <= '9' || len(out) == 0 {
			out = append(out, line)
			continue
		}
		out[len(out)-1] += line
	}
	return out
}

// linkStanzaName is the stanza's link name, without an `@peer` suffix.
func linkStanzaName(stanza string) string {
	_, rest, _ := strings.Cut(stanza, ": ")
	name, _, _ := strings.Cut(rest, ":")
	name, _, _ = strings.Cut(name, "@")
	return name
}
