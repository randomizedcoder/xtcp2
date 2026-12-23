package xtcpnl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The fibx rows' oracle (workbench breadth W15,
// tools/nlcapgen/matrix_fibx.go), shaped like the nbnhx and rtx ones: each
// row's requests are pinned as text, and every nexthop and route reply must
// decode. The pins are the capture's side of the W15 leads in
// docs/netlink/upstream/iproute2-fib-selftest-write.md and
// kernel-nexthop-res-timer-u32.md; where the lead is what the kernel kept,
// the row's readback (dump.out) is pinned too.

// wsFibxRequests is the nexthop rows' requests in wsNbnhxRequests' form
// and the route rows' in wsRtxRequests'.
func wsFibxRequests(row string, msgs []capturedNlMsg) ([]string, error) {
	if strings.HasPrefix(row, "fx4-") || strings.HasPrefix(row, "fx5-") {
		return wsRtxRequests(msgs)
	}
	return wsNbnhxRequests(msgs)
}

func TestWsFibxCorpus(t *testing.T) {
	tests := []struct {
		description string
		row         string
		expected    string // the requests, joined by " | "
		readback    string // a line the readback must hold, or ""
	}{
		// NHA_*: ID 1, GROUP 2 (two 8-byte members), GROUP_TYPE 3 (0 mpath, 1 resilient),
		// HW_STATS_ENABLE 16, RES_GROUP 12 {BUCKETS 1, IDLE_TIMER 2,
		// UNBALANCED_TIMER 3}. The timers are seconds times 100 (clock_t).
		// Route nf: 0x600 CREATE|EXCL (add), 0x400 CREATE (prepend), 0xc00
		// CREATE|APPEND (append), 0x200 EXCL (test), 0x100 REPLACE (change).
		{"positive: the buckets-only request is one BUCKETS in the nest (FX3)", "fx3-res-buckets-only",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 12{1=0800} 3=0100", "buckets 8 idle_timer 120 "},
		{"boundary: idle_timer 42949671 is sent as 4294967100 (FX2)", "fx2-idle-max",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 12{1=0800 2=3cffffff} 3=0100", ""},
		{"corner: the kernel keeps the timer in u32 jiffies and reads back 4294965 s (KF4, FX6)", "fx2-idle-max",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 12{1=0800 2=3cffffff} 3=0100",
			"idle_timer 4.29497e+06 "},
		{"corner: the unbalanced timer wraps the same way (KF4)", "fx2-unbal-max",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 12{1=0800 3=3cffffff} 3=0100",
			"unbalanced_timer 4.29497e+06 "},
		{"boundary: idle_timer 0 is sent and kept (FX2)", "fx2-idle-0",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 12{1=0800 2=00000000} 3=0100", "idle_timer 0 "},
		{"negative: idle_timer at UINT32_MAX/100 is refused, nothing sent (FX2)", "fx2-idle-over", "", ""},
		{"negative: a bare type resilient sends no nest (FX3)", "fx3-res-bare",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 3=0100", ""},
		{"corner: type resilient before hw_stats sends an empty nest (FX3)", "fx3-res-empty-nest",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 12{} 3=0100 16=00000000", ""},
		{"positive: a bare replace keeps the buckets and the idle timer (FX3)", "fx3-replace-bare",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 3=0100", "buckets 8 idle_timer 30 "},
		{"corner: duplicate buckets are both in the nest, 16 kept (FX1)", "fx1-res-buckets-dup",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 12{1=0800 1=1000} 3=0100", "buckets 16 "},
		{"corner: duplicate idle timers, 10 s kept (FX1)", "fx1-res-idle-dup",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 12{1=0800 2=f4010000 2=e8030000} 3=0100",
			"idle_timer 10 "},
		{"negative: type resilient then mpath sends two GROUP_TYPE, the last wins (FX1)", "fx1-type-res-mpath",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 12{1=0800} 3=0100 3=0000", ""},
		{"corner: type mpath then resilient makes a resilient group (FX1)", "fx1-type-mpath-res",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 3=0000 12{1=0800} 3=0100", "type resilient buckets 8 "},
		{"boundary: buckets 65535 (KF1)", "kf1-buckets-65535",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 12{1=ffff} 3=0100", "buckets 65535 "},
		{"negative: a replace with another bucket count is sent and refused (KF2)", "kf2-buckets-change",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16] 12{1=1000} 3=0100", "buckets 8 "},
		{"negative: an mpath replace of a resilient group (KF2)", "kf2-res-to-mpath",
			"nh new 0 p=0 f=0x0 1=0a000000 2[16]", "type resilient buckets 8 "},
		{"negative: idle_timer after type mpath is refused by ip (KF3)", "kf3-idle-on-mpath", "", ""},
		{"positive: a is add (FX4)", "fx4-route-a",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000", ""},
		{"corner: t is test, EXCL alone (FX4)", "fx4-route-t-missing",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x200 1=c6336400 4=03000000", ""},
		{"corner: p is prepend, CREATE alone (FX4)", "fx4-route-p",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x400 1=c6336400 4=03000000", ""},
		{"corner: ap is append (FX4)", "fx4-route-ap",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0xc00 1=c6336400 4=03000000", ""},
		{"negative: c is change, REPLACE alone (FX4)", "fx4-route-c-missing",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x100 1=c6336400 4=03000000", ""},
		{"corner: an IPv4 prepend lands ahead of the first route (FX5)", "fx5-prepend-v4",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x400 1=c6336400 5=c0000202 4=03000000",
			"198.51.100.0/24 via 192.0.2.2 dev d0 \n198.51.100.0/24 via 192.0.2.1 dev d0"},
	}
	root := filepath.Join("testdata", "7_3_1", "ws", "fibx")
	// The tree is opened as a root, so a row id cannot reach outside it.
	tree, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tree.Close(); err != nil {
			t.Error(err)
		}
	})
	if os.Getenv("FIBX_DUMP") != "" {
		dirs, _ := filepath.Glob(filepath.Join(root, "*"))
		for _, d := range dirs {
			reqs, err := wsFibxRequests(filepath.Base(d), pcapNlMsgs(t, filepath.Join(d, "ip.pcap")))
			t.Logf("%s: %q %v", filepath.Base(d), strings.Join(reqs, " | "), err)
		}
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			msgs := pcapNlMsgs(t, filepath.Join(root, tc.row, "ip.pcap"))
			reqs, err := wsFibxRequests(tc.row, msgs)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(reqs, " | "); got != tc.expected {
				t.Errorf("requests\n got %q\nexpected %q", got, tc.expected)
			}
			for _, m := range msgs {
				if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST != 0 {
					continue
				}
				switch m.h.Type {
				case unix.RTM_NEWNEXTHOP:
					if _, err := ParseNewNexthop(m.body); err != nil {
						t.Errorf("nexthop reply: %v", err)
					}
				case unix.RTM_NEWROUTE:
					if _, err := ParseNewRoute(m.body); err != nil {
						t.Errorf("route reply: %v", err)
					}
				}
			}
			if tc.readback == "" {
				return
			}
			dump, err := tree.ReadFile(filepath.Join(tc.row, "dump.out"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(dump), tc.readback) {
				t.Errorf("dump.out lacks %q", tc.readback)
			}
		})
	}
}
