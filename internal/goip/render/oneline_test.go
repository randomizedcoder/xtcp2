package render

import (
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// go test ./internal/goip/render/ -run TestOneline
func TestOneline(t *testing.T) {
	tests := []struct {
		description string
		in          string
		expected    string
		expectedAll string // a message whose last break is print_nl
	}{
		{"positive: inner breaks become backslashes, the last stays", "a\n    b\n", "a\\    b\n", `a\    b\`},
		{"boundary: one line", "a\n", "a\n", `a\`},
		{"boundary: nothing", "", "", ""},
		{"negative: no break, nothing to change", "a b", "a b", "a b"},
		{"corner: two breaks at the end, one of them kept", "a\n\n", "a\\\n", `a\\`},
		{"corner: a backslash in the text stays", "a\\b\nc\n", "a\\b\\c\n", `a\b\c\`},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := Oneline(tt.in); got != tt.expected {
				t.Errorf("Oneline = %q, want %q", got, tt.expected)
			}
			if got := OnelineAll(tt.in); got != tt.expectedAll {
				t.Errorf("OnelineAll = %q, want %q", got, tt.expectedAll)
			}
		})
	}
}

// go test ./internal/goip/render/ -run TestLinkViewOnelineText
func TestLinkViewOnelineText(t *testing.T) {
	tests := []struct {
		description string
		alias       string
		altNames    []string
		expected    string // what follows the link/ line
	}{
		{"positive: an alias and an altname go on the line", "uplink", []string{"alt"}, `\    alias uplink\    altname alt` + "\n"},
		{"boundary: neither", "", nil, "\n"},
		{"corner: a newline in an alias stays one, as in ip", "two\nlines", nil, `\    alias two` + "\nlines\n"},
		{"corner: a newline in an altname stays one", "", []string{"a\nb", "c"}, `\    altname a` + "\nb" + `\    altname c` + "\n"},
		{"negative: a backslash in an alias is not a break", `a\b`, nil, `\    alias a\b` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			li := xtcpnl.LinkInfo{Index: 4, Name: "d0", AltNames: tt.altNames}
			v := LinkViewOf(li, fakeNames{})
			v.IfAlias = tt.alias
			bare := li
			bare.AltNames = nil
			head := Oneline(LinkViewOf(bare, fakeNames{}).Text())
			if got, want := v.OnelineText(), head[:len(head)-1]+tt.expected; got != want {
				t.Errorf("got  %q\nwant %q", got, want)
			}
		})
	}
}

// go test ./internal/goip/render/ -run TestGenlOneline
func TestGenlOneline(t *testing.T) {
	tests := []struct {
		description string
		render      func(string) string
		in          string
		expected    string
	}{
		{"positive: an IP tunnel ends in print_nl", L2tpTunnelOneline, "Tunnel 2, encap IP\n  Peer tunnel 2\n", `Tunnel 2, encap IP\  Peer tunnel 2\`},
		{"corner: a UDP tunnel's checksum line ends in a newline", L2tpTunnelOneline, "Tunnel 1, encap UDP\n  UDP checksum: disabled\n",
			`Tunnel 1, encap UDP\  UDP checksum: disabled` + "\n"},
		{"boundary: no tunnel", L2tpTunnelOneline, "", ""},
		{"boundary: no session", L2tpSessionOneline, "", ""},
		{"corner: a session's offsets line keeps its newline", L2tpSessionOneline, "Session 1\n" + l2tpOffsetsCst + "  cookie 01\n",
			`Session 1\` + l2tpOffsetsCst + "  cookie 01\n"},
		{"negative: a session with no offsets line is one line", L2tpSessionOneline, "Session 1\n  x\n", `Session 1\  x` + "\n"},
		{"boundary: no SecY", MacsecOneline, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := tt.render(tt.in); got != tt.expected {
				t.Errorf("got  %q\nwant %q", got, tt.expected)
			}
		})
	}
}
