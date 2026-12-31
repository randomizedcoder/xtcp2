package goip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// routeGetCorpusDir is the C1-T02 `route get` rows, one subdirectory each with
// ip.{pcap,out,err,rc} (scripts/rtnl-write-corpus.exp).
const routeGetCorpusDir = "../../pkg/xtcpnl/testdata/7_1_4/link-write/rtnl"

func routeGetDst(s string) xtcpnl.RouteAttr {
	a := netip.MustParseAddr(s)
	return xtcpnl.RouteAttrBytes(uint16(unix.RTA_DST), a.AsSlice())
}

func routeGetSrc(s string) xtcpnl.RouteAttr {
	a := netip.MustParseAddr(s)
	return xtcpnl.RouteAttrBytes(uint16(unix.RTA_SRC), a.AsSlice())
}

// errRouteGetTalk is a vrf check's talk failing.
var errRouteGetTalk = errors.New("talk failed")

// TestParseRouteGetArgs is iproute_get's argument loop: which arm each word
// takes in the chain's order, the attributes in argv order, and the errors it
// stops on before any request is sent.
//
// go test ./internal/goip/ -run TestParseRouteGetArgs
func TestParseRouteGetArgs(t *testing.T) {
	v4 := uint8(unix.AF_INET)
	tests := []struct {
		description  string
		family       uint8
		args         string
		expected     routeGetState
		wantWarn     string
		wantErr      error
		wantErrText  string
		vrfs         map[string]bool
		vrfErr       error
		wantVRFCalls []string
	}{
		{
			description: "positive: a bare destination is RTA_DST with dst_len 32",
			args:        "192.0.2.5",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "positive: `to` before the destination is the same request",
			args:        "to 192.0.2.5",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "positive: -6 keeps AF_INET6 and dst_len 128",
			family:      unix.AF_INET6,
			args:        "2001:db8::5",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: unix.AF_INET6, DstLen: 128, Attrs: []xtcpnl.RouteAttr{routeGetDst("2001:db8::5")}}},
		},
		{
			description: "positive: `from` before the destination puts RTA_SRC first, in argv order",
			args:        "from 198.51.100.2 192.0.2.5",
			expected: routeGetState{addressFound: true, fromOK: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, SrcLen: 32,
				Attrs: []xtcpnl.RouteAttr{routeGetSrc("198.51.100.2"), routeGetDst("192.0.2.5")}}},
		},
		{
			description: "positive: `from` after the destination puts RTA_SRC second",
			args:        "192.0.2.5 from 198.51.100.2",
			expected: routeGetState{addressFound: true, fromOK: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, SrcLen: 32,
				Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5"), routeGetSrc("198.51.100.2")}}},
		},
		{
			description: "positive: `f` is from, which the chain tests before fibmatch",
			args:        "f 198.51.100.2 192.0.2.5",
			expected: routeGetState{addressFound: true, fromOK: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, SrcLen: 32,
				Attrs: []xtcpnl.RouteAttr{routeGetSrc("198.51.100.2"), routeGetDst("192.0.2.5")}}},
		},
		{
			description: "positive: `i d1` is iif, which the chain tests before ipproto",
			args:        "i d1 192.0.2.5",
			expected: routeGetState{idev: "d1", idevSet: true, addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "positive: `o` is oif and `dev` is its exact synonym",
			args:        "o d0 192.0.2.5 dev d1",
			expected: routeGetState{odev: "d1", odevSet: true, addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "positive: `fibmatch` and `n` (notify) set their flags",
			args:        "fibmatch 192.0.2.5 n",
			expected: routeGetState{fibMatch: true, addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, RtmFlags: unix.RTM_F_NOTIFY,
				Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "positive: uid is RTA_UID where it is parsed; mark waits for the end",
			args:        "mark 0x10 uid 1000 192.0.2.5",
			expected: routeGetState{mark: 16, addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32,
				Attrs: []xtcpnl.RouteAttr{
					xtcpnl.RouteAttrU32(uint16(unix.RTA_UID), 1000), routeGetDst("192.0.2.5")}}},
		},
		{
			description: "boundary: a /24 destination warns and is sent as /32",
			args:        "192.0.2.0/24",
			wantWarn:    "Warning: /24 as prefix is invalid, only /32 (or none) is supported.\n",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.0")}}},
		},
		{
			description: "boundary: an explicit /32 does not warn",
			args:        "192.0.2.5/32",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "boundary: a v6 /64 warns with /128",
			family:      unix.AF_INET6,
			args:        "2001:db8::/64",
			wantWarn:    "Warning: /64 as prefix is invalid, only /128 (or none) is supported.\n",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: unix.AF_INET6, DstLen: 128, Attrs: []xtcpnl.RouteAttr{routeGetDst("2001:db8::")}}},
		},
		{
			description: "negative: no destination at all",
			args:        "",
			wantErr:     ErrInvalidArgument,
			wantErrText: "need at least a destination address",
		},
		{
			description: "negative: flags but no destination",
			args:        "fibmatch notify",
			wantErr:     ErrInvalidArgument,
			wantErrText: "need at least a destination address",
		},
		{
			description: "negative: `from` with no value",
			args:        "192.0.2.5 from",
			wantErr:     ErrInvalidArgument,
		},
		{
			description: "negative: a mark that is not a number",
			args:        "mark x 192.0.2.5",
			wantErr:     ErrInvalidArgument,
			wantErrText: "invalid mark value",
		},
		{
			description: "negative: a destination that is not an address",
			args:        "not-an-address",
			wantErr:     ErrInvalidArgument,
		},
		{
			description: "negative: `help` in the destination's place is refused as route help",
			args:        "help",
			wantErr:     ErrNotImplemented,
		},
		{
			description: "positive: tos is the header's rtm_tos, parsed base 16",
			args:        "192.0.2.5 tos 10",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Tos: 0x10, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "positive: dsfield takes an rt_dsfield name",
			args:        "dsfield CS1 192.0.2.5",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Tos: 0x20, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "positive: `d` is dsfield, which the chain tests before dport",
			args:        "d 0x08 192.0.2.5",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Tos: 0x08, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "positive: sport and dport are big-endian u16s, in argv order",
			args:        "192.0.2.5 sport 1234 dport 443",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5"),
					xtcpnl.RouteAttrBytes(uint16(unix.RTA_SPORT), []byte{0x04, 0xd2}),
					xtcpnl.RouteAttrBytes(uint16(unix.RTA_DPORT), []byte{0x01, 0xbb})}}},
		},
		{
			description: "positive: ipproto by name is one byte",
			args:        "192.0.2.5 ipproto tcp",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5"),
					xtcpnl.RouteAttrBytes(uint16(unix.RTA_IP_PROTO), []byte{6})}}},
		},
		{
			description: "positive: ipproto by number, base 10",
			args:        "192.0.2.5 ipproto 17",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5"),
					xtcpnl.RouteAttrBytes(uint16(unix.RTA_IP_PROTO), []byte{17})}}},
		},
		{
			description: "positive: flowlabel is RTA_FLOWLABEL, a big-endian u32",
			family:      unix.AF_INET6,
			args:        "2001:db8::5 flowlabel 0x12345",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: unix.AF_INET6, DstLen: 128, Attrs: []xtcpnl.RouteAttr{routeGetDst("2001:db8::5"),
					xtcpnl.RouteAttrBytes(xtcpnl.RtaFlowlabel, []byte{0x00, 0x01, 0x23, 0x45})}}},
		},
		{
			description:  "positive: vrf checks the name and makes it the oif",
			args:         "vrf red 192.0.2.5",
			vrfs:         map[string]bool{"red": true},
			wantVRFCalls: []string{"red"},
			expected: routeGetState{odev: "red", odevSet: true, addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "negative: a tos over 0xff is invarg, exit 255",
			args:        "tos 0x100 192.0.2.5",
			wantErr:     ErrRouteGetUsage,
			wantErrText: "TOS value is invalid\n",
		},
		{
			description: "negative: a dport over a u16 is invarg",
			args:        "192.0.2.5 dport 65536",
			wantErr:     ErrRouteGetUsage,
			wantErrText: "invalid dport\n",
		},
		{
			description: "negative: an sport that is not a number is invarg",
			args:        "192.0.2.5 sport x",
			wantErr:     ErrRouteGetUsage,
			wantErrText: "invalid sport\n",
		},
		{
			description: "negative: an unknown ipproto name is invarg",
			args:        "192.0.2.5 ipproto nosuch",
			wantErr:     ErrRouteGetUsage,
			wantErrText: "Invalid \"ipproto\" value\n",
		},
		{
			description: "negative: a flowlabel over a u32 is invarg, with no newline",
			family:      unix.AF_INET6,
			args:        "2001:db8::5 flowlabel 0x100000000",
			wantErr:     ErrRouteGetUsage,
			wantErrText: "is wrong: invalid flowlabel",
		},
		{
			description:  "negative: a vrf name that is not a VRF is invarg",
			args:         "vrf d0 192.0.2.5",
			vrfs:         map[string]bool{},
			wantVRFCalls: []string{"d0"},
			wantErr:      ErrRouteGetUsage,
			wantErrText:  "Invalid VRF\n",
		},
		{
			description:  "negative: a vrf name IFLA_IFNAME cannot carry is not a VRF, as the kernel's refusal is to ip",
			args:         "vrf " + strings.Repeat("v", 16) + " 192.0.2.5",
			vrfErr:       xtcpnl.ErrBadIfName,
			wantVRFCalls: []string{strings.Repeat("v", 16)},
			wantErr:      ErrRouteGetUsage,
			wantErrText:  "Invalid VRF\n",
		},
		{
			description:  "negative: a failed vrf check is returned as it is",
			args:         "vrf red 192.0.2.5",
			vrfErr:       errors.New("talk failed"),
			wantVRFCalls: []string{"red"},
			wantErr:      errRouteGetTalk,
		},
		{
			description: "negative: a mark over a u32 is invarg, exit 255, not 1",
			args:        "192.0.2.5 mark 4294967296",
			wantErr:     ErrRouteGetUsage,
			wantErrText: "invalid mark value",
		},
		{
			description: "negative: a keyword with no value is incomplete_command, exit 255",
			args:        "192.0.2.5 dport",
			wantErr:     ErrRouteGetUsage,
			wantErrText: "Command line is not complete",
		},
		{
			description: "boundary: dport 0 and sport 65535",
			args:        "192.0.2.5 dport 0 sport 65535",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5"),
					xtcpnl.RouteAttrBytes(uint16(unix.RTA_DPORT), []byte{0, 0}),
					xtcpnl.RouteAttrBytes(uint16(unix.RTA_SPORT), []byte{0xff, 0xff})}}},
		},
		{
			description: "boundary: tos 0xff is the largest",
			args:        "tos 0xff 192.0.2.5",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Tos: 0xff, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "boundary: flowlabel 0xffffffff is sent as it is; only the kernel checks 20 bits",
			family:      unix.AF_INET6,
			args:        "2001:db8::5 flowlabel 0xffffffff",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: unix.AF_INET6, DstLen: 128, Attrs: []xtcpnl.RouteAttr{routeGetDst("2001:db8::5"),
					xtcpnl.RouteAttrBytes(xtcpnl.RtaFlowlabel, []byte{0xff, 0xff, 0xff, 0xff})}}},
		},
		{
			description: "corner: flowlabel is strcmp, so `fl` is read as a destination",
			args:        "fl 5",
			wantErr:     ErrInvalidArgument,
		},
		{
			description:  "corner: whichever of vrf and oif comes last is the oif",
			args:         "vrf red oif d0 192.0.2.5",
			vrfs:         map[string]bool{"red": true},
			wantVRFCalls: []string{"red"},
			expected: routeGetState{odev: "d0", odevSet: true, addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description:  "corner: the vrf check is asked before the missing destination is found",
			args:         "vrf red",
			vrfs:         map[string]bool{"red": true},
			wantVRFCalls: []string{"red"},
			wantErr:      ErrInvalidArgument,
			wantErrText:  "need at least a destination address",
		},
		{
			description: "corner: tos accepts a sign, as strtoul does (L9)",
			args:        "tos -FFFFFFFFFFFFFFFF 192.0.2.5",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Tos: 1, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5")}}},
		},
		{
			description: "corner: `ip` is ipproto",
			args:        "ip tcp 192.0.2.5",
			expected: routeGetState{addressFound: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, Attrs: []xtcpnl.RouteAttr{
					xtcpnl.RouteAttrBytes(uint16(unix.RTA_IP_PROTO), []byte{6}), routeGetDst("192.0.2.5")}}},
		},
		{
			description: "corner: `c` is connected, and `from` is noted beside it",
			args:        "192.0.2.5 c from 192.0.2.9",
			expected: routeGetState{addressFound: true, connected: true, fromOK: true, g: xtcpnl.RouteGet{
				Family: v4, DstLen: 32, SrcLen: 32, Attrs: []xtcpnl.RouteAttr{routeGetDst("192.0.2.5"), routeGetSrc("192.0.2.9")}}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var warn strings.Builder
			var calls []string
			got, err := parseRouteGetArgs(tc.family, strings.Fields(tc.args), func(s string) { warn.WriteString(s) },
				func(name string) (bool, error) {
					calls = append(calls, name)
					if tc.vrfErr != nil && !errors.Is(tc.vrfErr, xtcpnl.ErrBadIfName) {
						return false, errRouteGetTalk
					}
					return tc.vrfs[name], tc.vrfErr
				})
			if !reflect.DeepEqual(calls, tc.wantVRFCalls) {
				t.Errorf("vrf checks = %q, want %q", calls, tc.wantVRFCalls)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if err != nil {
				if !strings.Contains(err.Error(), tc.wantErrText) {
					t.Errorf("err = %q, want it to contain %q", err, tc.wantErrText)
				}
				return
			}
			if warn.String() != tc.wantWarn {
				t.Errorf("warning = %q, want %q", warn.String(), tc.wantWarn)
			}
			if !reflect.DeepEqual(got, tc.expected) {
				t.Errorf("state =\n  %+v\nwant\n  %+v", got, tc.expected)
			}
		})
	}
}

// TestRouteGetFinish is iproute_get after its loop: RTA_IIF, RTA_OIF and
// RTA_MARK appended in that order, the AF_INET default, and the flags.
//
// go test ./internal/goip/ -run TestRouteGetFinish
func TestRouteGetFinish(t *testing.T) {
	resolve := func(name string) (int32, error) {
		switch name {
		case "d0":
			return 3, nil
		case "d1":
			return 4, nil
		case "broken":
			return 0, errors.New("talk failed")
		}
		return 0, nil
	}
	dst := routeGetDst("192.0.2.5")
	tests := []struct {
		description string
		in          routeGetState
		expected    xtcpnl.RouteGet
		wantErr     error
	}{
		{
			description: "positive: AF_INET gets RTM_F_LOOKUP_TABLE",
			in:          routeGetState{g: xtcpnl.RouteGet{Family: unix.AF_INET, DstLen: 32, Attrs: []xtcpnl.RouteAttr{dst}}},
			expected: xtcpnl.RouteGet{Family: unix.AF_INET, DstLen: 32, RtmFlags: unix.RTM_F_LOOKUP_TABLE,
				Attrs: []xtcpnl.RouteAttr{dst}},
		},
		{
			description: "positive: iif, oif and mark follow the loop's attributes, in that order",
			in: routeGetState{idev: "d1", idevSet: true, odev: "d0", odevSet: true, mark: 7,
				g: xtcpnl.RouteGet{Family: unix.AF_INET, Attrs: []xtcpnl.RouteAttr{dst}}},
			expected: xtcpnl.RouteGet{Family: unix.AF_INET, RtmFlags: unix.RTM_F_LOOKUP_TABLE,
				Attrs: []xtcpnl.RouteAttr{dst,
					xtcpnl.RouteAttrU32(uint16(unix.RTA_IIF), 4),
					xtcpnl.RouteAttrU32(uint16(unix.RTA_OIF), 3),
					xtcpnl.RouteAttrU32(uint16(unix.RTA_MARK), 7)}},
		},
		{
			description: "positive: fibmatch adds RTM_F_FIB_MATCH beside the lookup-table flag",
			in:          routeGetState{fibMatch: true, g: xtcpnl.RouteGet{Family: unix.AF_INET}},
			expected:    xtcpnl.RouteGet{Family: unix.AF_INET, RtmFlags: unix.RTM_F_LOOKUP_TABLE | unix.RTM_F_FIB_MATCH},
		},
		{
			description: "boundary: AF_INET6 gets no lookup-table flag",
			in:          routeGetState{g: xtcpnl.RouteGet{Family: unix.AF_INET6}},
			expected:    xtcpnl.RouteGet{Family: unix.AF_INET6},
		},
		{
			description: "boundary: mark 0 sends no RTA_MARK",
			in:          routeGetState{g: xtcpnl.RouteGet{Family: unix.AF_INET}},
			expected:    xtcpnl.RouteGet{Family: unix.AF_INET, RtmFlags: unix.RTM_F_LOOKUP_TABLE},
		},
		{
			description: "corner: AF_UNSPEC becomes AF_INET, and so takes the lookup-table flag",
			in:          routeGetState{g: xtcpnl.RouteGet{}},
			expected:    xtcpnl.RouteGet{Family: unix.AF_INET, RtmFlags: unix.RTM_F_LOOKUP_TABLE},
		},
		{
			description: "negative: an unknown iif is no such device",
			in:          routeGetState{idev: "nosuch0", idevSet: true},
			wantErr:     ErrNoSuchDevice,
		},
		{
			description: "negative: an unknown oif is no such device, and an invalid argument (exit 1)",
			in:          routeGetState{odev: "nosuch0", odevSet: true},
			wantErr:     ErrInvalidArgument,
		},
		{
			description: "negative: a failed lookup is returned as it is",
			in:          routeGetState{odev: "broken", odevSet: true},
			wantErr:     errors.New("talk failed"),
		},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			st := tc.in
			err := st.finish(resolve)
			switch {
			case tc.wantErr == nil && err != nil:
				t.Fatalf("finish: %v", err)
			case tc.wantErr != nil:
				if err == nil || (!errors.Is(err, tc.wantErr) && err.Error() != tc.wantErr.Error()) {
					t.Fatalf("finish err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if !reflect.DeepEqual(st.g, tc.expected) {
				t.Errorf("request =\n  %+v\nwant\n  %+v", st.g, tc.expected)
			}
		})
	}
}

// routeGetReplay is a statsReplay that also answers a recorded request with
// the kernel's NLMSG_ERROR as a syscall.Errno, as TalkRtnetlink does, so the
// unreachable row fails the way a live get fails.
type routeGetReplay struct{ *statsReplay }

func (s routeGetReplay) Talk(request []byte, msgType uint16) ([]byte, error) {
	body, err := s.statsReplay.Talk(request, msgType)
	if !errors.Is(err, ErrNoReplay) {
		return body, err
	}
	want := zeroSeqPidCopy(request)
	msgs := s.inner.cap.Msgs()
	for i, m := range msgs {
		if !m.IsRequest() || !bytes.Equal(capturedRequest(m), want) || i+1 >= len(msgs) {
			continue
		}
		r := msgs[i+1]
		if r.Hdr.Type == unix.NLMSG_ERROR && len(r.Body) >= 4 {
			if errno := -int32(binary.LittleEndian.Uint32(r.Body[0:4])); errno != 0 {
				return nil, fmt.Errorf("talk: %w", syscall.Errno(errno))
			}
		}
	}
	return body, err
}

// TestRouteGetMatchesIp replays each `route get` capture through routeGet and
// compares what goip sends and prints with what ip sent and printed: every
// request byte for byte and in order (the get, then the GETLINK by index that
// names the reply's device, with the from/iif row's GETLINK by name first),
// and stdout with ip.out.
//
// go test ./internal/goip/ -run TestRouteGetMatchesIp
func TestRouteGetMatchesIp(t *testing.T) {
	const (
		getlink  = 18 // RTM_GETLINK
		getroute = 26 // RTM_GETROUTE
	)
	tests := []struct {
		description string
		slug        string
		family      uint8
		args        string
		expected    []uint16 // request types, in order
		wantErr     error
	}{
		{"positive: `route get 192.0.2.5`, a cloned reply with uid 0 and an empty cache line",
			"route_get", unix.AF_UNSPEC, "192.0.2.5", []uint16{getroute, getlink}, nil},
		{"positive: `route get fibmatch 192.0.2.5` prints the matched /24",
			"route_get_fibmatch", unix.AF_UNSPEC, "fibmatch 192.0.2.5", []uint16{getroute, getlink}, nil},
		{"positive: `route get 192.0.2.5 notify` prints notify and cache <notify>",
			"route_get_notify", unix.AF_UNSPEC, "192.0.2.5 notify", []uint16{getroute, getlink}, nil},
		{"positive: `-6 route get 2001:db8::5`, no cache line for IPv6",
			"route_get_v6", unix.AF_INET6, "2001:db8::5", []uint16{getroute, getlink}, nil},
		{"corner: `from … iif d1` resolves d1 by name first and names it from that lookup",
			"route_get_from_iif", unix.AF_UNSPEC, "192.0.2.5 from 198.51.100.2 iif d1",
			[]uint16{getlink, getroute, getlink}, nil},
		{"negative: an unreachable destination is the kernel's ENETUNREACH, and nothing on stdout",
			"route_get_unreachable", unix.AF_UNSPEC, "203.0.113.1", []uint16{getroute}, unix.ENETUNREACH},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			dir := routeGetCorpusDir + "/" + tc.slug
			pcap := dir + "/ip.pcap"
			src := routeGetReplay{newStatsReplay(t, pcap)}
			var out bytes.Buffer
			c := &runCtx{src: src, lltab: NewLLTab(), out: &out, errOut: io.Discard, family: tc.family}
			err := routeGet(c, strings.Fields(tc.args))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("routeGet = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr != nil && exitCodeOf(err) != ExitFailure {
				t.Errorf("exit %d, want %d (ip.rc)", exitCodeOf(err), ExitFailure)
			}

			want, rerr := os.ReadFile(dir + "/ip.out")
			if rerr != nil {
				t.Fatal(rerr)
			}
			if out.String() != string(want) {
				t.Errorf("stdout differs from ip.out\n got %q\nwant %q", out.String(), want)
			}

			capt, perr := nlparity.ParseRouteCaptureFile(pcap)
			if perr != nil {
				t.Fatal(perr)
			}
			var ip [][]byte
			for _, m := range capt.Requests() {
				ip = append(ip, capturedRequest(m))
			}
			if len(src.sent) != len(tc.expected) || len(ip) != len(tc.expected) {
				t.Fatalf("goip sent %d requests, ip %d; want %d each", len(src.sent), len(ip), len(tc.expected))
			}
			for i := range ip {
				if typ := requestTypeOf(src.sent[i]); typ != tc.expected[i] {
					t.Errorf("request %d type %d, want %d", i+1, typ, tc.expected[i])
				}
				if !bytes.Equal(src.sent[i], ip[i]) {
					t.Errorf("request %d differs\ngoip %x\nip   %x", i+1, src.sent[i], ip[i])
				}
			}
		})
	}

	// corner: filter_nlmsg's family test. A -4 get answered in another family
	// prints nothing and still exits 0. The kernel answers in the request's
	// family, so no capture has this; the stub hands the v6 reply to a v4 get.
	t.Run("corner: a reply in a family other than the one -4 asked for prints nothing", func(t *testing.T) {
		capt, err := nlparity.ParseRouteCaptureFile(routeGetCorpusDir + "/route_get_v6/ip.pcap")
		if err != nil {
			t.Fatal(err)
		}
		var v6 []byte
		for _, m := range capt.Msgs() {
			if !m.IsRequest() && m.Hdr.Type == unix.RTM_NEWROUTE {
				v6 = m.Body
			}
		}
		if v6 == nil {
			t.Fatal("route_get_v6 holds no RTM_NEWROUTE reply")
		}
		src := fixedTalk{body: v6}
		var out bytes.Buffer
		c := &runCtx{src: src, lltab: NewLLTab(), out: &out, errOut: io.Discard, family: unix.AF_INET}
		if err := routeGet(c, []string{"192.0.2.5"}); err != nil {
			t.Fatalf("routeGet: %v", err)
		}
		if out.Len() != 0 {
			t.Errorf("stdout = %q, want nothing", out.String())
		}
	})
}

// fixedTalk answers every get with one body and every dump with nothing.
type fixedTalk struct{ body []byte }

func (f fixedTalk) Dump([]byte, uint16) ([][]byte, error) { return nil, nil }

func (f fixedTalk) Talk([]byte, uint16) ([]byte, error) { return f.body, nil }

// connectedTalk answers each RTM_GETROUTE from replies in turn and keeps the
// requests; any link get is ENODEV.
type connectedTalk struct {
	replies [][]byte
	sent    [][]byte
}

func (c *connectedTalk) Dump([]byte, uint16) ([][]byte, error) { return nil, nil }

func (c *connectedTalk) Talk(request []byte, _ uint16) ([]byte, error) {
	if requestTypeOf(request) != unix.RTM_GETROUTE {
		return nil, unix.ENODEV
	}
	if len(c.sent) == len(c.replies) {
		return nil, unix.ENETUNREACH
	}
	c.sent = append(c.sent, zeroSeqPidCopy(request))
	return c.replies[len(c.sent)-1], nil
}

// TestRouteGetConnected is iproute_get after its first talk: `connected`
// prints the reply, sends the first request again and prints that one too.
//
// go test ./internal/goip/ -run TestRouteGetConnected
func TestRouteGetConnected(t *testing.T) {
	reply := func(attrs ...[]byte) []byte {
		b := make([]byte, xtcpnl.RtMsgSizeCst)
		b[0], b[1], b[5], b[7] = unix.AF_INET, 32, unix.RTPROT_BOOT, unix.RTN_UNICAST
		return bytes.Join(append([][]byte{b, goipRtattr(unix.RTA_DST, []byte{192, 0, 2, 5})}, attrs...), nil)
	}
	src := goipRtattr(unix.RTA_PREFSRC, []byte{192, 0, 2, 1})
	const line = "192.0.2.5 src 192.0.2.1 \n"
	tests := []struct {
		description string
		family      uint8
		json        bool
		args        string
		replies     [][]byte
		expected    string
		wantGets    int
		wantErr     error
		wantErrText string
	}{
		{description: "positive: connected prints both replies", args: "192.0.2.5 connected",
			replies: [][]byte{reply(src), reply(src)}, expected: line + line, wantGets: 2},
		{description: "positive: without it there is one", args: "192.0.2.5",
			replies: [][]byte{reply(src), reply(src)}, expected: line, wantGets: 1},
		{description: "boundary: a reply with neither prefsrc nor src is printed, then refused", args: "192.0.2.5 connected",
			replies: [][]byte{reply(), reply()}, expected: "192.0.2.5 \n", wantGets: 1,
			wantErr: ErrInvalidArgument, wantErrText: "Failed to connect the route"},
		{description: "negative: the second get fails", args: "192.0.2.5 connected",
			replies: [][]byte{reply(src)}, expected: line, wantGets: 1, wantErr: unix.ENETUNREACH},
		{description: "corner: `from` turns connected off", args: "192.0.2.5 connected from 192.0.2.1",
			replies: [][]byte{reply(src), reply(src)}, expected: line, wantGets: 1},
		{description: "corner: under -j the second reply is text", json: true, args: "192.0.2.5 connected",
			replies:  [][]byte{reply(src), reply(src)},
			expected: `[{"dst":"192.0.2.5","prefsrc":"192.0.2.1","flags":[]}]` + "\n" + line, wantGets: 2},
		{description: "corner: -6 prints no IPv4 reply, an empty array under -j", family: unix.AF_INET6, json: true,
			args: "2001:db8::5", replies: [][]byte{reply(src)}, expected: "[]\n", wantGets: 1},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			talk := &connectedTalk{replies: tc.replies}
			var out bytes.Buffer
			c := &runCtx{src: talk, lltab: NewLLTab(), out: &out, errOut: io.Discard, family: tc.family, json: tc.json}
			err := routeGet(c, strings.Fields(tc.args))
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), tc.wantErrText) {
				t.Errorf("err = %q, want %q in it", err, tc.wantErrText)
			}
			if out.String() != tc.expected {
				t.Errorf("stdout = %q, want %q", out.String(), tc.expected)
			}
			if len(talk.sent) != tc.wantGets {
				t.Fatalf("%d route gets, want %d", len(talk.sent), tc.wantGets)
			}
			if tc.wantGets == 2 && !bytes.Equal(talk.sent[0], talk.sent[1]) {
				t.Errorf("the second get differs:\n%x\n%x", talk.sent[0], talk.sent[1])
			}
		})
	}
}
