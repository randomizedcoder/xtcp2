package goip

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// TestParseRuleFilter is iprule_list_flush_or_save's argument loop.
//
// go test ./internal/goip/ -run TestParseRuleFilter
func TestParseRuleFilter(t *testing.T) {
	v4 := func(plen int, b ...byte) inetPrefix { return inetPrefix{family: unix.AF_INET, bitlen: plen, data: b} }
	type want struct {
		filter ruleFilter
		err    error
		errHas string
	}
	usage := func(has string) want { return want{err: ErrRuleUsage, errHas: has} }
	tests := []struct {
		description string
		args        string
		expected    want
	}{
		{"positive: no words", "", want{}},
		{"positive: pref", "pref 100", want{filter: ruleFilter{pref: 100, hasPref: true}}},
		{"positive: not and l3mdev take no value", "not l3mdev", want{filter: ruleFilter{not: true, l3mdev: true}}},
		{"positive: from and to", "from 10.0.0.0/8 to 10.1.0.0/16",
			want{filter: ruleFilter{src: v4(8, 10, 0, 0, 0), dst: v4(16, 10, 1, 0, 0)}}},
		{"positive: tos", "tos 0x10", want{filter: ruleFilter{tos: 0x10, hasTos: true}}},
		{"positive: fwmark with a mask", "fwmark 1/0xff", want{filter: ruleFilter{fwmark: 1, fwmask: 0xff}}},
		{"positive: iif and oif", "iif lo oif d0", want{filter: ruleFilter{iif: "lo", hasIif: true, oif: "d0", hasOif: true}}},
		{"positive: uidrange", "uidrange 1-9",
			want{filter: ruleFilter{uid: xtcpnl.FibRuleUidRange{Start: 1, End: 9}, hasUID: true}}},
		{"positive: ipproto by name, sport range, dport", "ipproto tcp sport 1-9 dport 80", want{filter: ruleFilter{ipproto: 6,
			sport: xtcpnl.FibRulePortRange{Start: 1, End: 9}, sportMask: 0xffff,
			dport: xtcpnl.FibRulePortRange{Start: 80, End: 80}, dportMask: 0xffff}}},
		{"positive: dscp and flowlabel take their full masks", "dscp 1 flowlabel 2",
			want{filter: ruleFilter{dscp: 1, dscpMask: 0x3f, flowlabel: 2, flowlabelMask: 0xfffff}}},
		{"positive: protocol", "protocol static", want{filter: ruleFilter{protocol: 4, hasProtocol: true}}},
		{"boundary: pref 0 is a filter", "pref 0", want{filter: ruleFilter{hasPref: true}}},
		{"boundary: the largest pref", "pref 4294967295", want{filter: ruleFilter{pref: 4294967295, hasPref: true}}},
		{"boundary: pref past u32", "pref 4294967296", usage("preference value is invalid")},
		{"boundary: tos 255", "tos 0xff", want{filter: ruleFilter{tos: 0xff, hasTos: true}}},
		{"boundary: a 16-character iif", "iif abcdefghijklmnop", usage("not a valid ifname")},
		{"boundary: port 65536", "dport 65536", usage("invalid port")},
		{"corner: `p` is preference, not protocol", "p 5", want{filter: ruleFilter{pref: 5, hasPref: true}}},
		{"corner: `t` is tun_id, `ta` table", "t 7 ta 5", want{filter: ruleFilter{tunID: 7, tb: 5}}},
		{"corner: `l` is lookup, not l3mdev", "l main", want{filter: ruleFilter{tb: 254}}},
		{"corner: `s` is src, `d` dst", "s 10.0.0.0/8 d 10.1.0.0/16",
			want{filter: ruleFilter{src: v4(8, 10, 0, 0, 0), dst: v4(16, 10, 1, 0, 0)}}},
		{"corner: a bare prefix is the destination", "10.1.0.0/16", want{filter: ruleFilter{dst: v4(16, 10, 1, 0, 0)}}},
		{"corner: protocol all clears an earlier one", "protocol 3 protocol all", want{}},
		{"corner: a second fwmark keeps the first one's mask", "fwmark 1/2 fwmark 3", want{filter: ruleFilter{fwmark: 3, fwmask: 2}}},
		{"negative: `help` is a bad destination here", "help", want{err: ErrInvalidArgument, errHas: `rather than "help"`}},
		{"negative: an IPv6 prefix in an IPv4 dump", "from fe80::/10", want{err: ErrInvalidArgument, errHas: "inet prefix is expected"}},
		{"negative: a keyword with no value", "pref", usage("Command line is not complete")},
		{"negative: `to` with no value", "to", usage("Command line is not complete")},
		{"negative: a bad table", "table x", usage("table id value is invalid")},
		{"negative: a bad UID range", "uidrange 5", usage("invalid UID range")},
		{"negative: a bad ipproto", "ipproto nosuchproto", usage(`Invalid "ipproto" value`)},
		{"negative: a bad protocol", "protocol 256", usage(`invalid "protocol"`)},
		{"negative: a bad dscp mask", "dscp 1/x", usage("invalid dscp mask")},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, err := parseRuleFilter(strings.Fields(tc.args), unix.AF_UNSPEC, unix.AF_INET)
			if tc.expected.err != nil {
				if !errors.Is(err, tc.expected.err) || !strings.Contains(err.Error(), tc.expected.errHas) {
					t.Fatalf("err = %v, expected %v containing %q", err, tc.expected.err, tc.expected.errHas)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(*got, tc.expected.filter) {
				t.Errorf("got %+v, expected %+v", *got, tc.expected.filter)
			}
		})
	}
}

// TestRuleFilterKeep is filter_nlmsg on one reply, and flush_rule's protocol.
//
// go test ./internal/goip/ -run TestRuleFilterKeep
func TestRuleFilterKeep(t *testing.T) {
	full := xtcpnl.RuleInfo{
		Family: unix.AF_INET, Priority: 100, HasPriority: true, Flags: unix.FIB_RULE_INVERT, Tos: 0x10,
		Src: []byte{10, 0, 0, 0}, SrcLen: 8, Dst: []byte{10, 1, 0, 0}, DstLen: 16,
		Fwmark: 1, HasFwmark: true, Fwmask: 0xff, HasFwmask: true,
		IifName: "lo", HasIifName: true, OifName: "d0", HasOifName: true, L3mdev: 1, HasL3mdev: true,
		UidRange: xtcpnl.FibRuleUidRange{Start: 1, End: 9}, HasUidRange: true, IPProto: 6, HasIPProto: true,
		SportRange: xtcpnl.FibRulePortRange{Start: 5, End: 5}, HasSportRange: true,
		DportRange: xtcpnl.FibRulePortRange{Start: 80, End: 80}, HasDportRange: true, DportMask: 0xf0, HasDportMask: true,
		TunID: 7, HasTunID: true, Table: 5, Dscp: 1, HasDscp: true,
		Flowlabel: 2, HasFlowlabel: true, FlowlabelMask: 0xfffff, HasFlowlabelMask: true,
		Protocol: 4, HasProtocol: true,
	}
	bare := xtcpnl.RuleInfo{Family: unix.AF_INET, Table: 254}
	type kept struct{ show, flush bool }
	yes, no := kept{true, true}, kept{}
	tests := []struct {
		description string
		args        string
		rule        xtcpnl.RuleInfo
		expected    kept
	}{
		{"positive: no selector", "", bare, yes},
		{"positive: every selector matches", "pref 100 not from 10.0.0.0/8 to 10.1.0.0/16 tos 0x10 fwmark 1/0xff iif lo oif d0 l3mdev " +
			"uidrange 1-9 ipproto tcp sport 5 dport 80/0xf0 tun_id 7 table 5 dscp 1 flowlabel 2 protocol static", full, yes},
		{"positive: a wider from holds the rule's", "from 0.0.0.0/4", full, yes},
		{"negative: another pref", "pref 99", full, no},
		{"negative: not, on a rule that isn't inverted", "not", bare, no},
		{"negative: a narrower from", "from 10.0.0.0/9", full, no},
		{"negative: another tos", "tos 4", full, no},
		{"negative: another mark", "fwmark 2", full, no},
		{"negative: another fwmask", "fwmark 1/1", full, no},
		{"negative: iif on a rule with none", "iif lo", bare, no},
		{"negative: another oif", "oif lo", full, no},
		{"negative: l3mdev on a rule with none", "l3mdev", bare, no},
		{"negative: a wider UID range is not the same", "uidrange 0-9", full, no},
		{"negative: another ipproto", "ipproto udp", full, no},
		{"negative: sport on a rule with none", "sport 5", bare, no},
		{"negative: dport without its mask", "dport 80", full, no},
		{"negative: another tun_id", "tun_id 8", full, no},
		{"negative: another table", "table 6", full, no},
		{"negative: dscp with another mask", "dscp 1/1", full, no},
		{"negative: flowlabel on a rule with none", "flowlabel 2", bare, no},
		{"boundary: pref 0 keeps a rule with no priority", "pref 0", bare, yes},
		{"boundary: a /0 from keeps a rule from all", "from all", bare, yes},
		{"boundary: a /32 against a /16", "to 10.1.0.0/32", full, no},
		{"boundary: sport 0 is still a filter", "sport 0", bare, no},
		{"corner: a zero fwmark, ipproto, tun_id and table filter nothing", "fwmark 0 ipproto 0 tun_id 0 table 0", full, yes},
		{"corner: a zero mask turns the port and dscp off", "sport 1/0 dscp 9/0", full, yes},
		{"corner: only flush reads the protocol", "protocol 77", full, kept{show: true}},
		{"corner: flush passes a rule with no protocol", "protocol 77", bare, yes},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			f, err := parseRuleFilter(strings.Fields(tc.args), unix.AF_UNSPEC, unix.AF_INET)
			if err != nil {
				t.Fatal(err)
			}
			if got := (kept{f.keep(&tc.rule), f.flushKeep(&tc.rule)}); got != tc.expected {
				t.Errorf("kept %+v, expected %+v", got, tc.expected)
			}
		})
	}
}
