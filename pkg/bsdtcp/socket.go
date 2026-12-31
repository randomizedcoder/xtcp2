package bsdtcp

import "net"

// Socket is one TCP control block decoded from a pcblist_n reply: the socket
// (xsocket_n), its two buffers (xsockbuf_n), its per-traffic-class counters
// (xsockstat_n), the Internet PCB (xinpcb_n) and the TCP PCB (xtcpcb_n).
//
// Field names follow the C members so they can be checked against the kernel
// headers; the JSON tags are what `xtcp2-mac -marshal jsonl` emits. Values
// are raw kernel units (bytes, ticks, fixed-point shifts) — the conversions
// into xtcp2 record fields live in the mapper, not here.
type Socket struct {
	// xsocket_n
	SoType      uint16 `json:"so_type"`
	SoOptions   uint32 `json:"so_options"`
	SoLinger    int16  `json:"so_linger"`
	SoState     int16  `json:"so_state"`
	Protocol    int32  `json:"protocol"`
	Family      int32  `json:"family"`
	SoQlen      int16  `json:"so_qlen"`
	SoIncqlen   int16  `json:"so_incqlen"`
	SoQlimit    int16  `json:"so_qlimit"`
	SoTimeo     int16  `json:"so_timeo"`
	SoError     uint16 `json:"so_error"`
	SoPgid      int32  `json:"so_pgid"`
	SoOobmark   uint32 `json:"so_oobmark"`
	UID         uint32 `json:"uid"`
	LastPID     int32  `json:"last_pid"`
	EPID        int32  `json:"e_pid"`
	SoGencnt    uint64 `json:"so_gencnt"`
	SoFlags     uint32 `json:"so_flags"`
	SoFlags1    uint32 `json:"so_flags1"`
	SoUsecount  int32  `json:"so_usecount"`
	SoRetaincnt int32  `json:"so_retaincnt"`
	FilterFlags uint32 `json:"xso_filter_flags"`
	XsoSo       uint64 `json:"-"` // kernel address of the socket
	SoPcb       uint64 `json:"-"` // kernel address of the protocol PCB

	// xsockbuf_n, the receive and the send buffer; zero values when the PCB
	// had no socket.
	Buffers SockBufs `json:"buffers"`

	// xsockstat_n: counters per traffic class (SO_TC_STATS_MAX = 4).
	TCStats [TrafficClasses]DataStats `json:"tc_stats"`

	// xinpcb_n
	LocalAddr  net.IP `json:"local_addr"`
	RemoteAddr net.IP `json:"remote_addr"`
	LocalPort  uint16 `json:"local_port"`
	RemotePort uint16 `json:"remote_port"`
	InpGencnt  uint64 `json:"inp_gencnt"`
	InpFlags   int32  `json:"inp_flags"`
	InpFlow    uint32 `json:"inp_flow"`
	InpVflag   uint8  `json:"inp_vflag"`
	IPTTL      uint8  `json:"inp_ip_ttl"`
	TOS        uint8  `json:"inp4_ip_tos"`
	Hlim       uint8  `json:"inp6_hlim"`    // IPv6 hop limit
	Ifindex    uint16 `json:"inp6_ifindex"` // IPv6 scope id
	Flowhash   uint32 `json:"inp_flowhash"`
	InpFlags2  uint32 `json:"inp_flags2"`
	XiInpp     uint64 `json:"-"` // kernel address of the inpcb
	InpPpcb    uint64 `json:"-"` // kernel address of the protocol PCB

	// xtcpcb_n. TCP is absent for a PCB without a control block (a TIME_WAIT
	// entry kept by the inpcb alone, for instance), hence the pointer.
	TCP *TCPControlBlock `json:"tcp,omitempty"`
}

// SockBuf is one struct xsockbuf_n: the receive or the send buffer.
type SockBuf struct {
	CC    uint32 `json:"cc"`    // bytes in the buffer now (Recv-Q / Send-Q)
	Hiwat uint32 `json:"hiwat"` // high-water mark
	Mbcnt uint32 `json:"mbcnt"` // bytes of mbufs held
	Mbmax uint32 `json:"mbmax"` // most bytes of mbufs allowed
	Lowat int32  `json:"lowat"` // low-water mark
	Flags int16  `json:"flags"` // sb_flags
	Timeo int16  `json:"timeo"` // sb_timeo
}

// DataStats is one struct data_stats, a per-traffic-class byte/packet tally.
type DataStats struct {
	RxPackets uint64 `json:"rxpackets"`
	RxBytes   uint64 `json:"rxbytes"`
	TxPackets uint64 `json:"txpackets"`
	TxBytes   uint64 `json:"txbytes"`
}

// TCPControlBlock is the TCP-specific half of a socket: struct xtcpcb_n,
// which is the BSD counterpart of Linux's tcp_info. Raw kernel units.
type TCPControlBlock struct {
	State   int32    `json:"state"`
	Flags   uint32   `json:"t_flags"` // TF_* (XNU bsd/netinet/tcp_var.h)
	Dupacks int32    `json:"t_dupacks"`
	Timer   [4]int32 `json:"t_timer"` // TCPT_NTIMERS_EXT: rexmt, persist, keep, 2msl; ticks, 0 = off
	Force   int32    `json:"t_force"`

	SndUna    uint32 `json:"snd_una"`
	SndMax    uint32 `json:"snd_max"`
	SndNxt    uint32 `json:"snd_nxt"`
	SndUp     uint32 `json:"snd_up"`
	SndWl1    uint32 `json:"snd_wl1"`
	SndWl2    uint32 `json:"snd_wl2"`
	Iss       uint32 `json:"iss"`
	Irs       uint32 `json:"irs"`
	RcvNxt    uint32 `json:"rcv_nxt"`
	RcvAdv    uint32 `json:"rcv_adv"`
	RcvUp     uint32 `json:"rcv_up"`
	RcvWnd    uint32 `json:"rcv_wnd"` // receive window, bytes
	SndWnd    uint32 `json:"snd_wnd"` // peer's advertised window, bytes
	MaxSndwnd uint32 `json:"max_sndwnd"`

	SndCwnd         uint32 `json:"snd_cwnd"`     // congestion window, bytes
	SndSsthresh     uint32 `json:"snd_ssthresh"` // bytes
	SndCwndPrev     uint32 `json:"snd_cwnd_prev"`
	SndSsthreshPrev uint32 `json:"snd_ssthresh_prev"`
	SndRecover      uint32 `json:"snd_recover"`
	MaxSeg          uint32 `json:"t_maxseg"` // MSS, bytes
	MaxOpd          uint32 `json:"t_maxopd"` // MSS + options, bytes

	Srtt       int32  `json:"t_srtt"`       // smoothed RTT, ticks << TCPRTTShift
	Rttvar     int32  `json:"t_rttvar"`     // RTT variance, ticks << TCPRTTVarShift
	Rttupdated uint32 `json:"t_rttupdated"` // RTT samples taken
	Rttmin     uint32 `json:"t_rttmin"`
	Rxtcur     int32  `json:"t_rxtcur"` // current RTO, ticks
	Rxtshift   int32  `json:"t_rxtshift"`
	Rtttime    int32  `json:"t_rtttime"` // ticks since the timed segment
	Rtseq      uint32 `json:"t_rtseq"`
	Rcvtime    uint32 `json:"t_rcvtime"`   // last receive time, ticks
	StartTime  uint32 `json:"t_starttime"` // connection start, ticks

	SndScale        uint8  `json:"snd_scale"` // our window scale
	RcvScale        uint8  `json:"rcv_scale"` // peer's window scale
	RequestRScale   uint8  `json:"request_r_scale"`
	RequestedSScale uint8  `json:"requested_s_scale"`
	TsRecent        uint32 `json:"ts_recent"`
	TsRecentAge     uint32 `json:"ts_recent_age"`
	LastAckSent     uint32 `json:"last_ack_sent"`
	CCSend          uint32 `json:"cc_send"`
	CCRecv          uint32 `json:"cc_recv"`
	Softerror       int32  `json:"t_softerror"`
	Oobflags        int8   `json:"t_oobflags"`
	Iobc            int8   `json:"t_iobc"`
	Segq            uint64 `json:"-"` // kernel address of the reassembly queue
}

// StateName returns the XNU name of the TCP state, or "" when the socket
// has no TCP control block.
func (s *Socket) StateName() string {
	if s.TCP == nil {
		return ""
	}
	return StateName(s.TCP.State)
}

// SockBufs holds the two struct xsockbuf_n records of a socket: the
// receive buffer (XSO_RCVBUF) and the send buffer (XSO_SNDBUF).
type SockBufs struct {
	Rcv SockBuf `json:"rcvbuf"`
	Snd SockBuf `json:"sndbuf"`
}

// RecvQ is the receive-queue depth in bytes, netstat's Recv-Q.
func (s *Socket) RecvQ() uint32 { return s.Buffers.Rcv.CC }

// SendQ is the send-queue depth in bytes, netstat's Send-Q.
func (s *Socket) SendQ() uint32 { return s.Buffers.Snd.CC }

// Address helpers -------------------------------------------------------------

// IsIPv4 reports whether the PCB is IPv4 (INP_IPV4 set), in which case both
// address slots hold a v4 address in the last four bytes (see offV4InV6).
func (s *Socket) IsIPv4() bool { return s.InpVflag&InpIPv4 != 0 }

// IsIPv6 reports whether the PCB is IPv6 (INP_IPV6 set).
func (s *Socket) IsIPv6() bool { return s.InpVflag&InpIPv6 != 0 }

// IsListener reports whether the socket is listening. Only a socket with a
// TCP control block can be: TCPS_LISTEN.
func (s *Socket) IsListener() bool {
	if s.TCP != nil {
		return s.TCP.State == TCPSListen
	}
	return false
}
