package xtcpnl

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// xfrmxSummary renders a capture's SA and policy messages, one line each:
// what ip sent (requests), what the kernel answered (NLMSG_ERROR), and
// what a dump returned. It names the fields the W16 xfrm write leads
// (XW2-XW5 in docs/netlink/upstream/iproute2-xfrm-objects.md) turn on.
func xfrmxSummary(msgs []capturedNlMsg) ([]string, error) {
	opt := func(p *uint32) string {
		if p == nil {
			return "-"
		}
		return fmt.Sprint(*p)
	}
	var out []string
	for _, m := range msgs {
		dir := "reply"
		if m.h.Flags&unix.NLM_F_REQUEST != 0 {
			dir = "req"
		}
		switch m.h.Type {
		case unix.NLMSG_ERROR:
			e, err := ParseNlMsgErr(m.h.Flags, m.body)
			if err != nil {
				return nil, err
			}
			out = append(out, fmt.Sprintf("err %d %q", e.Errno, e.Msg))
		case XfrmMsgNewSA, XfrmMsgUpdSA:
			s, err := ParseXfrmState(m.h, m.body)
			if err != nil {
				return nil, err
			}
			replay, esn := "-", "-"
			if r := s.Attrs.ReplayVal; r != nil {
				replay = fmt.Sprintf("seq=%d,oseq=%d", r.Seq, r.OSeq)
			}
			if r := s.Attrs.ReplayESNVal; r != nil {
				esn = fmt.Sprintf("seq_hi=%d,oseq_hi=%d,win=%d,bmp_len=%d", r.SeqHi, r.OSeqHi, r.ReplayWindow, len(r.Bmp))
				if r.BmpOmitted {
					esn += ",bitmap_omitted"
				}
			}
			out = append(out, fmt.Sprintf("%s %s spi=%08x reqid=%d mode=%d win=%d replay=%s esn=%s if_id=%s tfcpad=%s",
				dir, map[uint16]string{XfrmMsgNewSA: "NEWSA", XfrmMsgUpdSA: "UPDSA"}[m.h.Type], s.Info.ID.SPI,
				s.Info.Reqid, s.Info.Mode, s.Info.ReplayWindow, replay, esn, opt(s.Attrs.IfID), opt(s.Attrs.TFCPad)))
		case XfrmMsgNewPolicy, XfrmMsgUpdPolicy:
			p, err := ParseXfrmPolicy(m.h, m.body)
			if err != nil {
				return nil, err
			}
			out = append(out, fmt.Sprintf("%s %s dir=%d index=%d action=%d",
				dir, map[uint16]string{XfrmMsgNewPolicy: "NEWPOLICY", XfrmMsgUpdPolicy: "UPDPOLICY"}[m.h.Type],
				p.Info.Dir, p.Info.Index, p.Info.Action))
		case XfrmMsgDelSA, XfrmMsgDelPolicy, XfrmMsgGetSA, XfrmMsgGetPolicy:
			out = append(out, fmt.Sprintf("%s type=%d", dir, m.h.Type))
		}
	}
	return out, nil
}

// TestWsXfrmxCorpus decodes the W16 xfrmx captures
// (testdata/7_3_1/ws/xfrmx) and pins what each lead turns on: what ip
// sent, what the kernel answered, and what it kept.
func TestWsXfrmxCorpus(t *testing.T) {
	root := filepath.Join("testdata", "7_3_1", "ws", "xfrmx")
	tests := []struct {
		description string
		row, pcap   string
		expected    []string
	}{
		{"positive: replay-seq-hi without esn sends neither replay attribute (XW2)", "xw2-seq-hi-no-esn", "ip.pcap",
			[]string{"req NEWSA spi=00000140 reqid=0 mode=0 win=0 replay=- esn=- if_id=- tfcpad=-", `err 0 ""`}},
		{"positive: replay-oseq-hi without esn is dropped the same way (XW2)", "xw2-oseq-hi-no-esn", "ip.pcap",
			[]string{"req NEWSA spi=00000141 reqid=0 mode=0 win=0 replay=- esn=- if_id=- tfcpad=-", `err 0 ""`}},
		{"positive: the ESN control sends seq_hi 5 in a bare REPLAY_ESN_VAL: bmp_len 2, no bitmap words (XW2)",
			"xw2-seq-hi-esn", "ip.pcap",
			[]string{"req NEWSA spi=00000142 reqid=0 mode=0 win=0 replay=- esn=seq_hi=5,oseq_hi=0,win=64,bmp_len=2,bitmap_omitted if_id=- tfcpad=-",
				`err 0 ""`}},
		{"positive: the kernel keeps the ESN control's seq_hi (XW2)", "xw2-seq-hi-esn", "netlink_xfrm_states.pcap",
			[]string{"req type=18", "reply NEWSA spi=00000142 reqid=0 mode=0 win=0 replay=- esn=seq_hi=5,oseq_hi=0,win=64,bmp_len=2 if_id=- tfcpad=-"}},
		{"positive: replay-seq without esn goes in REPLAY_VAL (XW2)", "xw2-seq-no-esn", "ip.pcap",
			[]string{"req NEWSA spi=00000143 reqid=0 mode=0 win=0 replay=seq=5,oseq=0 esn=- if_id=- tfcpad=-", `err 0 ""`}},
		{"negative: ip refuses the unknown word and sends nothing (XW1)", "xw1-policy-unknown-word", "ip.pcap", nil},
		{"negative: ip refuses min above max and sends nothing (XW4)", "xw4-allocspi-min-gt-max", "ip.pcap", nil},
		{"boundary: the repeated if_id sends one XFRMA_IF_ID, the last (XW3)", "xw3-if-id-dup", "ip.pcap",
			[]string{"req NEWSA spi=00000150 reqid=0 mode=0 win=0 replay=- esn=- if_id=2 tfcpad=-", `err 0 ""`}},
		{"boundary: the repeated tfcpad sends one XFRMA_TFCPAD, the last (XW3)", "xw3-tfcpad-dup", "ip.pcap",
			[]string{"req NEWSA spi=00000151 reqid=0 mode=1 win=0 replay=- esn=- if_id=- tfcpad=32", `err 0 ""`}},
		{"boundary: the repeated reqid sends the last (XW3)", "xw3-reqid-dup", "ip.pcap",
			[]string{"req NEWSA spi=00000152 reqid=2 mode=0 win=0 replay=- esn=- if_id=- tfcpad=-", `err 0 ""`}},
		{"corner: an out policy with index 8 is sent as given and refused by the kernel (XW5)",
			"xw5-index-wrong-dir", "ip.pcap",
			[]string{"req NEWPOLICY dir=1 index=8 action=0", `err -22 "Policy index doesn't match direction"`}},
		{"corner: an out policy with index 9 is sent as given (XW5)", "xw5-index-right-dir", "ip.pcap",
			[]string{"req NEWPOLICY dir=1 index=9 action=0", `err 0 ""`}},
		{"corner: the kernel keeps index 9 (XW5)", "xw5-index-right-dir", "netlink_xfrm_policies.pcap",
			[]string{"req type=21", "reply NEWPOLICY dir=1 index=9 action=0"}},
		{"corner: an update with reqid 2 is acked (KX1)", "state-update-mark", "ip.pcap",
			[]string{"req UPDSA spi=00000100 reqid=2 mode=1 win=0 replay=- esn=- if_id=- tfcpad=-", `err 0 ""`}},
		{"corner: and the SA keeps reqid 1 (KX1)", "state-update-mark", "netlink_xfrm_states.pcap",
			[]string{"req type=18", "reply NEWSA spi=00000100 reqid=1 mode=1 win=0 replay=seq=0,oseq=0 esn=- if_id=- tfcpad=-"}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			path := filepath.Join(root, tc.row, tc.pcap)
			if _, err := os.Stat(path); err != nil {
				t.Fatal(err)
			}
			got, err := xfrmxSummary(pcapNlMsgs(t, path))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(got, "\n") != strings.Join(tc.expected, "\n") {
				t.Errorf("got\n%s\nexpected\n%s", strings.Join(got, "\n"), strings.Join(tc.expected, "\n"))
			}
		})
	}
	t.Run("corner: ip's refusals are rc 255 and 1, before any request", func(t *testing.T) {
		for row, rc := range map[string]string{"xw1-policy-unknown-word": "255", "xw1-policy-dir-twice": "255",
			"xw3-coa-dup": "255", "xw4-allocspi-min-gt-max": "1"} {
			b, err := os.ReadFile(filepath.Join(root, row, "ip.rc"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(string(b)) != rc {
				t.Errorf("%s: rc %q, expected %s", row, b, rc)
			}
		}
	})
}
