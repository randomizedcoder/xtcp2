package bsdtcp

import "encoding/binary"

// ClockInfo is the kernel's struct clockinfo (sysctl kern.clockrate). Hz
// is the tick rate of the sockbuf timeouts (xsockbuf_n sb_timeo). The TCP
// timer fields in xtcpcb_n are not in ticks: XNU stamps them from tcp_now,
// whose granularity is TCP_RETRANSHZ = 1000, i.e. milliseconds, whatever
// kern.clockrate.hz is.
type ClockInfo struct {
	Hz      int32 `json:"hz"`
	Tick    int32 `json:"tick"`    // microseconds per tick (1e6 / Hz)
	TickAdj int32 `json:"tickadj"` // clock skew rate for adjtime(2)
	StatHz  int32 `json:"stathz"`
	ProfHz  int32 `json:"profhz"`
}

// ClockInfoSize is sizeof(struct clockinfo): five ints.
const ClockInfoSize = 20

// ParseClockInfo decodes a raw kern.clockrate reply.
func ParseClockInfo(b []byte) (ClockInfo, error) {
	if len(b) < ClockInfoSize {
		return ClockInfo{}, ErrShort
	}
	return ClockInfo{
		Hz:      int32(binary.LittleEndian.Uint32(b[0:])),
		Tick:    int32(binary.LittleEndian.Uint32(b[4:])),
		TickAdj: int32(binary.LittleEndian.Uint32(b[8:])),
		StatHz:  int32(binary.LittleEndian.Uint32(b[12:])),
		ProfHz:  int32(binary.LittleEndian.Uint32(b[16:])),
	}, nil
}

// TicksToNanos converts a duration in kernel ticks to nanoseconds. A zero
// or negative Hz yields 0 rather than dividing by zero: no clock, no time.
func (c ClockInfo) TicksToNanos(ticks int64) int64 {
	if c.Hz <= 0 {
		return 0
	}
	// Multiply first, divide second, in 128-bit-free steps that keep
	// precision for the ~2^32 tick range (136 years at 100 Hz).
	const nanosPerSec = int64(1_000_000_000)
	if ticks > (1<<62)/nanosPerSec {
		return ticks / int64(c.Hz) * nanosPerSec
	}
	return ticks * nanosPerSec / int64(c.Hz)
}

// TicksToMicros converts kernel ticks to whole microseconds.
func (c ClockInfo) TicksToMicros(ticks int64) int64 {
	return c.TicksToNanos(ticks) / 1000
}

// TCPTimestampHz is TCP_RETRANSHZ: the granularity of tcp_now, the clock
// every TCP timestamp and duration in xtcpcb_n is counted in (t_timer,
// t_rxtcur, t_rttmin, t_rcvtime, t_starttime, and the fractions of t_srtt
// and t_rttvar after their shifts).
const TCPTimestampHz = 1000

// TcpTimestampMicros converts a whole tcp_now duration (t_rxtcur, t_rttmin)
// to microseconds, the unit Linux's tcp_info reports. Negative and zero
// values yield 0.
func TcpTimestampMicros(v int32) int64 {
	if v <= 0 {
		return 0
	}
	return int64(v) * (1_000_000 / TCPTimestampHz)
}

// SrttMicros converts t_srtt, the smoothed RTT in TCP_RETRANSHZ units with
// TCPRTTShift fractional bits, to microseconds.
func SrttMicros(srtt int32) int64 {
	if srtt <= 0 {
		return 0
	}
	return TcpTimestampMicros(srtt >> TCPRTTShift)
}

// RttvarMicros converts t_rttvar to microseconds the same way, with its own
// shift (TCPRTTVarShift).
func RttvarMicros(rttvar int32) int64 {
	if rttvar <= 0 {
		return 0
	}
	return TcpTimestampMicros(rttvar >> TCPRTTVarShift)
}
