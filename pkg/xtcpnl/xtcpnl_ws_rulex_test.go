package xtcpnl

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// The rulex rows' oracle (workbench breadth W14,
// tools/nlcapgen/matrix_rulex.go), shaped like the rtx one: each row's
// requests are pinned as text, and every rule request and reply must
// decode. The pins are the capture's side of the W14 leads in
// docs/netlink/upstream/iproute2-rule-write.md and its kernel-fib*-rule-*.md
// companions; where the lead is what the kernel kept, the row's readback
// (dump.out) is pinned too.

// wsRulexRequests is msgs' route socket requests as text, in order:
// "rule TYPE FAM dl=DST_LEN sl=SRC_LEN tos=TOS t=TABLE a=ACTION f=FLAGS
// nf=NLM_FLAGS ATTRS" for a NEWRULE or DELRULE (nf without NLM_F_REQUEST
// and NLM_F_ACK), and "getlink" for a lookup.
func wsRulexRequests(msgs []capturedNlMsg) ([]string, error) {
	var out []string
	for _, m := range msgs {
		if m.proto != unix.NETLINK_ROUTE || m.h.Flags&unix.NLM_F_REQUEST == 0 {
			continue
		}
		switch m.h.Type {
		case unix.RTM_GETLINK:
			out = append(out, "getlink")
		case unix.RTM_NEWRULE, unix.RTM_DELRULE:
			var h FibRuleHdr
			if _, err := DeserializeFibRuleHdr(m.body, &h); err != nil {
				return nil, err
			}
			if _, err := ParseRule(m.body); err != nil {
				return nil, fmt.Errorf("rule request: %w", err)
			}
			t := "new"
			if m.h.Type == unix.RTM_DELRULE {
				t = "del"
			}
			s := fmt.Sprintf("rule %s %d dl=%d sl=%d tos=%d t=%d a=%d f=%#x nf=%#x", t, h.Family, h.DstLen, h.SrcLen,
				h.Tos, h.Table, h.Action, h.Flags, m.h.Flags&^(unix.NLM_F_REQUEST|unix.NLM_F_ACK))
			attrs, err := linkaddrxAttrs(m.body[FibRuleHdrSizeCst:], map[uint16]bool{unix.FRA_IIFNAME: true,
				unix.FRA_OIFNAME: true}, nil, nil)
			if err != nil {
				return nil, err
			}
			if attrs != "" {
				s += " " + attrs
			}
			out = append(out, s)
		default:
			out = append(out, fmt.Sprintf("type%d", m.h.Type))
		}
	}
	return out, nil
}

func TestWsRulexCorpus(t *testing.T) {
	tests := []struct {
		description string
		row         string
		expected    string // the requests, joined by " | "
		readback    string // a line the readback must hold, or ""
	}{
		// FRA_*: DST 1, SRC 2, IIFNAME 3, GOTO 4, UNUSED2 5 (RTA_GATEWAY), PRIORITY 6,
		// FWMARK 10, FLOW 11, TUN_ID 12, SUPPRESS_IFGROUP 13,
		// SUPPRESS_PREFIXLEN 14, TABLE 15, FWMASK 16, OIFNAME 17, L3MDEV 19,
		// UID_RANGE 20, IP_PROTO 22, SPORT_RANGE 23, DPORT_RANGE 24,
		// SPORT_MASK 28, DPORT_MASK 29. nf 0x600 is CREATE|EXCL (add). Actions:
		// 1 TO_TBL, 2 GOTO, 3 NOP, 6 BLACKHOLE, 7 UNREACHABLE; 4, 5 and 9-11 are
		// route types past the rule actions (IR1, KR1).
		{"corner: anycast is stored as reserved action 4 (IR1, KR1)", "ir1-type-anycast",
			"rule new 2 dl=24 sl=0 tos=0 t=0 a=4 f=0x0 nf=0x600 1=c6336400 6=64000000", "anycast"},
		{"positive: blackhole is action 6 on both tables (IR1)", "ir1-type-blackhole",
			"rule new 2 dl=24 sl=0 tos=0 t=0 a=6 f=0x0 nf=0x600 1=c6336400 6=64000000", ""},
		{"negative: an unknown type word is refused by ip (IR1, IR9)", "ir1-type-bogus",
			"", ""},
		{"corner: broadcast is route type 3, the nop action (IR1)", "ir1-type-broadcast",
			"rule new 2 dl=24 sl=0 tos=0 t=0 a=3 f=0x0 nf=0x600 1=c6336400 6=64000000", "to 198.51.100.0/24 nop"},
		{"negative: local is route type 2, the goto action without a target (IR1)", "ir1-type-local",
			"rule new 2 dl=24 sl=0 tos=0 t=0 a=2 f=0x0 nf=0x600 1=c6336400 6=64000000", ""},
		{"boundary: a numeric type 200 is stored as action 200 (IR1, KR1)", "ir1-type-num-200",
			"rule new 2 dl=24 sl=0 tos=0 t=0 a=200 f=0x0 nf=0x600 1=c6336400 6=64000000", "to 198.51.100.0/24 200 proto"},
		{"boundary: type 255 is the largest number ip takes (IR1)", "ir1-type-num-255",
			"rule new 2 dl=24 sl=0 tos=0 t=0 a=255 f=0x0 nf=0x600 1=c6336400 6=64000000", ""},
		{"boundary: type 256 is refused by ip (IR1, IR9)", "ir1-type-num-256",
			"", ""},
		{"corner: throw is stored as action 9, past FR_ACT_MAX (IR1, KR1)", "ir1-type-throw",
			"rule new 2 dl=24 sl=0 tos=0 t=0 a=9 f=0x0 nf=0x600 1=c6336400 6=64000000", "to 198.51.100.0/24 throw"},
		{"corner: IPv6 throw is stored as action 9 (IR1, KR1)", "ir1-type-throw-v6",
			"rule new 10 dl=64 sl=0 tos=0 t=0 a=9 f=0x0 nf=0x600 1[16] 6=64000000", "to 2001:db8:2::/64 throw"},
		{"positive: IPv6 unreachable is action 7 on both tables (IR1)", "ir1-type-unreachable-v6",
			"rule new 10 dl=64 sl=0 tos=0 t=0 a=7 f=0x0 nf=0x600 1[16] 6=64000000", ""},
		{"corner: xresolve is stored as action 11 (IR1, KR1)", "ir1-type-xresolve",
			"rule new 2 dl=24 sl=0 tos=0 t=0 a=11 f=0x0 nf=0x600 1=c6336400 6=64000000", "xresolve"},
		{"boundary: sup_pl 200 is past /32 and accepted (IR10, KR4)", "ir10-suppl-200",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 14=c8000000", "suppress_prefixlength 200"},
		{"boundary: IPv6 sup_pl 200 is past /128 and accepted (IR10, KR4)", "ir10-suppl-200-v6",
			"rule new 10 dl=64 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1[16] 6=64000000 14=c8000000", "suppress_prefixlength 200"},
		{"negative: sup_pl -1 is refused by ip (IR10)", "ir10-suppl-neg",
			"", ""},
		{"positive: dport 80/0xff sends a port mask (IR11)", "ir11-dport-mask",
			"rule new 2 dl=0 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 6=64000000 22=06 24=50005000 29=ff00", "dport 0x50/0xff"},
		{"negative: a port with bits outside its mask is refused by the kernel (IR11)", "ir11-dport-mask-bad",
			"rule new 2 dl=0 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 6=64000000 22=06 24=51005100 29=f000", ""},
		{"negative: a range with a mask is refused by ip (IR11)", "ir11-dport-range-mask",
			"", ""},
		{"negative: a reversed sport range is refused by the kernel (IR11)", "ir11-sport-rev",
			"rule new 2 dl=0 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 6=64000000 22=06 23=64003200", ""},
		{"corner: del table main removes the default main rule (IR12)", "ir12-del-main",
			"rule del 2 dl=0 sl=0 tos=0 t=254 a=0 f=0x0 nf=0x0", "0:\tfrom all lookup local proto kernel\n32767:"},
		{"corner: g is goto (IR2)", "ir2-g",
			"rule new 2 dl=24 sl=0 tos=0 t=0 a=2 f=0x0 nf=0x600 1=c6336400 6=64000000 4=c8000000", "goto 200 [unresolved]"},
		{"negative: h is help, and ip prints the usage (IR2)", "ir2-h",
			"", ""},
		{"corner: n is nop, as not is strcmp'd (IR2)", "ir2-n",
			"rule new 2 dl=24 sl=0 tos=0 t=0 a=3 f=0x0 nf=0x600 1=c6336400 6=64000000", ""},
		{"corner: r is realms (IR2)", "ir2-r",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 11=05000000", "realms 5"},
		{"corner: s is suppress_prefixlength (IR2)", "ir2-s",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 14=08000000", "suppress_prefixlength 8"},
		{"corner: t is tun_id, which comes before table (IR2)", "ir2-t",
			"rule new 2 dl=24 sl=0 tos=0 t=254 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 12=000000000000000a", "tun_id 10 lookup main"},
		{"positive: ta is table (IR2)", "ir2-ta",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000", ""},
		{"corner: nat sends attribute 5 and is stored as action 10 (IR3, KR1)", "ir3-nat",
			"rule new 2 dl=24 sl=0 tos=0 t=254 a=10 f=0x0 nf=0x600 1=c6336400 6=64000000 5=c0000201", "lookup main masquerade"},
		{"negative: an IPv6 from without -6 is sent in an IPv4 rule (IR4)", "ir4-from-v6-nofamily",
			"rule new 2 dl=0 sl=64 tos=0 t=10 a=1 f=0x0 nf=0x600 2[16] 6=64000000", ""},
		{"corner: from ::/0 without -6 is an IPv4 match-all (IR4, KR2)", "ir4-from-v6-zero",
			"rule new 2 dl=0 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 2[16] 6=64000000", "100:\tfrom all lookup 10"},
		{"negative: an IPv4 to under -6 is refused by ip (IR4)", "ir4-to-v4-on-v6",
			"", ""},
		{"positive: l3mdev alone (IR5)", "ir5-l3mdev",
			"rule new 2 dl=0 sl=0 tos=0 t=0 a=1 f=0x0 nf=0x600 6=64000000 19=01", ""},
		{"negative: l3mdev table main is refused by ip with -EINVAL (IR5)", "ir5-l3mdev-table-main",
			"", ""},
		{"corner: l3mdev table 0 passes the tid check (IR5)", "ir5-l3mdev-table0",
			"rule new 2 dl=0 sl=0 tos=0 t=0 a=1 f=0x0 nf=0x600 6=64000000 19=01", "lookup [l3mdev-table]"},
		{"boundary: uidrange 0-4294967295 ends on the invalid uid (IR6)", "ir6-uid-invalid",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 20=00000000ffffffff", ""},
		{"corner: uidrange 1000-2000junk is accepted (IR6)", "ir6-uid-junk",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 20=e8030000d0070000", "uidrange 1000-2000"},
		{"boundary: uidrange 0-4294967294 is the widest valid range (IR6)", "ir6-uid-max",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 20=00000000feffffff", ""},
		{"negative: uidrange -1-5 wraps to an invalid start (IR6)", "ir6-uid-neg",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 20=ffffffff05000000", ""},
		{"negative: a reversed uidrange is refused by the kernel (IR6)", "ir6-uid-rev",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 20=d0070000e8030000", ""},
		{"negative: fwmark 1/ is refused by ip (IR7)", "ir7-fwmask-empty",
			"", ""},
		{"corner: a mark with bits outside its mask is accepted (IR7)", "ir7-mark-outside-mask",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 10=00010000 16=ff000000", "fwmark 0x100/0xff"},
		{"corner: fwmark 0/0xff sends a zero mark with a mask (IR7)", "ir7-mark0-mask",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 10=00000000 16=ff000000", ""},
		{"corner: pref 100 pref 200 sends two FRA_PRIORITY (IR8)", "ir8-pref-dup",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 6=c8000000", "200:\tfrom all to 198.51.100.0/24 lookup 10"},
		{"positive: table 10 then table 1000 lands in 1000 (IR8)", "ir8-table-10-1000",
			"rule new 2 dl=24 sl=0 tos=0 t=0 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 15=e8030000", ""},
		{"corner: table 1000 then table 10 keeps FRA_TABLE 1000 (IR8)", "ir8-table-1000-10",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 15=e8030000", "lookup 1000"},
		{"negative: iif a/b is refused by ip without a newline (IR9)", "ir9-iif-slash",
			"", ""},
		{"boundary: a 15-character oif is accepted for a missing device (IR9)", "ir9-oif-15",
			"rule new 2 dl=24 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 1=c6336400 6=64000000 17=\"abcdefghijklmno\"", ""},
		{"boundary: a 16-character oif is refused by ip (IR9)", "ir9-oif-16",
			"", ""},
		{"positive: the same rule twice is EEXIST (KR3)", "kr3-dup",
			"rule new 2 dl=0 sl=24 tos=0 t=10 a=1 f=0x0 nf=0x600 2=c6336400 6=64000000", ""},
		{"corner: not from after from at the same pref is EEXIST (KR3)", "kr3-not-dup",
			"rule new 2 dl=0 sl=24 tos=0 t=10 a=1 f=0x2 nf=0x600 2=c6336400 6=64000000", ""},
		{"corner: an IPv6 rule takes realms (KR5)", "kr5-v6-realms",
			"rule new 10 dl=0 sl=64 tos=0 t=10 a=1 f=0x0 nf=0x600 2[16] 6=64000000 11=05000000", "100:\tfrom 2001:db8:2::/64 lookup 10 proto"},
		{"corner: an IPv6 rule takes tos (KR5)", "kr5-v6-tos",
			"rule new 10 dl=0 sl=64 tos=16 t=10 a=1 f=0x0 nf=0x600 2[16] 6=64000000", ""},
		{"negative: a backward goto is refused (KR6)", "kr6-goto-back",
			"rule new 2 dl=0 sl=0 tos=0 t=0 a=2 f=0x0 nf=0x600 6=64000000 4=32000000", ""},
		{"corner: a goto to a missing pref is stored unresolved (KR6)", "kr6-goto-missing",
			"rule new 2 dl=0 sl=0 tos=0 t=0 a=2 f=0x0 nf=0x600 6=64000000 4=c8000000", "goto 200 [unresolved]"},
		{"negative: a goto to its own pref is refused (KR6)", "kr6-goto-self",
			"rule new 2 dl=0 sl=0 tos=0 t=0 a=2 f=0x0 nf=0x600 6=64000000 4=64000000", ""},
		{"corner: del pref 0 removes the local rule (KR7)", "kr7-del-pref0",
			"rule del 2 dl=0 sl=0 tos=0 t=0 a=0 f=0x0 nf=0x0 6=00000000", "32766:\tfrom all lookup main proto kernel\n32767:"},
		{"boundary: dport 65534 is the largest port the kernel takes (KR8)", "kr8-dport-65534",
			"rule new 2 dl=0 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 6=64000000 22=06 24=fefffeff", "dport 65534"},
		{"boundary: dport 65535 is refused as a range (KR8)", "kr8-dport-65535",
			"rule new 2 dl=0 sl=0 tos=0 t=10 a=1 f=0x0 nf=0x600 6=64000000 22=06 24=ffffffff", ""},
	}
	root := filepath.Join("testdata", "7_3_1", "ws", "rulex")
	if d := os.Getenv("RULEX_DUMP"); d != "" {
		dirs, _ := filepath.Glob(filepath.Join(d, "*"))
		for _, dir := range dirs {
			reqs, err := wsRulexRequests(pcapNlMsgs(t, filepath.Join(dir, "ip.pcap")))
			t.Logf("ROW %s\t%s\t%v", filepath.Base(dir), strings.Join(reqs, " | "), err)
		}
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			reqs, err := wsRulexRequests(pcapNlMsgs(t, filepath.Join(root, tc.row, "ip.pcap")))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Join(reqs, " | "); got != tc.expected {
				t.Errorf("requests\n got %q\nwant %q", got, tc.expected)
			}
			for _, m := range pcapNlMsgs(t, filepath.Join(root, tc.row, "netlink_route_dump.pcap")) {
				if m.h.Flags&unix.NLM_F_REQUEST == 0 && m.h.Type == unix.RTM_NEWRULE {
					if _, err := ParseRule(m.body); err != nil {
						t.Errorf("rule reply: %v", err)
					}
				}
			}
			if tc.readback == "" {
				return
			}
			out, err := os.ReadFile(filepath.Join(root, tc.row, "dump.out"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(out), tc.readback) {
				t.Errorf("dump.out lacks %q", tc.readback)
			}
		})
	}
	t.Run("corner: the table covers every rulex row", func(t *testing.T) {
		dirs, err := filepath.Glob(filepath.Join(root, "*", "cmd.json"))
		if err != nil {
			t.Fatal(err)
		}
		if len(dirs) != len(tests) {
			t.Errorf("%d rows on disk, %d in the table", len(dirs), len(tests))
		}
	})
}
