package bsdtcp

import (
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"net"
	"os"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// The mapper tests follow design-macos-record-mapping.md's table: each
// case maps one socket and compares the set of fields that are set on the
// record with the set the case expects, so a field that should stay zero
// and does not fails the test by name.

var (
	testAt   = time.Unix(1_700_000_000, 5).UTC()
	testMeta = Meta{
		DaemonVersion: "0.2.1",
		Hostname:      "mac",
		Platform:      "darwin",
		KernelVersion: "27.3.0",
		BootID:        "BOOT-UUID",
	}
	testNow  uint32 = 1_000_000
	testBase        = &Socket{
		Family:     2,
		LocalAddr:  net.IPv4(10, 0, 0, 1).To4(),
		RemoteAddr: net.IPv4(10, 0, 0, 2).To4(),
		LocalPort:  1234,
		RemotePort: 5678,
		UID:        501,
		XsoSo:      0x1234,
		TCP:        &TCPControlBlock{State: TCPSEstablished},
	}
)

// testCookie is the cookie rule, written out here so the mapper's is
// checked against it rather than against itself.
func testCookie(boot string, addr uint64) uint64 {
	h := fnv.New64a()
	if _, err := h.Write([]byte(boot)); err != nil {
		panic(err)
	}
	var b [8]byte
	for i := range b {
		b[i] = byte(addr >> (8 * i))
	}
	if _, err := h.Write(b[:]); err != nil {
		panic(err)
	}
	return h.Sum64()
}

// fields returns every field that is set on r by proto name: a scalar
// when it is non-zero, a string when it is not empty, and a bytes field
// always (an all-zero address is a value, not an absence).
func fields(r *xtcp_flat_record.XtcpFlatRecord) map[string]string {
	m := map[string]string{}
	r.ProtoReflect().Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		name := string(fd.Name())
		switch fd.Kind() {
		case protoreflect.BytesKind:
			m[name] = hex.EncodeToString(v.Bytes())
		case protoreflect.StringKind:
			if s := v.String(); s != "" {
				m[name] = s
			}
		default:
			m[name] = fmt.Sprint(v.Interface())
		}
		return true
	})
	return m
}

// baseFields is what the base socket maps to with the test metadata and
// counter 7: the metadata, the socket's identity, and nothing else, since
// the base control block carries no quantities.
func baseFields() map[string]string {
	return map[string]string{
		"schema_version":                        "2",
		"daemon_version":                        "0.2.1",
		"platform":                              "darwin",
		"kernel_version":                        "27.3.0",
		"timestamp_ns":                          "1700000000000000005",
		"hostname":                              "mac",
		"host_boot_id":                          "BOOT-UUID",
		"record_counter":                        "7",
		"inet_diag_msg_family":                  "2",
		"inet_diag_msg_state":                   "1",
		"inet_diag_msg_socket_source_port":      "1234",
		"inet_diag_msg_socket_destination_port": "5678",
		"inet_diag_msg_socket_source":           "0a000001" + zeros12,
		"inet_diag_msg_socket_destination":      "0a000002" + zeros12,
		"inet_diag_msg_socket_cookie":           fmt.Sprint(testCookie("BOOT-UUID", 0x1234)),
		"inet_diag_msg_uid":                     "501",
		"tcp_info_state":                        "1",
	}
}

const (
	zeros12 = "000000000000000000000000"
	zeros16 = "00000000000000000000000000000000"
)

func clone(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func set(m map[string]string, kv ...string) map[string]string {
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

func del(m map[string]string, keys ...string) map[string]string {
	for _, k := range keys {
		delete(m, k)
	}
	return m
}

func one(base *Socket, edit func(s *Socket)) *Socket {
	s := *base
	if base.TCP != nil {
		t := *base.TCP
		s.TCP = &t
	}
	edit(&s)
	return &s
}

func TestMapperStates(t *testing.T) {
	cases := []struct {
		description string
		state       int32
		expected    uint32
		unknown     bool
	}{
		{"CLOSED is TCP_CLOSE", TCPSClosed, 7, false},
		{"LISTEN is TCP_LISTEN", TCPSListen, 10, false},
		{"SYN_SENT is TCP_SYN_SENT", TCPSSynSent, 2, false},
		{"SYN_RECEIVED is TCP_SYN_RECV", TCPSSynReceived, 3, false},
		{"ESTABLISHED is TCP_ESTABLISHED", TCPSEstablished, 1, false},
		{"CLOSE_WAIT is TCP_CLOSE_WAIT", TCPSCloseWait, 8, false},
		{"FIN_WAIT_1 is TCP_FIN_WAIT1", TCPSFinWait1, 4, false},
		{"FIN_WAIT_2 is TCP_FIN_WAIT2", TCPSFinWait2, 5, false},
		{"CLOSING is TCP_CLOSING", TCPSClosing, 11, false},
		{"LAST_ACK is TCP_LAST_ACK", TCPSLastAck, 9, false},
		{"TIME_WAIT is TCP_TIME_WAIT", TCPSTimeWait, 6, false},
		{"corner: 11 is no state XNU names", 11, 7, true},
		{"corner: 255 is no state XNU names", 255, 7, true},
		{"corner: -1 is no state XNU names", -1, 7, true},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			m := &Mapper{Meta: testMeta}
			r, err := m.Map(one(testBase, func(s *Socket) { s.TCP.State = tc.state }), testAt, 7, testNow)
			if err != nil {
				t.Fatal(err)
			}
			if got := r.GetInetDiagMsgState(); got != tc.expected {
				t.Fatalf("state = %d, want %d", got, tc.expected)
			}
			if got := r.GetTcpInfoState(); tc.state != TCPSTimeWait && got != tc.expected {
				t.Fatalf("tcp_info_state = %d, want %d", got, tc.expected)
			}
			var want uint64
			if tc.unknown {
				want = 1
			}
			if m.StateUnknown != want {
				t.Fatalf("StateUnknown = %d, want %d", m.StateUnknown, want)
			}
		})
	}
}

func TestMapperProcPid(t *testing.T) {
	cases := []struct {
		description string
		epid, last  int32
		expected    uint32
	}{
		{"positive: so_e_pid set is the owner", 501, 1, 501},
		{"positive: only so_last_pid set", 0, 4242, 4242},
		{"negative: neither set has no owner", 0, 0, 0},
		{"negative: so_e_pid negative falls back to so_last_pid", -1, 4242, 4242},
		{"boundary: so_last_pid is the largest PID XNU stores", 0, math.MaxInt32, math.MaxInt32},
		{"boundary: so_e_pid is the largest PID XNU stores", math.MaxInt32, 0, math.MaxInt32},
		{"corner: negative so_last_pid alone is no owner", 0, -1, 0},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			m := &Mapper{Meta: testMeta}
			r, err := m.Map(one(testBase, func(s *Socket) { s.EPID, s.LastPID = tc.epid, tc.last }), testAt, 7, testNow)
			if err != nil {
				t.Fatal(err)
			}
			if got := r.GetProcPid(); got != tc.expected {
				t.Fatalf("proc_pid = %d, want %d", got, tc.expected)
			}
			// The macOS collector reports the PID only until the daemon resolves
			// names, so the other two process fields stay empty.
			if r.GetProcName() != "" || r.GetProcStartTimeNs() != 0 {
				t.Fatalf("proc_name = %q, proc_start_time_ns = %d; want both empty", r.GetProcName(), r.GetProcStartTimeNs())
			}
		})
	}
}

func TestMapperTimers(t *testing.T) {
	deadline := int32(testNow) + 5000
	past := int32(testNow) - 5000
	cases := []struct {
		description string
		edit        func(s *Socket)
		expected    map[string]string
	}{
		{"no timer armed", func(s *Socket) {}, baseFields()},
		{"rexmt alone is timer 1", func(s *Socket) { s.TCP.Timer[TimerRexmt] = deadline },
			set(baseFields(), "inet_diag_msg_timer", "1", "inet_diag_msg_expires", "5000")},
		{"persist alone is timer 4", func(s *Socket) { s.TCP.Timer[TimerPersist] = deadline },
			set(baseFields(), "inet_diag_msg_timer", "4", "inet_diag_msg_expires", "5000")},
		{"2msl alone is timer 3", func(s *Socket) { s.TCP.Timer[Timer2MSL] = deadline },
			set(baseFields(), "inet_diag_msg_timer", "3", "inet_diag_msg_expires", "5000")},
		{"keep without SO_KEEPALIVE is no timer", func(s *Socket) { s.TCP.Timer[TimerKeep] = deadline },
			baseFields()},
		{"keep with SO_KEEPALIVE is timer 2", func(s *Socket) { s.TCP.Timer[TimerKeep] = deadline; s.SoOptions |= SoKeepalive },
			set(baseFields(), "inet_diag_msg_timer", "2", "inet_diag_msg_expires", "5000")},
		{"rexmt and keep both armed is timer 1", func(s *Socket) {
			s.TCP.Timer[TimerRexmt] = deadline
			s.TCP.Timer[TimerKeep] = deadline
			s.SoOptions |= SoKeepalive
		},
			set(baseFields(), "inet_diag_msg_timer", "1", "inet_diag_msg_expires", "5000")},
		{"persist and keep both armed is timer 4", func(s *Socket) {
			s.TCP.Timer[TimerPersist] = deadline
			s.TCP.Timer[TimerKeep] = deadline
			s.SoOptions |= SoKeepalive
		},
			set(baseFields(), "inet_diag_msg_timer", "4", "inet_diag_msg_expires", "5000")},
		{"a deadline in the past gives expires 0", func(s *Socket) { s.TCP.Timer[TimerRexmt] = past },
			set(baseFields(), "inet_diag_msg_timer", "1")},
		{"retrans is 0 unless the timer is 1", func(s *Socket) { s.TCP.Timer[TimerPersist] = deadline; s.TCP.Rxtshift = 3 },
			set(baseFields(), "inet_diag_msg_timer", "4", "inet_diag_msg_expires", "5000",
				"tcp_info_retransmits", "3", "tcp_info_backoff", "3", "tcp_info_ca_state", "4")},
		{"retrans is t_rxtshift when the timer is 1", func(s *Socket) { s.TCP.Timer[TimerRexmt] = deadline; s.TCP.Rxtshift = 3 },
			set(baseFields(), "inet_diag_msg_timer", "1", "inet_diag_msg_expires", "5000", "inet_diag_msg_retrans", "3",
				"tcp_info_retransmits", "3", "tcp_info_backoff", "3", "tcp_info_ca_state", "4")},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			m := &Mapper{Meta: testMeta}
			r, err := m.Map(one(testBase, tc.edit), testAt, 7, testNow)
			if err != nil {
				t.Fatal(err)
			}
			checkFields(t, r, tc.expected)
		})
	}
}

func TestMapperTimerAcrossWrap(t *testing.T) {
	// tcp_now just before its 32-bit wrap, a deadline just after it.
	m := &Mapper{Meta: testMeta}
	r, err := m.Map(one(testBase, func(s *Socket) { s.TCP.Timer[TimerRexmt] = 100 }), testAt, 7, 0xFFFFFFF0)
	if err != nil {
		t.Fatal(err)
	}
	checkFields(t, r, set(baseFields(), "inet_diag_msg_timer", "1", "inet_diag_msg_expires", "116"))
}

func TestMapperTimerWithoutClock(t *testing.T) {
	m := &Mapper{Meta: testMeta}
	r, err := m.Map(one(testBase, func(s *Socket) { s.TCP.Timer[TimerRexmt] = int32(testNow) + 5000 }), testAt, 7, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.GetInetDiagMsgExpires(); got != 0 {
		t.Fatalf("expires = %d without tcp_now, want 0", got)
	}
}

func TestMapperFamilyAndAddresses(t *testing.T) {
	v6 := net.ParseIP("2001:db8::1")
	mapped := net.ParseIP("::ffff:10.0.0.2")
	cases := []struct {
		description string
		edit        func(s *Socket)
		expected    map[string]string
	}{
		{"IPv4 socket: 4 bytes then 12 zero bytes", func(s *Socket) {}, baseFields()},
		{"IPv6 socket: the 16 bytes as stored", func(s *Socket) {
			s.Family = 30
			s.InpVflag = InpIPv6
			s.LocalAddr = v6
			s.RemoteAddr = net.ParseIP("2001:db8::2")
		}, set(baseFields(), "inet_diag_msg_family", "10",
			"inet_diag_msg_socket_source", "20010db8000000000000000000000001",
			"inet_diag_msg_socket_destination", "20010db8000000000000000000000002")},
		{"dual-stack listener: vflag 3 on ::", func(s *Socket) {
			s.Family = 30
			s.InpVflag = InpIPv4 | InpIPv6
			s.LocalAddr = make(net.IP, 16)
			s.RemoteAddr = nil
		}, set(baseFields(), "inet_diag_msg_family", "10",
			"inet_diag_msg_socket_source", zeros16, "inet_diag_msg_socket_destination", zeros16)},
		{"socket accepted from a dual-stack listener: AF_INET6 socket, vflag 1", func(s *Socket) {
			s.Family = 30
			s.InpVflag = InpIPv4
			s.LocalAddr = net.IPv4(10, 0, 0, 1).To4()
			s.RemoteAddr = mapped.To4()
		}, set(baseFields(), "inet_diag_msg_family", "10",
			"inet_diag_msg_socket_source", "00000000000000000000ffff0a000001",
			"inet_diag_msg_socket_destination", "00000000000000000000ffff0a000002")},
		{"an unconnected socket has a zero destination", func(s *Socket) { s.RemoteAddr = net.IPv4zero.To4() },
			set(baseFields(), "inet_diag_msg_socket_destination", zeros16)},
		{"corner: another family is an error", func(s *Socket) { s.Family = 1 }, nil},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			m := &Mapper{Meta: testMeta}
			r, err := m.Map(one(testBase, tc.edit), testAt, 7, testNow)
			if tc.expected == nil {
				if !errors.Is(err, ErrFamily) {
					t.Fatalf("err = %v, want ErrFamily", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for name, b := range map[string][]byte{
				"source": r.GetInetDiagMsgSocketSource(), "destination": r.GetInetDiagMsgSocketDestination(),
			} {
				if len(b) != 16 {
					t.Fatalf("%s is %d bytes, want 16", name, len(b))
				}
			}
			checkFields(t, r, tc.expected)
		})
	}
}

func TestMapperUnits(t *testing.T) {
	cases := []struct {
		description string
		edit        func(s *Socket)
		expected    map[string]string
	}{
		{"t_srtt 985 is 30000 us", func(s *Socket) { s.TCP.Srtt = 985 },
			set(baseFields(), "tcp_info_rtt", "30000")},
		{"t_rttvar 130 is 8000 us", func(s *Socket) { s.TCP.Rttvar = 130 },
			set(baseFields(), "tcp_info_rttvar", "8000")},
		{"t_rxtcur 305 is 305000 us", func(s *Socket) { s.TCP.Rxtcur = 305 },
			set(baseFields(), "tcp_info_rto", "305000")},
		{"RTO floor leaves minimum RTT unset", func(s *Socket) { s.TCP.Rttmin = 5 }, baseFields()},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			m := &Mapper{Meta: testMeta}
			r, err := m.Map(one(testBase, tc.edit), testAt, 7, testNow)
			if err != nil {
				t.Fatal(err)
			}
			checkFields(t, r, tc.expected)
		})
	}
}

func TestMapperDivision(t *testing.T) {
	cases := []struct {
		description string
		edit        func(s *Socket)
		expected    map[string]string
	}{
		{"mss 0 gives 0 for the segment fields", func(s *Socket) {
			s.TCP.SndCwnd = 165411
			s.TCP.SndSsthresh = 24560
			s.TCP.SndUna = 1
			s.TCP.SndNxt = 100
		}, baseFields()},
		{"cwnd 165411 with mss 1461 is 113", func(s *Socket) { s.TCP.MaxSeg = 1461; s.TCP.SndCwnd = 165411 },
			set(baseFields(), "tcp_info_snd_mss", "1461", "tcp_info_advmss", "1461", "tcp_info_snd_cwnd", "113")},
		{"ssthresh 1073725440 is 4294967295", func(s *Socket) { s.TCP.MaxSeg = 1461; s.TCP.SndSsthresh = 1073725440 },
			set(baseFields(), "tcp_info_snd_mss", "1461", "tcp_info_advmss", "1461", "tcp_info_snd_ssthresh", "4294967295")},
		{"ssthresh 24560 with mss 1228 is 20", func(s *Socket) { s.TCP.MaxSeg = 1228; s.TCP.SndSsthresh = 24560 },
			set(baseFields(), "tcp_info_snd_mss", "1228", "tcp_info_advmss", "1228", "tcp_info_snd_ssthresh", "20")},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			m := &Mapper{Meta: testMeta}
			r, err := m.Map(one(testBase, tc.edit), testAt, 7, testNow)
			if err != nil {
				t.Fatal(err)
			}
			checkFields(t, r, tc.expected)
		})
	}
}

func TestMapperSequenceWrap(t *testing.T) {
	m := &Mapper{Meta: testMeta}
	s := one(testBase, func(s *Socket) {
		s.TCP.MaxSeg = 16
		s.TCP.SndUna = 0xFFFFFFF0
		s.TCP.SndNxt = 0x10
	})
	r, err := m.Map(s, testAt, 7, testNow)
	if err != nil {
		t.Fatal(err)
	}
	// 0x10 - 0xFFFFFFF0 wraps to 0x20 bytes, two 16-byte segments.
	checkFields(t, r, set(baseFields(), "tcp_info_snd_mss", "16", "tcp_info_advmss", "16", "tcp_info_unacked", "2"))
}

func TestMapperBuffers(t *testing.T) {
	cases := []struct {
		description string
		edit        func(s *Socket)
		expected    map[string]string
	}{
		{"sb_cc below inflight gives notsent 0", func(s *Socket) {
			s.TCP.MaxSeg = 16
			s.TCP.SndUna = 0
			s.TCP.SndNxt = 0x40
			s.Buffers.Snd.CC = 0x10
		}, set(baseFields(), "tcp_info_snd_mss", "16", "tcp_info_advmss", "16", "tcp_info_unacked", "4",
			"inet_diag_msg_wqueue", "16", "sk_mem_info_wmem_queued", "16")},
		{"sb_hiwat below sb_cc gives rcv_space 0", func(s *Socket) {
			s.Buffers.Rcv.Hiwat = 100
			s.Buffers.Rcv.CC = 200
		}, set(baseFields(), "inet_diag_msg_rqueue", "200", "sk_mem_info_rcvbuf", "100")},
		{"rcv_space is hiwat minus cc", func(s *Socket) {
			s.Buffers.Rcv.Hiwat = 131072
			s.Buffers.Rcv.CC = 2000
		}, set(baseFields(), "inet_diag_msg_rqueue", "2000", "sk_mem_info_rcvbuf", "131072", "tcp_info_rcv_space", "129072")},
		{"notsent is sb_cc minus inflight", func(s *Socket) {
			s.TCP.MaxSeg = 10
			s.TCP.SndUna = 0
			s.TCP.SndNxt = 0x14
			s.Buffers.Snd.CC = 0x32
		}, set(baseFields(), "tcp_info_snd_mss", "10", "tcp_info_advmss", "10", "tcp_info_unacked", "2",
			"inet_diag_msg_wqueue", "50", "sk_mem_info_wmem_queued", "50", "tcp_info_notsent_bytes", "30")},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			m := &Mapper{Meta: testMeta}
			r, err := m.Map(one(testBase, tc.edit), testAt, 7, testNow)
			if err != nil {
				t.Fatal(err)
			}
			checkFields(t, r, tc.expected)
		})
	}
}

func TestMapperQueues(t *testing.T) {
	type queues struct{ receive, send uint32 }
	for _, tc := range []struct {
		description              string
		state                    int32
		total, incomplete, limit int16
		expected                 queues
	}{
		{"empty", TCPSListen, 0, 0, 128, queues{0, 128}},
		{"partly occupied", TCPSListen, 12, 0, 128, queues{12, 128}},
		{"full", TCPSListen, 128, 0, 128, queues{128, 128}},
		{"incomplete connections", TCPSListen, 12, 5, 128, queues{7, 128}},
		{"inconsistent counts", TCPSListen, 2, 5, 128, queues{0, 128}},
		{"negative count and limit", TCPSListen, -1, 0, -1, queues{}},
		{"negative incomplete count", TCPSListen, 32767, -1, 32767, queues{32767, 32767}},
		{"connected socket uses bytes", TCPSEstablished, 12, 5, 128, queues{20, 30}},
	} {
		t.Run(tc.description, func(t *testing.T) {
			s := one(testBase, func(s *Socket) {
				s.TCP.State = tc.state
				s.SoQlen, s.SoIncqlen, s.SoQlimit = tc.total, tc.incomplete, tc.limit
				s.Buffers.Rcv.CC, s.Buffers.Snd.CC = 20, 30
			})
			r, err := new(Mapper).Map(s, testAt, 1, testNow)
			if err != nil {
				t.Fatal(err)
			}
			if got := (queues{r.GetInetDiagMsgRqueue(), r.GetInetDiagMsgWqueue()}); got != tc.expected {
				t.Fatalf("queues = %+v, want %+v", got, tc.expected)
			}
		})
	}
}

func TestMapperCounters(t *testing.T) {
	type slots [TrafficClasses]DataStats
	data := DataStats{RxPackets: 5, RxBytes: 500, TxPackets: 7, TxBytes: 700}
	other := DataStats{RxPackets: 1, RxBytes: 10, TxPackets: 2, TxBytes: 20}
	// 50 bytes queued, including 20 in flight. Only 30 are unsent.
	base := set(baseFields(), "tcp_info_snd_mss", "10", "tcp_info_advmss", "10", "tcp_info_unacked", "2",
		"tcp_info_notsent_bytes", "30", "inet_diag_msg_wqueue", "50", "sk_mem_info_wmem_queued", "50")
	positive := set(clone(base), "tcp_info_bytes_received", "500", "tcp_info_bytes_acked", "650", "tcp_info_bytes_sent", "670")
	for _, tc := range []struct {
		description string
		stats       slots
		expected    map[string]string
	}{
		{"data slot excludes packet counts", slots{data}, positive},
		{"buffer space failures only", slots{1: other}, base},
		{"all slots populated", slots{data, other, other, other}, positive},
		{"empty slots", slots{}, base},
		{"sent and acked clamp at zero", slots{other}, set(clone(base), "tcp_info_bytes_received", "10")},
	} {
		t.Run(tc.description, func(t *testing.T) {
			s := one(testBase, func(s *Socket) {
				s.TCP.MaxSeg = 10
				s.TCP.SndNxt = 20
				s.Buffers.Snd.CC = 50
				s.TCStats = tc.stats
			})
			m := &Mapper{Meta: testMeta}
			r, err := m.Map(s, testAt, 7, testNow)
			if err != nil {
				t.Fatal(err)
			}
			checkFields(t, r, tc.expected)
		})
	}
}

func TestMapperOptions(t *testing.T) {
	cases := []struct {
		description string
		flags       uint32
		expected    uint32
	}{
		{"request only: no timestamps", TFReqTstmp, 0},
		{"received only: no timestamps", TFRCVDTstmp, 0},
		{"timestamps requested and received", TFReqTstmp | TFRCVDTstmp, 1},
		{"SACK permitted alone", TFSACKPermit, 2},
		{"window scale received alone", TFRCVDScale, 4},
		{"all three", TFReqTstmp | TFRCVDTstmp | TFSACKPermit | TFRCVDScale, 7},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			m := &Mapper{Meta: testMeta}
			r, err := m.Map(one(testBase, func(s *Socket) { s.TCP.Flags = tc.flags }), testAt, 7, testNow)
			if err != nil {
				t.Fatal(err)
			}
			want := baseFields()
			if tc.expected != 0 {
				set(want, "tcp_info_options", fmt.Sprint(tc.expected))
			}
			checkFields(t, r, want)
		})
	}
}

func TestMapperCaState(t *testing.T) {
	cases := []struct {
		description string
		rxtshift    int32
		dupacks     int32
		expected    uint32
	}{
		{"open", 0, 0, 0},
		{"disorder: one or two dupacks", 0, 1, 1},
		{"recovery: three dupacks", 0, 3, 3},
		{"loss: a retransmit shift", 1, 0, 4},
		{"loss wins over recovery", 1, 3, 4},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			m := &Mapper{Meta: testMeta}
			r, err := m.Map(one(testBase, func(s *Socket) { s.TCP.Rxtshift = tc.rxtshift; s.TCP.Dupacks = tc.dupacks }), testAt, 7, testNow)
			if err != nil {
				t.Fatal(err)
			}
			if got := r.GetTcpInfoCaState(); got != tc.expected {
				t.Fatalf("ca_state = %d, want %d", got, tc.expected)
			}
		})
	}
}

func TestMapperSocketFields(t *testing.T) {
	cases := []struct {
		description string
		edit        func(s *Socket)
		expected    map[string]string
	}{
		{"window scales and windows", func(s *Socket) { s.TCP.SndScale = 7; s.TCP.RcvScale = 8; s.TCP.SndWnd = 65535; s.TCP.RcvWnd = 128000 },
			set(baseFields(), "tcp_info_snd_wscale", "7", "tcp_info_rcv_wscale", "8", "tcp_info_snd_wnd", "65535", "tcp_info_rcv_wnd", "128000")},
		{"memory: mbuf bytes and buffer limits", func(s *Socket) {
			s.Buffers.Rcv.Mbcnt = 4096
			s.Buffers.Rcv.Hiwat = 131072
			s.Buffers.Snd.Mbcnt = 2048
			s.Buffers.Snd.Hiwat = 146944
		}, set(baseFields(), "sk_mem_info_rmem_alloc", "4096", "sk_mem_info_rcvbuf", "131072", "sk_mem_info_wmem_alloc", "2048", "sk_mem_info_sndbuf", "146944", "tcp_info_rcv_space", "131072")},
		{"tos on an IPv4-only PCB", func(s *Socket) { s.InpVflag = InpIPv4; s.TOS = 0xb8 },
			set(baseFields(), "inet_diag_tos", "184")},
		{"tclass is bits 20-27 of inp_flow on an IPv6 PCB", func(s *Socket) { s.InpVflag = InpIPv6; s.InpFlow = 0x2e<<20 | 0x12345 },
			set(baseFields(), "inet_diag_tclass", "46")},
		{"a dual-stack PCB reports tclass, and not tos", func(s *Socket) { s.InpVflag = InpIPv4 | InpIPv6; s.TOS = 0xb8; s.InpFlow = 0x2e << 20 },
			set(baseFields(), "inet_diag_tclass", "46")},
		{"shutdown: receive", func(s *Socket) { s.SoState = SSCantrcvmore }, set(baseFields(), "inet_diag_shutdown", "1")},
		{"shutdown: send", func(s *Socket) { s.SoState = SSCantsendmore }, set(baseFields(), "inet_diag_shutdown", "2")},
		{"shutdown: both", func(s *Socket) { s.SoState = SSCantrcvmore | SSCantsendmore }, set(baseFields(), "inet_diag_shutdown", "3")},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			m := &Mapper{Meta: testMeta}
			r, err := m.Map(one(testBase, tc.edit), testAt, 7, testNow)
			if err != nil {
				t.Fatal(err)
			}
			checkFields(t, r, tc.expected)
		})
	}
}

func TestMapperSocketlessTimeWait(t *testing.T) {
	snap, err := Parse(timewaitReply(8443))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		description string
		edit        func(*Socket)
		expected    uint32
	}{
		{"parsed IPv4 PCB", func(*Socket) {}, 2},
		{"IPv6 PCB", func(s *Socket) {
			s.InpVflag = InpIPv6
			s.LocalAddr = net.ParseIP("2001:db8::1")
			s.RemoteAddr = net.ParseIP("2001:db8::2")
		}, 10},
		{"no address flags", func(s *Socket) { s.InpVflag = 0 }, 0},
		{"ambiguous flags", func(s *Socket) { s.InpVflag = InpIPv4 | InpIPv6 }, 0},
		{"invalid family", func(s *Socket) { s.Family = 1 }, 0},
		{"socket present", func(s *Socket) { s.XsoSo = 1 }, 0},
		{"established", func(s *Socket) { s.TCP.State = TCPSEstablished }, 0},
	} {
		t.Run(tc.description, func(t *testing.T) {
			m := &Mapper{}
			r, err := m.Map(one(&snap.Sockets[0], tc.edit), testAt, 1, testNow)
			if tc.expected == 0 {
				if !errors.Is(err, ErrFamily) {
					t.Fatalf("err = %v, want ErrFamily", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{
				"schema_version": "2", "timestamp_ns": fmt.Sprint(testAt.UnixNano()), "record_counter": "1",
				"inet_diag_msg_family": fmt.Sprint(tc.expected), "inet_diag_msg_state": "6",
				"inet_diag_msg_socket_source_port": "8443",
				"inet_diag_msg_socket_source":      zeros16, "inet_diag_msg_socket_destination": zeros16,
			}
			if tc.expected == 10 {
				want["inet_diag_msg_socket_source"] = "20010db8000000000000000000000001"
				want["inet_diag_msg_socket_destination"] = "20010db8000000000000000000000002"
			}
			checkFields(t, r, want)
		})
	}
}

func TestMapperTimeWait(t *testing.T) {
	m := &Mapper{Meta: testMeta}
	s := one(testBase, func(s *Socket) {
		s.TCP.State = TCPSTimeWait
		s.TCP.MaxSeg = 1461
		s.TCP.SndCwnd = 10
		s.TCP.Rttvar = 130
		s.TCP.Timer[Timer2MSL] = int32(testNow) + 1000
		s.Buffers.Rcv.CC = 100
		s.Buffers.Snd.Hiwat = 200
		s.Buffers.Snd.Mbcnt = 300
		s.SoState = SSCantrcvmore
		s.SoOptions = SoKeepalive
		s.TCStats[0] = DataStats{RxBytes: 1, TxBytes: 1}
	})
	r, err := m.Map(s, testAt, 7, testNow)
	if err != nil {
		t.Fatal(err)
	}
	// Only the inet_diag_msg fields: no queues, tcp_info, memory or
	// shutdown, but the timer that Linux reports for the state.
	checkFields(t, r, set(del(baseFields(), "tcp_info_state"), "inet_diag_msg_state", "6", "inet_diag_msg_timer", "3", "inet_diag_msg_expires", "1000"))
}

func TestMapperNoTCB(t *testing.T) {
	m := &Mapper{Meta: testMeta}
	r, err := m.Map(&Socket{Family: 2}, testAt, 7, testNow)
	if !errors.Is(err, ErrNoTCB) {
		t.Fatalf("err = %v, want ErrNoTCB", err)
	}
	if r != nil {
		t.Fatalf("record = %v, want nil", r)
	}
}

func TestMapperMetadata(t *testing.T) {
	m := &Mapper{Meta: Meta{DaemonVersion: "9.9", Hostname: "h", Location: "l", Label: "lb", Tag: "tg",
		Platform: "darwin", KernelVersion: "1.2.3", BootID: "boot"}}
	var stamps []int64
	for counter := uint64(1); counter <= 3; counter++ {
		r, err := m.Map(testBase, testAt, counter, testNow)
		if err != nil {
			t.Fatal(err)
		}
		stamps = append(stamps, r.GetTimestampNs())
		checkFields(t, r, set(baseFields(),
			"daemon_version", "9.9", "hostname", "h", "location", "l", "label", "lb", "tag", "tg",
			"kernel_version", "1.2.3", "host_boot_id", "boot",
			"record_counter", fmt.Sprint(counter),
			"inet_diag_msg_socket_cookie", fmt.Sprint(testCookie("boot", 0x1234))))
	}
	for _, ts := range stamps {
		if ts != testAt.UnixNano() {
			t.Fatalf("timestamp_ns = %d, want %d on every row of a poll", ts, testAt.UnixNano())
		}
	}
}

func TestMapperCookie(t *testing.T) {
	hash := &Mapper{Meta: testMeta}
	raw := &Mapper{Meta: testMeta, RawCookie: true}
	other := &Mapper{Meta: Meta{BootID: "ANOTHER"}}

	a, err := hash.Map(testBase, testAt, 1, testNow)
	if err != nil {
		t.Fatal(err)
	}
	b, err := hash.Map(one(testBase, func(s *Socket) { s.UID = 1 }), testAt, 1, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if a.GetInetDiagMsgSocketCookie() != b.GetInetDiagMsgSocketCookie() {
		t.Fatal("the same address and salt gave two cookies")
	}
	c, err := other.Map(testBase, testAt, 1, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if c.GetInetDiagMsgSocketCookie() == a.GetInetDiagMsgSocketCookie() {
		t.Fatal("another salt gave the same cookie")
	}
	zero, err := hash.Map(one(testBase, func(s *Socket) { s.XsoSo = 0 }), testAt, 1, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if zero.GetInetDiagMsgSocketCookie() != 0 {
		t.Fatalf("cookie for no address = %d, want 0", zero.GetInetDiagMsgSocketCookie())
	}
	r, err := raw.Map(testBase, testAt, 1, testNow)
	if err != nil {
		t.Fatal(err)
	}
	if r.GetInetDiagMsgSocketCookie() != testBase.XsoSo {
		t.Fatalf("raw cookie = %#x, want the address %#x", r.GetInetDiagMsgSocketCookie(), testBase.XsoSo)
	}
	if got := a.GetInetDiagMsgSocketCookie(); got == testBase.XsoSo || got == 0 {
		t.Fatalf("hashed cookie = %#x, want neither the address %#x nor 0", got, testBase.XsoSo)
	}
}

// TestMapperFixture decodes the root capture of macOS 27.3 into rows: 89
// of them, with the sshd and DNS listeners on ports 22 and 53, and no row
// carrying a raw kernel address.
func TestMapperFixture(t *testing.T) {
	raw, err := os.ReadFile("testdata/macos-27.3-arm64-root.bin")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	m := &Mapper{Meta: testMeta}
	listeners := map[uint16]bool{}
	for i := range snap.Sockets {
		s := &snap.Sockets[i]
		r, err := m.Map(s, testAt, uint64(i+1), testNow)
		if err != nil {
			t.Fatalf("socket %d: %v", i, err)
		}
		if r.GetTcpInfoMinRtt() != 0 || r.GetTcpInfoSegsIn() != 0 || r.GetTcpInfoSegsOut() != 0 {
			t.Fatalf("socket %d reports unsupported minimum RTT or segment counts", i)
		}
		if s.IsListener() {
			if r.GetInetDiagMsgRqueue() != 0 || r.GetInetDiagMsgWqueue() != 128 {
				t.Fatalf("listener %d queues = %d/%d, want 0/128", i, r.GetInetDiagMsgRqueue(), r.GetInetDiagMsgWqueue())
			}
			listeners[s.LocalPort] = true
			if r.GetInetDiagMsgState() != LinuxTCPListen {
				t.Fatalf("listener on port %d maps to state %d, want TCP_LISTEN", s.LocalPort, r.GetInetDiagMsgState())
			}
		}
		if r.GetInetDiagMsgSocketCookie() == s.XsoSo && s.XsoSo != 0 {
			t.Fatalf("socket %d: the cookie is the socket's kernel address", i)
		}
		if r.GetInetDiagMsgSocketSourcePort() != uint32(s.LocalPort) {
			t.Fatalf("socket %d: source port %d, want %d", i, r.GetInetDiagMsgSocketSourcePort(), s.LocalPort)
		}
	}
	if len(snap.Sockets) != 89 {
		t.Fatalf("%d sockets, want 89", len(snap.Sockets))
	}
	if !listeners[22] || !listeners[53] {
		t.Fatalf("the sshd and DNS listeners are missing: %v", listeners)
	}
}

// checkFields fails when the record's set fields differ from want.
func checkFields(t *testing.T, r *xtcp_flat_record.XtcpFlatRecord, want map[string]string) {
	t.Helper()
	got := fields(r)
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	for k, v := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("%s = %q, want it unset", k, v)
		}
	}
}
