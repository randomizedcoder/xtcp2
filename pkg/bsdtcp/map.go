package bsdtcp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
	"github.com/randomizedcoder/xtcp2/pkg/recordfmt"
)

// map.go turns decoded sockets into the records the Linux daemon produces,
// so Mac rows and Linux rows land in one table. The rules are
// docs/design-macos-record-mapping.md: a field is filled only when XNU
// exports the same quantity, and zero means "not exported".

// ErrNoTCB is returned for a PCB that has no TCP control block. XNU only
// produces one when a socket is being attached; its TCP state cannot be
// known, so it is not guessed.
var ErrNoTCB = errors.New("no TCP control block")

// ErrFamily is returned for a socket whose family is neither AF_INET nor
// AF_INET6, which the record has no value for.
var ErrFamily = errors.New("socket family is neither AF_INET nor AF_INET6")

// Meta is what every record of a run is stamped with.
type Meta struct {
	DaemonVersion string
	Hostname      string
	Location      string
	Label         string
	Tag           string
	Platform      string
	KernelVersion string
	// BootID is kern.bootsessionuuid. It is stamped as host_boot_id and
	// salts the cookie hash.
	BootID string
}

// Mapper turns sockets into records with one set of metadata. The zero
// value maps with empty metadata and hashed cookies.
type Mapper struct {
	Meta Meta
	// RawCookie writes each socket's kernel address as its cookie. Off by
	// default: the address is a kernel pointer, and the hash keeps it out
	// of the records while still identifying the socket for the boot.
	RawCookie bool

	// StateUnknown counts sockets whose TCPS_* value has no Linux state.
	StateUnknown uint64
	// NoTCB counts sockets that had no TCP control block.
	NoTCB uint64
}

// Map converts one decoded socket into a record. at is the read time of
// the poll, the same on every row of a poll, and counter the socket's 1-based
// position in the poll. tcpNowMS is the kernel's tcp_now (milliseconds of
// uptime, truncated to 32 bits) read just after the bytes arrived; 0 when
// unknown, which leaves inet_diag_msg_expires zero.
func (m *Mapper) Map(s *Socket, at time.Time, counter uint64, tcpNowMS uint32) (*xtcp_flat_record.XtcpFlatRecord, error) {
	if s.TCP == nil {
		m.NoTCB++
		return nil, ErrNoTCB
	}
	family, src, dst, err := addresses(s)
	if err != nil {
		return nil, err
	}
	state, known := linuxTCPState(s.TCP.State)
	if !known {
		m.StateUnknown++
	}

	r := &xtcp_flat_record.XtcpFlatRecord{
		SchemaVersion:                    recordfmt.XtcpFlatRecordSchemaVersion,
		DaemonVersion:                    m.Meta.DaemonVersion,
		Platform:                         m.Meta.Platform,
		KernelVersion:                    m.Meta.KernelVersion,
		TimestampNs:                      at.UnixNano(),
		Hostname:                         m.Meta.Hostname,
		Location:                         m.Meta.Location,
		HostBootId:                       m.Meta.BootID,
		Label:                            m.Meta.Label,
		Tag:                              m.Meta.Tag,
		RecordCounter:                    counter,
		InetDiagMsgFamily:                family,
		InetDiagMsgState:                 state,
		InetDiagMsgSocketSourcePort:      uint32(s.LocalPort),
		InetDiagMsgSocketDestinationPort: uint32(s.RemotePort),
		InetDiagMsgSocketSource:          src,
		InetDiagMsgSocketDestination:     dst,
		InetDiagMsgSocketCookie:          m.cookie(s),
		InetDiagMsgUid:                   s.UID,
		ProcPid:                          ownerPID(s),
	}

	t := s.TCP
	timer, slot := diagTimer(t.Timer, s.SoOptions)
	r.InetDiagMsgTimer = timer
	if timer == diagTimerRetrans {
		r.InetDiagMsgRetrans = nonNegative(t.Rxtshift)
	}
	if slot >= 0 && tcpNowMS != 0 {
		r.InetDiagMsgExpires = idleMS(t.Timer[slot], tcpNowMS)
	}
	if state == LinuxTCPTimeWait {
		// Linux attaches no attributes to a TIME_WAIT socket: its queues,
		// tcp_info, memory and shutdown state are not reported.
		return r, nil
	}

	mss := t.MaxSeg
	inflight := t.SndNxt - t.SndUna
	// SO_STATS_DATA counts socket bytes. Its packet counters measure
	// buffer operations, so TCP segment counts stay unset.
	data := s.TCStats[soStatsData]
	unsent := s.Buffers.Snd.CC - min(s.Buffers.Snd.CC, inflight)

	if state == LinuxTCPListen {
		// Linux reports completed connections and the backlog limit.
		// XNU includes incomplete connections in so_qlen.
		completed := int32(s.SoQlen) - max(0, int32(s.SoIncqlen))
		r.InetDiagMsgRqueue = nonNegative(completed)
		r.InetDiagMsgWqueue = nonNegative(int32(s.SoQlimit))
	} else {
		r.InetDiagMsgRqueue = s.Buffers.Rcv.CC
		r.InetDiagMsgWqueue = s.Buffers.Snd.CC
	}
	r.TcpInfoState = state
	r.TcpInfoCaState = caState(t.Rxtshift, t.Dupacks)
	r.TcpInfoRetransmits = nonNegative(t.Rxtshift)
	r.TcpInfoBackoff = nonNegative(t.Rxtshift)
	r.TcpInfoOptions = tcpInfoOptions(t.Flags)
	r.TcpInfoSndWscale = uint32(t.SndScale)
	r.TcpInfoRcvWscale = uint32(t.RcvScale)
	r.TcpInfoRto = msToMicros(nonNegative(t.Rxtcur))
	r.TcpInfoSndMss = mss
	r.TcpInfoUnacked = segments(inflight, mss)
	r.TcpInfoRtt = uint32(SrttMicros(t.Srtt))
	r.TcpInfoRttvar = uint32(RttvarMicros(t.Rttvar))
	r.TcpInfoSndSsthresh = sndSsthreshSegments(t.SndSsthresh, mss)
	r.TcpInfoSndCwnd = segments(t.SndCwnd, mss)
	r.TcpInfoAdvmss = mss
	r.TcpInfoRcvSpace = s.Buffers.Rcv.Hiwat - min(s.Buffers.Rcv.Hiwat, s.Buffers.Rcv.CC)
	r.TcpInfoBytesAcked = data.TxBytes - min(data.TxBytes, uint64(s.Buffers.Snd.CC))
	r.TcpInfoBytesReceived = data.RxBytes
	r.TcpInfoNotsentBytes = unsent
	// XNU's t_rttmin is the RTO floor. Leave TcpInfoMinRtt unset.
	r.TcpInfoBytesSent = data.TxBytes - min(data.TxBytes, uint64(unsent))
	r.TcpInfoSndWnd = t.SndWnd
	r.TcpInfoRcvWnd = t.RcvWnd

	r.SkMemInfoRmemAlloc = s.Buffers.Rcv.Mbcnt
	r.SkMemInfoRcvbuf = s.Buffers.Rcv.Hiwat
	r.SkMemInfoWmemAlloc = s.Buffers.Snd.Mbcnt
	r.SkMemInfoSndbuf = s.Buffers.Snd.Hiwat
	r.SkMemInfoWmemQueued = s.Buffers.Snd.CC

	// The two class fields: the IPv4 header's TOS on an IPv4-only PCB, and
	// the traffic class in the IPv6 flow field of an IPv6 PCB.
	if s.InpVflag == InpIPv4 {
		r.InetDiagTos = uint32(s.TOS)
	}
	if s.InpVflag&InpIPv6 != 0 {
		r.InetDiagTclass = s.InpFlow >> 20 & 0xff
	}
	if s.SoState&SSCantrcvmore != 0 {
		r.InetDiagShutdown |= 1 // RCV_SHUTDOWN
	}
	if s.SoState&SSCantsendmore != 0 {
		r.InetDiagShutdown |= 2 // SEND_SHUTDOWN
	}
	return r, nil
}

// addresses returns the record's family and the two 16-byte addresses. The
// family is the socket's, not the PCB's, which is what reproduces Linux's
// row for a dual-stack listener: the socket accepted from an AF_INET6
// listener by an IPv4 peer is family 10 with a ::ffff: address there, and
// XNU keeps that socket AF_INET6 with an IPv4-only PCB.
func addresses(s *Socket) (family uint32, src, dst []byte, err error) {
	af := s.Family
	// XNU can retain the TIME_WAIT PCB after freeing its socket. Only
	// then is the PCB the sole source of the address family.
	if af == 0 && s.XsoSo == 0 && s.TCP.State == TCPSTimeWait {
		switch s.InpVflag & (InpIPv4 | InpIPv6) {
		case InpIPv4:
			af = afInet
		case InpIPv6:
			af = afInet6Darwin
		}
	}
	switch af {
	case afInet:
		return afInet, v4Record(s.LocalAddr), v4Record(s.RemoteAddr), nil
	case afInet6Darwin:
		return afInet6Linux, v6Record(s.LocalAddr), v6Record(s.RemoteAddr), nil
	}
	return 0, nil, nil, fmt.Errorf("%w: %d", ErrFamily, s.Family)
}

// v4Record is the IPv4 address followed by twelve zero bytes, Linux's
// layout for an AF_INET socket.
func v4Record(ip net.IP) []byte {
	b := make([]byte, net.IPv6len)
	if v4 := ip.To4(); v4 != nil {
		copy(b, v4)
	}
	return b
}

// v6Record is the 16 bytes as stored. An IPv4-mapped address (the PCB is
// IPv4-only on an AF_INET6 socket) keeps its ::ffff: prefix.
func v6Record(ip net.IP) []byte {
	b := make([]byte, net.IPv6len)
	if v4 := ip.To4(); v4 != nil {
		b[10], b[11] = 0xff, 0xff
		copy(b[12:], v4)
		return b
	}
	copy(b, ip)
	return b
}

// FNV-1a-64 (hash/fnv's New64a), written out so the byte sequence it
// hashes is explicit.
const (
	fnvOffset64 uint64 = 14695981039346656037
	fnvPrime64  uint64 = 1099511628211
)

// cookie is the socket's identity for the boot: FNV-1a-64 over the boot
// session UUID, then the 8 address bytes. A hash of 0 reads as 1, so 0
// still means "no address". RawCookie writes the address itself.
func (m *Mapper) cookie(s *Socket) uint64 {
	if s.XsoSo == 0 {
		return 0
	}
	if m.RawCookie {
		return s.XsoSo
	}
	sum := fnvOffset64
	for _, b := range []byte(m.Meta.BootID) {
		sum = (sum ^ uint64(b)) * fnvPrime64
	}
	var addr [8]byte
	binary.LittleEndian.PutUint64(addr[:], s.XsoSo)
	for _, b := range addr {
		sum = (sum ^ uint64(b)) * fnvPrime64
	}
	if sum != 0 {
		return sum
	}
	return 1
}

// nonNegative reads an int32 counter as uint32; a negative value (not a
// counter the kernel should produce) reads as 0.
func nonNegative(v int32) uint32 {
	if v < 0 {
		return 0
	}
	return uint32(v)
}

// ownerPID is the process that owns the socket as XNU reports it: so_e_pid
// for a socket created on behalf of another process, otherwise so_last_pid,
// the creating process, which a socket accepted from a listener inherits.
// XNU stores both as positive PIDs; anything else means no owner.
func ownerPID(s *Socket) uint32 {
	if s.EPID > 0 {
		return uint32(s.EPID)
	}
	if s.LastPID > 0 {
		return uint32(s.LastPID)
	}
	return 0
}

// msToMicros converts whole milliseconds to microseconds, stopping at the
// largest uint32 rather than wrapping.
func msToMicros(ms uint32) uint32 {
	if ms > ^uint32(0)/1000 {
		return ^uint32(0)
	}
	return ms * 1000
}
