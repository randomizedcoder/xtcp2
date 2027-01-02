// Package bsdtcp decodes the TCP PCB list that BSD kernels — in practice
// Apple's XNU — return for the sysctl net.inet.tcp.pcblist_n, and names the
// fields of each socket it describes.
//
// The decoder is platform-neutral on purpose. The kernel reply is a
// self-describing byte stream (every record starts with its own length and
// kind), so the same code reads a live reply on a Mac and a captured one on
// any other OS; only the sysctl read itself lives in pkg/bsdtcp/darwin. The
// fixtures in testdata/ are real captures, so the decoder is tested wherever
// `go test` runs, not only on macOS.
//
// # Layout
//
// XNU writes C structs straight into the reply. The structs are PRIVATE in
// the kernel source and absent from the public SDK, so the offsets below are
// transcribed from the XNU headers (xnu-12377.121.6: bsd/sys/socketvar.h,
// bsd/netinet/in_pcb.h, bsd/netinet/tcp_var.h) under #pragma pack(4), which
// is why 64-bit fields sit at 4-byte alignment. Two things keep them honest:
// pkg/bsdtcp/darwin/layout/layout.c declares the same structs and prints
// their offsetof/sizeof for the C compiler (the bsdtcp-layout nix check diffs
// that against `xtcp2-mac layout`), and Parse rejects any record whose
// length disagrees with the expected struct size at runtime.
//
// See docs/design-macos-tcp-collection.md for the design.
package bsdtcp

import (
	"fmt"
	"strings"
)

// Record kinds, from the xgn_kind / xi_kind / xso_kind header of every record
// (XNU bsd/sys/socketvar.h, XSO_*).
const (
	KindSocket = 0x001 // struct xsocket_n
	KindRcvBuf = 0x002 // struct xsockbuf_n, the receive buffer
	KindSndBuf = 0x004 // struct xsockbuf_n, the send buffer
	KindStats  = 0x008 // struct xsockstat_n, socket statistics
	KindInpcb  = 0x010 // struct xinpcb_n
	KindTCPCB  = 0x020 // struct xtcpcb_n
)

// Struct sizes in bytes, under #pragma pack(4). Identical on arm64 and
// x86_64: no struct holds a pointer.
const (
	SizeofXinpgen    = 24 // the header and trailer record
	SizeofXsocketN   = 104
	SizeofXsockbufN  = 32
	SizeofXsockstatN = 136 // header + 4 × data_stats
	SizeofXinpcbN    = 104
	SizeofXtcpcbN    = 204
	SizeofDataStats  = 32
	SizeofXgnHdr     = 8 // length + kind, at the start of every record
	// Number of statistics slots in xsockstat_n (SO_TC_STATS_MAX).
	TrafficClasses = 4
	soStatsData    = 0 // SO_STATS_DATA in XNU bsd/sys/socketvar.h
)

// Field offsets. Names follow the C struct member, so they can be checked
// against layout.c line by line.
const (
	// struct xinpgen
	offXigLen   = 0
	offXigCount = 4
	offXigGen   = 8
	offXigSogen = 16
	// struct xsocket_n
	offXsoLen      = 0
	offXsoKind     = 4
	offXsoSo       = 8
	offSoType      = 16
	offSoOptions   = 20
	offSoLinger    = 24
	offSoState     = 26
	offSoPcb       = 28
	offXsoProtocol = 36
	// OffXsoFamily is exported for the tests that build replies by hand.
	OffXsoFamily      = 40
	offSoQlen         = 44
	offSoIncqlen      = 46
	offSoQlimit       = 48
	offSoTimeo        = 50
	offSoError        = 52
	offSoPgid         = 56
	offSoOobmark      = 60
	offSoUID          = 64
	offSoLastPID      = 68
	offSoEPID         = 72
	offSoGencnt       = 76
	offSoFlags        = 84
	offSoFlags1       = 88
	offSoUsecount     = 92
	offSoRetaincnt    = 96
	offXsoFilterFlags = 100
	// struct xsockbuf_n
	offXsbLen  = 0
	offXsbKind = 4
	offSbCC    = 8
	offSbHiwat = 12
	offSbMbcnt = 16
	offSbMbmax = 20
	offSbLowat = 24
	offSbFlags = 28
	offSbTimeo = 30
	// struct xsockstat_n
	offXstLen      = 0
	offXstKind     = 4
	offXstTcStats  = 8
	offDataRxPkts  = 0
	offDataRxBytes = 8
	offDataTxPkts  = 16
	offDataTxBytes = 24
	// struct xinpcb_n
	offXiLen          = 0
	offXiKind         = 4
	offXiInpp         = 8
	offInpFport       = 16
	offInpLport       = 18
	offInpPpcb        = 20
	offInpGencnt      = 28
	offInpFlags       = 36
	offInpFlow        = 40
	offInpVflag       = 44
	offInpIPTTL       = 45
	offInpIPP         = 46
	offInpDependFaddr = 48 // union in_addr_4in6 | in6_addr, 16 bytes
	offInpDependLaddr = 64
	offInpDepend4     = 80 // inp4_ip_tos
	offInpDepend6     = 84 // inp6_hlim, inp6_cksum, inp6_ifindex, inp6_hops
	offInpFlowhash    = 96
	offInpFlags2      = 100
	// struct xtcpcb_n
	offXtLen           = 0
	offXtKind          = 4
	offTSegq           = 8
	offTDupacks        = 16
	offTTimer          = 20 // int[TCPT_NTIMERS_EXT]
	offTState          = 36
	offTFlags          = 40
	offTForce          = 44
	offSndUna          = 48
	offSndMax          = 52
	offSndNxt          = 56
	offSndUp           = 60
	offSndWl1          = 64
	offSndWl2          = 68
	offIss             = 72
	offIrs             = 76
	offRcvNxt          = 80
	offRcvAdv          = 84
	offRcvWnd          = 88
	offRcvUp           = 92
	offSndWnd          = 96
	offSndCwnd         = 100
	offSndSsthresh     = 104
	offTMaxopd         = 108
	offTRcvtime        = 112
	offTStarttime      = 116
	offTRtttime        = 120
	offTRtseq          = 124
	offTRxtcur         = 128
	offTMaxseg         = 132
	offTSrtt           = 136
	offTRttvar         = 140
	offTRxtshift       = 144
	offTRttmin         = 148
	offTRttupdated     = 152
	offMaxSndwnd       = 156
	offTSofterror      = 160
	offTOobflags       = 164
	offTIobc           = 165
	offSndScale        = 166
	offRcvScale        = 167
	offRequestRScale   = 168
	offReqSScale       = 169
	offTsRecent        = 172
	offTsRecentAge     = 176
	offLastAckSent     = 180
	offCCSend          = 184
	offCCRecv          = 188
	offSndRecover      = 192
	offSndCwndPrev     = 196
	offSndSsthreshPrev = 200
)

// In xinpcb_n.inp_vflag: which address family the 16-byte address slots hold.
const (
	InpIPv4 = 0x1
	InpIPv6 = 0x2
)

// AddrV4InV6 is the offset of the IPv4 address inside the 16-byte union:
// struct in_addr_4in6 pads with three words first, and an IPv6 PCB holding
// a v4-mapped peer uses the ::ffff:0:0/96 prefix, so both put the four bytes
// last. Verified against layout.c (in_addr_4in6.ia46_addr4).
const AddrV4InV6 = 12

// RTT units: t_srtt and t_rttvar are fixed-point in ticks scaled by these
// shifts (XNU bsd/netinet/tcp_var.h). The tick is 1/kern.clockrate.hz.
const (
	TCPRTTShift    = 5
	TCPRTTVarShift = 4
)

// TCPS_* connection states (XNU bsd/netinet/tcp_fsm.h).
const (
	TCPSClosed      = 0
	TCPSListen      = 1
	TCPSSynSent     = 2
	TCPSSynReceived = 3
	TCPSEstablished = 4
	TCPSCloseWait   = 5
	TCPSFinWait1    = 6
	TCPSClosing     = 7
	TCPSLastAck     = 8
	TCPSFinWait2    = 9
	TCPSTimeWait    = 10
)

var stateNames = [...]string{
	"CLOSED", "LISTEN", "SYN_SENT", "SYN_RECEIVED", "ESTABLISHED",
	"CLOSE_WAIT", "FIN_WAIT_1", "CLOSING", "LAST_ACK", "FIN_WAIT_2", "TIME_WAIT",
}

// StateName returns the XNU name of a TCPS_* state.
func StateName(state int32) string {
	if state < 0 || int(state) >= len(stateNames) {
		return fmt.Sprintf("UNKNOWN(%d)", state)
	}
	return stateNames[state]
}

// The six structs of the export, named as layout.c prints them.
const (
	structXinpgen   = "xinpgen"
	structXsocket   = "xsocket_n"
	structXsockbuf  = "xsockbuf_n"
	structXsockstat = "xsockstat_n"
	structXinpcb    = "xinpcb_n"
	structXtcpcb    = "xtcpcb_n"
)

type layoutField struct {
	strct  string
	field  string
	offset int
	size   int
}

// layoutFields mirrors layout.c's FIELD() list, in the same order, each entry
// pointing at the constant the decoder reads through.
var layoutFields = []layoutField{
	{structXinpgen, "xig_len", offXigLen, 4},
	{structXinpgen, "xig_count", offXigCount, 4},
	{structXinpgen, "xig_gen", offXigGen, 8},
	{structXinpgen, "xig_sogen", offXigSogen, 8},

	{structXsocket, "xso_len", offXsoLen, 4},
	{structXsocket, "xso_kind", offXsoKind, 4},
	{structXsocket, "xso_so", offXsoSo, 8},
	{structXsocket, "so_type", offSoType, 2},
	{structXsocket, "so_options", offSoOptions, 4},
	{structXsocket, "so_linger", offSoLinger, 2},
	{structXsocket, "so_state", offSoState, 2},
	{structXsocket, "so_pcb", offSoPcb, 8},
	{structXsocket, "xso_protocol", offXsoProtocol, 4},
	{structXsocket, "xso_family", OffXsoFamily, 4},
	{structXsocket, "so_qlen", offSoQlen, 2},
	{structXsocket, "so_incqlen", offSoIncqlen, 2},
	{structXsocket, "so_qlimit", offSoQlimit, 2},
	{structXsocket, "so_timeo", offSoTimeo, 2},
	{structXsocket, "so_error", offSoError, 2},
	{structXsocket, "so_pgid", offSoPgid, 4},
	{structXsocket, "so_oobmark", offSoOobmark, 4},
	{structXsocket, "so_uid", offSoUID, 4},
	{structXsocket, "so_last_pid", offSoLastPID, 4},
	{structXsocket, "so_e_pid", offSoEPID, 4},
	{structXsocket, "so_gencnt", offSoGencnt, 8},
	{structXsocket, "so_flags", offSoFlags, 4},
	{structXsocket, "so_flags1", offSoFlags1, 4},
	{structXsocket, "so_usecount", offSoUsecount, 4},
	{structXsocket, "so_retaincnt", offSoRetaincnt, 4},
	{structXsocket, "xso_filter_flags", offXsoFilterFlags, 4},

	{structXsockbuf, "xsb_len", offXsbLen, 4},
	{structXsockbuf, "xsb_kind", offXsbKind, 4},
	{structXsockbuf, "sb_cc", offSbCC, 4},
	{structXsockbuf, "sb_hiwat", offSbHiwat, 4},
	{structXsockbuf, "sb_mbcnt", offSbMbcnt, 4},
	{structXsockbuf, "sb_mbmax", offSbMbmax, 4},
	{structXsockbuf, "sb_lowat", offSbLowat, 4},
	{structXsockbuf, "sb_flags", offSbFlags, 2},
	{structXsockbuf, "sb_timeo", offSbTimeo, 2},

	{structXsockstat, "xst_len", offXstLen, 4},
	{structXsockstat, "xst_kind", offXstKind, 4},
	{structXsockstat, "xst_tc_stats", offXstTcStats, SizeofXsockstatN - offXstTcStats},

	{structXinpcb, "xi_len", offXiLen, 4},
	{structXinpcb, "xi_kind", offXiKind, 4},
	{structXinpcb, "xi_inpp", offXiInpp, 8},
	{structXinpcb, "inp_fport", offInpFport, 2},
	{structXinpcb, "inp_lport", offInpLport, 2},
	{structXinpcb, "inp_ppcb", offInpPpcb, 8},
	{structXinpcb, "inp_gencnt", offInpGencnt, 8},
	{structXinpcb, "inp_flags", offInpFlags, 4},
	{structXinpcb, "inp_flow", offInpFlow, 4},
	{structXinpcb, "inp_vflag", offInpVflag, 1},
	{structXinpcb, "inp_ip_ttl", offInpIPTTL, 1},
	{structXinpcb, "inp_ip_p", offInpIPP, 1},
	{structXinpcb, "inp_dependfaddr", offInpDependFaddr, 16},
	{structXinpcb, "inp_dependladdr", offInpDependLaddr, 16},
	{structXinpcb, "inp_depend4", offInpDepend4, 1},
	{structXinpcb, "inp_depend6", offInpDepend6, 12},
	{structXinpcb, "inp_flowhash", offInpFlowhash, 4},
	{structXinpcb, "inp_flags2", offInpFlags2, 4},

	{structXtcpcb, "xt_len", offXtLen, 4},
	{structXtcpcb, "xt_kind", offXtKind, 4},
	{structXtcpcb, "t_segq", offTSegq, 8},
	{structXtcpcb, "t_dupacks", offTDupacks, 4},
	{structXtcpcb, "t_timer", offTTimer, 16},
	{structXtcpcb, "t_state", offTState, 4},
	{structXtcpcb, "t_flags", offTFlags, 4},
	{structXtcpcb, "t_force", offTForce, 4},
	{structXtcpcb, "snd_una", offSndUna, 4},
	{structXtcpcb, "snd_max", offSndMax, 4},
	{structXtcpcb, "snd_nxt", offSndNxt, 4},
	{structXtcpcb, "snd_up", offSndUp, 4},
	{structXtcpcb, "snd_wl1", offSndWl1, 4},
	{structXtcpcb, "snd_wl2", offSndWl2, 4},
	{structXtcpcb, "iss", offIss, 4},
	{structXtcpcb, "irs", offIrs, 4},
	{structXtcpcb, "rcv_nxt", offRcvNxt, 4},
	{structXtcpcb, "rcv_adv", offRcvAdv, 4},
	{structXtcpcb, "rcv_wnd", offRcvWnd, 4},
	{structXtcpcb, "rcv_up", offRcvUp, 4},
	{structXtcpcb, "snd_wnd", offSndWnd, 4},
	{structXtcpcb, "snd_cwnd", offSndCwnd, 4},
	{structXtcpcb, "snd_ssthresh", offSndSsthresh, 4},
	{structXtcpcb, "t_maxopd", offTMaxopd, 4},
	{structXtcpcb, "t_rcvtime", offTRcvtime, 4},
	{structXtcpcb, "t_starttime", offTStarttime, 4},
	{structXtcpcb, "t_rtttime", offTRtttime, 4},
	{structXtcpcb, "t_rtseq", offTRtseq, 4},
	{structXtcpcb, "t_rxtcur", offTRxtcur, 4},
	{structXtcpcb, "t_maxseg", offTMaxseg, 4},
	{structXtcpcb, "t_srtt", offTSrtt, 4},
	{structXtcpcb, "t_rttvar", offTRttvar, 4},
	{structXtcpcb, "t_rxtshift", offTRxtshift, 4},
	{structXtcpcb, "t_rttmin", offTRttmin, 4},
	{structXtcpcb, "t_rttupdated", offTRttupdated, 4},
	{structXtcpcb, "max_sndwnd", offMaxSndwnd, 4},
	{structXtcpcb, "t_softerror", offTSofterror, 4},
	{structXtcpcb, "t_oobflags", offTOobflags, 1},
	{structXtcpcb, "t_iobc", offTIobc, 1},
	{structXtcpcb, "snd_scale", offSndScale, 1},
	{structXtcpcb, "rcv_scale", offRcvScale, 1},
	{structXtcpcb, "request_r_scale", offRequestRScale, 1},
	{structXtcpcb, "requested_s_scale", offReqSScale, 1},
	{structXtcpcb, "ts_recent", offTsRecent, 4},
	{structXtcpcb, "ts_recent_age", offTsRecentAge, 4},
	{structXtcpcb, "last_ack_sent", offLastAckSent, 4},
	{structXtcpcb, "cc_send", offCCSend, 4},
	{structXtcpcb, "cc_recv", offCCRecv, 4},
	{structXtcpcb, "snd_recover", offSndRecover, 4},
	{structXtcpcb, "snd_cwnd_prev", offSndCwndPrev, 4},
	{structXtcpcb, "snd_ssthresh_prev", offSndSsthreshPrev, 4},
}

var layoutSizes = []struct {
	strct string
	size  int
}{
	{structXinpgen, SizeofXinpgen},
	{structXsocket, SizeofXsocketN},
	{structXsockbuf, SizeofXsockbufN},
	{structXsockstat, SizeofXsockstatN},
	{structXinpcb, SizeofXinpcbN},
	{structXtcpcb, SizeofXtcpcbN},
}

// Layout returns the decoder's view of the record layout: one
// `sizeof <struct> = <n>` line per struct, then one
// `<struct>.<field> <offset> <size>` line per field, in the same order as
// layout.c prints them. The bsdtcp-layout nix check diffs the two.
func Layout() string {
	var b strings.Builder
	for _, s := range layoutSizes {
		fmt.Fprintf(&b, "sizeof %s = %d\n", s.strct, s.size)
		for _, f := range layoutFields {
			if f.strct == s.strct {
				fmt.Fprintf(&b, "%s.%s %d %d\n", f.strct, f.field, f.offset, f.size)
			}
		}
	}
	return b.String()
}
