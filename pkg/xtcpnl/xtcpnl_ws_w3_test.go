package xtcpnl

// The W3 rows' O3/O4 (tools/nlcapgen matrix_w3.go): ip macsec and ip vrf.
// Every macsec reply (its genl family resolved from the capture's
// CTRL_CMD_NEWFAMILY) decodes through ParseMacsec, and each TXSC, SA and
// RXSC line `ip macsec show` printed equals a decoded one: the SCI, the
// encoding SA, each SA's AN, PN, state and key id, each RXSC's SCI and
// state (MS1: the state is the kernel's u8). Every RTM_NEWLINK reply of a
// vrf row decodes through ParseNewLink, and each VRF ip printed, text or
// JSON, is a decoded vrf link with that table.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// macsecGenlID is the macsec family's id, from the capture's
// CTRL_CMD_NEWFAMILY reply.
func macsecGenlID(msgs []capturedNlMsg) (uint16, bool) {
	for _, m := range msgs {
		if m.h.Type != ethGenlCtrl || m.h.Flags&unix.NLM_F_REQUEST != 0 {
			continue
		}
		if f, err := ParseGenericNetlinkFamily(m.body); err == nil && f.Name == MacsecGenlName {
			return f.ID, true
		}
	}
	return 0, false
}

var (
	macsecTxscRE = regexp.MustCompile(`^    TXSC: ([0-9a-f]{16}) on SA (\d+)$`)
	macsecSARE   = regexp.MustCompile(`^        (\d+): PN (\d+),(?:SSCI [0-9a-f]{8})? state (on|off), key ([0-9a-f]+)$`)
	macsecRxscRE = regexp.MustCompile(`^    RXSC: ([0-9a-f]{16}), state (on|off)$`)
)

// macsecTextKeys reads `ip macsec show`'s text into the lines the oracle
// compares, in order.
func macsecTextKeys(out string) []string {
	var keys []string
	for _, l := range strings.Split(out, "\n") {
		if m := macsecTxscRE.FindStringSubmatch(l); m != nil {
			keys = append(keys, "txsc "+m[1]+" sa "+m[2])
		} else if m := macsecSARE.FindStringSubmatch(l); m != nil {
			keys = append(keys, fmt.Sprintf("sa %s pn %s %s key %s", m[1], m[2], m[3], m[4]))
		} else if m := macsecRxscRE.FindStringSubmatch(l); m != nil {
			keys = append(keys, "rxsc "+m[1]+" "+m[2])
		}
	}
	return keys
}

func TestMacsecTextKeys(t *testing.T) {
	cases := []struct {
		description string
		out         string
		expected    string
	}{
		{"positive: a TXSC, an SA and an RXSC",
			"    TXSC: 0200000000100001 on SA 0\n        0: PN 1, state on, key 01000000000000000000000000000000\n    RXSC: 0200000000010001, state on\n",
			"[txsc 0200000000100001 sa 0 sa 0 pn 1 on key 01000000000000000000000000000000 rxsc 0200000000010001 on]"},
		{"corner: an XPN SA's PN and SSCI run together (MS6)", "        0: PN 1,SSCI 00000001 state on, key 01\n", "[sa 0 pn 1 on key 01]"},
		{"boundary: nothing to compare", "4: ms0: protect on\n", "[]"},
		{"negative: a stats line is not a key", "    stats: OutPktsUntagged\n", "[]"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if got := fmt.Sprint(macsecTextKeys(tc.out)); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

// macsecDecodedKeys is a decoded SecY as macsecTextKeys reads it.
func macsecDecodedKeys(m *Macsec) []string {
	var keys []string
	onoff := func(p *uint8) string {
		if p != nil && *p != 0 {
			return "on"
		}
		return "off"
	}
	if m.SecY != nil && m.SecY.SCI != nil && m.SecY.EncodingSA != nil {
		keys = append(keys, fmt.Sprintf("txsc %016x sa %d", *m.SecY.SCI, *m.SecY.EncodingSA))
	}
	sa := func(s *MacsecSA) {
		if s.AN != nil && s.PN != nil {
			keys = append(keys, fmt.Sprintf("sa %d pn %d %s key %x", *s.AN, *s.PN, onoff(s.Active), s.KeyID))
		}
	}
	for i := range m.TxSAs {
		sa(&m.TxSAs[i])
	}
	for i := range m.RxSCs {
		sc := &m.RxSCs[i]
		if sc.SCI != nil {
			keys = append(keys, fmt.Sprintf("rxsc %016x %s", *sc.SCI, onoff(sc.Active)))
		}
		for j := range sc.SAs {
			sa(&sc.SAs[j])
		}
	}
	return keys
}

// w3Counts is how much the W3 oracle checked.
type w3Counts struct{ replies, entries int }

func TestWsW3Corpus(t *testing.T) {
	counts := map[string]*w3Counts{"macsec": {}, "vrf": {}}
	for _, dir := range wsRows(t) {
		row := wsLoadRow(t, dir)
		fam, _, _ := strings.Cut(row.ID, "/")
		if counts[fam] == nil || strings.Contains(filepath.ToSlash(dir), "/ws-ip730/") {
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
				proto := rb.Proto
				if proto == "" {
					proto = "route"
				}
				caps = append(caps, capture{"netlink_" + proto + "_" + rb.Name + ".pcap", rb.Name + ".out", rb.Cmd})
			}
			for i, c := range caps {
				ok := i > 0 || (row.Result.RC != nil && *row.Result.RC == 0)
				out, err := os.ReadFile(filepath.Join(dir, c.out))
				if err != nil {
					t.Fatal(err)
				}
				msgs := pcapNlMsgs(t, filepath.Join(dir, c.pcap))
				var n, replies int
				if fam == "macsec" {
					n, replies, err = w3Macsec(msgs, c.cmd, string(out), ok)
				} else {
					n, replies, err = w3Vrf(msgs, c.cmd, string(out), ok)
				}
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

// w3Macsec decodes a capture's macsec replies and holds a show's text to
// them.
func w3Macsec(msgs []capturedNlMsg, cmd, out string, ok bool) (entries, replies int, err error) {
	id, resolved := macsecGenlID(msgs)
	if !resolved {
		return 0, 0, nil
	}
	var want []string
	for _, m := range msgs {
		if m.h.Type != id || m.h.Flags&unix.NLM_F_REQUEST != 0 {
			continue
		}
		replies++
		d, err := ParseMacsec(m.body)
		if err != nil {
			return 0, replies, err
		}
		want = append(want, macsecDecodedKeys(&d)...)
	}
	_, verb, j := rtcfgVerbW2(cmd)
	if !ok || j || verb != "show" {
		return 0, replies, nil
	}
	got := macsecTextKeys(out)
	return len(got), replies, rtcfgSubseqW2(got, want)
}

var vrfLineRE = regexp.MustCompile(`^(\S+)\s+(\d+)$`)

// w3Vrf decodes a capture's link replies and holds a vrf show to them.
func w3Vrf(msgs []capturedNlMsg, cmd, out string, ok bool) (entries, replies int, err error) {
	tables := map[string]uint32{}
	for _, m := range msgs {
		if m.h.Type != unix.RTM_NEWLINK || m.h.Flags&unix.NLM_F_REQUEST != 0 {
			continue
		}
		replies++
		li, err := ParseNewLink(m.body)
		if err != nil {
			return 0, replies, err
		}
		if li.Kind == "vrf" && li.VrfTable.Present {
			tables[li.Name] = li.VrfTable.Value
		}
	}
	_, verb, j := rtcfgVerbW2(cmd)
	if !ok || (verb != "" && verb != "show" && verb != "list") {
		return 0, replies, nil
	}
	got := map[string]string{}
	if j && strings.HasPrefix(out, "[") {
		var arr []struct {
			Name  string `json:"name"`
			Table uint32 `json:"table"`
		}
		if err := json.Unmarshal([]byte(out), &arr); err != nil {
			return 0, replies, err
		}
		for _, e := range arr {
			got[e.Name] = strconv.FormatUint(uint64(e.Table), 10)
		}
	} else {
		for _, l := range strings.Split(out, "\n") {
			if m := vrfLineRE.FindStringSubmatch(strings.TrimSpace(l)); m != nil && m[1] != "default" {
				got[m[1]] = m[2]
			}
		}
	}
	for name, table := range got {
		w, ok := tables[name]
		if !ok {
			return 0, replies, fmt.Errorf("printed VRF %s is not a decoded vrf link", name)
		}
		if strconv.FormatUint(uint64(w), 10) != table {
			return 0, replies, fmt.Errorf("VRF %s printed table %s, decoded %d", name, table, w)
		}
	}
	return len(got), replies, nil
}
