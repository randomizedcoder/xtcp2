package xtcpnl

// The W7 rows' O3/O4 (tools/nlcapgen matrix_w7.go): ip tcp_metrics and ip
// mptcp's writes. Every tcp_metrics and mptcp_pm message in a row's
// captures decodes through ParseTCPMetrics or ParseMPTCPPM, and each entry
// a show printed equals a decoded reply, in order: a metrics entry's
// destination and source, an endpoint's address and id, the limits.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

var (
	tcpmLineRE  = regexp.MustCompile(`^(\S+) age .* source (\S+)$`)
	mptcpEpRE   = regexp.MustCompile(`^(\S+) id (\d+) `)
	mptcpLimRE  = regexp.MustCompile(`^add_addr_accepted (\d+) subflows (\d+) $`)
	w7Families  = map[string]string{"tcpm": TCPMetricsGenlName, "mptcpwrite": MPTCPPMGenlName}
	w7ShowVerbs = map[string]bool{"show": true, "list": true}
)

func TestWsW7Corpus(t *testing.T) {
	type counts struct{ replies, entries int }
	got := map[string]*counts{"tcpm": {}, "mptcpwrite": {}}
	for _, dir := range wsRows(t) {
		row := wsLoadRow(t, dir)
		fam, _, _ := strings.Cut(row.ID, "/")
		genl, ok := w7Families[fam]
		if !ok || strings.Contains(filepath.ToSlash(dir), "/ws-ip730/") {
			continue
		}
		t.Run(row.Env.Kernel+"/"+row.ID, func(t *testing.T) {
			if row.Result.Status != "OK" {
				return // TestWsCorpusRows fails it
			}
			var raw struct {
				Readback []struct{ Name, Cmd, Proto string } `json:"readback"`
			}
			data, err := os.ReadFile(filepath.Join(dir, "cmd.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, &raw); err != nil {
				t.Fatal(err)
			}
			type capture struct{ pcap, out, cmd string }
			caps := []capture{{"ip.pcap", "ip.out", row.Cmd}}
			for _, rb := range raw.Readback {
				caps = append(caps, capture{"netlink_" + rb.Proto + "_" + rb.Name + ".pcap", rb.Name + ".out", rb.Cmd})
			}
			for i, c := range caps {
				okRC := i > 0 || (row.Result.RC != nil && *row.Result.RC == 0)
				out, err := os.ReadFile(filepath.Join(dir, c.out))
				if err != nil {
					t.Fatal(err)
				}
				msgs := pcapNlMsgs(t, filepath.Join(dir, c.pcap))
				id, resolved := w4GenlID(msgs, genl)
				if !resolved {
					continue
				}
				var want []string
				for _, m := range msgs {
					if m.h.Type != id || m.h.Flags&unix.NLM_F_REQUEST != 0 {
						continue
					}
					got[fam].replies++
					if fam == "tcpm" {
						d, err := ParseTCPMetrics(m.body)
						if err != nil {
							t.Fatalf("%s: %v", c.pcap, err)
						}
						want = append(want, d.Addr.String()+" "+d.Saddr.String())
						continue
					}
					d, err := ParseMPTCPPM(m.body)
					if err != nil {
						t.Fatalf("%s: %v", c.pcap, err)
					}
					switch {
					case d.Addr != nil && d.Addr.ID != nil:
						want = append(want, fmt.Sprintf("%s %d", d.Addr.Addr, *d.Addr.ID))
					case d.Subflows != nil || d.RcvAddAddrs != nil:
						var acc, sub uint32
						if d.RcvAddAddrs != nil {
							acc = *d.RcvAddAddrs
						}
						if d.Subflows != nil {
							sub = *d.Subflows
						}
						want = append(want, fmt.Sprintf("limits %d %d", acc, sub))
					}
				}
				_, _, j := rtcfgVerbW2(c.cmd)
				f := strings.Fields(c.cmd)
				show := false
				for _, w := range f {
					show = show || w7ShowVerbs[w]
				}
				if !okRC || j || !show {
					continue
				}
				var printed []string
				for _, l := range strings.Split(string(out), "\n") {
					if m := tcpmLineRE.FindStringSubmatch(l); m != nil && fam == "tcpm" {
						printed = append(printed, m[1]+" "+m[2])
					} else if m := mptcpEpRE.FindStringSubmatch(l); m != nil && fam == "mptcpwrite" {
						printed = append(printed, m[1]+" "+m[2])
					} else if m := mptcpLimRE.FindStringSubmatch(l); m != nil {
						printed = append(printed, "limits "+m[1]+" "+m[2])
					}
				}
				if err := rtcfgSubseqW2(printed, want); err != nil {
					t.Errorf("%s (%s): %v", c.pcap, c.cmd, err)
				}
				got[fam].entries += len(printed)
			}
		})
	}
	for fam, c := range got {
		t.Logf("%s: decoded %d replies, held %d printed entries to them", fam, c.replies, c.entries)
		if c.replies == 0 || c.entries == 0 {
			t.Errorf("%s: checked nothing", fam)
		}
	}
}
