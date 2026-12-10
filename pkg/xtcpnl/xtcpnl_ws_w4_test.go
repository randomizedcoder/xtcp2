package xtcpnl

// The W4 rows' O3/O4 (tools/nlcapgen matrix_w4.go): ip l2tp, ip fou's
// writes and ip ila. Every reply of the family (its genl id resolved from
// the capture's CTRL_CMD_NEWFAMILY) decodes through ParseL2TP, ParseFOU or
// ParseILA, and each entry a show printed equals a decoded one, in order:
// l2tp's tunnel and session ids, fou's port, ipproto or gue and family,
// ila's locator match and locator.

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

// w4GenlID is family name's id, from the capture's CTRL_CMD_NEWFAMILY reply.
func w4GenlID(msgs []capturedNlMsg, name string) (uint16, bool) {
	for _, m := range msgs {
		if m.h.Type != ethGenlCtrl || m.h.Flags&unix.NLM_F_REQUEST != 0 {
			continue
		}
		if f, err := ParseGenericNetlinkFamily(m.body); err == nil && f.Name == name {
			return f.ID, true
		}
	}
	return 0, false
}

// ilaLoc formats a 64-bit locator as ip does: four 16-bit groups in hex.
func ilaLoc(v uint64) string {
	return fmt.Sprintf("%x:%x:%x:%x", v>>48, (v>>32)&0xffff, (v>>16)&0xffff, v&0xffff)
}

func TestIlaLoc(t *testing.T) {
	cases := []struct {
		description string
		v           uint64
		expected    string
	}{
		{"positive: a documentation locator", 0x20010db800010002, "2001:db8:1:2"},
		{"boundary: zero", 0, "0:0:0:0"},
		{"boundary: all ones", ^uint64(0), "ffff:ffff:ffff:ffff"},
		{"corner: a low group alone", 1, "0:0:0:1"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if got := ilaLoc(tc.v); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

var (
	l2tpTunnelRE  = regexp.MustCompile(`^Tunnel (\d+), encap (\S+)$`)
	l2tpSessionRE = regexp.MustCompile(`^Session (\d+) in tunnel (\d+)$`)
	fouLineRE     = regexp.MustCompile(`^port (\d+) (gue|ipproto \d+)`)
	ilaLineRE     = regexp.MustCompile(`^(\S+)\s+(\S+)\s`)
)

// w4Counts is how much the W4 oracle checked.
type w4Counts struct{ replies, entries int }

func TestWsW4Corpus(t *testing.T) {
	fams := map[string]string{"l2tp": L2TPGenlName, "fouwrite": FOUGenlName, "ilaobj": ILAGenlName}
	counts := map[string]*w4Counts{}
	for f := range fams {
		counts[f] = &w4Counts{}
	}
	for _, dir := range wsRows(t) {
		row := wsLoadRow(t, dir)
		fam, _, _ := strings.Cut(row.ID, "/")
		genl, ok := fams[fam]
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
				n, replies, err := w4Check(pcapNlMsgs(t, filepath.Join(dir, c.pcap)), fam, genl, c.cmd, string(out), okRC)
				if err != nil {
					t.Errorf("%s (%s): %v", c.pcap, c.cmd, err)
				}
				counts[fam].replies += replies
				counts[fam].entries += n
			}
		})
	}
	for fam, c := range counts {
		t.Logf("%s: decoded %d replies, held %d printed entries to them", fam, c.replies, c.entries)
		if c.replies == 0 || c.entries == 0 {
			t.Errorf("%s: checked nothing: are its rows under testdata/*/ws?", fam)
		}
	}
}

// w4Check decodes a capture's replies and, for a show that succeeded,
// holds the printed entries to them.
func w4Check(msgs []capturedNlMsg, fam, genl, cmd, out string, ok bool) (entries, replies int, err error) {
	id, resolved := w4GenlID(msgs, genl)
	if !resolved {
		return 0, 0, nil
	}
	var want []string
	for _, m := range msgs {
		if m.h.Type != id || m.h.Flags&unix.NLM_F_REQUEST != 0 {
			continue
		}
		replies++
		switch fam {
		case "l2tp":
			d, err := ParseL2TP(m.body)
			if err != nil {
				return 0, replies, err
			}
			switch {
			case d.SessionID != nil && d.ConnID != nil:
				want = append(want, fmt.Sprintf("session %d %d", *d.SessionID, *d.ConnID))
			case d.ConnID != nil:
				want = append(want, fmt.Sprintf("tunnel %d", *d.ConnID))
			}
		case "fouwrite":
			d, err := ParseFOU(m.body)
			if err != nil {
				return 0, replies, err
			}
			if d.Port == nil {
				return 0, replies, fmt.Errorf("a fou reply with no port")
			}
			k := fmt.Sprintf("port %d ", *d.Port)
			if d.Type != nil && *d.Type == 2 { // FOU_ENCAP_GUE
				k += "gue"
			} else if d.IPProto != nil {
				k += fmt.Sprintf("ipproto %d", *d.IPProto)
			}
			want = append(want, k)
		case "ilaobj":
			d, err := ParseILA(m.body)
			if err != nil {
				return 0, replies, err
			}
			if d.Locator == nil || d.LocatorMatch == nil {
				return 0, replies, fmt.Errorf("an ila reply with no locator")
			}
			want = append(want, ilaLoc(*d.LocatorMatch)+" "+ilaLoc(*d.Locator))
		}
	}
	_, verb, j := rtcfgVerbW2(cmd)
	if !ok || (verb != "show" && verb != "list") {
		return 0, replies, nil
	}
	var got []string
	switch {
	case fam == "ilaobj" && j:
		var arr []struct {
			LocatorMatch string `json:"locator_match"`
			Locator      string `json:"locator"`
		}
		if err := json.Unmarshal([]byte(out), &arr); err != nil {
			return 0, replies, err
		}
		for _, e := range arr {
			got = append(got, e.LocatorMatch+" "+e.Locator)
		}
	case j:
		return 0, replies, nil // l2tp's and fou's JSON are held by goip's replay
	default:
		for _, l := range strings.Split(out, "\n") {
			switch fam {
			case "l2tp":
				if m := l2tpTunnelRE.FindStringSubmatch(l); m != nil {
					got = append(got, "tunnel "+m[1])
				} else if m := l2tpSessionRE.FindStringSubmatch(l); m != nil {
					got = append(got, "session "+m[1]+" "+m[2])
				}
			case "fouwrite":
				if m := fouLineRE.FindStringSubmatch(l); m != nil {
					got = append(got, "port "+m[1]+" "+m[2])
				}
			case "ilaobj":
				if m := ilaLineRE.FindStringSubmatch(l); m != nil {
					got = append(got, m[1]+" "+m[2])
				}
			}
		}
	}
	return len(got), replies, rtcfgSubseqW2(got, want)
}
