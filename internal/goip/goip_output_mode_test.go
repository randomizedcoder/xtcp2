package goip

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRunOutputModes covers -br and -o once an object is named (A3-T01,
// A3-T02).
//
// Each rendered row compares stdout with the mixed_links sidecar of the form
// ip prints, so a row whose extra option ip ignores names the same sidecar.
// An address write ignores both options. TestWsOutm holds the other objects.
//
// go test ./internal/goip/ -run TestRunOutputModes
func TestRunOutputModes(t *testing.T) {
	type result struct {
		code      int
		stderr    string // a fragment that must appear
		writeSlug string // the slug whose write GOIP_WRITE_OUT must hold; "" for no file
		sidecar   string // the mixed_links sidecar stdout must equal; "" for no output
	}
	const (
		unknown = "is unknown"
	)
	mixed := filepath.Join(linkWriteDir, "addr-show", "mixed_links")
	briefPcap := filepath.Join(mixed, "netlink_route_getaddr_br.pcap")
	briefJSONPcap := filepath.Join(mixed, "netlink_route_getaddr_br_json.pcap")
	onelinePcap := filepath.Join(mixed, "netlink_route_getaddr_o.pcap")
	addPcap := filepath.Join(addrWriteCorpusDir, "add_v4", "ip.pcap")
	tests := []struct {
		description string
		pcap        string
		args        string
		expected    result
	}{
		{description: "positive: -br addr show renders the brief listing",
			pcap: briefPcap, args: "-br addr show",
			expected: result{code: ExitOK, sidecar: "ip_addr_br"}},
		{description: "positive: -o addr show renders one line per address",
			pcap: onelinePcap, args: "-o addr show",
			expected: result{code: ExitOK, sidecar: "ip_addr_o"}},
		{description: "corner: -br and -j together render the brief JSON",
			pcap: briefJSONPcap, args: "-br -j addr show",
			expected: result{code: ExitOK, sidecar: "ip_addr_br_json"}},
		{description: "corner: the abbreviation a with no verb is address show",
			pcap: briefPcap, args: "-br a",
			expected: result{code: ExitOK, sidecar: "ip_addr_br"}},
		{description: "corner: -br wins over -o",
			pcap: briefPcap, args: "-br -o addr show",
			expected: result{code: ExitOK, sidecar: "ip_addr_br"}},
		{description: "corner: -br -d prints no detail",
			pcap: briefPcap, args: "-br -d addr show",
			expected: result{code: ExitOK, sidecar: "ip_addr_br"}},
		{description: "corner: -br -s prints no counters",
			pcap: briefPcap, args: "-br -s addr show",
			expected: result{code: ExitOK, sidecar: "ip_addr_br"}},
		{description: "corner: -o -d prints no link detail",
			pcap: onelinePcap, args: "-o -d addr show",
			expected: result{code: ExitOK, sidecar: "ip_addr_o"}},
		{description: "corner: -o drops type X_slave, which print_linkinfo would test (OL5)",
			pcap: onelinePcap, args: "-o addr show type vrf_slave",
			expected: result{code: ExitOK, sidecar: "ip_addr_o"}},
		{description: "boundary: -on is -oneline's prefix",
			pcap: onelinePcap, args: "-on addr show",
			expected: result{code: ExitOK, sidecar: "ip_addr_o"}},
		{description: "corner: -br is ignored by an address write, as in ip",
			pcap: addPcap, args: "-br addr add 192.0.2.10/24 dev d0",
			expected: result{code: ExitOK, writeSlug: "add_v4"}},
		{description: "negative: -br does not make an unknown selector good",
			pcap: briefPcap, args: "-br addr show scope frob",
			expected: result{code: ExitUsage, stderr: "frob"}},
		{description: "boundary: -b with addr is unknown, not brief",
			pcap: briefPcap, args: "-b addr show",
			expected: result{code: ExitUsage, stderr: unknown}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			t.Setenv("GOIP_REPLAY", tc.pcap)
			out := filepath.Join(t.TempDir(), "write.bin")
			t.Setenv(writeOutEnvCst, out)
			var stdout, stderr bytes.Buffer
			code := Run(strings.Fields(tc.args), &stdout, &stderr)
			skipIfNotCompiledText(t, stderr.String())
			if code != tc.expected.code {
				t.Errorf("code = %d, want %d; stderr %q", code, tc.expected.code, stderr.String())
			}
			var want []byte
			if tc.expected.sidecar != "" {
				var err error
				if want, err = os.ReadFile(filepath.Join(mixed, tc.expected.sidecar)); err != nil {
					t.Fatal(err)
				}
			}
			if !bytes.Equal(stdout.Bytes(), want) {
				t.Errorf("stdout = %q, want %q", stdout.String(), want)
			}
			if !strings.Contains(stderr.String(), tc.expected.stderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tc.expected.stderr)
			}
			if tc.expected.stderr != unknown && strings.Contains(stderr.String(), unknown) {
				t.Errorf("stderr = %q, want the option accepted", stderr.String())
			}
			got, rerr := os.ReadFile(out)
			switch {
			case tc.expected.writeSlug == "" && rerr == nil:
				t.Errorf("wrote %x, want no file", got)
			case tc.expected.writeSlug != "":
				if want := addrSlugWrite(t, tc.expected.writeSlug); !bytes.Equal(zeroSeqPidCopy(got), want) {
					t.Errorf("wrote %x (%v)\nwant  %x", zeroSeqPidCopy(got), rerr, want)
				}
			}
		})
	}
}
