//go:build goip_write

package goipparity

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/cint"
	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// tdLinkWrite, tdRouteWrite and tdAddrWrite are the link-write corpus's
// link, route and address rows. Each write row of the table names its corpus
// directory in its slug, after linkWriteSlugPrefixCst,
// routeWriteSlugPrefixCst or addrWriteSlugPrefixCst.
const (
	tdLinkWrite             = "../../pkg/xtcpnl/testdata/7_1_4/link-write/write"
	tdWs731                 = "../../pkg/xtcpnl/testdata/7_3_1/ws"
	tdRouteWrite            = "../../pkg/xtcpnl/testdata/7_1_4/link-write/route"
	tdAddrWrite             = "../../pkg/xtcpnl/testdata/7_1_4/link-write/addr"
	tdAddrFlush             = "../../pkg/xtcpnl/testdata/7_1_4/link-write/addr-flush"
	linkWriteSlugPrefixCst  = "link_write_"
	routeWriteSlugPrefixCst = "route_write_"
	addrWriteSlugPrefixCst  = "addr_write_"
	// addrFlushSlugPrefixCst names a flush row, whose corpus slug is
	// flush_ and the rest.
	addrFlushSlugPrefixCst = "addr_flush_"
	// addrRestoreSlugPrefixCst names a restore row, whose corpus slug is
	// restore_ and the rest, under tdAddrSave.
	addrRestoreSlugPrefixCst = "addr_restore_"
	// routeRestoreSlugCst is G2-T02's one route restore row.
	routeRestoreSlugCst = "route_restore"
	// routeFlushSlugCst and routeFlushStatsSlugCst are G2-T03's flush write
	// rows, both on route_flush's capture.
	routeFlushSlugCst      = "route_flush"
	routeFlushStatsSlugCst = "route_flush_stats"
	// neighWriteSlugPrefixCst names G3-T01's neigh write rows, each on the
	// capture of its own slug under tdRtnl; neighFlushSlugCst and
	// neighFlushStatsSlugCst are its flush write rows, both on neigh_flush.
	neighWriteSlugPrefixCst = "neigh_"
	neighFlushSlugCst       = "neigh_flush"
	neighFlushStatsSlugCst  = "neigh_flush_stats"
	// ruleWriteSlugPrefixCst names G3-T02's rule write rows, each on the
	// capture of its own slug under tdRtnl but the selector adds, which
	// share ruleSelectorsSlugCst's; ruleFlushSlugCst and ruleRestoreSlugCst
	// are its flush and restore rows.
	ruleWriteSlugPrefixCst = "rule_"
	ruleSelectorsSlugCst   = "rule_add_selectors"
	ruleFlushSlugCst       = "rule_flush"
	ruleRestoreSlugCst     = "rule_restore"
	// nexthopWriteSlugPrefixCst names G3-T03's nexthop write rows, each on
	// the capture of its own slug under tdRtnl; nexthopFlushSlugCst is its
	// flush write row, on a single-nexthops cut of nexthop_flush's.
	nexthopWriteSlugPrefixCst = "nexthop_"
	nexthopFlushSlugCst       = "nexthop_flush"
	// addrLabelWriteSlugPrefixCst names G3-T04's addrlabel write rows, each
	// on the capture of its own slug under tdRtnl; addrLabelFlushSlugCst is
	// its flush write row.
	addrLabelWriteSlugPrefixCst = "addrlabel_"
	addrLabelFlushSlugCst       = "addrlabel_flush"
	// ntableWriteSlugPrefixCst and statsSetSlugPrefixCst name G3-T05's
	// ntable and stats write rows, each on the capture of its own slug under
	// tdRtnl.
	ntableWriteSlugPrefixCst = "ntable_change"
	statsSetSlugPrefixCst    = "stats_set_"
	// linkAltnameSlugPrefixCst names G3-T06's link property rows, each on
	// the capture of its own slug under tdRtnl.
	linkAltnameSlugPrefixCst = "link_altname_"
	// tokenWriteSlugPrefixCst names G4-T03's token write rows, each on the
	// capture of its own slug under tdRtnl.
	tokenWriteSlugPrefixCst = "token_set"
	// netnsSetSlugCst is G4-T04's netns set row, on the head of its
	// capture under tdRtnl.
	netnsSetSlugCst = "netns_set"
	// The try-step rows (W15) add a dummy as link_write_add_dummy does, so a
	// clean run of either is that row's corpus capture.
	tryOKSlugCst  = "try_ok"
	tryDivSlugCst = "try_div"
	// tcpmSlugPrefixCst names G6-T01's tcp_metrics rows, each on the
	// capture of its own slug under tdGenl; tcpmFlushPrefixSlugCst and
	// tcpmFlushV6SlugCst are its flush rows that dump, and
	// tcpmFlushAllSlugCst its flush of all, one acked DEL.
	tcpmSlugPrefixCst      = "tcpm_"
	tcpmFlushAllSlugCst    = "tcpm_flush_all"
	tcpmFlushPrefixSlugCst = "tcpm_flush_prefix"
	tcpmFlushV6SlugCst     = "tcpm_flush_v6"
	// srSlugPrefixCst names G6-T02's sr rows, likewise each on its own
	// slug's capture under tdGenl.
	srSlugPrefixCst = "sr_"
	// ioamSlugPrefixCst names G6-T03's ioam rows, likewise, and
	// mptcpSlugPrefixCst G6-T04's mptcp rows, fouSlugPrefixCst G6-T05's
	// fou rows, ilaSlugPrefixCst G6-T06's ila rows, l2tpSlugPrefixCst
	// G6-T07's l2tp rows and macsecSlugPrefixCst G6-T08's macsec rows.
	ioamSlugPrefixCst   = "ioam_"
	mptcpSlugPrefixCst  = "mptcp_"
	fouSlugPrefixCst    = "fou_"
	ilaSlugPrefixCst    = "ila_"
	l2tpSlugPrefixCst   = "l2tp_"
	macsecSlugPrefixCst = "macsec_"
	// xfrmDeleteallSlugCst is G7-T02's deleteall row, whose DELSAs ask for
	// no ack, and xfrmFlushSlugCst and xfrmFlushAhSlugCst its flush rows,
	// one acked FLUSHSA each.
	xfrmDeleteallSlugCst = "xfrm_state_deleteall"
	xfrmFlushSlugCst     = "xfrm_state_flush"
	xfrmFlushAhSlugCst   = "xfrm_state_flush_proto_ah"
	// xfrmPolicyDeleteallSlugCst is G7-T04's deleteall row, whose
	// DELPOLICYs ask for no ack, and xfrmPolicyFlushSlugCst and
	// xfrmPolicyFlushEmptySlugCst its flush rows, one acked FLUSHPOLICY each.
	xfrmPolicyDeleteallSlugCst  = "xfrm_policy_deleteall"
	xfrmPolicyFlushSlugCst      = "xfrm_policy_flush"
	xfrmPolicyFlushEmptySlugCst = "xfrm_policy_flush_empty"
	// genlProtoCst is NETLINK_GENERIC, and xfrmProtoCst NETLINK_XFRM.
	genlProtoCst = 16
	xfrmProtoCst = 6
	// xfrmMsgNewSACst is XFRM_MSG_NEWSA, xfrmMsgDelSACst XFRM_MSG_DELSA,
	// and xfrmMsgDelPolicyCst XFRM_MSG_DELPOLICY.
	xfrmMsgNewSACst     = 16
	xfrmMsgDelSACst     = 17
	xfrmMsgDelPolicyCst = 20
	tdAddrSave          = "../../pkg/xtcpnl/testdata/7_1_4/link-write/addr-save"
	// tdRtnl is the C1 rtnetlink corpus, route_restore\'s among it.
	tdRtnl = "../../pkg/xtcpnl/testdata/7_1_4/link-write/rtnl"
	// tdRtnl730 is the 7.3.0 rtnetlink corpus, KC1-T01's inet rows among it.
	tdRtnl730 = "../../pkg/xtcpnl/testdata/7_3_0/link-write/rtnl"
	// tdKinds730 is the 7.3.0 link kind corpus, KC2's to KC4's rows among it.
	tdKinds730       = "../../pkg/xtcpnl/testdata/7_3_0/link-write/kinds"
	pcapGlobalHdrCst = 24
	pcapRecordHdrCst = 16
	// nlmonHdrCst is the cooked header LINKTYPE_NETLINK puts before each
	// datagram.
	nlmonHdrCst = 16
	// rtmNewAddrCst, rtmDelAddrCst and nlmFRequestCst are RTM_NEWADDR,
	// RTM_DELADDR and NLM_F_REQUEST.
	rtmNewAddrCst  = 20
	rtmNewRouteCst = 24
	rtmDelRouteCst = 25
	rtmDelAddrCst  = 21
	rtmDelNeighCst = 29
	rtmNewRuleCst  = 32
	rtmDelRuleCst  = 33
	// rtmNewNexthopCst and rtmDelNexthopCst are RTM_NEWNEXTHOP and
	// RTM_DELNEXTHOP.
	rtmNewNexthopCst = 104
	rtmDelNexthopCst = 105
	// rtmDelAddrLabelCst is RTM_DELADDRLABEL.
	rtmDelAddrLabelCst = 73
	// rtmGetNsidCst is RTM_GETNSID.
	rtmGetNsidCst  = 90
	nlmFRequestCst = 0x1
	// nlMsgHdrCst is sizeof(struct nlmsghdr). Spelled here because this
	// package may not import pkg/xtcpnl (TestParityCannotOpenASocket).
	nlMsgHdrCst = 16
)

// dropLastRecords returns a pcap without its last n records. The write
// corpus holds one datagram per record, and a write and its NLMSG_ERROR are
// the last two, so dropping them leaves exactly the lookups goip would send.
func dropLastRecords(t *testing.T, b []byte, n int) []byte {
	t.Helper()
	offs := pcapRecords(t, b)
	if len(offs) < n {
		t.Fatalf("pcap holds %d records, cannot drop %d", len(offs), n)
	}
	if len(offs) == n {
		return append([]byte(nil), b[:pcapGlobalHdrCst]...)
	}
	return append([]byte(nil), b[:offs[len(offs)-n]]...)
}

// pcapRecords returns the byte offset of each record in a pcap.
func pcapRecords(t *testing.T, b []byte) []int {
	t.Helper()
	var offs []int
	for off := pcapGlobalHdrCst; off < len(b); {
		if off+pcapRecordHdrCst > len(b) {
			t.Fatalf("truncated pcap record header at %d", off)
		}
		offs = append(offs, off)
		off += pcapRecordHdrCst + int(binary.LittleEndian.Uint32(b[off+8:off+12]))
	}
	return offs
}

// dropDelRecords returns a pcap without the records that carry RTM_DELADDR
// or RTM_DELROUTE requests: a flush capture less its DEL batch, which is what goip sends
// while it writes the batch to GOIP_WRITE_OUT.
func dropDelRecords(t *testing.T, b []byte) []byte {
	t.Helper()
	out := append([]byte(nil), b[:pcapGlobalHdrCst]...)
	offs := pcapRecords(t, b)
	for i, off := range offs {
		end := len(b)
		if i+1 < len(offs) {
			end = offs[i+1]
		}
		msg := off + pcapRecordHdrCst + nlmonHdrCst
		typ := uint16(0)
		if msg+8 <= end {
			typ = binary.LittleEndian.Uint16(b[msg+4 : msg+6])
		}
		if (typ == rtmDelAddrCst || typ == rtmDelRouteCst || typ == rtmDelNeighCst) &&
			binary.LittleEndian.Uint16(b[msg+6:msg+8])&nlmFRequestCst != 0 {
			continue
		}
		out = append(out, b[off:end]...)
	}
	return out
}

// keepBeforeRequest returns a pcap cut at the first record that carries a
// request of type typ: a restore capture less its writes and their acks,
// which is the link dump goip sends while it writes the rest.
func keepBeforeRequest(t *testing.T, b []byte, typ uint16) []byte {
	t.Helper()
	for _, off := range pcapRecords(t, b) {
		msg := off + pcapRecordHdrCst + nlmonHdrCst
		if msg+8 <= len(b) && binary.LittleEndian.Uint16(b[msg+4:msg+6]) == typ &&
			binary.LittleEndian.Uint16(b[msg+6:msg+8])&nlmFRequestCst != 0 {
			return append([]byte(nil), b[:off]...)
		}
	}
	return append([]byte(nil), b...)
}

// writeRowFiles is one write row's files as a perfect run would leave them:
// ip_a and ip_b are the corpus capture, goip is the same capture without the
// write, and goip's GOIP_WRITE_OUT file is ip's write request. edit, when set,
// changes them before they are written.
type writeRowFiles struct {
	pcaps map[string][]byte
	rcs   map[string]string
	write []byte
	// stdout is every side's stdout: empty, except a flush row's ip.out.
	stdout []byte
}

func corpusWriteRow(t *testing.T, c Command) writeRowFiles {
	t.Helper()
	if c.Proto == ProtoXfrmCst {
		return corpusXfrmWriteRow(t, c)
	}
	dir := filepath.Join(tdLinkWrite, strings.TrimPrefix(c.Slug, linkWriteSlugPrefixCst))
	if slug, ok := strings.CutPrefix(c.Slug, routeWriteSlugPrefixCst); ok {
		dir = filepath.Join(tdRouteWrite, slug)
	}
	if slug, ok := strings.CutPrefix(c.Slug, addrWriteSlugPrefixCst); ok {
		dir = filepath.Join(tdAddrWrite, slug)
	}
	if slug, ok := strings.CutPrefix(c.Slug, addrFlushSlugPrefixCst); ok {
		return corpusFlushRow(t, c, filepath.Join(tdAddrFlush, "flush_"+slug))
	}
	if slug, ok := strings.CutPrefix(c.Slug, addrRestoreSlugPrefixCst); ok {
		return corpusRestoreRow(t, c, filepath.Join(tdAddrSave, "restore_"+slug), rtmNewAddrCst)
	}
	if c.Slug == routeFlushSlugCst || c.Slug == routeFlushStatsSlugCst {
		return corpusFlushRow(t, c, filepath.Join(tdRtnl, "route_flush"))
	}
	if c.Slug == routeRestoreSlugCst {
		return corpusRestoreRow(t, c, filepath.Join(tdRtnl, "route_restore"), rtmNewRouteCst)
	}
	if c.Slug == neighFlushSlugCst || c.Slug == neighFlushStatsSlugCst {
		return corpusFlushRow(t, c, filepath.Join(tdRtnl, neighFlushSlugCst))
	}
	if strings.HasPrefix(c.Slug, neighWriteSlugPrefixCst) {
		dir = filepath.Join(tdRtnl, c.Slug)
	}
	if selxFlush(c.Slug) {
		return corpusSelxFlushRow(t, c)
	}
	if statsxFlush(c.Slug) {
		return corpusStatsxFlushRow(t, c)
	}
	if numxFlush(c.Slug) {
		return corpusFlushRow(t, c, numxCorpusDir(c.Slug))
	}
	if c.Slug == ruleFlushSlugCst {
		// Each DEL is acked, so goip's capture is ip's cut at the first.
		f := corpusFlushRow(t, c, filepath.Join(tdRtnl, ruleFlushSlugCst))
		f.pcaps[SideGoip] = keepBeforeRequest(t, f.pcaps[SideIPA], rtmDelRuleCst)
		return f
	}
	if c.Slug == ruleRestoreSlugCst {
		return corpusRestoreRow(t, c, filepath.Join(tdRtnl, ruleRestoreSlugCst), rtmNewRuleCst)
	}
	if i, ok := ruleSelectorIndex[c.Slug]; ok {
		return corpusRuleSelectorRow(t, i)
	}
	if strings.HasPrefix(c.Slug, ruleWriteSlugPrefixCst) {
		dir = filepath.Join(tdRtnl, c.Slug)
	}
	if c.Slug == nexthopFlushSlugCst {
		f := corpusFlushRow(t, c, nexthopSinglesFlushDir(t))
		f.pcaps[SideGoip] = keepBeforeRequest(t, f.pcaps[SideIPA], rtmDelNexthopCst)
		return f
	}
	if strings.HasPrefix(c.Slug, nexthopWriteSlugPrefixCst) {
		dir = filepath.Join(tdRtnl, c.Slug)
	}
	if c.Slug == addrLabelFlushSlugCst {
		// Each copy is acked, so goip's capture is ip's cut at the first.
		f := corpusFlushRow(t, c, filepath.Join(tdRtnl, addrLabelFlushSlugCst))
		f.pcaps[SideGoip] = keepBeforeRequest(t, f.pcaps[SideIPA], rtmDelAddrLabelCst)
		return f
	}
	if c.Slug == tryOKSlugCst || c.Slug == tryDivSlugCst {
		dir = filepath.Join(tdLinkWrite, "add_dummy")
	}
	if c.Slug == netnsSetSlugCst {
		return corpusNetnsSetRow(t)
	}
	if strings.HasPrefix(c.Slug, tcpmSlugPrefixCst) || strings.HasPrefix(c.Slug, srSlugPrefixCst) ||
		strings.HasPrefix(c.Slug, ioamSlugPrefixCst) || strings.HasPrefix(c.Slug, mptcpSlugPrefixCst) ||
		strings.HasPrefix(c.Slug, fouSlugPrefixCst) || strings.HasPrefix(c.Slug, ilaSlugPrefixCst) ||
		strings.HasPrefix(c.Slug, l2tpSlugPrefixCst) || strings.HasPrefix(c.Slug, macsecSlugPrefixCst) {
		return corpusGenlWriteRow(t, c)
	}
	if strings.HasPrefix(c.Slug, addrLabelWriteSlugPrefixCst) ||
		strings.HasPrefix(c.Slug, ntableWriteSlugPrefixCst) ||
		strings.HasPrefix(c.Slug, statsSetSlugPrefixCst) ||
		strings.HasPrefix(c.Slug, linkAltnameSlugPrefixCst) ||
		strings.HasPrefix(c.Slug, tokenWriteSlugPrefixCst) {
		dir = filepath.Join(tdRtnl, c.Slug)
	}
	if slug, ok := strings.CutPrefix(c.Slug, inetSlugPrefixCst); ok {
		dir = filepath.Join(tdRtnl730, "inet_"+slug)
	}
	if kind, slug, ok := kindRowKind(c.Slug); ok {
		dir = filepath.Join(tdKinds730, kind, slug)
	}
	if strings.HasPrefix(c.Slug, gwSlugPrefixCst) {
		dir = gwCorpusDir(t, c.Slug)
	}
	if wrMine(c.Slug) {
		dir = wrCorpusDir(t, c.Slug)
	}
	if row, ok := linkNetnsCorpus[c.Slug]; ok {
		dir = filepath.Join(tdWs731, "linkns", row)
	}
	if c.Slug == "link_macsec_add_window_max" {
		// The corpus ip refused this window: the same add with 2147483648.
		dir = filepath.Join(tdWs731, "macsec", "window-big")
	}
	if standIn, ok := v740StandIns[c.Slug]; ok {
		dir = standIn
	}
	if row, ok := mplsRouteCorpus[c.Slug]; ok {
		dir = filepath.Join(tdWs731, "mpls", row)
	}
	ipPcap := mustReadBytes(t, filepath.Join(dir, "ip.pcap"))
	rc := strings.TrimSpace(mustRead(t, filepath.Join(dir, "ip.rc")))

	capture, err := nlparity.ParseRouteCaptureFile(filepath.Join(dir, "ip.pcap"))
	if err != nil {
		t.Fatal(err)
	}
	w, err := nlparity.SplitWrites(nlparity.SegmentCapture(capture), 1)
	if err != nil {
		t.Fatal(err)
	}

	return writeRowFiles{
		pcaps: map[string][]byte{SideIPA: ipPcap, SideGoip: dropLastRecords(t, ipPcap, 2), SideIPB: ipPcap},
		rcs:   map[string]string{SideIPA: rc, SideGoip: "0", SideIPB: rc},
		write: writeRequest(w.Writes[0], 1),
	}
}

// corpusGenlWriteRow is a genl write row's files as a perfect run would
// leave them, its capture read as NETLINK_GENERIC. A tcp_metrics delete or
// flush of all, and an sr set, is one acked write, the last two records, so
// goip's capture is ip's without them. A prefix flush's DELs ask for no
// ack, so goip's is ip's without the DELs' records, its second dump kept.
// Every stdout is empty.
func corpusGenlWriteRow(t *testing.T, c Command) writeRowFiles {
	t.Helper()
	dir := filepath.Join(tdGenl, c.Slug)
	if statsxFlush(c.Slug) {
		dir = statsxCorpusDir(c.Slug)
	}
	ipPcap := mustReadBytes(t, filepath.Join(dir, "ip.pcap"))
	capture, err := nlparity.ParseCaptureFile(filepath.Join(dir, "ip.pcap"), genlProtoCst)
	if err != nil {
		t.Fatal(err)
	}
	w, err := nlparity.SplitWrites(nlparity.SegmentCapture(capture), c.WriteCount())
	if err != nil {
		t.Fatal(err)
	}
	file := make([]byte, 0, len(w.Writes)*nlMsgHdrCst)
	var seq uint32
	for _, m := range w.Writes {
		seq++
		file = append(file, writeRequest(m, seq)...)
	}
	goip := dropLastRecords(t, ipPcap, 2)
	if c.Slug == tcpmFlushPrefixSlugCst || c.Slug == tcpmFlushV6SlugCst || c.Slug == statsxTCPMPrefixSlugCst {
		goip = dropGenlRequests(t, ipPcap, w.Writes[0].Hdr.Type, w.Writes[0].Body[0])
	}
	rc := strings.TrimSpace(mustRead(t, filepath.Join(dir, "ip.rc")))
	return writeRowFiles{
		pcaps: map[string][]byte{SideIPA: ipPcap, SideGoip: goip, SideIPB: ipPcap},
		rcs:   map[string]string{SideIPA: rc, SideGoip: "0", SideIPB: rc},
		write: file,
	}
}

// corpusXfrmWriteRow is an XFRM write row's files as a perfect run would
// leave them, its capture read as NETLINK_XFRM: a hand row's is the C3
// corpus's, its slug without xfrm_, and a W16 row's its workbench row's
// (xfrmCorpusDir). A write is one request and its answer, the last two
// records, so goip's capture is ip's without them; deleteall's DELSAs ask
// for no ack, so goip's is ip's without their datagram, its second dump
// kept. Every stdout is empty.
func corpusXfrmWriteRow(t *testing.T, c Command) writeRowFiles {
	t.Helper()
	dir := xfrmCorpusDir(t, c.Slug)
	ipPcap := mustReadBytes(t, filepath.Join(dir, "ip.pcap"))
	capture, err := nlparity.ParseCaptureFile(filepath.Join(dir, "ip.pcap"), xfrmProtoCst)
	if err != nil {
		t.Fatal(err)
	}
	w, err := nlparity.SplitWrites(nlparity.SegmentCapture(capture), c.WriteCount())
	if err != nil {
		t.Fatal(err)
	}
	file := make([]byte, 0, len(w.Writes)*nlMsgHdrCst)
	var seq uint32
	for _, m := range w.Writes {
		seq++
		file = append(file, writeRequest(m, seq)...)
	}
	goip := dropLastRecords(t, ipPcap, 2)
	if typ, ok := xfrmDeleteallType(c.Name); ok {
		goip = dropRequestsOfType(t, ipPcap, typ)
	}
	rc := strings.TrimSpace(mustRead(t, filepath.Join(dir, "ip.rc")))
	return writeRowFiles{
		pcaps: map[string][]byte{SideIPA: ipPcap, SideGoip: goip, SideIPB: ipPcap},
		rcs:   map[string]string{SideIPA: rc, SideGoip: "0", SideIPB: rc},
		write: file,
	}
}

// xfrmCorpusDir is an XFRM write row's corpus row: a W16 row's (wr_) is
// its workbench row (wrCorpusDir), a hand row's (xfrm_) its C3 row, the
// slug without xfrm_.
func xfrmCorpusDir(t *testing.T, slug string) string {
	t.Helper()
	if wrMine(slug) {
		return wrCorpusDir(t, slug)
	}
	if statsxFlush(slug) {
		return statsxCorpusDir(slug)
	}
	// No corpus has 7.4.0's cpu-acquire: the same add without the flag.
	if slug == "xfrm_policy_add_cpu_acquire" {
		slug = "xfrm_policy_add_v6_block"
	}
	return filepath.Join(tdXfrm, strings.TrimPrefix(slug, xfrmSlugPrefixCst))
}

// xfrmDeleteallType is the delete a deleteall row's name sends one of per
// entry, unacked: DELSA for a state, DELPOLICY for a policy. ok is false
// for any other row. ip's verb is a prefix match (do_xfrm_state), so
// delall is deleteall too.
func xfrmDeleteallType(name string) (uint16, bool) {
	f := strings.Fields(name)
	for i, w := range f {
		if w != wrXfrmCst {
			continue
		}
		if i+2 >= len(f) || (f[i+2] != "deleteall" && f[i+2] != "delall") {
			return 0, false
		}
		switch f[i+1] {
		case "state", "sa":
			return xfrmMsgDelSACst, true
		case "policy":
			return xfrmMsgDelPolicyCst, true
		}
		return 0, false
	}
	return 0, false
}

// dropRequestsOfType returns a pcap without the records that open with a
// request of type typ: an XFRM deleteall capture less its DELSA or
// DELPOLICY batch.
func dropRequestsOfType(t *testing.T, b []byte, typ uint16) []byte {
	t.Helper()
	out := append([]byte(nil), b[:pcapGlobalHdrCst]...)
	offs := pcapRecords(t, b)
	for i, off := range offs {
		end := len(b)
		if i+1 < len(offs) {
			end = offs[i+1]
		}
		msg := off + pcapRecordHdrCst + nlmonHdrCst
		if msg+nlMsgHdrCst <= end && binary.LittleEndian.Uint16(b[msg+4:msg+6]) == typ &&
			binary.LittleEndian.Uint16(b[msg+6:msg+8])&nlmFRequestCst != 0 {
			continue
		}
		out = append(out, b[off:end]...)
	}
	return out
}

// dropGenlRequests returns a pcap without the records that carry a request
// of the generic netlink family typ and command cmd: a tcp_metrics flush
// capture less its DEL batch.
func dropGenlRequests(t *testing.T, b []byte, typ uint16, cmd byte) []byte {
	t.Helper()
	out := append([]byte(nil), b[:pcapGlobalHdrCst]...)
	offs := pcapRecords(t, b)
	for i, off := range offs {
		end := len(b)
		if i+1 < len(offs) {
			end = offs[i+1]
		}
		msg := off + pcapRecordHdrCst + nlmonHdrCst
		if msg+nlMsgHdrCst < end && binary.LittleEndian.Uint16(b[msg+4:msg+6]) == typ &&
			binary.LittleEndian.Uint16(b[msg+6:msg+8])&nlmFRequestCst != 0 && b[msg+nlMsgHdrCst] == cmd {
			continue
		}
		out = append(out, b[off:end]...)
	}
	return out
}

// corpusNetnsSetRow is netns_set's files as a perfect run would leave them.
// The capture ran `ip netns set c1set 7 && ip netns list-id`, so ip's side
// is its head, the RTM_NEWNSID and its ack, cut at list-id's first
// RTM_GETNSID; goip's side sends nothing, and its file is the RTM_NEWNSID.
// ip.out is list-id's, so every stdout is empty.
func corpusNetnsSetRow(t *testing.T) writeRowFiles {
	t.Helper()
	dir := filepath.Join(tdRtnl, netnsSetSlugCst)
	ipPcap := keepBeforeRequest(t, mustReadBytes(t, filepath.Join(dir, "ip.pcap")), rtmGetNsidCst)
	path := filepath.Join(t.TempDir(), "ip.pcap")
	if err := os.WriteFile(path, ipPcap, 0o600); err != nil {
		t.Fatal(err)
	}
	capture, err := nlparity.ParseRouteCaptureFile(path)
	if err != nil {
		t.Fatal(err)
	}
	w, err := nlparity.SplitWrites(nlparity.SegmentCapture(capture), 1)
	if err != nil {
		t.Fatal(err)
	}
	rc := strings.TrimSpace(mustRead(t, filepath.Join(dir, "ip.rc")))
	return writeRowFiles{
		pcaps: map[string][]byte{SideIPA: ipPcap, SideGoip: dropLastRecords(t, ipPcap, 2), SideIPB: ipPcap},
		rcs:   map[string]string{SideIPA: rc, SideGoip: "0", SideIPB: rc},
		write: writeRequest(w.Writes[0], 1),
	}
}

// nexthopSinglesFlushDir is nexthop_flush's capture as the matrix row,
// which flushes the two single nexthops alone, leaves it: the groups dump's
// reply less resilient group 20 (its DONE alone), and without group 20's DEL
// and ack, so the two DELs after the full dump are the one run of writes. ip
// then prints "Flushed 2 nexthops".
func nexthopSinglesFlushDir(t *testing.T) string {
	t.Helper()
	src := filepath.Join(tdRtnl, nexthopFlushSlugCst)
	all := mustReadBytes(t, filepath.Join(src, "ip.pcap"))
	offs := append(pcapRecords(t, all), len(all))
	if len(offs) != 11 {
		t.Fatalf("%s holds %d records, want 10", nexthopFlushSlugCst, len(offs)-1)
	}
	out := append([]byte(nil), all[:offs[1]]...)
	// Record 2 is [NEWNEXTHOP group 20, DONE]: keep its headers and the DONE.
	rec := append([]byte(nil), all[offs[1]:offs[2]]...)
	msg := pcapRecordHdrCst + nlmonHdrCst
	if binary.LittleEndian.Uint16(rec[msg+4:msg+6]) != rtmNewNexthopCst {
		t.Fatalf("%s record 2 does not open with RTM_NEWNEXTHOP", nexthopFlushSlugCst)
	}
	n := binary.LittleEndian.Uint32(rec[msg : msg+4])
	for _, at := range []int{8, 12} { // incl_len and orig_len
		binary.LittleEndian.PutUint32(rec[at:at+4], binary.LittleEndian.Uint32(rec[at:at+4])-n)
	}
	rec = append(rec[:msg], rec[msg+int(n):]...)
	out = append(append(out, rec...), all[offs[4]:]...)
	dir := t.TempDir()
	for name, b := range map[string][]byte{
		"ip.pcap": out, "ip.rc": mustReadBytes(t, filepath.Join(src, "ip.rc")), "ip.out": []byte("Flushed 2 nexthops\n"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// ruleSelectorIndex is each selector add row's place in rule_add_selectors,
// whose fourteen adds ran in this order, each a write and its ack.
var ruleSelectorIndex = map[string]int{
	"rule_add_from": 0, "rule_add_to": 1, "rule_add_tos": 2, "rule_add_dscp": 3, "rule_add_fwmark": 4,
	"rule_add_iif": 5, "rule_add_oif": 6, "rule_add_uidrange": 7, "rule_add_ports": 8, "rule_add_goto": 9,
	"rule_add_suppress": 10, "rule_add_protocol": 11, "rule_add_l3mdev": 12, "rule_add_flowlabel": 13,
}

// corpusRuleSelectorRow is one selector add's files as a perfect run would
// leave them: ip's capture is rule_add_selectors' records 2i and 2i+1, the
// add and its ack, goip's is empty, and its file is the add.
func corpusRuleSelectorRow(t *testing.T, i int) writeRowFiles {
	t.Helper()
	dir := filepath.Join(tdRtnl, ruleSelectorsSlugCst)
	all := mustReadBytes(t, filepath.Join(dir, "ip.pcap"))
	offs := append(pcapRecords(t, all), len(all))
	if len(offs) != 2*len(ruleSelectorIndex)+1 {
		t.Fatalf("%s holds %d records, want %d", ruleSelectorsSlugCst, len(offs)-1, 2*len(ruleSelectorIndex))
	}
	ipPcap := append(append([]byte(nil), all[:pcapGlobalHdrCst]...), all[offs[2*i]:offs[2*i+2]]...)
	capture, err := nlparity.ParseRouteCaptureFile(filepath.Join(dir, "ip.pcap"))
	if err != nil {
		t.Fatal(err)
	}
	w, err := nlparity.SplitWrites(nlparity.SegmentCapture(capture), len(ruleSelectorIndex))
	if err != nil {
		t.Fatal(err)
	}
	rc := strings.TrimSpace(mustRead(t, filepath.Join(dir, "ip.rc")))
	return writeRowFiles{
		pcaps: map[string][]byte{SideIPA: ipPcap, SideGoip: dropLastRecords(t, ipPcap, 2), SideIPB: ipPcap},
		rcs:   map[string]string{SideIPA: rc, SideGoip: "0", SideIPB: rc},
		write: writeRequest(w.Writes[i], 1),
	}
}

// corpusFlushRow is a flush row's files as a perfect run would leave them:
// goip's capture is ip's less the DEL batch, and its file is the batch, every
// DEL the row's Writes count names. Its round-2 reply stays ip's (empty);
// goip's real one is the pre-flush dump, which CompareWrites leaves out by
// rule, and TestCompareWritesBatch is where that is shown.
func corpusFlushRow(t *testing.T, c Command, dir string) writeRowFiles {
	t.Helper()
	ipPcap := mustReadBytes(t, filepath.Join(dir, "ip.pcap"))
	rc := strings.TrimSpace(mustRead(t, filepath.Join(dir, "ip.rc")))
	capture, err := nlparity.ParseRouteCaptureFile(filepath.Join(dir, "ip.pcap"))
	if err != nil {
		t.Fatal(err)
	}
	w, err := nlparity.SplitWrites(nlparity.SegmentCapture(capture), c.WriteCount())
	if err != nil {
		t.Fatal(err)
	}
	file := make([]byte, 0, len(w.Writes)*nlMsgHdrCst)
	var seq uint32
	for _, m := range w.Writes {
		seq++
		file = append(file, writeRequest(m, seq)...)
	}
	return writeRowFiles{
		pcaps:  map[string][]byte{SideIPA: ipPcap, SideGoip: dropDelRecords(t, ipPcap), SideIPB: ipPcap},
		rcs:    map[string]string{SideIPA: rc, SideGoip: "0", SideIPB: rc},
		write:  file,
		stdout: mustReadBytes(t, filepath.Join(dir, "ip.out")),
	}
}

// corpusRestoreRow is a restore row's files as a perfect run would leave
// them: goip's capture is ip's link dump alone, and its file is ip's writes
// of type typ, each at the next seq. ip's stdout is empty; its stderr, the
// kernel's EEXIST answers, is not compared.
func corpusRestoreRow(t *testing.T, c Command, dir string, typ uint16) writeRowFiles {
	t.Helper()
	f := corpusFlushRow(t, c, dir)
	f.pcaps[SideGoip] = keepBeforeRequest(t, f.pcaps[SideIPA], typ)
	return f
}

// writeRequest is one captured write as goip writes it to GOIP_WRITE_OUT,
// with its own seq.
func writeRequest(m nlparity.Msg, seq uint32) []byte {
	req := make([]byte, nlMsgHdrCst+len(m.Body))
	n, ok := cint.U32(len(req))
	if !ok {
		panic("a captured message past 4 GiB")
	}
	binary.LittleEndian.PutUint32(req[0:4], n)
	binary.LittleEndian.PutUint16(req[4:6], m.Hdr.Type)
	binary.LittleEndian.PutUint16(req[6:8], m.Hdr.Flags)
	binary.LittleEndian.PutUint32(req[8:12], seq)
	copy(req[nlMsgHdrCst:], m.Body)
	return req
}

func (f writeRowFiles) lay(t *testing.T, dir string, c Command) {
	t.Helper()
	for _, side := range Sides() {
		writeInDir(t, dir, c.CaptureName(side), f.pcaps[side])
		writeInDir(t, dir, c.StdoutName(side), f.stdout)
		if rc, ok := f.rcs[side]; ok {
			writeInDir(t, dir, c.RCName(side), []byte(rc+"\n"))
		}
	}
	if f.write != nil {
		writeInDir(t, dir, c.WriteName(), f.write)
	}
}

// writeCleanWriteRow lays out a write row as a perfect goip run would.
func writeCleanWriteRow(t *testing.T, dir string, c Command) {
	t.Helper()
	corpusWriteRow(t, c).lay(t, dir, c)
}

func mustReadBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestCompareWriteRow is the comparator over write rows: the clean run every
// row of the table produces from its corpus capture, and the ways a side can
// rule the comparison out.
//
// go test ./internal/goipparity/ -run TestCompareWriteRow
func TestCompareWriteRow(t *testing.T) {
	al := testAllowlist(t)
	enslave := lookupPtr(t, "link set la1 down master bond0")
	refused := lookupPtr(t, "link set la1 master bond0")
	add := lookupPtr(t, "link add d0 type dummy")
	routeNFS := lookupPtr(t, "route replace 192.0.2.50/32 dev d0 congctl lock cubic rto_min 3ms initcwnd 32 initrwnd 32 quickack 1")
	blackhole := lookupPtr(t, "route add blackhole 198.51.100.0/24")
	flushDev := lookupPtr(t, "addr flush dev d0")
	flushMany := lookupPtr(t, "addr flush d0")
	flushStats := lookupPtr(t, "-s addr flush dev d0")
	flushPrimary := lookupPtr(t, "addr flush dev d0 primary")
	type result struct {
		status Status
		err    error
	}
	tests := []struct {
		description string
		c           *Command
		edit        func(f *writeRowFiles)
		expected    result
	}{
		{description: "positive: enslave, two lookups and the write, is a pass", c: enslave,
			expected: result{status: StatusPass}},
		{description: "positive: add, the write file alone, is a pass", c: add,
			expected: result{status: StatusPass}},
		{description: "positive: a write the kernel refused passes on its request", c: refused,
			expected: result{status: StatusPass}},
		{description: "positive: a route write, the d0 lookup and the metrics, is a pass", c: routeNFS,
			expected: result{status: StatusPass}},
		{description: "positive: a dev-less route write, the file alone, is a pass", c: blackhole,
			expected: result{status: StatusPass}},
		// testAllowlist gates only `link show`, so a divergence on this row
		// is a WARN here; on the committed allowlist it gates and fails.
		{description: "negative: a route write with RTAX_LOCK changed is a divergence", c: routeNFS,
			edit:     func(f *writeRowFiles) { f.write[len(f.write)-1] ^= 0xff },
			expected: result{status: StatusWarn}},
		{description: "negative: different write flags are an ungated warning", c: enslave,
			edit: func(f *writeRowFiles) {
				binary.LittleEndian.PutUint16(f.write[6:8], binary.LittleEndian.Uint16(f.write[6:8])&^0x4)
			},
			expected: result{status: StatusWarn}},
		{description: "negative: goip exiting non-zero fails", c: enslave,
			edit:     func(f *writeRowFiles) { f.rcs[SideGoip] = "1" },
			expected: result{status: StatusFail, err: ErrWriteSide}},
		{description: "negative: the two ip runs disagreeing fails", c: refused,
			edit:     func(f *writeRowFiles) { f.rcs[SideIPB] = "0" },
			expected: result{status: StatusFail, err: ErrWriteSide}},
		{description: "negative: a write file that is not a request fails", c: enslave,
			edit:     func(f *writeRowFiles) { f.write = f.write[:8] },
			expected: result{status: StatusFail, err: nlparity.ErrBadWriteFile}},
		{description: "negative: goip putting the write on the wire fails", c: enslave,
			edit:     func(f *writeRowFiles) { f.pcaps[SideGoip] = f.pcaps[SideIPA] },
			expected: result{status: StatusFail}},
		{description: "boundary: no write file is MISSING", c: enslave,
			edit:     func(f *writeRowFiles) { f.write = nil },
			expected: result{status: StatusMissing}},
		{description: "corner: no exit status is MISSING", c: add,
			edit:     func(f *writeRowFiles) { delete(f.rcs, SideIPB) },
			expected: result{status: StatusMissing}},
		{description: "positive: a flush, four DELs and a round-2 dump, is a pass", c: flushDev,
			expected: result{status: StatusPass}},
		{description: "positive: 120 DELs in three of ip's datagrams are a pass", c: flushMany,
			expected: result{status: StatusPass}},
		{description: "positive: primary, one DEL and no round 2, is a pass", c: flushPrimary,
			expected: result{status: StatusPass}},
		{description: "positive: -s's round text is compared on stdout and passes", c: flushStats,
			expected: result{status: StatusPass}},
		{description: "negative: one DEL missing from goip's file fails, unsuppressibly", c: flushDev,
			edit:     func(f *writeRowFiles) { f.write = f.write[:len(f.write)*3/4] },
			expected: result{status: StatusFail}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			dir := t.TempDir()
			f := corpusWriteRow(t, *tc.c)
			if tc.edit != nil {
				tc.edit(&f)
			}
			f.lay(t, dir, *tc.c)
			r := compareOne(dir, *tc.c, al)
			if r.Status != tc.expected.status {
				t.Fatalf("status = %v, want %v (err %v, findings %v)", r.Status, tc.expected.status,
					r.Err, r.Netlink.Findings)
			}
			if tc.expected.err != nil && !errors.Is(r.Err, tc.expected.err) {
				t.Fatalf("err = %v, want %v", r.Err, tc.expected.err)
			}
		})
	}

	t.Run("negative: a flush row whose Writes says 1 cannot split ip's batch of four", func(t *testing.T) {
		dir := t.TempDir()
		corpusWriteRow(t, *flushDev).lay(t, dir, *flushDev)
		one := *flushDev
		one.Writes = 1
		r := compareOne(dir, one, al)
		if r.Status != StatusFail || !errors.Is(r.Err, nlparity.ErrWriteCount) {
			t.Fatalf("status = %v, err = %v; want FAIL with ErrWriteCount", r.Status, r.Err)
		}
	})

	t.Run("positive: flush_many is 123 transactions on both sides: the lookup, two dumps and 120 DELs", func(t *testing.T) {
		dir := t.TempDir()
		corpusWriteRow(t, *flushMany).lay(t, dir, *flushMany)
		r := compareOne(dir, *flushMany, al)
		if got := [2]int{r.Netlink.RefTxns, r.Netlink.SubTxns}; got != [2]int{123, 123} {
			t.Fatalf("txns = %v, want [123 123]", got)
		}
	})

	t.Run("positive: every write row in the table passes on its own corpus capture", func(t *testing.T) {
		for _, c := range Commands() {
			if !c.Write {
				continue
			}
			dir := t.TempDir()
			writeCleanWriteRow(t, dir, c)
			if r := compareOne(dir, c, al); r.Status != StatusPass {
				t.Errorf("%s: status %v, err %v, findings %v", c.Slug, r.Status, r.Err, r.Netlink.Findings)
			}
		}
	})
}

// linkNetnsCorpus is the linkns row each netns write row has the shape of
// (NX2), its capture offline.
var linkNetnsCorpus = map[string]string{
	"link_netns_name":      "ec-002",
	"link_netns_self":      "ec-003",
	"link_netns_add_index": "add-index",
}

// v740StandIns are older captures of each 7.4.0 row's shape, its own argv
// having none.
var v740StandIns = map[string]string{
	"v740_vti_link_kept":         filepath.Join(tdKinds730, "vti", "set_fwmark"),
	"v740_vti6_link_kept":        filepath.Join(tdKinds730, "vti6", "set_fwmark"),
	"v740_seg6local_nflen_first": filepath.Join(gwWsDirCst, "seg6local", "ec-003"),
	"v740_route_encap_62_segs":   filepath.Join(gwWsDirCst, "seg6route6", "ec-001"),
	"v740_nexthop_encap_61_segs": filepath.Join(gwWsDirCst, "lwtxnh", "ec-001"),
}

// mplsRouteCorpus is the mpls row each MPLS route write row is (NX3), its
// capture offline. The rows spell -f mpls as -M, which sends the same bytes.
var mplsRouteCorpus = map[string]string{
	"mpls_route_pw_001":     "pw-001",
	"mpls_route_ec_005":     "ec-005",
	"mpls_route_pw_018":     "pw-018",
	"mpls_route_ec_007":     "ec-007",
	"mpls_route_ng_001":     "ng-001",
	"mpls_route_del_absent": "del-absent",
	"mpls_route_inet_as":    "inet-as",
}

// TestCorpusWriteRowRouting pins where an XFRM write row's capture comes
// from (W16): the workbench for the wr_ rows, the C3 corpus for the hand
// rows, and which deleteall drops its unacked deletes.
//
// go test -tags goip_write ./internal/goipparity/ -run TestCorpusWriteRowRouting
func TestCorpusWriteRowRouting(t *testing.T) {
	ws := "../../pkg/xtcpnl/testdata/7_3_1/ws"
	dirs := []struct {
		description string
		slug        string
		expected    string
	}{
		{"positive: an xfrmobj row reads its workbench row", "wr_xfrmobj_state_add_ah", filepath.Join(ws, "xfrmobj", "state-add-ah")},
		{"positive: an xfrmx row reads its workbench row", "wr_xfrmx_xw2_seq_hi_no_esn", filepath.Join(ws, "xfrmx", "xw2-seq-hi-no-esn")},
		{"negative: a hand row still reads the C3 corpus", "xfrm_state_add", filepath.Join(tdXfrm, "state_add")},
		{"boundary: a hand deleteall row", "xfrm_state_deleteall", filepath.Join(tdXfrm, "state_deleteall")},
		{"corner: a wr_ deleteall row", "wr_xfrmobj_deleteall", filepath.Join(ws, "xfrmobj", "deleteall")},
	}
	for _, tc := range dirs {
		t.Run(tc.description, func(t *testing.T) {
			if got := xfrmCorpusDir(t, tc.slug); filepath.Clean(got) != filepath.Clean(tc.expected) {
				t.Errorf("xfrmCorpusDir(%q) = %q; expected %q", tc.slug, got, tc.expected)
			}
		})
	}
	types := []struct {
		description string
		name        string
		expected    string // the type, or "-" for none
	}{
		{"positive: a state deleteall drops its DELSAs", "xfrm state deleteall proto esp", fmt.Sprint(xfrmMsgDelSACst)},
		{"positive: a policy deleteall drops its DELPOLICYs", "xfrm policy deleteall dir out", fmt.Sprint(xfrmMsgDelPolicyCst)},
		{"negative: an add drops nothing", "xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100", "-"},
		{"negative: a route row drops nothing", "route add 198.51.100.0/24 encap xfrm if_id 1 dev d0", "-"},
		{"boundary: xfrm with no verb", "xfrm state", "-"},
		{"corner: sa is state, delall is deleteall", "xfrm sa delall", fmt.Sprint(xfrmMsgDelSACst)},
		{"corner: an option before the object", "-6 xfrm policy deleteall", fmt.Sprint(xfrmMsgDelPolicyCst)},
	}
	for _, tc := range types {
		t.Run(tc.description, func(t *testing.T) {
			got := "-"
			if typ, ok := xfrmDeleteallType(tc.name); ok {
				got = fmt.Sprint(typ)
			}
			if got != tc.expected {
				t.Errorf("xfrmDeleteallType(%q) = %s; expected %s", tc.name, got, tc.expected)
			}
		})
	}
	t.Run("corner: a W16 row's capture reads as XFRM, its write a NEWSA", func(t *testing.T) {
		c, err := Lookup(`xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x130 seq 1 enc "cbc(aes)" 0x0123456789abcdef0123456789abcdef`)
		if err != nil {
			t.Fatal(err)
		}
		f := corpusWriteRow(t, c)
		if len(f.write) < 6 || binary.LittleEndian.Uint16(f.write[4:]) != xfrmMsgNewSACst {
			t.Errorf("%s: the write file does not open with a NEWSA: % x", c.Slug, f.write[:min(len(f.write), 16)])
		}
	})
}
