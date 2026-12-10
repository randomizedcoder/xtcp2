package xtcpnl

// The W5 rows' O3/O4 (tools/nlcapgen matrix_w5.go): ip xfrm state and
// policy. Every SA and policy reply (and every request) in a row's
// captures decodes through ParseXfrmState or ParseXfrmPolicy, and each
// state or policy a list printed equals a decoded one, in order: the SA's
// SPI (and, with -s, the seq ip prints in decimal behind 0x: X29), the
// policy's direction and priority. The encap template's pad bytes in each
// add request are collected for X25.

import (
	"encoding/binary"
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

var (
	xfrmSpiRE    = regexp.MustCompile(`^\tproto \S+ spi 0x([0-9a-f]{8})`)
	xfrmSeqRE    = regexp.MustCompile(`^\treplay-window \d+ seq 0x(\d+) `)
	xfrmDirRE    = regexp.MustCompile(`^\tdir (in|out|fwd) priority (\d+)`)
	xfrmDirNames = map[uint8]string{0: "in", 1: "out", 2: "fwd"}
)

// xfrmEncapPad is the two pad bytes after encap_dport in an add request's
// XFRMA_ENCAP, if it has one.
func xfrmEncapPad(body []byte) ([]byte, bool) {
	off := (XfrmUsersaInfoSizeCst + 3) &^ 3
	for off+4 <= len(body) {
		l := int(binary.LittleEndian.Uint16(body[off:]))
		typ := binary.LittleEndian.Uint16(body[off+2:]) & 0x3fff
		if l < 4 || off+l > len(body) {
			return nil, false
		}
		if typ == XfrmAttrEncap && l >= 4+8 {
			return body[off+4+6 : off+4+8], true
		}
		off += (l + 3) &^ 3
	}
	return nil, false
}

func TestXfrmEncapPad(t *testing.T) {
	sa := make([]byte, (XfrmUsersaInfoSizeCst+3)&^3)
	attr := func(typ uint16, payload []byte) []byte {
		b := make([]byte, 4, 4+len(payload)+3)
		binary.LittleEndian.PutUint16(b, uint16(4+len(payload)))
		binary.LittleEndian.PutUint16(b[2:], typ)
		b = append(b, payload...)
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		return b
	}
	encap := make([]byte, 24)
	encap[6], encap[7] = 0xaa, 0xbb
	cases := []struct {
		description string
		body        []byte
		expected    string
	}{
		{"positive: the pad of an encap attribute", append(append([]byte(nil), sa...), attr(XfrmAttrEncap, encap)...), "aabb true"},
		{"negative: no encap attribute", append(append([]byte(nil), sa...), attr(2, make([]byte, 8))...), " false"},
		{"boundary: the bare struct", sa, " false"},
		{"corner: an attribute running past the body", append(append([]byte(nil), sa...), 0xff, 0x00, 0x04, 0x00), " false"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			pad, ok := xfrmEncapPad(tc.body)
			if got := fmt.Sprintf("%x %t", pad, ok); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestWsXfrmObjCorpus(t *testing.T) {
	var replies, entries int
	pads := map[string]int{}
	for _, dir := range wsRows(t) {
		row := wsLoadRow(t, dir)
		if !strings.HasPrefix(row.ID, "xfrmobj/") || strings.Contains(filepath.ToSlash(dir), "/ws-ip730/") {
			continue
		}
		t.Run(row.Env.Kernel+"/"+row.ID, func(t *testing.T) {
			if row.Result.Status != "OK" {
				return // TestWsCorpusRows fails it
			}
			var raw struct {
				Readback []struct{ Name, Cmd string } `json:"readback"`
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
				caps = append(caps, capture{"netlink_xfrm_" + rb.Name + ".pcap", rb.Name + ".out", rb.Cmd})
			}
			for i, c := range caps {
				okRC := i > 0 || (row.Result.RC != nil && *row.Result.RC == 0)
				out, err := os.ReadFile(filepath.Join(dir, c.out))
				if err != nil {
					t.Fatal(err)
				}
				n, rs, err := xfrmCheck(t, pcapNlMsgs(t, filepath.Join(dir, c.pcap)), c.cmd, string(out), okRC, pads)
				if err != nil {
					t.Errorf("%s (%s): %v", c.pcap, c.cmd, err)
				}
				replies += rs
				entries += n
			}
		})
	}
	t.Logf("decoded %d replies, held %d printed entries to them; XFRMA_ENCAP pad bytes seen: %v", replies, entries, pads)
	if replies == 0 || entries == 0 {
		t.Error("checked nothing: are the xfrmobj rows under testdata/*/ws?")
	}
}

// xfrmCheck decodes a capture's SA and policy messages and holds a list's
// output to the decoded entries.
func xfrmCheck(t *testing.T, msgs []capturedNlMsg, cmd, out string, ok bool, pads map[string]int) (entries, replies int, err error) {
	t.Helper()
	var wantSA, wantSeq, wantPol []string
	for _, m := range msgs {
		switch m.h.Type {
		case XfrmMsgNewSA, XfrmMsgUpdSA, XfrmMsgDelSA, XfrmMsgGetSA:
			s, err := ParseXfrmState(m.h, m.body)
			if err != nil {
				return 0, replies, fmt.Errorf("type %d: %w", m.h.Type, err)
			}
			if m.h.Flags&unix.NLM_F_REQUEST != 0 {
				if m.h.Type == XfrmMsgNewSA {
					if pad, found := xfrmEncapPad(m.body); found {
						pads[fmt.Sprintf("%x", pad)]++
					}
				}
				continue
			}
			replies++
			if s.Info != nil {
				wantSA = append(wantSA, fmt.Sprintf("%08x", s.Info.ID.SPI))
				wantSeq = append(wantSeq, strconv.FormatUint(uint64(s.Info.Seq), 10))
			}
		case XfrmMsgNewPolicy, XfrmMsgUpdPolicy, XfrmMsgDelPolicy, XfrmMsgGetPolicy:
			p, err := ParseXfrmPolicy(m.h, m.body)
			if err != nil {
				return 0, replies, fmt.Errorf("type %d: %w", m.h.Type, err)
			}
			if m.h.Flags&unix.NLM_F_REQUEST != 0 {
				continue
			}
			replies++
			if p.Info != nil {
				wantPol = append(wantPol, fmt.Sprintf("%s %d", xfrmDirNames[p.Info.Dir], p.Info.Priority))
			}
		}
	}
	// ip xfrm state|policy VERB: the verb is the word after the sub-object.
	_, _, j := rtcfgVerbW2(cmd)
	verb := ""
	if f := strings.Fields(cmd); len(f) > 0 {
		for i, w := range f {
			if (w == "state" || w == "policy") && i+1 < len(f) {
				verb = f[i+1]
				break
			}
		}
	}
	if !ok || j || (verb != "list" && verb != "get") {
		return 0, replies, nil
	}
	var gotSA, gotSeq, gotPol []string
	for _, l := range strings.Split(out, "\n") {
		if m := xfrmSpiRE.FindStringSubmatch(l); m != nil {
			gotSA = append(gotSA, m[1])
		} else if m := xfrmSeqRE.FindStringSubmatch(l); m != nil {
			gotSeq = append(gotSeq, strings.TrimLeft(m[1], "0"))
		} else if m := xfrmDirRE.FindStringSubmatch(l); m != nil {
			gotPol = append(gotPol, m[1]+" "+m[2])
		}
	}
	for i, s := range gotSeq {
		if s == "" {
			gotSeq[i] = "0"
		}
	}
	for _, pair := range [][2][]string{{gotSA, wantSA}, {gotSeq, wantSeq}, {gotPol, wantPol}} {
		if err := rtcfgSubseqW2(pair[0], pair[1]); err != nil {
			return 0, replies, err
		}
	}
	return len(gotSA) + len(gotPol), replies, nil
}
