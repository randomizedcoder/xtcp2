package bsdtcp

// tables.go holds the constants and pure conversions that turn what XNU
// reports into the values Linux's inet_diag reports: the TCP state table,
// the timer rules, and the divisions. Nothing here reads a clock or a file.

// Timer slots of xtcpcb_n's t_timer (XNU bsd/netinet/tcp_timer.h,
// TCPT_NTIMERS_EXT). A slot holds an absolute deadline in tcp_now units, or
// 0 when the timer is off.
const (
	TimerRexmt   = 0
	TimerPersist = 1
	TimerKeep    = 2
	Timer2MSL    = 3
)

// t_flags bits the record's tcp_info_options is built from (XNU
// bsd/netinet/tcp_var.h).
const (
	TFRCVDScale  = 0x0040
	TFReqTstmp   = 0x0080
	TFRCVDTstmp  = 0x0100
	TFSACKPermit = 0x0200
)

// so_options and so_state bits (XNU bsd/sys/socket.h, socketvar.h).
const (
	SoKeepalive    = 0x0008
	SSCantsendmore = 0x0010
	SSCantrcvmore  = 0x0020
)

// TCPI_OPT_* bits of tcp_info_options, Linux's values.
const (
	TCPIOptTimestamps = 1
	TCPIOptSACK       = 2
	TCPIOptWScale     = 4
)

// The Linux TCP states the record's two state fields hold
// (include/net/tcp_states.h). XNU's TCPS_* order differs: XNU numbers
// CLOSED 0 and ESTABLISHED 4, Linux numbers ESTABLISHED 1 and CLOSE 7.
const (
	LinuxTCPEstablished = 1
	LinuxTCPSynSent     = 2
	LinuxTCPSynRecv     = 3
	LinuxTCPFinWait1    = 4
	LinuxTCPFinWait2    = 5
	LinuxTCPTimeWait    = 6
	LinuxTCPClose       = 7
	LinuxTCPCloseWait   = 8
	LinuxTCPLastAck     = 9
	LinuxTCPListen      = 10
	LinuxTCPClosing     = 11
)

// inet_diag_msg.timer values (Linux include/uapi/linux/inet_diag.h, the
// enum after the diag_timer_* hints: off, retransmit, keepalive,
// time-wait, persist).
const (
	diagTimerNone      = 0
	diagTimerRetrans   = 1
	diagTimerKeepalive = 2
	diagTimerTimeWait  = 3
	diagTimerPersist   = 4
)

// Address families as the two systems number them: XNU's on the socket
// (bsd/sys/socket.h), Linux's in the record.
const (
	afInet        = 2
	afInet6Darwin = 30
	afInet6Linux  = 10
)

// sndSsthreshUnlimited is the value XNU gives t_snd_ssthresh until it has
// reduced it: TCP_MAXWIN << TCP_MAX_WINSHIFT (bsd/netinet/tcp.h).
const sndSsthreshUnlimited uint32 = 65535 << 14

// linuxTCPState maps an XNU TCPS_* value onto the Linux TCP_* value of the
// record. ok is false for a value XNU has no name for; the caller reports
// TCP_CLOSE for it and counts it.
func linuxTCPState(xnu int32) (linux uint32, ok bool) {
	switch xnu {
	case TCPSClosed:
		return LinuxTCPClose, true
	case TCPSListen:
		return LinuxTCPListen, true
	case TCPSSynSent:
		return LinuxTCPSynSent, true
	case TCPSSynReceived:
		return LinuxTCPSynRecv, true
	case TCPSEstablished:
		return LinuxTCPEstablished, true
	case TCPSCloseWait:
		return LinuxTCPCloseWait, true
	case TCPSFinWait1:
		return LinuxTCPFinWait1, true
	case TCPSFinWait2:
		return LinuxTCPFinWait2, true
	case TCPSClosing:
		return LinuxTCPClosing, true
	case TCPSLastAck:
		return LinuxTCPLastAck, true
	case TCPSTimeWait:
		return LinuxTCPTimeWait, true
	}
	return LinuxTCPClose, false
}

// diagTimer picks the timer inet_diag_msg reports, and the slot whose
// deadline becomes inet_diag_msg_expires; the slot is -1 when no timer is
// reported. The rules are Linux's own order in inet_diag_msg_common_fill
// and the timer block after it, with one difference: XNU arms the keep
// timer on every established socket and Linux only with SO_KEEPALIVE, so
// the keep timer counts only when the option is set.
func diagTimer(timers [4]int32, soOptions uint32) (timer uint32, slot int) {
	switch {
	case timers[TimerRexmt] != 0:
		return diagTimerRetrans, TimerRexmt
	case timers[TimerPersist] != 0:
		return diagTimerPersist, TimerPersist
	case timers[TimerKeep] != 0 && soOptions&SoKeepalive != 0:
		return diagTimerKeepalive, TimerKeep
	case timers[Timer2MSL] != 0:
		return diagTimerTimeWait, Timer2MSL
	}
	return diagTimerNone, -1
}

// idleMS converts a deadline counted in tcp_now units into the whole
// milliseconds left on it, which is what inet_diag_msg_expires holds. A
// deadline already past gives 0. The subtraction wraps like the kernel's
// 32-bit clock does.
func idleMS(deadline int32, tcpNow uint32) uint32 {
	left := deadline - int32(tcpNow)
	if left < 0 {
		return 0
	}
	return uint32(left)
}

// segments divides a count of bytes into segments of mss bytes. An MSS of
// 0 yields 0: there is no segment size to divide by.
func segments(bytes, mss uint32) uint32 {
	if mss == 0 {
		return 0
	}
	return bytes / mss
}

// sndSsthreshSegments converts XNU's byte-valued t_snd_ssthresh into the
// segment count Linux reports. XNU's "not reduced yet" value becomes
// 4294967295, which is also what Linux reports for an unlimited threshold.
func sndSsthreshSegments(bytes, mss uint32) uint32 {
	if bytes == sndSsthreshUnlimited {
		return ^uint32(0)
	}
	return segments(bytes, mss)
}

// tcpInfoOptions builds tcp_info_options from t_flags.
func tcpInfoOptions(flags uint32) uint32 {
	var opts uint32
	if flags&TFReqTstmp != 0 && flags&TFRCVDTstmp != 0 {
		opts |= TCPIOptTimestamps
	}
	if flags&TFSACKPermit != 0 {
		opts |= TCPIOptSACK
	}
	if flags&TFRCVDScale != 0 {
		opts |= TCPIOptWScale
	}
	return opts
}

// caState derives tcp_info_ca_state, Linux's enum, from the two counters
// XNU exports that carry the same information. Linux sets the state through
// its own events (CA_Open, Disorder, Recovery, Loss); XNU keeps
// t_dupacks and t_rxtshift, which move the same way.
func caState(rxtshift, dupacks int32) uint32 {
	switch {
	case rxtshift > 0:
		return 4 // TCP_CA_Loss
	case dupacks >= 3:
		return 3 // TCP_CA_Recovery
	case dupacks > 0:
		return 1 // TCP_CA_Disorder
	}
	return 0 // TCP_CA_Open
}
