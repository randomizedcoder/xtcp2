package goip

import (
	"errors"
	"fmt"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// TestGoipTunnel6Unit holds ip6tunnel.c parse_args' arms, as goip mirrors
// them (obj_tunnel6.go), to ip's semantics: the mode words, encaplimit,
// the hop limit, flowlabel, tclass and dscp, and which words take a value.
func TestGoipTunnel6Unit(t *testing.T) {
	t.Run("mode", func(t *testing.T) {
		tests := []struct {
			description string
			mode        string
			expected    string // proto iflags, or "usage"
		}{
			{"positive: ip6ip6", "ip6ip6", "41 0x0"},
			{"positive: ipip6", "ipip6", "4 0x0"},
			{"positive: ip6gre", "ip6gre", "47 0x0"},
			{"positive: vti6 sets VTI_ISVTI", "vti6", "41 0x100"},
			{"boundary: any is protocol 0", "any", "0 0x0"},
			{"negative: an unknown mode", "frob", "usage"},
			{"corner: an abbreviation is not a mode", "ip6", "usage"},
		}
		for _, tc := range tests {
			t.Run(tc.description, func(t *testing.T) {
				var p xtcpnl.IP6TnlParm2
				got := "usage"
				if err := tnlModeV6(&p, tc.mode); err == nil {
					got = fmt.Sprintf("%d %#x", p.Proto, p.IFlags)
				} else if !errors.Is(err, ErrTunnelUsage) {
					got = err.Error()
				}
				if got != tc.expected {
					t.Errorf("got %q, want %q", got, tc.expected)
				}
			})
		}
	})
	t.Run("value", func(t *testing.T) {
		tests := []struct {
			description string
			word, value string
			expected    string // taken encaplimit hoplimit flowinfo flags, or "usage"
		}{
			{"positive: encaplimit 4", "encaplimit", "4", "true 4 0 0x0 0x0"},
			{"positive: hoplimit 64", "hoplimit", "64", "true 0 64 0x0 0x0"},
			{"positive: flowlabel 0x12345", "flowlabel", "0x12345", "true 0 0 0x12345 0x0"},
			{"positive: tclass 0x10 lands in bits 20-27", "tclass", "0x10", "true 0 0 0x1000000 0x0"},
			{"boundary: encaplimit 0", "encaplimit", "0", "true 0 0 0x0 0x0"},
			{"boundary: encaplimit 255", "encaplimit", "255", "true 255 0 0x0 0x0"},
			{"boundary: encaplimit none sets IGN_ENCAP_LIMIT", "encaplimit", "none", "true 0 0 0x0 0x1"},
			{"boundary: flowlabel 0xfffff, the mask", "flowlabel", "0xfffff", "true 0 0 0xfffff 0x0"},
			{"negative: flowlabel past the mask", "flowlabel", "0x100000", "usage"},
			{"negative: a hop limit that is not a number", "hoplimit", "x", "usage"},
			{"negative: dscp other than inherit", "dscp", "7", "usage"},
			{"negative: a word that is not a value arm", "frob", "1", "false 0 0 0x0 0x0"},
			{"corner: a bad encaplimit leaves 0 (T20)", "encaplimit", "x", "true 0 0 0x0 0x0"},
			{"corner: tclass inherit sets USE_ORIG_TCLASS", "tclass", "inherit", "true 0 0 0x0 0x2"},
			{"corner: flowlabel inherit sets USE_ORIG_FLOWLABEL", "flowlabel", "inherit", "true 0 0 0x0 0x4"},
			{"corner: dscp inherit sets RCV_DSCP_COPY", "dscp", "inherit", "true 0 0 0x0 0x10"},
			{"corner: dsfield is matched by prefix, as tclass", "dsf", "0x10", "true 0 0 0x1000000 0x0"},
		}
		for _, tc := range tests {
			t.Run(tc.description, func(t *testing.T) {
				var p xtcpnl.IP6TnlParm2
				taken, err := tnl6Value(&p, tc.word, tc.value)
				got := fmt.Sprintf("%t %d %d %#x %#x", taken, p.EncapLimit, p.HopLimit, p.FlowInfo, p.Flags)
				if err != nil {
					got = "usage"
					if !errors.Is(err, ErrTunnelUsage) {
						got = err.Error()
					}
				}
				if got != tc.expected {
					t.Errorf("got %q, want %q", got, tc.expected)
				}
			})
		}
	})
	t.Run("takes value", func(t *testing.T) {
		tests := []struct {
			description string
			word        string
			expected    bool
		}{
			{"positive: remote", "remote", true},
			{"positive: encaplimit", "encaplimit", true},
			{"negative: a flag word takes none", "seq", false},
			{"boundary: the shortest dsfield prefix ip accepts", "dsf", true},
			{"corner: fl is flowlabel", "fl", true},
		}
		for _, tc := range tests {
			t.Run(tc.description, func(t *testing.T) {
				if got := tnl6TakesValue(tc.word); got != tc.expected {
					t.Errorf("tnl6TakesValue(%q) = %t, want %t", tc.word, got, tc.expected)
				}
			})
		}
	})
}
