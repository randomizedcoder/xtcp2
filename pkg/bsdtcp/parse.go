package bsdtcp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
)

// Errors returned by Parse. A malformed reply is never repaired silently:
// the kernel's record lengths are the contract, and a reply that breaks it
// means the layout assumptions are wrong for this kernel, which must stop the
// collector rather than ship shifted bytes.
var (
	// ErrShort: the reply is shorter than the xinpgen header and trailer.
	ErrShort = errors.New("pcblist_n: reply shorter than header and trailer")
	// ErrBadHeader: the first record is not a 24-byte xinpgen.
	ErrBadHeader = errors.New("pcblist_n: bad xinpgen header")
	// ErrNoTrailer: fewer bytes than a trailer remain after the last record.
	ErrNoTrailer = errors.New("pcblist_n: missing xinpgen trailer")
	// ErrBadTrailer: the trailer is not a 24-byte xinpgen.
	ErrBadTrailer = errors.New("pcblist_n: bad xinpgen trailer")
	// ErrBadLength: a record's declared length differs from its struct
	// size, or the padding after the tcpcb is not zero.
	ErrBadLength = errors.New("pcblist_n: record length differs from struct size")
	// ErrBadItem: the bytes between header and trailer are not a whole
	// number of PCB items, so this kernel's structs differ from layout.go.
	ErrBadItem = errors.New("pcblist_n: reply is not a whole number of PCB items")
	// ErrBadTag: a record's kind is not the one its slot must carry.
	ErrBadTag = errors.New("pcblist_n: record kind does not match its slot")
	// ErrGenMismatch: the PCB list changed between the header and the trailer;
	// the caller should read again.
	ErrGenMismatch = errors.New("pcblist_n: generation changed during the read")
	// ErrMoreItems: more PCB items than the header announced.
	ErrMoreItems = errors.New("pcblist_n: more items than the header announced")
)

// Xinpgen is the struct xinpgen that brackets every reply: once at the start
// with the kernel's PCB count and generation counters, once at the end.
type Xinpgen struct {
	Count uint32 `json:"count"` // PCBs in the list when the reply began
	Gen   uint64 `json:"gen"`   // tcbinfo.ipi_gencnt
	Sogen uint64 `json:"sogen"` // socket generation count
}

// Snapshot is one decoded pcblist_n reply.
type Snapshot struct {
	Header  Xinpgen  `json:"header"`
	Trailer Xinpgen  `json:"trailer"`
	Sockets []Socket `json:"sockets"`
}

// The kernel emits the PCB list as fixed-size items (XNU
// bsd/netinet/in_pcblist.c, get_pcblist_n): for each PCB it bzeroes one
// buffer, lays out xinpcb_n, xsocket_n, the receive and send xsockbuf_n,
// xsockstat_n and xtcpcb_n in slots rounded up to 8 bytes (ADVANCE64), and
// copies it out whole. A PCB without a socket (TIME_WAIT) still has every
// slot: the kernel writes each record's length before it checks for the
// socket, so lengths are always present, the socket and stats kinds are
// always present, the two buffer kinds stay zero, and the socket address
// (xso_so) is zero.
const (
	// ItemSize is the size of one PCB item: 616 bytes.
	ItemSize = SlotTCPCB + ((SizeofXtcpcbN + 7) &^ 7)

	SlotInpcb  = 0
	SlotSocket = SlotInpcb + ((SizeofXinpcbN + 7) &^ 7)
	SlotRcvBuf = SlotSocket + ((SizeofXsocketN + 7) &^ 7)
	SlotSndBuf = SlotRcvBuf + ((SizeofXsockbufN + 7) &^ 7)
	SlotStats  = SlotSndBuf + ((SizeofXsockbufN + 7) &^ 7)
	SlotTCPCB  = SlotStats + ((SizeofXsockstatN + 7) &^ 7)
)

// Parse decodes a raw net.inet.tcp.pcblist_n reply: a xinpgen header, whole
// PCB items, and a xinpgen trailer. Every slot's length and kind is checked
// against the layout in layout.go, so a kernel whose structs differ fails
// here, by name, instead of yielding shifted fields.
//
// What the counts mean (bsd/netinet/in_pcblist.c, get_pcblist_n): the
// header's xig_count is ipi_count, every PCB on the list, and the items
// are the live ones. The kernel holds ipi_lock exclusively for the whole
// walk, so the PCB generation (xig_gen) is the same in the header and the
// trailer, and there are never more items than announced. The socket
// generation (xig_sogen) counts every socket created on the system, unix
// and UDP included, and is bumped without that lock, so it is normally a
// little higher in the trailer: it says nothing about this list.
func Parse(buf []byte) (*Snapshot, error) {
	if len(buf) < 2*SizeofXinpgen {
		return nil, ErrShort
	}
	d := &decoder{buf: buf}
	header, err := d.xinpgen(ErrBadHeader)
	if err != nil {
		return nil, err
	}
	trailerAt := len(buf) - SizeofXinpgen
	body := buf[d.off:trailerAt]
	if len(body)%ItemSize != 0 {
		return nil, fmt.Errorf("%w: %d bytes between header and trailer, not a multiple of %d",
			ErrBadItem, len(body), ItemSize)
	}

	snap := &Snapshot{Header: *header, Sockets: make([]Socket, 0, len(body)/ItemSize)}
	for i := 0; i < len(body); i += ItemSize {
		var s Socket
		if err := decodeItem(body[i:i+ItemSize], &s); err != nil {
			return nil, fmt.Errorf("PCB %d: %w", i/ItemSize, err)
		}
		snap.Sockets = append(snap.Sockets, s)
	}

	d.off = trailerAt
	trailer, err := d.xinpgen(ErrBadTrailer)
	if err != nil {
		return nil, err
	}
	snap.Trailer = *trailer
	if n := len(body) / ItemSize; uint64(n) > uint64(header.Count) {
		return nil, fmt.Errorf("%w: %d items, but the header announced %d",
			ErrMoreItems, n, header.Count)
	}
	// A PCB generation that moved means the list was not walked under one
	// lock, and the reply is not a consistent snapshot. The socket
	// generation only ever rises; a lower one is not a counter that moved.
	if trailer.Gen != header.Gen || trailer.Sogen < header.Sogen {
		return nil, fmt.Errorf("%w: gen %d→%d, sogen %d→%d",
			ErrGenMismatch, header.Gen, trailer.Gen, header.Sogen, trailer.Sogen)
	}
	return snap, nil
}

// decodeItem reads one PCB. item is ItemSize bytes.
func decodeItem(item []byte, s *Socket) error {
	if err := tag(item, SlotInpcb, SizeofXinpcbN, KindInpcb); err != nil {
		return err
	}
	decodeInpcb(item[SlotInpcb:], s)

	if err := tag(item, SlotSocket, SizeofXsocketN, KindSocket); err != nil {
		return err
	}
	decodeSocket(item[SlotSocket:], s)

	if err := tag(item, SlotStats, SizeofXsockstatN, KindStats); err != nil {
		return err
	}
	decodeStats(item[SlotStats:], s)

	// The buffers are the only records whose kind depends on the socket.
	if err := bufTag(item, SlotRcvBuf, KindRcvBuf, s.XsoSo != 0); err != nil {
		return err
	}
	decodeSockBuf(item[SlotRcvBuf:], &s.Buffers.Rcv)
	if err := bufTag(item, SlotSndBuf, KindSndBuf, s.XsoSo != 0); err != nil {
		return err
	}
	decodeSockBuf(item[SlotSndBuf:], &s.Buffers.Snd)

	if err := tag(item, SlotTCPCB, SizeofXtcpcbN, KindTCPCB); err != nil {
		return err
	}
	s.TCP = new(TCPControlBlock)
	decodeTCPCB(item[SlotTCPCB:], s.TCP)

	for i, b := range item[SlotTCPCB+SizeofXtcpcbN:] {
		if b != 0 {
			return fmt.Errorf("%w: the padding after the tcpcb is not zero (byte %d is %#x)",
				ErrBadLength, i, b)
		}
	}
	return nil
}

// tag checks the record at slot off: it must declare size bytes and kind.
func tag(item []byte, off, size int, kind uint32) error {
	d := decoder{buf: item[off:]}
	if got := d.u32(0); got != uint32(size) {
		return fmt.Errorf("%w: slot %d declares %d bytes, struct is %d", ErrBadLength, off, got, size)
	}
	if got := d.u32(4); got != kind {
		return fmt.Errorf("%w: slot %d has kind %#x, want %#x", ErrBadTag, off, got, kind)
	}
	return nil
}

// bufTag is tag for the two buffer slots: the kind is zero when the PCB has
// no socket.
func bufTag(item []byte, off int, kind uint32, haveSocket bool) error {
	if !haveSocket {
		kind = 0
	}
	return tag(item, off, SizeofXsockbufN, kind)
}

// decoder reads little-endian fields out of the reply with bounds checks.
// arm64 and x86_64, the two architectures macOS runs on, are both little-
// endian and the kernel emits structs in native byte order.
type decoder struct {
	buf []byte
	off int
}

func (d *decoder) remaining() int { return len(d.buf) - d.off }

// xinpgen reads the xinpgen at the current position and advances past it.
// badErr is what a wrong xig_len reports: ErrBadHeader for the first,
// ErrBadTrailer for the last.
func (d *decoder) xinpgen(badErr error) (*Xinpgen, error) {
	if d.remaining() < SizeofXinpgen {
		if badErr == ErrBadTrailer {
			return nil, fmt.Errorf("%w: %d bytes remain", ErrNoTrailer, d.remaining())
		}
		return nil, ErrShort
	}
	if int(d.u32(0)) != SizeofXinpgen {
		return nil, fmt.Errorf("%w: xig_len %d at offset %d", badErr, d.u32(0), d.off)
	}
	g := &Xinpgen{
		Count: d.u32(offXigCount),
		Gen:   d.u64(offXigGen),
		Sogen: d.u64(offXigSogen),
	}
	d.off += SizeofXinpgen
	return g, nil
}

func (d *decoder) u8(off int) uint8 {
	return d.buf[d.off+off]
}
func (d *decoder) u16(off int) uint16 {
	return binary.LittleEndian.Uint16(d.buf[d.off+off:])
}

// u16be reads a uint16 stored in network byte order, which is how the
// kernel keeps inp_lport and inp_fport. The counters and flags around them
// in xinpcb_n are in host order, and the addresses are raw bytes.
func (d *decoder) u16be(off int) uint16 {
	return binary.BigEndian.Uint16(d.buf[d.off+off:])
}

// u32be reads a uint32 stored in network byte order, which is how the
// kernel keeps inp_flow: the IPv6 flow info as it goes on the wire. The
// kernel builds the flow label with htonl (raw_ip6.c) and copies inp_flow
// into the packet header unchanged (tcp_subr.c).
func (d *decoder) u32be(off int) uint32 {
	return binary.BigEndian.Uint32(d.buf[d.off+off:])
}
func (d *decoder) i16(off int) int16 { return int16(d.u16(off)) }
func (d *decoder) u32(off int) uint32 {
	return binary.LittleEndian.Uint32(d.buf[d.off+off:])
}
func (d *decoder) i32(off int) int32 { return int32(d.u32(off)) }
func (d *decoder) u64(off int) uint64 {
	return binary.LittleEndian.Uint64(d.buf[d.off+off:])
}
func (d *decoder) bytes(off, n int) []byte {
	return d.buf[d.off+off : d.off+off+n]
}

// The record decoders below read a whole record (its length and kind
// included) through a decoder positioned at its start. Each is called
// only after tag() has checked that the record holds the whole struct, so
// none of them can fail and none of them returns an error.

func decodeSocket(rec []byte, s *Socket) {
	d := decoder{buf: rec}
	s.SoType = d.u16(offSoType)
	s.SoOptions = d.u32(offSoOptions)
	s.SoLinger = d.i16(offSoLinger)
	s.SoState = d.i16(offSoState)
	s.XsoSo = d.u64(offXsoSo)
	s.SoPcb = d.u64(offSoPcb)
	s.Protocol = d.i32(offXsoProtocol)
	s.Family = d.i32(OffXsoFamily)
	s.SoQlen = d.i16(offSoQlen)
	s.SoIncqlen = d.i16(offSoIncqlen)
	s.SoQlimit = d.i16(offSoQlimit)
	s.SoTimeo = d.i16(offSoTimeo)
	s.SoError = d.u16(offSoError)
	s.SoPgid = d.i32(offSoPgid)
	s.SoOobmark = d.u32(offSoOobmark)
	s.UID = d.u32(offSoUID)
	s.LastPID = d.i32(offSoLastPID)
	s.EPID = d.i32(offSoEPID)
	s.SoGencnt = d.u64(offSoGencnt)
	s.SoFlags = d.u32(offSoFlags)
	s.SoFlags1 = d.u32(offSoFlags1)
	s.SoUsecount = d.i32(offSoUsecount)
	s.SoRetaincnt = d.i32(offSoRetaincnt)
	s.FilterFlags = d.u32(offXsoFilterFlags)

}

func decodeSockBuf(rec []byte, sb *SockBuf) {
	d := decoder{buf: rec}
	sb.CC = d.u32(offSbCC)
	sb.Hiwat = d.u32(offSbHiwat)
	sb.Mbcnt = d.u32(offSbMbcnt)
	sb.Mbmax = d.u32(offSbMbmax)
	sb.Lowat = d.i32(offSbLowat)
	sb.Flags = d.i16(offSbFlags)
	sb.Timeo = d.i16(offSbTimeo)

}

func decodeStats(rec []byte, s *Socket) {
	d := decoder{buf: rec}
	for i := 0; i < TrafficClasses; i++ {
		base := offXstTcStats + i*SizeofDataStats
		s.TCStats[i] = DataStats{
			RxPackets: d.u64(base + offDataRxPkts),
			RxBytes:   d.u64(base + offDataRxBytes),
			TxPackets: d.u64(base + offDataTxPkts),
			TxBytes:   d.u64(base + offDataTxBytes),
		}
	}

}

func decodeInpcb(rec []byte, s *Socket) {
	d := decoder{buf: rec}
	s.XiInpp = d.u64(offXiInpp)
	s.RemotePort = d.u16be(offInpFport)
	s.LocalPort = d.u16be(offInpLport)
	s.InpPpcb = d.u64(offInpPpcb)
	s.InpGencnt = d.u64(offInpGencnt)
	s.InpFlags = d.i32(offInpFlags)
	s.InpFlow = d.u32be(offInpFlow)
	s.InpVflag = d.u8(offInpVflag)
	s.IPTTL = d.u8(offInpIPTTL)
	s.TOS = d.u8(offInpDepend4)
	s.Hlim = d.u8(offInpDepend6)
	s.Ifindex = d.u16(offInpDepend6 + 8)
	s.Flowhash = d.u32(offInpFlowhash)
	s.InpFlags2 = d.u32(offInpFlags2)
	s.LocalAddr = addr(d.bytes(offInpDependLaddr, 16), s.InpVflag)
	s.RemoteAddr = addr(d.bytes(offInpDependFaddr, 16), s.InpVflag)

}

func decodeTCPCB(rec []byte, t *TCPControlBlock) {
	d := decoder{buf: rec}
	t.Segq = d.u64(offTSegq)
	t.Dupacks = d.i32(offTDupacks)
	for i := range t.Timer {
		t.Timer[i] = d.i32(offTTimer + 4*i)
	}
	t.State = d.i32(offTState)
	t.Flags = d.u32(offTFlags)
	t.Force = d.i32(offTForce)
	t.SndUna = d.u32(offSndUna)
	t.SndMax = d.u32(offSndMax)
	t.SndNxt = d.u32(offSndNxt)
	t.SndUp = d.u32(offSndUp)
	t.SndWl1 = d.u32(offSndWl1)
	t.SndWl2 = d.u32(offSndWl2)
	t.Iss = d.u32(offIss)
	t.Irs = d.u32(offIrs)
	t.RcvNxt = d.u32(offRcvNxt)
	t.RcvAdv = d.u32(offRcvAdv)
	t.RcvWnd = d.u32(offRcvWnd)
	t.RcvUp = d.u32(offRcvUp)
	t.SndWnd = d.u32(offSndWnd)
	t.MaxSndwnd = d.u32(offMaxSndwnd)
	t.SndCwnd = d.u32(offSndCwnd)
	t.SndSsthresh = d.u32(offSndSsthresh)
	t.SndCwndPrev = d.u32(offSndCwndPrev)
	t.SndSsthreshPrev = d.u32(offSndSsthreshPrev)
	t.SndRecover = d.u32(offSndRecover)
	t.MaxSeg = d.u32(offTMaxseg)
	t.MaxOpd = d.u32(offTMaxopd)
	t.Srtt = d.i32(offTSrtt)
	t.Rttvar = d.i32(offTRttvar)
	t.Rttupdated = d.u32(offTRttupdated)
	t.Rttmin = d.u32(offTRttmin)
	t.Rxtcur = d.i32(offTRxtcur)
	t.Rxtshift = d.i32(offTRxtshift)
	t.Rtttime = d.i32(offTRtttime)
	t.Rtseq = d.u32(offTRtseq)
	t.Rcvtime = d.u32(offTRcvtime)
	t.StartTime = d.u32(offTStarttime)
	t.SndScale = d.u8(offSndScale)
	t.RcvScale = d.u8(offRcvScale)
	t.RequestRScale = d.u8(offRequestRScale)
	t.RequestedSScale = d.u8(offReqSScale)
	t.TsRecent = d.u32(offTsRecent)
	t.TsRecentAge = d.u32(offTsRecentAge)
	t.LastAckSent = d.u32(offLastAckSent)
	t.CCSend = d.u32(offCCSend)
	t.CCRecv = d.u32(offCCRecv)
	t.Softerror = d.i32(offTSofterror)
	t.Oobflags = int8(d.u8(offTOobflags))
	t.Iobc = int8(d.u8(offTIobc))

}

// addr turns a 16-byte address slot into a net.IP. An IPv4 PCB (INP_IPV4, or
// an IPv6 slot holding a v4-mapped ::ffff:a.b.c.d address) yields the
// four-byte form, which is what makes net.IP.Equal and net.IP.To4 behave as
// xtcp2's records expect; a genuine IPv6 address keeps all 16 bytes.
func addr(slot []byte, vflag uint8) net.IP {
	if vflag&InpIPv4 != 0 || isV4Mapped(slot) {
		ip := make(net.IP, 4)
		copy(ip, slot[AddrV4InV6:AddrV4InV6+4])
		return ip
	}
	ip := make(net.IP, 16)
	copy(ip, slot)
	return ip
}

// isV4Mapped reports whether the 16 bytes are ::ffff:a.b.c.d.
func isV4Mapped(slot []byte) bool {
	for i := 0; i < 10; i++ {
		if slot[i] != 0 {
			return false
		}
	}
	return slot[10] == 0xff && slot[11] == 0xff
}
