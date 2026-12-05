package gobridge

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/internal/nlmon"
	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// fakeMonSource is a fakeSource that can subscribe: the subscription's
// first Talk answers ll_init_map's dump, Listen hands it events.
type fakeMonSource struct {
	fakeSource
	events    []Msg
	dump      Reply
	failOpen  bool
	failGroup uint32 // a group AddGroup refuses
	groups    uint32
	added     []uint32
}

func (f *fakeMonSource) Subscribe(groups uint32, _ io.Writer) (MonitorConn, error) {
	if f.failOpen {
		return nil, errors.New("Cannot open netlink socket: Protocol not supported")
	}
	f.groups = groups
	return &fakeMonConn{f: f}, nil
}

// Talk answers the script first; past it, an RTM_GETLINK by index is
// ll_link_get's lookup, answered for br0 (3), d1 (4) and d2 (5).
func (f *fakeMonSource) Talk(req []byte) (Reply, error) {
	if len(f.replies) > 0 || len(req) < nlHeaderLen+xtcpnl.IfInfomsgSizeCst ||
		binary.LittleEndian.Uint16(req[4:6]) != unix.RTM_GETLINK {
		return f.fakeSource.Talk(req)
	}
	f.reqs = append(f.reqs, req)
	index := binary.LittleEndian.Uint32(req[nlHeaderLen+4 : nlHeaderLen+8])
	n, ok := map[uint32]string{3: "br0", 4: "d1", 5: "d2"}[index]
	if !ok {
		return rep(nlErr(unix.ENODEV)), nil
	}
	m := link(unix.AF_UNSPEC, index, up, name(n))
	m.Flags = 0
	return rep(m), nil
}

type fakeMonConn struct {
	f      *fakeMonSource
	dumped bool
}

func (c *fakeMonConn) Talk([]byte) (Reply, error) {
	if c.dumped {
		return Reply{}, errScript
	}
	c.dumped = true
	return c.f.dump, nil
}

func (c *fakeMonConn) AddGroup(g uint32) error {
	if g == c.f.failGroup {
		return unix.EINVAL
	}
	c.f.added = append(c.f.added, g)
	return nil
}

func (c *fakeMonConn) Listen(fn func(nlmon.Msg) error) error {
	for _, m := range c.f.events {
		l, _ := cint.U32(len(m.Body) + nlHeaderLen)
		nm := nlmon.Msg{Body: m.Body}
		nm.Hdr.Len = l
		nm.Hdr.Type, nm.Hdr.Flags = m.Type, m.Flags
		if err := fn(nm); err != nil {
			return err
		}
	}
	return nil
}

func (c *fakeMonConn) Close() error { return nil }

func (c *fakeMonConn) LinkSource(main Source) Source { return main }

// rec is one rtnl_from_file record of m.
func rec(m Msg) []byte {
	l, _ := cint.U32(nlHeaderLen + len(m.Body))
	b := binary.LittleEndian.AppendUint32(nil, l)
	b = binary.LittleEndian.AppendUint16(b, m.Type)
	b = binary.LittleEndian.AppendUint16(b, m.Flags)
	b = append(b, make([]byte, 8)...)
	b = append(b, m.Body...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

// recs is ms as one rtnl_from_file file, each record padded to 4 bytes.
func recs(ms ...Msg) []byte {
	n := 0
	for _, m := range ms {
		n += (nlHeaderLen + len(m.Body) + 3) &^ 3
	}
	b := make([]byte, 0, n)
	for _, m := range ms {
		b = append(b, rec(m)...)
	}
	return b
}

func as(typ uint16, m Msg) Msg { m.Type = typ; return m }

// tunMsg is an RTM_NEWTUNNEL on index holding one VNI entry.
func tunMsg(index, vni uint32) Msg {
	ent := at(xtcpnl.VxlanVnifilterEntry|unix.NLA_F_NESTED, at(xtcpnl.VxlanVnifilterEntryStart, u32(vni)...)...)
	b := make([]byte, xtcpnl.TunnelMsgSizeCst, xtcpnl.TunnelMsgSizeCst+len(ent))
	b[0] = unix.AF_BRIDGE
	binary.LittleEndian.PutUint32(b[4:8], index)
	return Msg{Type: unix.RTM_NEWTUNNEL, Body: append(b, ent...)}
}

// monEvents is one NEW and one DEL of each object, in accept_msg's order.
func monEvents() []Msg {
	fdb := neigh(4, unix.NUD_NOARP, unix.NTF_MASTER, lladdr(1), at(unix.NDA_MASTER, u32(3)...), at(unix.NDA_VLAN, u16(10)...))
	mdb := mdbMsg(unix.RTM_NEWMDB, 3, mdbEntry(4, 1, 0, 10, []byte{239, 1, 1, 1}, unix.ETH_P_IP))
	vlan := vlanMsg(4, at(xtcpnl.BridgeVlandbEntry|unix.NLA_F_NESTED, at(xtcpnl.BridgeVlandbEntryInfo, cat(u16(0), u16(20))...)...))
	return []Msg{
		port(4, "d1"), as(unix.RTM_DELLINK, port(4, "d1")),
		fdb, as(unix.RTM_DELNEIGH, fdb),
		mdb, as(unix.RTM_DELMDB, mdb),
		as(unix.RTM_NEWVLAN, vlan), as(unix.RTM_DELVLAN, vlan),
		tunMsg(5, 500), as(unix.RTM_DELTUNNEL, tunMsg(5, 500)),
	}
}

// TestGobridgeMonitorUnit runs `bridge monitor` on a fake subscription and
// on files: the word parsing and group arithmetic, the printers in monitor
// mode, file mode, and the statics a batch carries (B58-B75).
//
// go test ./internal/gobridge/ -run TestGobridgeMonitorUnit
func TestGobridgeMonitorUnit(t *testing.T) {
	t.Setenv("TZ", "UTC")
	t.Setenv("GOBRIDGE_NOW", "2026-12-03T10:00:00Z")
	dir := t.TempDir()
	write := func(n string, ms ...Msg) string {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, recs(ms...), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	type want struct {
		stdout, stderr string
		rc             int
		groups         string // the bind mask and joins, for a live row
	}

	ev := monEvents()
	fdb4 := ev[2]
	fdb5 := neigh(5, unix.NUD_NOARP, unix.NTF_MASTER, lladdr(2), at(unix.NDA_MASTER, u32(3)...))
	inet := neigh(4, unix.NUD_PERMANENT, 0, at(unix.NDA_DST, 192, 0, 2, 5))
	inet.Body[0] = unix.AF_INET
	route := Msg{Type: unix.RTM_NEWROUTE, Body: make([]byte, 12)}
	unspec := link(unix.AF_UNSPEC, 7, up, name("mk0"), at(unix.IFLA_MTU, u32(1500)...))
	tstamp := Msg{Type: 15, Body: cat(u32(0), u32(7))}
	all := write("all.bin", ev...)
	one := write("one.bin", fdb4)
	empty := write("empty.bin")
	odd := write("odd.bin", inet, route, unspec, tstamp)
	twoPorts := write("two.bin", fdb4, fdb5)
	trunc := filepath.Join(dir, "trunc.bin")
	if err := os.WriteFile(trunc, rec(fdb4)[:20], 0o600); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad.bin")
	if err := os.WriteFile(bad, cat(u32(8), make([]byte, 12)), 0o600); err != nil {
		t.Fatal(err)
	}
	nbatch := 0
	batch := func(lines ...string) string {
		nbatch++
		p := filepath.Join(dir, fmt.Sprintf("b%d.txt", nbatch))
		if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	fdbShowD1 := []Reply{cache(), rep(done())}
	linkShow := []Reply{cache(), rep(port(4, "d1"), done())}
	tests := []struct {
		description string
		args        string
		mon         fakeMonSource
		expected    want
	}{
		// Positive.
		{"positive: a bare monitor prints each object's NEW and DEL", "monitor",
			fakeMonSource{events: ev}, want{stdout: "4: d1: <BROADCAST,UP,LOWER_UP> mtu 1500 master br0 state forwarding priority 32 cost 100 \nDeleted 4: d1: <BROADCAST,UP,LOWER_UP> mtu 1500 master br0 state forwarding priority 32 cost 100 \n02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\nDeleted 02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\ndev br0 port d1 grp 239.1.1.1 permanent vid 10\nDeleted dev br0 port d1 grp 239.1.1.1 permanent vid 10\nd1                20\n                    state disabled \nDeleted d1                20\n                    state disabled \nd2                500                \nDeleted d2                500                \n", groups: "0xfffffff7 []"}},
		{"positive: all prefixes each line with its banner", "monitor all",
			fakeMonSource{events: ev}, want{stdout: "[LINK]4: d1: <BROADCAST,UP,LOWER_UP> mtu 1500 master br0 state forwarding priority 32 cost 100 \n[LINK]Deleted 4: d1: <BROADCAST,UP,LOWER_UP> mtu 1500 master br0 state forwarding priority 32 cost 100 \n[NEIGH]02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\n[NEIGH]Deleted 02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\n[MDB]dev br0 port d1 grp 239.1.1.1 permanent vid 10\n[MDB]Deleted dev br0 port d1 grp 239.1.1.1 permanent vid 10\n[VLAN]d1                20\n                    state disabled \n[VLAN]Deleted d1                20\n                    state disabled \n[TUNNEL]d2                500                \n[TUNNEL]Deleted d2                500                \n", groups: "0xfffffff7 [33 35]"}},
		{"positive: link is RTNLGRP_LINK alone", "monitor link", fakeMonSource{}, want{groups: "0x1 []"}},
		{"positive: vlan binds no group and joins BRVLAN (B58)", "monitor vlan", fakeMonSource{}, want{groups: "0x0 [33]"}},
		{"positive: fdb mdb vni", "monitor fdb mdb vni", fakeMonSource{}, want{groups: "0x2000004 [35]"}},
		{"positive: all link is link's group with all's joins and banner (B60)", "monitor all link",
			fakeMonSource{events: ev[:1]}, want{stdout: "[LINK]4: d1: <BROADCAST,UP,LOWER_UP> mtu 1500 master br0 state forwarding priority 32 cost 100 \n", groups: "0x1 [33 35]"}},
		{"positive: link all is every group (B60)", "monitor link all", fakeMonSource{}, want{groups: "0xfffffff7 [33 35]"}},
		{"positive: a file of every object", "monitor file " + all, fakeMonSource{}, want{stdout: "4: d1: <BROADCAST,UP,LOWER_UP> mtu 1500 master br0 state forwarding priority 32 cost 100 \nDeleted 4: d1: <BROADCAST,UP,LOWER_UP> mtu 1500 master br0 state forwarding priority 32 cost 100 \n02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\nDeleted 02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\ndev br0 port d1 grp 239.1.1.1 permanent vid 10\nDeleted dev br0 port d1 grp 239.1.1.1 permanent vid 10\nd1                20\n                    state disabled \nDeleted d1                20\n                    state disabled \nd2                500                \nDeleted d2                500                \n"}},
		// Negative.
		{"negative: f is file and wants a name (B59)", "monitor f", fakeMonSource{}, want{stderr: "Command line is not complete. Try option \"help\"\n", rc: 255}},
		{"negative: a is not all (B59)", "monitor a", fakeMonSource{}, want{stderr: "Argument \"a\" is unknown, try \"bridge monitor help\".\n", rc: 255}},
		{"negative: vn is neither vlan nor vni (B59)", "monitor vn", fakeMonSource{}, want{stderr: "Argument \"vn\" is unknown, try \"bridge monitor help\".\n", rc: 255}},
		{"negative: fdbx", "monitor fdbx", fakeMonSource{}, want{stderr: "Argument \"fdbx\" is unknown, try \"bridge monitor help\".\n", rc: 255}},
		{"negative: help (B72)", "monitor help", fakeMonSource{}, want{stderr: "Usage: bridge monitor [file | link | fdb | mdb | vlan | vni | all]\n", rc: 255}},
		{"negative: h is help", "monitor h", fakeMonSource{}, want{stderr: "Usage: bridge monitor [file | link | fdb | mdb | vlan | vni | all]\n", rc: 255}},
		{"negative: file with no name", "monitor file", fakeMonSource{}, want{stderr: "Command line is not complete. Try option \"help\"\n", rc: 255}},
		{"negative: a missing file", "monitor file " + filepath.Join(dir, "nosuch"), fakeMonSource{}, want{stderr: "Cannot fopen: No such file or directory\n", rc: 255}},
		{"negative: the socket cannot open", "monitor", fakeMonSource{failOpen: true}, want{stderr: "Cannot open netlink socket: Protocol not supported\n", rc: 1}},
		{"negative: BRVLAN cannot be joined", "monitor vlan", fakeMonSource{failGroup: 33}, want{stderr: "Failed to add bridge vlan group to list\n", rc: 1}},
		{"negative: TUNNEL cannot be joined", "monitor vni", fakeMonSource{failGroup: 35}, want{stderr: "Failed to add bridge vni group to list\n", rc: 1}},
		// Boundary.
		{"boundary: an empty file", "monitor file " + empty, fakeMonSource{}, want{}},
		{"boundary: one record", "monitor file " + one, fakeMonSource{}, want{stdout: "02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\n"}},
		{"boundary: a record cut short", "monitor file " + trunc, fakeMonSource{}, want{stderr: "rtnl-from_file: truncated message\n", rc: 255}},
		{"boundary: a length under the header's", "monitor file " + bad, fakeMonSource{}, want{stderr: "!!!malformed message: len=8 @16\n", rc: 255}},
		// Corner.
		{"corner: file mode ignores the selectors (B65)", "monitor file " + one + " link", fakeMonSource{}, want{stdout: "02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\n"}},
		{"corner: -j prints text (B61)", "-j monitor file " + one, fakeMonSource{}, want{stdout: "02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\n"}},
		{"corner: -t stamps each record, and a TSTAMP prints (B75)", "-t monitor file " + odd, fakeMonSource{}, want{stdout: "Timestamp: Thu Dec  3 10:00:00 2026 0 usec\n7: mk0: <BROADCAST,UP,LOWER_UP> mtu 1500 \nTimestamp: Thu Jan  1 00:00:00 1970 7 us\n"}},
		{"corner: an AF_INET neighbor and a route dropped, an AF_UNSPEC link printed (B67, B73)",
			"monitor file " + odd, fakeMonSource{}, want{stdout: "7: mk0: <BROADCAST,UP,LOWER_UP> mtu 1500 \nTimestamp: Thu Jan  1 00:00:00 1970 7 us\n"}},
		{"corner: a show's dev filter applies to a later monitor (B69)",
			"-batch " + batch("fdb show dev d1", "monitor file "+twoPorts), fakeMonSource{fakeSource: fakeSource{replies: fdbShowD1}}, want{stdout: "02:00:00:00:00:01 vlan 10 master master br0 static\n"}},
		{"corner: all's banner outlives its line (B62)",
			"-batch " + batch("monitor file "+one+" all", "monitor file "+one), fakeMonSource{}, want{stdout: "[NEIGH]02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\n[NEIGH]02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\n"}},
		{"corner: monitor closes the batch's socket (B63)",
			"-batch " + batch("monitor file "+one, "vlan show"), fakeMonSource{}, want{stdout: "02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\n", stderr: "Cannot send dump request: Bad file descriptor\n", rc: 1}},
		{"corner: a show zeroes -t before a later monitor (B64)",
			"-t -batch " + batch("link show", "monitor file "+one), fakeMonSource{fakeSource: fakeSource{replies: linkShow}}, want{stdout: "4: d1: <BROADCAST,UP,LOWER_UP> mtu 1500 master br0 state forwarding priority 32 cost 100 \n02:00:00:00:00:01 dev d1 vlan 10 master master br0 static\n"}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			f := tc.mon
			if f.dump.Msgs == nil {
				f.dump = cache()
			}
			var stdout, stderr bytes.Buffer
			rc := run(config{src: &f}, strings.Fields(tc.args), &stdout, &stderr)
			got := want{stdout: stdout.String(), stderr: stderr.String(), rc: rc}
			if tc.expected.groups != "" {
				got.groups = fmt.Sprintf("%#x %v", f.groups, f.added)
			}
			if got != tc.expected {
				t.Errorf("\n got  %#v\n want %#v", got, tc.expected)
				t.Logf("GOT %q|%q|%d|%q", got.stdout, got.stderr, got.rc, got.groups)
			}
		})
	}
}

// FuzzGobridgeMonitorFile runs `bridge monitor file F` over arbitrary bytes,
// with up to two selector words: no panic, and only bridge's exit codes,
// 134 and 139 among them where bridge itself aborts or dies of SIGSEGV. Its
// first run found a vlan record whose entry has no
// BRIDGE_VLANDB_ENTRY_INFO: print_vlan_opts reads it through NULL (B20,
// reached through monitor file), kept as a seed.
//
// go test ./internal/gobridge/ -run '^$' -fuzz FuzzGobridgeMonitorFile -fuzztime 60s
func FuzzGobridgeMonitorFile(f *testing.F) {
	evs := monEvents()
	all := recs(evs...)
	for _, m := range evs {
		f.Add(rec(m), uint8(0))
	}
	f.Add(all, uint8(1))
	f.Add(all, uint8(7))
	f.Add([]byte{}, uint8(0))
	f.Add(cat(u32(0xffffffff), make([]byte, 12)), uint8(0))
	f.Add(rec(Msg{Type: 15, Body: u32(1)}), uint8(2))
	words := []string{"", "link", "fdb", "mdb", "vlan", "vni", "all", "link all"}
	dir := f.TempDir()
	f.Fuzz(func(t *testing.T, data []byte, sel uint8) {
		p := filepath.Join(dir, "f.bin")
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		args := append([]string{"monitor", "file", p}, strings.Fields(words[int(sel)%len(words)])...)
		src := &fakeMonSource{}
		var stdout, stderr bytes.Buffer
		switch rc := run(config{src: src}, args, &stdout, &stderr); rc {
		case 0, 1, 2, 255, 134, 139:
		default:
			t.Fatalf("rc %d; stderr %q", rc, stderr.String())
		}
	})
}
