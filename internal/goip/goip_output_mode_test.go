package goip

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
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
			expected: result{code: ExitMinusOne, stderr: "frob"}},
		{description: "boundary: -b is -batch, not brief, so addr is a file",
			pcap: briefPcap, args: "-b addr show",
			expected: result{code: ExitUsage, stderr: "cannot open file \"addr\""}},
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

// TestIPv6AddressGroup checks that the link dump carries group information
// while the address request and output stay IPv6-only (AG1).
func TestIPv6AddressGroup(t *testing.T) {
	addr := func(idx uint32, ip string) []byte {
		return catBytes([]byte{unix.AF_INET6, 64, unix.IFA_F_PERMANENT, 0}, le32(idx), nla(unix.IFA_ADDRESS, addrBytes(ip)))
	}
	replies := typedStatsSource{
		unix.RTM_NEWLINK: {
			catBytes(newLinkBody(3, "d0"), nla(unix.IFLA_GROUP, le32(0))),
			catBytes(newLinkBody(4, "d1"), nla(unix.IFLA_GROUP, le32(7))),
			newLinkBody(5, "unknown"),
		},
		unix.RTM_NEWADDR: {addr(3, "2001:db8::1"), addr(4, "2001:db8::2"), addr(5, "2001:db8::3")},
	}
	for _, tc := range []struct {
		group string
		brief bool
		want  string
	}{
		{"default", true, "d0               2001:db8::1/64 \n"},
		{"7", false, "4: d1    inet6 2001:db8::2/64 scope global \n"},
		{"8", true, ""},
	} {
		t.Run(tc.group, func(t *testing.T) {
			src := &recordingSource{inner: replies}
			var out bytes.Buffer
			c := newRunCtx(nil, &out, io.Discard)
			c.src, c.family, c.brief, c.oneline = src, unix.AF_INET6, tc.brief, !tc.brief
			if err := addrShow(c, []string{"group", tc.group}); err != nil {
				t.Fatal(err)
			}
			if len(src.requests) != 2 || src.requests[0][xtcpnl.NlMsgHdrSizeCst] != unix.AF_UNSPEC ||
				src.requests[1][xtcpnl.NlMsgHdrSizeCst] != unix.AF_INET6 {
				t.Errorf("want AF_UNSPEC links then AF_INET6 addresses, got %x", src.requests)
			}
			if got := out.String(); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// BenchmarkBriefLinks tracks the cost of rendering large interface lists.
func BenchmarkBriefLinks(b *testing.B) {
	for _, n := range []int{1000, 4000} {
		links := make([]xtcpnl.LinkInfo, n)
		for i := range links {
			links[i] = xtcpnl.LinkInfo{Index: int32(i + 1), Name: fmt.Sprintf("veth%d", i),
				HasOperState: true, Flags: unix.IFF_UP | unix.IFF_MULTICAST}
		}
		for _, json := range []bool{false, true} {
			b.Run(fmt.Sprintf("links=%d/json=%v", n, json), func(b *testing.B) {
				c := newRunCtx(nil, io.Discard, io.Discard)
				c.json, c.brief = json, true
				f := addrFilter{family: unix.AF_PACKET, group: -1}
				b.ReportAllocs()
				for b.Loop() {
					if err := renderAddrBrief(c, nil, &f, links, nil); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// TestOnelineAddressLabel feeds the same label through all three printers.
func TestOnelineAddressLabel(t *testing.T) {
	body := catBytes(monAddrBody(3), nla(unix.IFA_LABEL, strz("d0:foo\nbar")))
	const line = "    inet 10.0.0.1/24 scope global d0:foo\nbar\n"
	var out bytes.Buffer
	c := newRunCtx(nil, &out, io.Discard)
	c.oneline = true
	c.src = typedStatsSource{unix.RTM_NEWLINK: {newLinkBody(3, "d0")}, unix.RTM_NEWADDR: {body}}
	if err := addrShow(c, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "3: d0"+line; got != want {
		t.Errorf("show got %q, want %q", got, want)
	}

	out.Reset()
	m := newMonitor(c, &monitorArgs{})
	if err := m.accept(monMsg(unix.RTM_NEWADDR, body)); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "3: d0"+line; got != want {
		t.Errorf("monitor got %q, want %q", got, want)
	}

	out.Reset()
	record := monFileRecord(unix.RTM_NEWADDR, body, uint32(xtcpnl.NlMsgHdrSizeCst+len(body)))
	c.in = bytes.NewReader(catBytes(le32(addrDumpMagicCst), record))
	if err := addrShowdump(c, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "if3:\\"+line; got != want {
		t.Errorf("showdump got %q, want %q", got, want)
	}
}
