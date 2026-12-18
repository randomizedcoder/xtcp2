package xtcpnl

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The rtx rows' oracle (workbench breadth W13,
// tools/nlcapgen/matrix_rtx.go), shaped like the nbnhx one: each row's
// requests, in the order ip sent them, are pinned as text, and every
// route request and reply must decode. The pins are the capture's side of
// the W13 leads in docs/netlink/upstream/iproute2-route-write.md and its
// kernel-*.md companions; where the lead is what the kernel kept, the
// row's readback (dump.out, or get.out for K1) is pinned too.

// rtxHops renders RTA_MULTIPATH: each hop as (#IF f=FLAGS h=HOPS ATTRS)
// for up to four hops, or n=N for more.
func rtxHops(b []byte) (string, error) {
	var hops []string
	for len(b) > 0 {
		if len(b) < unix.SizeofRtNexthop {
			return "", fmt.Errorf("rtnexthop: %d bytes left", len(b))
		}
		l := int(binary.LittleEndian.Uint16(b[0:2]))
		if l < unix.SizeofRtNexthop || l > len(b) {
			return "", fmt.Errorf("rtnh_len %d of %d", l, len(b))
		}
		s := fmt.Sprintf("#%d f=%#x h=%d", int32(binary.LittleEndian.Uint32(b[4:8])), b[2], b[3])
		attrs, err := linkaddrxAttrs(b[unix.SizeofRtNexthop:l], nil, nil, nil)
		if err != nil {
			return "", err
		}
		if attrs != "" {
			s += " " + attrs
		}
		hops = append(hops, "("+s+")")
		b = b[(l+unix.RTA_ALIGNTO-1)&^(unix.RTA_ALIGNTO-1):]
	}
	if len(hops) > 4 {
		return fmt.Sprintf("n=%d", len(hops)), nil
	}
	return strings.Join(hops, ""), nil
}

// rtxNest renders RTA_METRICS by its RTAX attributes and RTA_MULTIPATH
// by its hops.
func rtxNest(a uint16, v []byte) (string, error) {
	if a == unix.RTA_MULTIPATH {
		return rtxHops(v)
	}
	return linkaddrxAttrs(v, nil, nil, nil)
}

var rtxNests = map[uint16]bool{unix.RTA_METRICS: true, unix.RTA_MULTIPATH: true}

// wsRtxRequests is msgs' route socket requests as text, in order:
// "route TYPE FAM dl=DST_LEN sl=SRC_LEN t=TABLE p=PROTO s=SCOPE ty=TYPE
// rf=RTM_FLAGS nf=NLM_FLAGS ATTRS" for a NEWROUTE or DELROUTE (nf without
// NLM_F_REQUEST and NLM_F_ACK), and "getlink" or "getroute" for the
// lookups and dumps.
func wsRtxRequests(msgs []capturedNlMsg) ([]string, error) {
	var out []string
	for _, m := range msgs {
		if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST == 0 {
			continue
		}
		switch m.h.Type {
		case unix.RTM_GETLINK:
			out = append(out, "getlink")
		case unix.RTM_GETROUTE:
			out = append(out, "getroute")
		case unix.RTM_NEWROUTE, unix.RTM_DELROUTE:
			if len(m.body) < unix.SizeofRtMsg {
				return nil, fmt.Errorf("route body %d bytes", len(m.body))
			}
			if _, err := ParseNewRoute(m.body); err != nil {
				return nil, fmt.Errorf("route request: %w", err)
			}
			b := m.body
			t := "new"
			if m.h.Type == unix.RTM_DELROUTE {
				t = "del"
			}
			s := fmt.Sprintf("route %s %d dl=%d sl=%d t=%d p=%d s=%d ty=%d rf=%#x nf=%#x", t, b[0], b[1], b[2], b[4], b[5],
				b[6], b[7], binary.LittleEndian.Uint32(b[8:12]), m.h.Flags&^(unix.NLM_F_REQUEST|unix.NLM_F_ACK))
			attrs, err := linkaddrxAttrs(b[unix.SizeofRtMsg:], nil, rtxNests, rtxNest)
			if err != nil {
				return nil, err
			}
			if attrs != "" {
				s += " " + attrs
			}
			out = append(out, s)
		}
	}
	return out, nil
}

// rtxDumpErrno is the errno an NLMSG_DONE or NLMSG_ERROR reply in the
// readback's pcap carries, 0 for none.
func rtxDumpErrno(msgs []capturedNlMsg) int32 {
	for _, m := range msgs {
		if m.h.Flags&unix.NLM_F_REQUEST != 0 || len(m.body) < 4 {
			continue
		}
		if m.h.Type == unix.NLMSG_DONE || m.h.Type == unix.NLMSG_ERROR {
			if e := int32(binary.LittleEndian.Uint32(m.body[0:4])); e != 0 {
				return e
			}
		}
	}
	return 0
}

func TestWsRtxCorpus(t *testing.T) {
	tests := []struct {
		description string
		row         string
		expected    string // the requests, joined by " | "
		readback    string // a line the readback must hold, or ""
	}{
		// RTA_*: DST 1, SRC 2, OIF 4, GATEWAY 5, PRIORITY 6, METRICS 8 (RTAX_LOCK 1,
		// MTU 2, WINDOW 3, RTTVAR 5, SSTHRESH 6, ADVMSS 8, REORDERING 9,
		// FEATURES 12), MULTIPATH 9, FLOW 11, TABLE 15, PREF 20, EXPIRES 23,
		// TTL_PROPAGATE 26, NH_ID 30. nf 0x600 is CREATE|EXCL (add), 0x400
		// CREATE (prepend), 0xc00 CREATE|APPEND, 0x200 EXCL alone (test); rf
		// 0x4 is RTNH_F_ONLINK. Types: 1 unicast, 2 local, 7 unreachable, 10 nat.
		{"positive: IPv4 per-hop onlink (K7)", "k7-onlink-hop-v4",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1=c6336400 9{(#3 f=0x4 h=0 5=cb007101)(#3 f=0x4 h=0 5=cb007102)}", "nexthop via 203.0.113.2 dev d0 weight 1 onlink"},
		{"positive: IPv4 prepend adds a separate route (K9)", "k9-prepend-v4",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x400 1=c6336400 5=c0000202 4=03000000", "198.51.100.0/24 via 192.0.2.2 dev d0"},
		{"positive: lock and 29 window metrics fit in mxbuf (RT3)", "rt3-mx-window-29",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000 8{2=78050000 " + strings.Repeat("3=01000000 ", 28) + "3=01000000 1=04000000}", "mtu lock 1400 window 1"},
		{"positive: table 10 then table 1000 lands in 1000 (RT4)", "rt4-table-10-1000",
			"getlink | route new 2 dl=24 sl=0 t=0 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 15=e8030000 4=03000000", "198.51.100.0/24 dev d0 table 1000"},
		{"negative: IPv4 nat is refused for its scope (K11)", "k11-nat-v4",
			"getlink | route new 2 dl=32 sl=0 t=255 p=3 s=254 ty=10 rf=0x0 nf=0x600 1=c6336405 4=03000000", ""},
		{"negative: IPv4 test of a missing route is ENOENT (K3, RT18)", "k3-test-v4",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x200 1=c6336400 4=03000000", ""},
		{"negative: IPv4 drops a top-level onlink from the hops (K7)", "k7-onlink-mp-v4",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=0 ty=1 rf=0x4 nf=0x600 1=c6336400 9{(#3 f=0x0 h=0 5=cb007101)(#3 f=0x0 h=0 5=cb007102)}", ""},
		{"negative: IPv6 refuses device-only hops without a via (K8)", "k8-devonly-v6",
			"getlink | getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1[16] 9{(#3 f=0x0 h=0)(#4 f=0x0 h=0)}", ""},
		{"negative: IPv4 checks the top-level via against the first hop (K8)", "k8-via-devhop-v4",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1=c6336400 5=c0000201 9{(#3 f=0x0 h=0)}", ""},
		{"negative: a missing top-level device exits 1 (RT10)", "rt10-dev-missing",
			"getlink", ""},
		{"negative: a missing hop device exits 255 (RT10)", "rt10-nh-dev-missing",
			"getlink", ""},
		{"negative: a second via is refused (RT11)", "rt11-via-dup",
			"", ""},
		{"negative: the usage's pervasive is refused (RT13)", "rt13-pervasive",
			"", ""},
		{"negative: quickack 2 is refused by ip (RT17)", "rt17-quickack-2",
			"", ""},
		{"negative: 256 via hops fail the per-hop rta_addattr_l (RT2)", "rt2-via-256",
			"getlink", ""},
		{"negative: IPv6 nhid 0 next to dev is refused (RT5, K2)", "rt5-nhid0-v6",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1[16] 30=00000000 4=03000000", ""},
		{"negative: features as the last word prints (null) (RT6)", "rt6-features-last",
			"", ""},
		{"negative: prefe falls through to the prefix parser (RT7)", "rt7-prefe",
			"", ""},
		{"negative: a numeric type is garbage (RT9)", "rt9-type-numeric",
			"", ""},
		{"boundary: pref 2 (INVALID) becomes medium (K5)", "k5-pref-2",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1[16] 20=02 4=03000000", "2001:db8:2::/64 dev d0 table main proto boot scope global metric 1024 pref medium"},
		{"boundary: advmss 70000 is clamped to 65495 (K6)", "k6-advmss-70000",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000 8{8=70110100}", "advmss 65495"},
		{"boundary: mtu 100000 is clamped to 65520 (K6)", "k6-mtu-100000",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000 8{2=a0860100}", "198.51.100.0/24 dev d0 table main proto boot scope link mtu 65520"},
		{"boundary: IPv6 mtu 100000 is clamped to 65520 (K6)", "k6-mtu-v6",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1[16] 4=03000000 8{2=a0860100}", "metric 1024 mtu 65520 pref medium"},
		{"boundary: 507 bare hops fit in the 4096-byte buffer (RT1)", "rt1-nh-507",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1=c6336400 9{n=507}", ""},
		{"boundary: 508 bare hops pass the buffer and addattr_l refuses (RT1)", "rt1-nh-508",
			"getlink", ""},
		{"boundary: pref 7 becomes medium (RT14, K5)", "rt14-pref-7",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1[16] 20=07 4=03000000", "metric 1024 pref medium"},
		{"boundary: 253 via hops fit (RT2)", "rt2-via-253",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1=c6336400 9{n=253}", ""},
		{"boundary: 254 via hops reach the final addattr_l bound (RT2)", "rt2-via-254",
			"getlink", ""},
		{"corner: an IPv4 from is accepted and dropped, so the route matches every source (K1)", "k1-from-v4",
			"getlink | route new 2 dl=24 sl=24 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 2=cb007100 4=03000000", "get:198.51.100.1 from 192.0.2.10 dev d0"},
		{"corner: an IPv6 duplicate append clears expires, then EEXIST (K10)", "k10-append-dup-expires",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0xc00 1[16] 5[16] 4=03000000", "2001:db8:2::/64 via 2001:db8:1::1 dev d0 table main proto boot scope global metric 1024 pref medium"},
		{"corner: IPv6 nat is added and forwards like unicast (K11)", "k11-nat-v6",
			"getlink | route new 10 dl=128 sl=0 t=255 p=3 s=0 ty=10 rf=0x0 nf=0x600 1[16] 4=03000000", "nat 2001:db8:2::5 dev d0 table local"},
		{"corner: IPv6 test of a missing route creates it (K3, RT18)", "k3-test-v6",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x200 1[16] 4=03000000", "unicast 2001:db8:2::/64 dev d0 table main"},
		{"corner: IPv4 accepts expires, pref and ttl-propagate and drops them (K4)", "k4-v4-expires-pref",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 23=0a000000 20=01 26=00 4=03000000", "unicast 198.51.100.0/24 dev d0 table main proto boot scope link \n"},
		{"corner: IPv6 keeps a top-level onlink for every hop (K7)", "k7-onlink-mp-v6",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x4 nf=0x600 1[16] 9{(#3 f=0x0 h=0 5[16])(#3 f=0x0 h=0 5[16])}", "nexthop via 2001:db8:3::2 dev d0 weight 1 onlink"},
		{"corner: IPv6 gives the top-level via to a device-only hop (K8)", "k8-via-devhop-v6",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1[16] 5[16] 9{(#3 f=0x0 h=0)}", "2001:db8:2::/64 via 2001:db8:1::2 dev d0 table main"},
		{"corner: IPv6 gives the top-level via to the hop without one (K8)", "k8-via-mp-v6",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1[16] 5[16] 9{(#3 f=0x0 h=0)(#3 f=0x0 h=0 5[16])}", "nexthop via 2001:db8:1::2 dev d0 weight 1"},
		{"corner: IPv6 prepend joins the route as a sibling (K9)", "k9-prepend-v6",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x400 1[16] 5[16] 4=03000000", "nexthop via 2001:db8:1::1 dev d0 weight 1 \n\tnexthop via 2001:db8:1::2 dev d0 weight 1"},
		{"corner: IPv6 drops realm (K extra)", "kx-v6-realm",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1[16] 11=05000000 4=03000000", "2001:db8:2::/64 dev d0 table main proto boot scope global metric 1024 pref medium"},
		{"corner: IPv6 drops scope link (K extra)", "kx-v6-scope-link",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1[16] 4=03000000", "2001:db8:2::/64 dev d0 table main proto boot scope global metric 1024 pref medium"},
		{"corner: 512 bare hops write past the stack buffer and ip aborts (RT1)", "rt1-nh-512",
			"getlink", ""},
		{"corner: a repeated dev is last-wins (RT11)", "rt11-dev-dup",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000", "198.51.100.0/24 dev d0 table main"},
		{"corner: a second features drops the first (RT12)", "rt12-features-dup",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000 8{12=01000000 12=10000000}", "scope link features tcp_usec_ts \n"},
		{"corner: mtu lock 1400 mtu 1300 keeps the lock on 1300 (RT12)", "rt12-mtu-lock-dup",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000 8{2=78050000 2=14050000 1=04000000}", "scope link mtu lock 1300 \n"},
		{"corner: table 0 sends a local route to main (RT15)", "rt15-local-table0",
			"getlink | route new 2 dl=32 sl=0 t=0 p=3 s=254 ty=2 rf=0x0 nf=0x600 1=c6336405 4=03000000", "local 198.51.100.5 dev d0 table main"},
		{"corner: a 250-character congctl passes mxbuf (RT3)", "rt3-mx-congctl-long",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000 8{2=78050000 1=04000000}", "scope link mtu lock 1400 \n"},
		{"corner: 31 window metrics pass mxbuf; the lock is dropped and ip exits 0 (RT3)", "rt3-mx-window-31",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000 8{2=78050000 " + strings.Repeat("3=01000000 ", 29) + "3=01000000}", "scope link mtu 1400 window 1"},
		{"corner: table 1000 then table 10 lands in 1000 (RT4)", "rt4-table-1000-10",
			"getlink | route new 2 dl=24 sl=0 t=10 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 15=e8030000 4=03000000", "198.51.100.0/24 dev d0 table 1000"},
		{"corner: IPv4 nhid 0 is read as no nhid (RT5, K2)", "rt5-nhid0-v4",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 30=00000000 4=03000000", "198.51.100.0/24 dev d0 table main proto boot scope link"},
		{"corner: pre is the RA preference (RT7)", "rt7-pre-v6",
			"getlink | route new 10 dl=64 sl=0 t=254 p=3 s=0 ty=1 rf=0x0 nf=0x600 1[16] 20=01 4=03000000", "pref high"},
		{"corner: preference is the metric (RT7)", "rt7-preference",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 6=05000000 4=03000000", "scope link metric 5"},
		{"corner: r matches reordering (RT8)", "rt8-r",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000 8{9=03000000}", "reordering 3"},
		{"corner: rt matches rttvar (RT8)", "rt8-rt",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000 8{5=0a000000}", "rttvar 2ms"},
		{"corner: s matches ssthresh (RT8)", "rt8-s",
			"getlink | route new 2 dl=24 sl=0 t=254 p=3 s=253 ty=1 rf=0x0 nf=0x600 1=c6336400 4=03000000 8{6=07000000}", "ssthresh 7"},
		{"corner: un is unreachable, not unicast (RT9)", "rt9-un",
			"route new 2 dl=24 sl=0 t=254 p=3 s=0 ty=7 rf=0x0 nf=0x600 1=c6336400", "unreachable 198.51.100.0/24 table main"},
	}
	root := filepath.Join("testdata", "7_3_1", "ws", "rtx")
	if d := os.Getenv("RTX_DUMP"); d != "" {
		dirs, _ := filepath.Glob(filepath.Join(d, "*"))
		for _, dir := range dirs {
			reqs, err := wsRtxRequests(pcapNlMsgs(t, filepath.Join(dir, "ip.pcap")))
			t.Logf("%s: %q %v", filepath.Base(dir), strings.Join(reqs, " | "), err)
		}
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			msgs := pcapNlMsgs(t, filepath.Join(root, tc.row, "ip.pcap"))
			reqs, err := wsRtxRequests(msgs)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(reqs, " | "); got != tc.expected {
				t.Errorf("requests\n got %q\nwant %q", got, tc.expected)
			}
			for _, m := range msgs {
				if m.proto == unix.NETLINK_ROUTE && m.h.Flags&unix.NLM_F_REQUEST == 0 && m.h.Type == unix.RTM_NEWROUTE {
					if _, err := ParseNewRoute(m.body); err != nil {
						t.Errorf("route reply: %v", err)
					}
				}
			}
			if tc.readback == "" {
				return
			}
			file := "dump.out"
			if strings.HasPrefix(tc.readback, "get:") {
				file = "get.out"
			}
			out, err := os.ReadFile(filepath.Join(root, tc.row, file))
			if err != nil {
				t.Fatal(err)
			}
			if want := strings.TrimPrefix(tc.readback, "get:"); !strings.Contains(string(out), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		})
	}
	dumps := []struct {
		description string
		row         string
		expected    string // the readback's dump errno and line count
	}{
		{"positive: an ordinary route lists", "rt4-table-10-1000", "0"},
		{"corner: the 507-hop route ends the dump with EMSGSIZE (K12)", "rt1-nh-507", "-90 1"},
		{"corner: the 253-via-hop route ends the dump with EMSGSIZE (K12)", "rt2-via-253", "-90 1"},
		{"negative: 508 hops were never added, so the dump is whole", "rt1-nh-508", "0"},
	}
	for _, tc := range dumps {
		t.Run(tc.description, func(t *testing.T) {
			e := rtxDumpErrno(pcapNlMsgs(t, filepath.Join(root, tc.row, "netlink_route_dump.pcap")))
			got := fmt.Sprint(e)
			if e != 0 {
				out, err := os.ReadFile(filepath.Join(root, tc.row, "dump.out"))
				if err != nil {
					t.Fatal(err)
				}
				got += fmt.Sprintf(" %d", strings.Count(string(out), "\n"))
			}
			if got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	t.Run("corner: the table covers every rtx row", func(t *testing.T) {
		dirs, err := filepath.Glob(filepath.Join(root, "*", "cmd.json"))
		if err != nil {
			t.Fatal(err)
		}
		if len(dirs) != len(tests) {
			t.Errorf("%d rows on disk, %d in the table", len(dirs), len(tests))
		}
	})
}
