package bsdtcp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/bits"
	"net"
	"os"
	"strings"
	"testing"
)

// builder assembles a pcblist_n reply the way the kernel does: a xinpgen
// header, whole PCB items, a xinpgen trailer. Every slot gets the length and
// kind the kernel writes; a test that wants a malformed record corrupts
// the bytes on purpose.
type builder struct {
	buf   bytes.Buffer
	count uint32
	gen   uint64
	sogen uint64
}

func newBuilder() *builder { return &builder{gen: 7, sogen: 9} }

func (b *builder) xinpgen(length uint32) {
	var r [SizeofXinpgen]byte
	binary.LittleEndian.PutUint32(r[offXigLen:], length)
	binary.LittleEndian.PutUint32(r[offXigCount:], b.count)
	binary.LittleEndian.PutUint64(r[offXigGen:], b.gen)
	binary.LittleEndian.PutUint64(r[offXigSogen:], b.sogen)
	b.buf.Write(r[:])
}

// header and trailer bracket the items.
func (b *builder) header(length uint32) { b.xinpgen(length) }
func (b *builder) finish() []byte {
	b.xinpgen(SizeofXinpgen)
	// The kernel counts the PCBs it is about to list; so does the builder,
	// which only knows the number once the items are in.
	binary.LittleEndian.PutUint32(b.buf.Bytes()[offXigCount:], b.count)
	return b.buf.Bytes()
}

// add appends one PCB item.
func (b *builder) add(it *item) {
	b.buf.Write(it.raw[:])
	b.count++
}

// corrupt hands item n's bytes to f for a deliberate malformation.
func (b *builder) corrupt(n int, f func(raw []byte)) {
	at := SizeofXinpgen + n*ItemSize
	f(b.buf.Bytes()[at : at+ItemSize])
}

// item is one PCB: ItemSize bytes with every slot tagged the way the kernel
// tags it. The kind methods fill a slot.
type item struct {
	raw [ItemSize]byte
}

func newItem() *item {
	it := &item{}
	it.tag(SlotInpcb, SizeofXinpcbN, KindInpcb)
	it.tag(SlotSocket, SizeofXsocketN, KindSocket)
	it.tag(SlotRcvBuf, SizeofXsockbufN, KindRcvBuf)
	it.tag(SlotSndBuf, SizeofXsockbufN, KindSndBuf)
	it.tag(SlotStats, SizeofXsockstatN, KindStats)
	it.tag(SlotTCPCB, SizeofXtcpcbN, KindTCPCB)
	// VM_KERNEL_ADDRHASH(so) for a PCB that has a socket.
	binary.LittleEndian.PutUint64(it.raw[SlotSocket+offXsoSo:], 0xfffffe00c0de1234)
	return it
}

func (it *item) tag(slot, size int, kind uint32) {
	binary.LittleEndian.PutUint32(it.raw[slot:], uint32(size))
	binary.LittleEndian.PutUint32(it.raw[slot+4:], kind)
}

func (it *item) slot(slot, size int, fill func(r []byte)) {
	if fill != nil {
		fill(it.raw[slot : slot+size])
	}
}

func (it *item) inpcb(fill func(r []byte)) *item { it.slot(SlotInpcb, SizeofXinpcbN, fill); return it }
func (it *item) socket(fill func(r []byte)) *item {
	it.slot(SlotSocket, SizeofXsocketN, fill)
	return it
}
func (it *item) rcv(fill func(r []byte)) *item {
	it.slot(SlotRcvBuf, SizeofXsockbufN, fill)
	return it
}
func (it *item) snd(fill func(r []byte)) *item {
	it.slot(SlotSndBuf, SizeofXsockbufN, fill)
	return it
}
func (it *item) stats(fill func(r []byte)) *item {
	it.slot(SlotStats, SizeofXsockstatN, fill)
	return it
}
func (it *item) tcpcb(fill func(r []byte)) *item { it.slot(SlotTCPCB, SizeofXtcpcbN, fill); return it }

// noSocket turns the item into a TIME_WAIT PCB: no socket address, and the
// two buffer kinds stay zero, as the kernel leaves them.
func (it *item) noSocket() *item {
	binary.LittleEndian.PutUint64(it.raw[SlotSocket+offXsoSo:], 0)
	binary.LittleEndian.PutUint32(it.raw[SlotRcvBuf+4:], 0)
	binary.LittleEndian.PutUint32(it.raw[SlotSndBuf+4:], 0)
	return it
}

// A reply with the header and trailer only, as the kernel gives an
// unprivileged caller: a count, and nothing listed.
func emptyReply(count uint32) []byte {
	b := newBuilder()
	b.count = count
	b.header(SizeofXinpgen)
	return b.finish()
}

// establishedItem is one ESTABLISHED IPv4 socket with data in every record.
func establishedItem() *item {
	it := newItem()
	it.socket(func(r []byte) {
		binary.LittleEndian.PutUint16(r[offSoType:], 1) // SOCK_STREAM
		binary.LittleEndian.PutUint32(r[offSoOptions:], 0x20)
		binary.LittleEndian.PutUint32(r[offSoUID:], 501)
		binary.LittleEndian.PutUint32(r[offSoLastPID:], 1234)
		binary.LittleEndian.PutUint32(r[offSoEPID:], 1235)
		binary.LittleEndian.PutUint64(r[offSoGencnt:], 99)
	})
	it.rcv(func(r []byte) {
		binary.LittleEndian.PutUint32(r[offSbCC:], 11)
		binary.LittleEndian.PutUint32(r[offSbHiwat:], 131072)
	})
	it.snd(func(r []byte) {
		binary.LittleEndian.PutUint32(r[offSbCC:], 22)
	})
	it.stats(func(r []byte) {
		binary.LittleEndian.PutUint64(r[offXstTcStats+offDataRxBytes:], 5000)
		binary.LittleEndian.PutUint64(r[offXstTcStats+SizeofDataStats+offDataTxBytes:], 6000)
	})
	it.inpcb(func(r []byte) {
		binary.BigEndian.PutUint16(r[offInpFport:], 443)
		binary.BigEndian.PutUint16(r[offInpLport:], 52341)
		binary.BigEndian.PutUint32(r[offInpFlow:], 0xabcde)
		r[offInpVflag] = InpIPv4
		r[offInpIPTTL] = 64
		r[offInpDepend4] = 0x10 // tos
		copy(r[offInpDependFaddr+AddrV4InV6:], []byte{17, 57, 145, 42})
		copy(r[offInpDependLaddr+AddrV4InV6:], []byte{192, 168, 1, 5})
	})
	it.tcpcb(func(r []byte) {
		binary.LittleEndian.PutUint32(r[offTState:], TCPSEstablished)
		binary.LittleEndian.PutUint32(r[offSndCwnd:], 14480)
		binary.LittleEndian.PutUint32(r[offSndSsthresh:], 0xffffffff)
		binary.LittleEndian.PutUint32(r[offTMaxseg:], 1460)
		binary.LittleEndian.PutUint32(r[offTSrtt:], 985) // 30 ms
		binary.LittleEndian.PutUint32(r[offTRttvar:], 297)
		binary.LittleEndian.PutUint32(r[offTRxtcur:], 305)
		binary.LittleEndian.PutUint32(r[offRcvWnd:], 131072)
		binary.LittleEndian.PutUint32(r[offSndWnd:], 65535)
		r[offRcvScale] = 7
	})
	return it
}

// fullReply is one ESTABLISHED IPv4 socket.
func fullReply() []byte {
	b := newBuilder()
	b.header(SizeofXinpgen)
	b.add(establishedItem())
	return b.finish()
}

// timewaitReply is a TIME_WAIT PCB without a socket: inpcb and tcpcb only,
// the socket-side records present but empty.
func timewaitReply(port uint16) []byte {
	b := newBuilder()
	b.header(SizeofXinpgen)
	it := newItem().noSocket()
	it.inpcb(func(r []byte) {
		binary.BigEndian.PutUint16(r[offInpLport:], port)
		r[offInpVflag] = InpIPv4
	})
	it.tcpcb(func(r []byte) { binary.LittleEndian.PutUint32(r[offTState:], TCPSTimeWait) })
	b.add(it)
	return b.finish()
}

func TestParse(t *testing.T) {
	fixture, err := os.ReadFile("testdata/macos-27.3-arm64-unprivileged-empty.bin")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	root, err := os.ReadFile("testdata/macos-27.3-arm64-root.bin")
	if err != nil {
		t.Fatalf("read root fixture: %v", err)
	}
	cases := []struct {
		description string
		input       []byte
		wantSockets int
		wantCount   uint32
		wantErr     error
	}{
		{"nil input is short", nil, 0, 0, ErrShort},
		{"47 bytes cannot hold a header and trailer", make([]byte, 47), 0, 0, ErrShort},
		{"real capture from an unprivileged caller: 91 PCBs, none listed", fixture, 0, 91, nil},
		{"real root capture from macOS 27.3: 89 PCBs listed of 94 counted", root, 89, 94, nil},
		{"header and trailer with count 0 is a machine without TCP", emptyReply(0), 0, 0, nil},
		{"one established IPv4 socket with every record", fullReply(), 1, 1, nil},
		{"TIME_WAIT PCB without a socket", timewaitReply(8443), 1, 1, nil},
		{"bad header length", func() []byte {
			b := newBuilder()
			b.header(20)
			return b.finish()
		}(), 0, 0, ErrBadHeader},
		{"bad trailer length", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.xinpgen(20)
			return b.buf.Bytes()
		}(), 0, 0, ErrBadTrailer},
		{"one item minus a byte is not a whole number of items", fullReply()[:len(fullReply())-1-SizeofXinpgen+SizeofXinpgen], 0, 0, ErrBadItem},
		{"a byte of junk after the last item", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.buf.WriteByte(0)
			return b.finish()
		}(), 0, 0, ErrBadItem},
		{"a record missing from the middle of an item", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.buf.Truncate(SizeofXinpgen + SlotStats)
			return b.finish()
		}(), 0, 0, ErrBadItem},
		{"inpcb length below its struct size", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.corrupt(0, func(raw []byte) { binary.LittleEndian.PutUint32(raw[SlotInpcb:], SizeofXinpcbN-4) })
			return b.finish()
		}(), 0, 0, ErrBadLength},
		{"inpcb length above its struct size", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.corrupt(0, func(raw []byte) { binary.LittleEndian.PutUint32(raw[SlotInpcb:], SizeofXinpcbN+4) })
			return b.finish()
		}(), 0, 0, ErrBadLength},
		{"zero-length inpcb", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.corrupt(0, func(raw []byte) { binary.LittleEndian.PutUint32(raw[SlotInpcb:], 0) })
			return b.finish()
		}(), 0, 0, ErrBadLength},
		{"socket record in the inpcb slot", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.corrupt(0, func(raw []byte) { binary.LittleEndian.PutUint32(raw[SlotInpcb+4:], KindSocket) })
			return b.finish()
		}(), 0, 0, ErrBadTag},
		{"the receive buffer tagged as the send buffer", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.corrupt(0, func(raw []byte) { binary.LittleEndian.PutUint32(raw[SlotRcvBuf+4:], KindSndBuf) })
			return b.finish()
		}(), 0, 0, ErrBadTag},
		{"a TIME_WAIT PCB whose buffer slot claims a kind", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			it := newItem().noSocket()
			binary.LittleEndian.PutUint32(it.raw[SlotRcvBuf+4:], KindRcvBuf)
			b.add(it)
			return b.finish()
		}(), 0, 0, ErrBadTag},
		{"a PCB without a socket keeps the socket tag", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			it := newItem().noSocket()
			binary.LittleEndian.PutUint32(it.raw[SlotSocket+4:], 0)
			b.add(it)
			return b.finish()
		}(), 0, 0, ErrBadTag},
		{"non-zero padding after the tcpcb", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.corrupt(0, func(raw []byte) { raw[SlotTCPCB+SizeofXtcpcbN+2] = 0x68 })
			return b.finish()
		}(), 0, 0, ErrBadLength},
		{"the error names the PCB that failed", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			it := establishedItem()
			binary.LittleEndian.PutUint32(it.raw[SlotTCPCB+4:], 0)
			b.add(it)
			return b.finish()
		}(), 0, 0, ErrBadTag},
		{"generation changed between header and trailer", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.gen++
			return b.finish()
		}(), 0, 0, ErrGenMismatch},
		{"socket generation higher in the trailer is not a mismatch", func() []byte {
			// Another socket was created anywhere on the system during the
			// walk: a DNS lookup, an XPC connection. It says nothing about
			// the TCP list, which was walked under one lock.
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.sogen += 3
			return b.finish()
		}(), 1, 1, nil},
		{"socket generation lower in the trailer", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.sogen--
			return b.finish()
		}(), 0, 0, ErrGenMismatch},
		{"more items than the header announced", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.count = 0
			return b.finish()
		}(), 0, 0, ErrMoreItems},
		{"fewer items than announced: the closed PCBs the kernel skipped", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.add(establishedItem())
			b.count = 5
			return b.finish()
		}(), 2, 5, nil},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			snap, err := Parse(tc.input)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Parse error = %v, want %v", err, tc.wantErr)
				}
				if strings.Contains(tc.description, "names the PCB") && !strings.Contains(err.Error(), "PCB 1") {
					t.Errorf("error %q does not name PCB 1", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if len(snap.Sockets) != tc.wantSockets {
				t.Errorf("sockets = %d, want %d", len(snap.Sockets), tc.wantSockets)
			}
			if snap.Header.Count != tc.wantCount {
				t.Errorf("header count = %d, want %d", snap.Header.Count, tc.wantCount)
			}
		})
	}
}

// TestParseDecodedFields reads every field of the synthetic full reply back.
func TestParseDecodedFields(t *testing.T) {
	snap, err := Parse(fullReply())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	s := snap.Sockets[0]
	checks := []struct {
		name string
		got  any
		want any
	}{
		{"so_type", s.SoType, uint16(1)},
		{"so_options", s.SoOptions, uint32(0x20)},
		{"uid", s.UID, uint32(501)},
		{"last_pid", s.LastPID, int32(1234)},
		{"e_pid", s.EPID, int32(1235)},
		{"so_gencnt", s.SoGencnt, uint64(99)},
		{"rcv cc", s.Buffers.Rcv.CC, uint32(11)},
		{"rcv hiwat", s.Buffers.Rcv.Hiwat, uint32(131072)},
		{"snd cc", s.Buffers.Snd.CC, uint32(22)},
		{"stats[0].rxbytes", s.TCStats[0].RxBytes, uint64(5000)},
		{"stats[1].txbytes", s.TCStats[1].TxBytes, uint64(6000)},
		{"local port", s.LocalPort, uint16(52341)},
		{"remote port", s.RemotePort, uint16(443)},
		{"inp_flow", s.InpFlow, uint32(0xabcde)},
		{"vflag", s.InpVflag, uint8(InpIPv4)},
		{"ttl", s.IPTTL, uint8(64)},
		{"tos", s.TOS, uint8(0x10)},
		{"local addr", s.LocalAddr.String(), "192.168.1.5"},
		{"remote addr", s.RemoteAddr.String(), "17.57.145.42"},
		{"local addr length (4-byte v4 form)", len(s.LocalAddr), 4},
		{"state", s.TCP.State, int32(TCPSEstablished)},
		{"state name", s.StateName(), "ESTABLISHED"},
		{"snd_cwnd", s.TCP.SndCwnd, uint32(14480)},
		{"snd_ssthresh", s.TCP.SndSsthresh, uint32(0xffffffff)},
		{"mss", s.TCP.MaxSeg, uint32(1460)},
		{"srtt raw", s.TCP.Srtt, int32(985)},
		{"rttvar raw", s.TCP.Rttvar, int32(297)},
		{"rxtcur", s.TCP.Rxtcur, int32(305)},
		{"rcv_wnd", s.TCP.RcvWnd, uint32(131072)},
		{"snd_wnd", s.TCP.SndWnd, uint32(65535)},
		{"rcv_scale", s.TCP.RcvScale, uint8(7)},
		{"is ipv4", s.IsIPv4(), true},
		{"is ipv6", s.IsIPv6(), false},
		{"is listener", s.IsListener(), false},
		{"recv q", s.RecvQ(), uint32(11)},
		{"send q", s.SendQ(), uint32(22)},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestParseAddresses(t *testing.T) {
	v6 := net.ParseIP("2001:db8::1")
	cases := []struct {
		description string
		vflag       uint8
		addr16      []byte
		want        string
		wantLen     int
	}{
		{"IPv4 PCB: v4 address from the last four bytes", InpIPv4, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 10, 1, 2, 3}, "10.1.2.3", 4},
		{"IPv4 PCB with an in_addr_4in6 slot (zeros then the address)", InpIPv4, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 10, 1, 2, 3}, "10.1.2.3", 4},
		{"IPv6 PCB with a v4-mapped address: 4-byte form", InpIPv6, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 10, 1, 2, 3}, "10.1.2.3", 4},
		{"IPv6 PCB with a genuine v6 address: 16 bytes", InpIPv6, v6, "2001:db8::1", 16},
		{"no vflag but a v4-mapped address: 4-byte form", 0, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 1, 2, 3, 4}, "1.2.3.4", 4},
		{"no vflag and no mapped prefix: 16 bytes", 0, v6, "2001:db8::1", 16},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			got := addr(tc.addr16, tc.vflag)
			if got.String() != tc.want {
				t.Errorf("addr = %s, want %s", got, tc.want)
			}
			if len(got) != tc.wantLen {
				t.Errorf("len = %d, want %d", len(got), tc.wantLen)
			}
		})
	}
}

// The kernel keeps inp_lport and inp_fport in network byte order (the
// fixture holds 00 16 for port 22). The root capture pins the byte order of
// both: read the other way round, port 22 comes out as 5632 and 443 as
// 47873.
func TestParseFixturePorts(t *testing.T) {
	root, err := os.ReadFile("testdata/macos-27.3-arm64-root.bin")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := Parse(root)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		description   string
		port          uint16
		wantListeners int // listening sockets with the port as their local port
		wantRemote    int // sockets with the port as their remote port
	}{
		{"port 22: two listeners, as a remote port on none", 22, 2, 0},
		{"port 53: two listeners, as a remote port on none", 53, 2, 0},
		{"port 443: a listener on none, the remote port of 48 connections", 443, 0, 48},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			listeners, remote, swapped := 0, 0, 0
			for i := range snap.Sockets {
				s := &snap.Sockets[i]
				if s.LocalPort == tc.port && s.IsListener() {
					listeners++
				}
				if s.RemotePort == tc.port {
					remote++
				}
				if s.LocalPort == bits.ReverseBytes16(tc.port) || s.RemotePort == bits.ReverseBytes16(tc.port) {
					swapped++
				}
			}
			if listeners != tc.wantListeners {
				t.Errorf("listeners on port %d = %d, want %d", tc.port, listeners, tc.wantListeners)
			}
			if remote != tc.wantRemote {
				t.Errorf("sockets with remote port %d = %d, want %d", tc.port, remote, tc.wantRemote)
			}
			if swapped != 0 {
				t.Errorf("%d sockets carry the byte-swapped port %d", swapped, bits.ReverseBytes16(tc.port))
			}
		})
	}
}

// inp_flow is in network byte order like the ports: the kernel copies it
// into the IPv6 header's flow field unchanged (XNU tcp_subr.c), so it reads
// as the wire does, with the 20-bit flow label in the low bits. Two sockets
// of the root capture pin the order; read the other way round, the first
// would be 0x00060d00.
func TestParseFixtureFlow(t *testing.T) {
	root, err := os.ReadFile("testdata/macos-27.3-arm64-root.bin")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := Parse(root)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		description   string
		local, remote uint16
		want          uint32
	}{
		{"the sshd session on local port 22", 22, 60494, 0x000d0600},
		{"the connection from local port 5307", 5307, 49972, 0x00090800},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			found := 0
			for i := range snap.Sockets {
				s := &snap.Sockets[i]
				if s.LocalPort == tc.local && s.RemotePort == tc.remote {
					found++
					if s.InpFlow != tc.want {
						t.Errorf("inp_flow = %#x, want %#x", s.InpFlow, tc.want)
					}
				}
			}
			if found != 1 {
				t.Errorf("sockets with ports %d -> %d = %d, want 1", tc.local, tc.remote, found)
			}
		})
	}
}

func TestParseItems(t *testing.T) {
	cases := []struct {
		description string
		build       func() []byte
		wantSockets int
		wantTCP     int // sockets carrying a TCP control block
		wantNoSock  int // PCBs without a socket (TIME_WAIT)
	}{
		{"two full items back to back", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			b.add(establishedItem())
			return b.finish()
		}, 2, 2, 0},
		{"an established PCB then a TIME_WAIT PCB", func() []byte {
			b := newBuilder()
			b.header(SizeofXinpgen)
			b.add(establishedItem())
			it := newItem().noSocket()
			it.tcpcb(func(r []byte) { binary.LittleEndian.PutUint32(r[offTState:], TCPSTimeWait) })
			b.add(it)
			return b.finish()
		}, 2, 2, 1},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			snap, err := Parse(tc.build())
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if len(snap.Sockets) != tc.wantSockets {
				t.Fatalf("sockets = %d, want %d", len(snap.Sockets), tc.wantSockets)
			}
			withTCP, noSock := 0, 0
			for _, s := range snap.Sockets {
				if s.TCP != nil {
					withTCP++
				}
				if s.XsoSo == 0 {
					noSock++
				}
			}
			if withTCP != tc.wantTCP {
				t.Errorf("sockets with TCP = %d, want %d", withTCP, tc.wantTCP)
			}
			if noSock != tc.wantNoSock {
				t.Errorf("PCBs without a socket = %d, want %d", noSock, tc.wantNoSock)
			}
		})
	}
}

func TestStateName(t *testing.T) {
	cases := []struct {
		description string
		state       int32
		want        string
	}{
		{"below range", -1, "UNKNOWN(-1)"},
		{"first", TCPSClosed, "CLOSED"},
		{"listen", TCPSListen, "LISTEN"},
		{"established", TCPSEstablished, "ESTABLISHED"},
		{"last", TCPSTimeWait, "TIME_WAIT"},
		{"above range", 11, "UNKNOWN(11)"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if got := StateName(tc.state); got != tc.want {
				t.Errorf("StateName(%d) = %q, want %q", tc.state, got, tc.want)
			}
		})
	}
}

func TestLayoutSelfConsistent(t *testing.T) {
	sizes := map[string]int{}
	for _, s := range layoutSizes {
		sizes[s.strct] = s.size
	}
	if len(layoutFields) != 117-6 {
		t.Errorf("layout has %d field entries, want %d (117 lines minus 6 sizeof lines)", len(layoutFields), 117-6)
	}
	for _, f := range layoutFields {
		size, ok := sizes[f.strct]
		if !ok {
			t.Errorf("%s.%s: unknown struct", f.strct, f.field)
			continue
		}
		if f.offset < 0 || f.offset+f.size > size {
			t.Errorf("%s.%s: [%d, %d) outside sizeof %s = %d", f.strct, f.field, f.offset, f.offset+f.size, f.strct, size)
		}
	}
	lines := strings.Split(strings.TrimRight(Layout(), "\n"), "\n")
	if len(lines) != len(layoutFields)+len(layoutSizes) {
		t.Errorf("Layout() has %d lines, want %d", len(lines), len(layoutFields)+len(layoutSizes))
	}
	if first := lines[0]; first != "sizeof xinpgen = 24" {
		t.Errorf("first line = %q", first)
	}
}

func TestClockInfo(t *testing.T) {
	hz100 := ClockInfo{Hz: 100, Tick: 10000}
	cases := []struct {
		description string
		clock       ClockInfo
		ticks       int64
		wantNanos   int64
		wantMicros  int64
	}{
		{"zero ticks", hz100, 0, 0, 0},
		{"one tick at 100 Hz is 10 ms", hz100, 1, 10_000_000, 10_000},
		{"100 ticks is one second", hz100, 100, 1_000_000_000, 1_000_000},
		{"1000 Hz: one tick is 1 ms", ClockInfo{Hz: 1000}, 1, 1_000_000, 1_000},
		{"2^32 ticks stays exact", hz100, 1 << 32, 1 << 32 * 10_000_000, 1 << 32 * 10_000},
		{"zero Hz yields zero rather than dividing by zero", ClockInfo{}, 50, 0, 0},
		{"negative Hz yields zero", ClockInfo{Hz: -1}, 50, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if got := tc.clock.TicksToNanos(tc.ticks); got != tc.wantNanos {
				t.Errorf("TicksToNanos(%d) = %d, want %d", tc.ticks, got, tc.wantNanos)
			}
			if got := tc.clock.TicksToMicros(tc.ticks); got != tc.wantMicros {
				t.Errorf("TicksToMicros(%d) = %d, want %d", tc.ticks, got, tc.wantMicros)
			}
		})
	}
	rtt := []struct {
		description  string
		srtt, rttvar int32
		wantS, wantV int64
	}{
		{"zero", 0, 0, 0, 0},
		{"negative: no sample yet", -1, -1, 0, 0},
		// A real macOS 27.3 socket: t_srtt 985 and t_rttvar 297 are
		// tcp_now milliseconds with 5 and 4 fraction bits, so 30 ms and
		// 18 ms whatever kern.clockrate.hz is.
		{"macOS 27.3 capture: 30 ms and 18 ms", 985, 297, 30_000, 18_000},
		{"fraction dropped: 1.5 ms is 1 ms", 3 << (TCPRTTShift - 1), 0, 1_000, 0},
	}
	for _, tc := range rtt {
		t.Run("srtt "+tc.description, func(t *testing.T) {
			if got := SrttMicros(tc.srtt); got != tc.wantS {
				t.Errorf("SrttMicros(%d) = %d, want %d", tc.srtt, got, tc.wantS)
			}
			if got := RttvarMicros(tc.rttvar); got != tc.wantV {
				t.Errorf("RttvarMicros(%d) = %d, want %d", tc.rttvar, got, tc.wantV)
			}
		})
	}
}

func TestTcpTimestampMicros(t *testing.T) {
	cases := []struct {
		description string
		v           int32
		want        int64
	}{
		{"zero", 0, 0},
		{"negative", -1, 0},
		{"the capture's RTO: 305 ms", 305, 305_000},
		{"the capture's t_rttmin: 30 ms", 30, 30_000},
		{"TCPTV_RTOBASE on a listener: 1000 ms", 1000, 1_000_000},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if got := TcpTimestampMicros(tc.v); got != tc.want {
				t.Errorf("TcpTimestampMicros(%d) = %d, want %d", tc.v, got, tc.want)
			}
		})
	}
}

func TestParseClockInfo(t *testing.T) {
	raw := make([]byte, ClockInfoSize)
	for i, v := range []int32{100, 10000, 0, 100, 100} {
		binary.LittleEndian.PutUint32(raw[4*i:], uint32(v))
	}
	got, err := ParseClockInfo(raw)
	if err != nil {
		t.Fatalf("ParseClockInfo: %v", err)
	}
	want := ClockInfo{Hz: 100, Tick: 10000, TickAdj: 0, StatHz: 100, ProfHz: 100}
	if got != want {
		t.Errorf("ParseClockInfo = %+v, want %+v", got, want)
	}
	if _, err := ParseClockInfo(raw[:19]); !errors.Is(err, ErrShort) {
		t.Errorf("19 bytes: err = %v, want ErrShort", err)
	}
}
