//go:build goip_write

package goip

import (
	"bytes"
	"encoding/hex"
	"strconv"
	"strings"
	"testing"
)

// TestParseMacsecLinkArgs runs macsec_parse_opt's words (ip/ipmacsec.c:
// 1343-1533) to the IFLA_INFO_DATA they build, or to the exit their
// refusal takes. expected is "rc N" for a refusal, else the nest's hex;
// warn, when set, is what goes to stderr on the way.
//
// go test -tags goip_write ./internal/goip/ -run TestParseMacsecLinkArgs
func TestParseMacsecLinkArgs(t *testing.T) {
	tests := []struct {
		description string
		args        string
		warn        string
		expected    string
	}{
		{description: "positive: port 1", args: "port 1", expected: "060002000001" + "0000"},
		{description: "positive: address then port, make_sci's SCI", args: "address 02:00:00:00:00:09 port 5",
			expected: "0c0001000200000000090005"},
		{description: "positive: the cipher and icvlen held to the end, after encrypt",
			args:     "port 1 cipher gcm-aes-256 encrypt on icvlen 16",
			expected: "060002000001" + "0000" + "0500070001000000" + "0c0004000200000100c28000" + "0500030010000000"},
		{description: "positive: an upper-case cipher name", args: "cipher GCM-AES-XPN-128",
			expected: "0c0004000300000100c28000"},
		{description: "positive: replay on window 32, the window before replay", args: "replay on window 32",
			expected: "0800050020000000" + "05000c0001000000"},
		{description: "positive: validate by matches' prefix, no warning", args: "validate ch",
			expected: "05000d0001000000"},
		{description: "positive: offload by prefix, matches_warn's warning", args: "offload ph",
			warn:     "WARNING: 'ph' matches 'phy' by prefix.",
			expected: "05000f0001000000"},
		{description: "negative: an unknown word is the line and usage, rc 1", args: "port 1 frob", expected: "rc 1"},
		{description: "negative: port then address leaves address to the loop, unknown, rc 1",
			args: "port 1 address 02:00:00:00:00:09", expected: "rc 1"},
		{description: "negative: port 0 is invarg's, rc 255", args: "port 0", expected: "rc 255"},
		{description: "negative: sci after address is invarg's expected port, rc 255",
			args: "address 02:00:00:00:00:09 sci 1", expected: "rc 255"},
		{description: "negative: a second cipher is duparg's, rc 255", args: "cipher default cipher default",
			expected: "rc 255"},
		{description: "negative: a second encodingsa is duparg2's, rc 255", args: "encodingsa 1 encodingsa 2",
			expected: "rc 255"},
		{description: "negative: an on/off word neither is parse_on_off's, rc 1", args: "encrypt yes", expected: "rc 1"},
		{description: "negative: a window with no replay, rc 1", args: "window 32", expected: "rc 1"},
		{description: "negative: replay on with no window, rc 1", args: "replay on", expected: "rc 1"},
		{description: "negative: scb with end_station, rc 1", args: "end_station on scb on", expected: "rc 1"},
		{description: "boundary: icvlen 8, the least", args: "icvlen 8", expected: "0500030008000000"},
		{description: "boundary: icvlen 7 is below the range, rc 255", args: "icvlen 7", expected: "rc 255"},
		{description: "boundary: icvlen 17 is above it, rc 255", args: "icvlen 17", expected: "rc 255"},
		{description: "boundary: encodingsa 3, get_an's last", args: "encodingsa 3", expected: "0500060003000000"},
		{description: "boundary: encodingsa 4 is invarg's, rc 255", args: "encodingsa 4", expected: "rc 255"},
		{description: "boundary: replay on window 0", args: "replay on window 0",
			expected: "0800050000000000" + "05000c0001000000"},
		{description: "boundary: port 65535", args: "port 65535", expected: "06000200ffff0000"},
		{description: "negative: address alone, refused since 7.4.0 (MS2), rc 255", args: "address 02:00:00:00:00:09",
			expected: "rc 255"},
		{description: "negative: address then another word, refused before that word is read, rc 255",
			args: "address 02:00:00:00:00:09 frob", expected: "rc 255"},
		{description: "corner: sci 0 is a zero SCI, so port 0 is sent", args: "sci 0", expected: "06000200" + "0000" + "0000"},
		{description: "corner: replay off window 32 drops the window", args: "replay off window 32",
			expected: "05000c0000000000"},
		{description: "boundary: window 4294967295, sent since 7.4.0 (MS3)", args: "replay on window 4294967295",
			expected: "08000500ffffffff" + "05000c0001000000"},
		{description: "negative: window 4294967295 with no replay, rc 1", args: "window 4294967295", expected: "rc 1"},
		{description: "boundary: window 4294967296 is past get_u32, rc 255", args: "replay on window 4294967296", expected: "rc 255"},
		{description: "corner: a missing value is incomplete_command, rc 255", args: "port 1 cipher", expected: "rc 255"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var errOut bytes.Buffer
			b, err := macsecLinkData(&errOut, strings.Fields(tc.args))
			got := hex.EncodeToString(b)
			if err != nil {
				got = "rc " + strconv.Itoa(exitCodeOf(err))
			}
			if got != tc.expected {
				t.Errorf("got %s (%v), want %s", got, err, tc.expected)
			}
			if !strings.Contains(errOut.String(), tc.warn) || tc.warn == "" && errOut.Len() != 0 {
				t.Errorf("stderr %q, want %q", errOut.String(), tc.warn)
			}
		})
	}
}
