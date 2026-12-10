package xtcpnl

// The W6 rows' O3/O4 (tools/nlcapgen matrix_w6.go): ip sr and ip ioam.
// Every SEG6 and IOAM6 message in a row's captures (requests included)
// decodes through ParseSeg6 or ParseIOAM6, and each key, namespace and
// schema a show printed equals a decoded reply, in order. The SR1 row's
// request carries SECRETLEN 0 for its 256-byte secret.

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
	srHmacRE   = regexp.MustCompile(`^hmac (\d+) algo `)
	ioamNsRE   = regexp.MustCompile(`^namespace (\d+)`)
	ioamSchRE  = regexp.MustCompile(`^schema (\d+)`)
	w6Families = map[string]string{"sr": Seg6GenlName, "ioam": IOAM6GenlName}
)

func TestWsW6Corpus(t *testing.T) {
	type counts struct{ replies, entries int }
	got := map[string]*counts{"sr": {}, "ioam": {}}
	sr1 := false
	for _, dir := range wsRows(t) {
		row := wsLoadRow(t, dir)
		fam, _, _ := strings.Cut(row.ID, "/")
		genl, ok := w6Families[fam]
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
					if m.h.Type != id {
						continue
					}
					req := m.h.Flags&unix.NLM_F_REQUEST != 0
					switch fam {
					case "sr":
						d, err := ParseSeg6(m.body)
						if err != nil {
							t.Fatalf("%s: %v", c.pcap, err)
						}
						if req && row.ID == "sr/secret-256" && d.SecretLen != nil && *d.SecretLen == 0 {
							sr1 = true
						}
						if !req && d.HmacKeyID != nil {
							want = append(want, fmt.Sprintf("hmac %d", *d.HmacKeyID))
						}
					case "ioam":
						d, err := ParseIOAM6(m.body)
						if err != nil {
							t.Fatalf("%s: %v", c.pcap, err)
						}
						switch {
						case req:
						case d.NsID != nil:
							want = append(want, fmt.Sprintf("namespace %d", *d.NsID))
						case d.ScID != nil:
							want = append(want, fmt.Sprintf("schema %d", *d.ScID))
						}
					}
					if !req {
						got[fam].replies++
					}
				}
				_, _, j := rtcfgVerbW2(c.cmd)
				if !okRC || j || !strings.Contains(c.cmd, " show") {
					continue
				}
				var printed []string
				for _, l := range strings.Split(string(out), "\n") {
					l = strings.TrimPrefix(l, "Enter secret for HMAC key ID (blank to delete): ")
					if m := srHmacRE.FindStringSubmatch(l); m != nil {
						printed = append(printed, "hmac "+m[1])
					} else if m := ioamNsRE.FindStringSubmatch(l); m != nil {
						printed = append(printed, "namespace "+m[1])
					} else if m := ioamSchRE.FindStringSubmatch(l); m != nil {
						printed = append(printed, "schema "+m[1])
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
	if !sr1 {
		t.Error("sr/secret-256's request does not carry SECRETLEN 0 (SR1)")
	}
}
