package xtcpnl

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// brEvent is one bridge monitor event: a header and its body.
type brEvent struct {
	h    NlMsgHdr
	body []byte
}

// brMonEvents picks the kernel's bridge-object messages out of a capture:
// a type accept_msg prints (BrEventKind), sent by the kernel (no
// NLM_F_REQUEST) and not part of a dump (no NLM_F_MULTI). A lookup's
// RTM_NEWLINK answer is among them; it decodes as any link does.
func brMonEvents(msgs []capturedNlMsg) []brEvent {
	var out []brEvent
	for _, m := range msgs {
		obj, _ := BrEventKind(m.h.Type)
		if m.proto != unix.NETLINK_ROUTE || obj == BrObjNone || obj == BrObjTstamp ||
			m.h.Flags&(unix.NLM_F_REQUEST|unix.NLM_F_MULTI) != 0 {
			continue
		}
		out = append(out, brEvent{m.h, m.body})
	}
	return out
}

// brMonFileRecs walks an rtnl_from_file record file.
func brMonFileRecs(t testing.TB, path string) []brEvent {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []brEvent
	for len(b) >= NlMsgHdrSizeCst {
		var h NlMsgHdr
		if _, err := DeserializeNlMsgHdr(b, &h); err != nil {
			t.Fatal(err)
		}
		l := int(h.Len)
		if l < NlMsgHdrSizeCst || l > len(b) {
			t.Fatalf("%s: record of %d bytes in %d", path, l, len(b))
		}
		out = append(out, brEvent{h, b[NlMsgHdrSizeCst:l]})
		b = b[min((l+3)&^3, len(b)):]
	}
	return out
}

// brEventDecode decodes an event with the parser bridge's printer leans on:
// ParseBridgeLink for an AF_BRIDGE link and ParseNewLink for any other,
// ParseNeigh, ParseMdbDumpRouters, ParseBrVlan and ParseTunnelMsg. A
// TSTAMP is two u32s.
func brEventDecode(typ uint16, body []byte) error {
	obj, _ := BrEventKind(typ)
	var err error
	switch obj {
	case BrObjNone:
	case BrObjLink:
		if len(body) > 0 && body[0] == unix.AF_BRIDGE {
			_, err = ParseBridgeLink(body)
		} else {
			_, err = ParseNewLink(body)
		}
	case BrObjNeigh:
		_, err = ParseNeigh(body)
	case BrObjMdb:
		_, err = ParseMdbDumpRouters(body)
	case BrObjVlan:
		_, err = ParseBrVlan(body)
	case BrObjTunnel:
		_, err = ParseTunnelMsg(body)
	case BrObjTstamp:
		if len(body) != 8 {
			err = fmt.Errorf("TSTAMP body of %d bytes, want 8", len(body))
		}
	}
	return err
}

// TestWsBrMonitor decodes every event in the brmonitor captures (gobridge
// 25P), live and in the record files, and pins what they show of the
// kernel: K11, K12, K13, K14, K15, K16, K17 and B76's missing STATE.
//
// go test ./pkg/xtcpnl/ -run TestWsBrMonitor
func TestWsBrMonitor(t *testing.T) {
	dir := filepath.Join("testdata", "7_3_1", "ws", "brmonitor")
	rows, err := filepath.Glob(filepath.Join(dir, "*", "cmd.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 44 {
		t.Fatalf("%d brmonitor rows, want 44", len(rows))
	}
	seen := map[string]int{}
	events := map[string][]brEvent{}
	files := map[string][]brEvent{}
	for _, cj := range rows {
		rd := filepath.Dir(cj)
		id := filepath.Base(rd)
		evs := brMonEvents(pcapNlMsgs(t, filepath.Join(rd, "ip.pcap")))
		if _, err := os.Stat(filepath.Join(rd, "m.bin")); err == nil && strings.HasPrefix(id, "ec") {
			files[id] = brMonFileRecs(t, filepath.Join(rd, "m.bin"))
			evs = append(evs, files[id]...)
		}
		events[id] = evs
		for i, e := range evs {
			obj, del := BrEventKind(e.h.Type)
			if obj == BrObjNone {
				continue
			}
			if err := brEventDecode(e.h.Type, e.body); err != nil {
				t.Errorf("%s event %d (type %d): %v", id, i, e.h.Type, err)
			}
			seen[fmt.Sprintf("%s del=%t", obj, del)]++
		}
	}

	evOf := func(id string, typ uint16) []brEvent {
		var out []brEvent
		for _, e := range events[id] {
			if e.h.Type == typ {
				out = append(out, e)
			}
		}
		return out
	}
	tests := []struct {
		description string
		check       func() error
		expected    string // "" for no problem
	}{
		{"positive: NEW and DEL of all five objects decode", func() error {
			var errs []error
			for _, o := range []BrObj{BrObjLink, BrObjNeigh, BrObjMdb, BrObjVlan, BrObjTunnel} {
				for _, del := range []bool{false, true} {
					if seen[fmt.Sprintf("%s del=%t", o, del)] == 0 {
						errs = append(errs, fmt.Errorf("no %s event with del=%t", o, del))
					}
				}
			}
			return errors.Join(errs...)
		}, ""},
		{"positive: K12, a vlan range add is one RTM_NEWVLAN with vid 30 and range 32 (ec-005)", func() error {
			for _, e := range evOf("ec-005", unix.RTM_NEWVLAN) {
				v, err := ParseBrVlan(e.body)
				if err != nil {
					return err
				}
				for _, en := range v.Entries {
					if en.HasRange {
						if en.Vid != 30 || en.Range != 32 {
							return fmt.Errorf("range %d-%d, want 30-32", en.Vid, en.Range)
						}
						return nil
					}
				}
			}
			return errors.New("no range entry")
		}, ""},
		{"positive: K13, a vni range add is one RTM_NEWTUNNEL per VNI, 600 to 602 (ec-006)", func() error {
			var vnis []uint32
			for _, e := range evOf("ec-006", unix.RTM_NEWTUNNEL) {
				tm, err := ParseTunnelMsg(e.body)
				if err != nil {
					return err
				}
				for _, en := range tm.Entries {
					st, _ := en.Attrs.U32(VxlanVnifilterEntryStart)
					if st >= 600 && st <= 602 {
						if en.Attrs.Has(VxlanVnifilterEntryEnd) {
							return fmt.Errorf("vni %d event has an END", st)
						}
						vnis = append(vnis, st)
					}
				}
			}
			if fmt.Sprint(vnis) != "[600 601 602]" {
				return fmt.Errorf("vnis %v, want [600 601 602]", vnis)
			}
			return nil
		}, ""},
		{"positive: K17, a vlan add notifies the port's local fdb entry before its RTM_NEWLINK (ec-008)", func() error {
			for i, e := range events["ec-008"] {
				if e.h.Type != unix.RTM_NEWNEIGH {
					continue
				}
				n, err := ParseNeigh(e.body)
				if err != nil {
					return err
				}
				if n.Vlan != 20 || !bytes.Equal(n.LLAddr, []byte{2, 0, 0, 0, 1, 1}) {
					continue
				}
				for _, l := range events["ec-008"][i+1:] {
					if l.h.Type == unix.RTM_NEWLINK && l.body[0] == unix.AF_BRIDGE {
						return nil
					}
				}
				return errors.New("no RTM_NEWLINK AF_BRIDGE after the fdb entry")
			}
			return errors.New("no fdb event for 02:00:00:00:01:01 vlan 20")
		}, ""},
		{"positive: K15, the AF_INET neighbour arrives and decodes (ec-002)", func() error {
			for _, e := range evOf("ec-002", unix.RTM_NEWNEIGH) {
				n, err := ParseNeigh(e.body)
				if err != nil {
					return err
				}
				if n.Family == unix.AF_INET {
					return nil
				}
			}
			return errors.New("no AF_INET neighbour event")
		}, ""},
		{"negative: K16, an fdb replace sends no RTM_DELNEIGH for the old port (ec-002)", func() error {
			var dels []int32
			for _, e := range evOf("ec-002", unix.RTM_DELNEIGH) {
				n, err := ParseNeigh(e.body)
				if err != nil {
					return err
				}
				dels = append(dels, n.Ifindex)
			}
			if fmt.Sprint(dels) != "[5]" {
				return fmt.Errorf("deletes on %v, want only the explicit one on d2 (5)", dels)
			}
			return nil
		}, ""},
		{"negative: K14, the router notification's port has no timer and no type (ec-004)", func() error {
			for _, e := range evOf("ec-004", unix.RTM_NEWMDB) {
				d, err := ParseMdbDumpRouters(e.body)
				if err != nil {
					return err
				}
				if !d.HasRouter {
					continue
				}
				if len(d.Routers) != 1 || d.Routers[0].Ifindex != 5 || d.Routers[0].HasTimer || d.Routers[0].HasType {
					return fmt.Errorf("routers %+v, want d2 (5) alone", d.Routers)
				}
				return nil
			}
			return errors.New("no router notification")
		}, ""},
		{"negative: B76, the RTM_DELVLAN entry carries no STATE (ec-005)", func() error {
			d := evOf("ec-005", unix.RTM_DELVLAN)
			if len(d) != 1 {
				return fmt.Errorf("%d RTM_DELVLAN, want 1", len(d))
			}
			v, err := ParseBrVlan(d[0].body)
			if err != nil {
				return err
			}
			if len(v.Entries) != 1 || !v.Entries[0].HasInfo || v.Entries[0].HasState || v.Entries[0].Vid != 20 {
				return fmt.Errorf("entries %+v, want vid 20 with no STATE", v.Entries)
			}
			return nil
		}, ""},
		{"boundary: the empty and one-record files (ec-026, ec-025)", func() error {
			if n, m := len(files["ec-026"]), len(files["ec-025"]); n != 0 || m != 1 {
				return fmt.Errorf("%d and %d records, want 0 and 1", n, m)
			}
			return nil
		}, ""},
		{"corner: K11, a port add is two AF_UNSPEC then three AF_BRIDGE RTM_NEWLINKs for d3, the last two equal (ec-001)", func() error {
			var fams []byte
			var bridge [][]byte
			for _, e := range evOf("ec-001", unix.RTM_NEWLINK) {
				if len(e.body) < 8 || e.body[4] != 6 || len(e.body) < 100 {
					continue // not d3, or a lookup's short answer
				}
				fams = append(fams, e.body[0])
				if e.body[0] == unix.AF_BRIDGE {
					bridge = append(bridge, e.body)
				}
				if len(fams) == 5 {
					break
				}
			}
			if !bytes.Equal(fams, []byte{0, 0, 7, 7, 7}) {
				return fmt.Errorf("families %v, want [0 0 7 7 7]", fams)
			}
			if !bytes.Equal(bridge[1], bridge[2]) || bytes.Equal(bridge[0], bridge[1]) {
				return errors.New("want the second and third AF_BRIDGE equal and the first different")
			}
			return nil
		}, ""},
		{"corner: the event file is 19 records, every NEW and DEL type, a TSTAMP and an RTM_NEWROUTE (ec-019)", func() error {
			recs := files["ec-019"]
			types := map[uint16]bool{}
			for _, r := range recs {
				types[r.h.Type] = true
			}
			if len(recs) != 19 || !types[nlmsgTstampCst] || !types[unix.RTM_NEWROUTE] || !types[unix.RTM_DELTUNNEL] || !types[unix.RTM_DELMDB] {
				return fmt.Errorf("%d records, types %v", len(recs), types)
			}
			return nil
		}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			err := tc.check()
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	t.Logf("events %v", seen)
}

// BenchmarkWsBrMonitor decodes every bridge event of the brmonitor corpus
// per iteration, the ec rows' record files included.
//
// go test ./pkg/xtcpnl/ -run '^$' -bench WsBrMonitor -benchmem
func BenchmarkWsBrMonitor(b *testing.B) {
	dirs, err := filepath.Glob(filepath.Join("testdata", "7_3_1", "ws", "brmonitor", "*"))
	if err != nil {
		b.Fatal(err)
	}
	all := make([]brEvent, 0, 512)
	for _, d := range dirs {
		all = append(all, brMonEvents(pcapNlMsgs(b, filepath.Join(d, "ip.pcap")))...)
		// The ng rows' files are the truncated and malformed ones.
		if _, err := os.Stat(filepath.Join(d, "m.bin")); err == nil && strings.HasPrefix(filepath.Base(d), "ec") {
			all = append(all, brMonFileRecs(b, filepath.Join(d, "m.bin"))...)
		}
	}
	evs := make([]brEvent, 0, len(all))
	for _, e := range all {
		if o, _ := BrEventKind(e.h.Type); o != BrObjNone {
			evs = append(evs, e)
		}
	}
	if len(evs) == 0 {
		b.Fatal("no events")
	}
	var n int
	for _, e := range evs {
		n += len(e.body)
	}
	b.ReportAllocs()
	b.SetBytes(int64(n))
	for b.Loop() {
		for _, e := range evs {
			if err := brEventDecode(e.h.Type, e.body); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(len(evs)), "ns/msg")
}

// BenchmarkBrEventKind is the dispatch alone.
func BenchmarkBrEventKind(b *testing.B) {
	types := []uint16{unix.RTM_NEWLINK, unix.RTM_DELNEIGH, unix.RTM_NEWMDB, unix.RTM_GETVLAN, unix.RTM_NEWROUTE, nlmsgTstampCst}
	var n int
	for b.Loop() {
		for _, typ := range types {
			if o, _ := BrEventKind(typ); o != BrObjNone {
				n++
			}
		}
	}
	if n == 0 {
		b.Fatal("no events")
	}
}
