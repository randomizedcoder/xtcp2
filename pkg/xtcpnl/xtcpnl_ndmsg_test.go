package xtcpnl

// WARNING: this file contains Go reflection (binary.Read / reflect).
//
// The reflection code here is only for performance comparison, and it is
// strongly recommended that it is NOT used in production. It lives in a
// _test.go file so that it never reaches the shipped library: pkg/xtcpnl
// ships zero reflection, and every production Deserialize* reads fields at
// fixed byte offsets instead.
//
// If reflection is ever measured as even close to a manual decoder, that
// indicates a problem rather than a license to use it. See
// xtcpnl_reflection_twins_test.go for the rationale and
// xtcpnl_perf_gate_test.go for the gate that fails on convergence.

import (
	"encoding/binary"
	"errors"
	"reflect"
	"testing"

	"golang.org/x/sys/unix"
)

// ---- byte builders -----------------------------------------------------------
//
// These complement the rtnetlink builders in xtcpnl_rtnetlink_test.go (rtattr,
// concat, le32, v4b are reused from there — same package, same test binary).

// ndmsgHdr encodes a 12-byte ndmsg family header.
func ndmsgHdr(family uint8, ifindex int32, state uint16, flags, ntype uint8) []byte {
	b := make([]byte, NdMsgSizeCst)
	b[0] = family
	// b[1] ndm_pad1 and b[2:4] ndm_pad2 stay zero, as the kernel sends them.
	binary.LittleEndian.PutUint32(b[4:8], uint32(ifindex))
	binary.LittleEndian.PutUint16(b[8:10], state)
	b[10] = flags
	b[11] = ntype
	return b
}

// ndaCacheInfoBytes encodes a 16-byte struct nda_cacheinfo value.
func ndaCacheInfoBytes(confirmed, used, updated, refcnt uint32) []byte {
	return concat(le32(confirmed), le32(used), le32(updated), le32(refcnt))
}

// macb is the link-layer address counterpart of v4b.
func macb(a, b, c, d, e, f byte) []byte { return []byte{a, b, c, d, e, f} }

// ---- deserializer tests ------------------------------------------------------

// TestDeserializeNdMsg checks the 12-byte ndmsg header decoder against both the
// manual and reflection implementations.
//
// go test ./pkg/xtcpnl/ -run TestDeserializeNdMsg
func TestDeserializeNdMsg(t *testing.T) {
	tests := []struct {
		description string
		data        []byte
		want        NdMsg
		wantErr     error
	}{
		{
			description: "positive: IPv4 reachable neighbor on ifindex 2",
			data:        ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, unix.RTN_UNICAST),
			want:        NdMsg{Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE, Type: unix.RTN_UNICAST},
		},
		{
			description: "positive: IPv6 permanent neighbor with NTF_ROUTER flag",
			data:        ndmsgHdr(unix.AF_INET6, 3, unix.NUD_PERMANENT, unix.NTF_ROUTER, unix.RTN_UNICAST),
			want: NdMsg{
				Family: unix.AF_INET6, Ifindex: 3, State: unix.NUD_PERMANENT,
				Flags: unix.NTF_ROUTER, Type: unix.RTN_UNICAST,
			},
		},
		{
			description: "boundary: all-zero header decodes to the zero value",
			data:        make([]byte, NdMsgSizeCst),
			want:        NdMsg{},
		},
		{
			description: "boundary: exactly NdMsgSizeCst bytes is sufficient",
			data:        ndmsgHdr(unix.AF_INET, 1, unix.NUD_NOARP, 0, 0),
			want:        NdMsg{Family: unix.AF_INET, Ifindex: 1, State: unix.NUD_NOARP},
		},
		{
			description: "boundary: negative ifindex round-trips as a signed __s32",
			data:        ndmsgHdr(unix.AF_INET, -1, unix.NUD_FAILED, 0, 0),
			want:        NdMsg{Family: unix.AF_INET, Ifindex: -1, State: unix.NUD_FAILED},
		},
		{
			description: "boundary: trailing attribute bytes are ignored by the header decoder",
			data:        append(ndmsgHdr(unix.AF_INET, 7, unix.NUD_STALE, 0, 0), 0xde, 0xad, 0xbe, 0xef),
			want:        NdMsg{Family: unix.AF_INET, Ifindex: 7, State: unix.NUD_STALE},
		},
		{
			description: "corner: one byte short -> ErrNdMsgSmall",
			data:        make([]byte, NdMsgSizeCst-1),
			wantErr:     ErrNdMsgSmall,
		},
		{
			description: "corner: empty input -> ErrNdMsgSmall",
			data:        nil,
			wantErr:     ErrNdMsgSmall,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var manual, refl NdMsg
			_, errM := DeserializeNdMsg(tc.data, &manual)
			if !errors.Is(errM, tc.wantErr) {
				t.Fatalf("manual err = %v, want %v", errM, tc.wantErr)
			}
			if tc.wantErr != nil {
				// The reflection decoder reports short input as binary.Read's
				// own io error rather than ErrNdMsgSmall, so only its
				// non-nil-ness is comparable — but it must agree that the input
				// is unusable.
				if _, errR := deserializeNdMsgReflection(tc.data, &refl); errR == nil {
					t.Error("reflection accepted input the manual decoder rejected")
				}
				return
			}
			if !reflect.DeepEqual(manual, tc.want) {
				t.Errorf("DeserializeNdMsg = %+v, want %+v", manual, tc.want)
			}
			if _, errR := deserializeNdMsgReflection(tc.data, &refl); errR != nil {
				t.Fatalf("reflection err = %v, want nil", errR)
			}
			if !reflect.DeepEqual(refl, manual) {
				t.Errorf("reflection = %+v, manual = %+v", refl, manual)
			}
		})
	}
}

// TestDeserializeNdaCacheInfo checks the 16-byte nda_cacheinfo decoder against
// both implementations.
//
// go test ./pkg/xtcpnl/ -run TestDeserializeNdaCacheInfo
func TestDeserializeNdaCacheInfo(t *testing.T) {
	tests := []struct {
		description string
		data        []byte
		want        NdaCacheInfo
		wantErr     error
	}{
		{
			description: "positive: four distinct counters in field order",
			data:        ndaCacheInfoBytes(1, 2, 3, 4),
			want:        NdaCacheInfo{Confirmed: 1, Used: 2, Updated: 3, Refcnt: 4},
		},
		{
			description: "boundary: all-zero counters (a freshly created entry)",
			data:        ndaCacheInfoBytes(0, 0, 0, 0),
			want:        NdaCacheInfo{},
		},
		{
			description: "boundary: max uint32 counters do not overflow",
			data:        ndaCacheInfoBytes(0xffffffff, 0xffffffff, 0xffffffff, 0xffffffff),
			want: NdaCacheInfo{
				Confirmed: 0xffffffff, Used: 0xffffffff,
				Updated: 0xffffffff, Refcnt: 0xffffffff,
			},
		},
		{
			description: "boundary: extra trailing bytes are ignored",
			data:        append(ndaCacheInfoBytes(9, 8, 7, 6), 0xff, 0xff),
			want:        NdaCacheInfo{Confirmed: 9, Used: 8, Updated: 7, Refcnt: 6},
		},
		{
			description: "corner: one byte short -> ErrNdaCacheInfoSmall",
			data:        make([]byte, NdaCacheInfoSizeCst-1),
			wantErr:     ErrNdaCacheInfoSmall,
		},
		{
			description: "corner: empty input -> ErrNdaCacheInfoSmall",
			data:        nil,
			wantErr:     ErrNdaCacheInfoSmall,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var manual, refl NdaCacheInfo
			_, errM := DeserializeNdaCacheInfo(tc.data, &manual)
			if !errors.Is(errM, tc.wantErr) {
				t.Fatalf("manual err = %v, want %v", errM, tc.wantErr)
			}
			if tc.wantErr != nil {
				if _, errR := deserializeNdaCacheInfoReflection(tc.data, &refl); errR == nil {
					t.Error("reflection accepted input the manual decoder rejected")
				}
				return
			}
			if !reflect.DeepEqual(manual, tc.want) {
				t.Errorf("DeserializeNdaCacheInfo = %+v, want %+v", manual, tc.want)
			}
			if _, errR := deserializeNdaCacheInfoReflection(tc.data, &refl); errR != nil {
				t.Fatalf("reflection err = %v, want nil", errR)
			}
			if !reflect.DeepEqual(refl, manual) {
				t.Errorf("reflection = %+v, manual = %+v", refl, manual)
			}
		})
	}
}

// ---- ParseNeigh --------------------------------------------------------------

// TestParseNeigh decodes RTM_NEWNEIGH / RTM_DELNEIGH bodies: the ndmsg header
// followed by NDA_* attributes.
//
// go test ./pkg/xtcpnl/ -run TestParseNeigh
func TestParseNeigh(t *testing.T) {
	tests := []struct {
		description string
		body        []byte
		want        NeighInfo
		wantErr     error
	}{
		{
			description: "positive: IPv4 permanent ARP entry with NDA_DST and NDA_LLADDR",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_PERMANENT, 0, unix.RTN_UNICAST),
				rtattr(unix.NDA_DST, v4b(192, 168, 1, 1)),
				rtattr(unix.NDA_LLADDR, macb(0x52, 0x54, 0x00, 0x12, 0x34, 0x56)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_PERMANENT,
				Type:   unix.RTN_UNICAST,
				Dst:    v4b(192, 168, 1, 1),
				LLAddr: macb(0x52, 0x54, 0x00, 0x12, 0x34, 0x56),
			},
		},
		{
			description: "positive: IPv6 reachable NDISC entry with NDA_CACHEINFO",
			body: concat(
				ndmsgHdr(unix.AF_INET6, 3, unix.NUD_REACHABLE, unix.NTF_ROUTER, unix.RTN_UNICAST),
				rtattr(unix.NDA_DST, mustV6(t, "fe80::1")),
				rtattr(unix.NDA_LLADDR, macb(0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff)),
				rtattr(unix.NDA_CACHEINFO, ndaCacheInfoBytes(10, 20, 30, 1)),
			),
			want: NeighInfo{
				Family: unix.AF_INET6, Ifindex: 3, State: unix.NUD_REACHABLE,
				Flags:        unix.NTF_ROUTER,
				Type:         unix.RTN_UNICAST,
				Dst:          mustV6(t, "fe80::1"),
				LLAddr:       macb(0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff),
				HasCacheInfo: true,
				CacheInfo:    NdaCacheInfo{Confirmed: 10, Used: 20, Updated: 30, Refcnt: 1},
			},
		},
		{
			description: "positive: NUD_FAILED entry keeps NDA_DST but has no lladdr",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_FAILED, 0, unix.RTN_UNICAST),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 99)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_FAILED,
				Type: unix.RTN_UNICAST,
				Dst:  v4b(10, 0, 0, 99),
			},
		},
		{
			description: "boundary: header only, no attributes",
			body:        ndmsgHdr(unix.AF_INET, 1, unix.NUD_NOARP, 0, 0),
			want:        NeighInfo{Family: unix.AF_INET, Ifindex: 1, State: unix.NUD_NOARP},
		},
		{
			description: "boundary: a single attribute exactly consuming the buffer",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_STALE, 0, 0),
				rtattr(unix.NDA_DST, v4b(172, 16, 0, 1)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_STALE,
				Dst: v4b(172, 16, 0, 1),
			},
		},
		{
			// CopyBytes collapses an empty value to nil, so a present-but-empty
			// NDA_LLADDR is indistinguishable from an absent one. That is the
			// intended behavior: either way there is no usable address.
			description: "corner: zero-length NDA_LLADDR (a link with no address) yields a nil LLAddr",
			body: concat(
				ndmsgHdr(unix.AF_INET, 4, unix.NUD_NOARP, 0, 0),
				rtattr(unix.NDA_DST, v4b(10, 1, 1, 1)),
				rtattr(unix.NDA_LLADDR, nil),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 4, State: unix.NUD_NOARP,
				Dst:    v4b(10, 1, 1, 1),
				LLAddr: nil,
			},
		},
		{
			description: "corner: short NDA_CACHEINFO is tolerated, HasCacheInfo stays false",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 1)),
				rtattr(unix.NDA_CACHEINFO, make([]byte, NdaCacheInfoSizeCst-4)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Dst: v4b(10, 0, 0, 1),
			},
		},
		{
			// NDA_PROBES used to be in this row as a second unknown type. It
			// is decoded now, so keeping it here would have asserted the
			// opposite of the rows further down. NDA_VLAN was here too until
			// the FDB fields, and NDA_LINK_NETNSID until gobridge 7P; type 40
			// is past NDA_MAX.
			description: "corner: unknown NDA attribute types are skipped, known ones still extracted",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(40, le32(1)),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 2)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Dst: v4b(10, 0, 0, 2),
			},
		},
		{
			description: "positive: NDA_LINK_NETNSID 1 lands in LinkNetnsid",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 7, unix.NUD_NOARP, 0, 0),
				rtattr(unix.NDA_LINK_NETNSID, le32(1)),
			),
			want: NeighInfo{Family: unix.AF_BRIDGE, Ifindex: 7, State: unix.NUD_NOARP, LinkNetnsid: 1, HasLinkNetnsid: true},
		},
		{
			description: "boundary: NDA_LINK_NETNSID 0xffffffff is -1, NETNSA_NSID_NOT_ASSIGNED (F8)",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 7, unix.NUD_NOARP, 0, 0),
				rtattr(unix.NDA_LINK_NETNSID, le32(0xffffffff)),
			),
			want: NeighInfo{Family: unix.AF_BRIDGE, Ifindex: 7, State: unix.NUD_NOARP, LinkNetnsid: -1, HasLinkNetnsid: true},
		},
		{
			description: "negative: a 3-byte NDA_LINK_NETNSID leaves its presence bit false",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 7, unix.NUD_NOARP, 0, 0),
				rtattr(unix.NDA_LINK_NETNSID, []byte{1, 0, 0}),
			),
			want: NeighInfo{Family: unix.AF_BRIDGE, Ifindex: 7, State: unix.NUD_NOARP},
		},
		{
			description: "positive: NDA_PROTOCOL lands in Protocol with its presence bit",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_PERMANENT, 0, 0),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 2)),
				rtattr(NdaProtocol, []byte{unix.RTPROT_STATIC}),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_PERMANENT,
				Dst: v4b(10, 0, 0, 2), Protocol: unix.RTPROT_STATIC, HasProtocol: true,
			},
		},
		{
			description: "boundary: NDA_PROTOCOL 0 is present and zero, not absent",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_PERMANENT, 0, 0),
				rtattr(NdaProtocol, []byte{0}),
			),
			want: NeighInfo{Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_PERMANENT, HasProtocol: true},
		},
		{
			description: "corner: a zero-length NDA_PROTOCOL leaves the presence bit false",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_PERMANENT, 0, 0),
				rtattr(NdaProtocol, nil),
			),
			want: NeighInfo{Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_PERMANENT},
		},
		{
			description: "positive: AF_BRIDGE FDB entry with NDA_MASTER and NDA_VLAN",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 4, unix.NUD_NOARP, unix.NTF_MASTER, 0),
				rtattr(unix.NDA_LLADDR, macb(0x02, 0, 0, 0, 0, 0x10)),
				rtattr(unix.NDA_MASTER, le32(3)),
				rtattr(unix.NDA_VLAN, le16(100)),
			),
			want: NeighInfo{
				Family: unix.AF_BRIDGE, Ifindex: 4, State: unix.NUD_NOARP, Flags: unix.NTF_MASTER,
				LLAddr: macb(0x02, 0, 0, 0, 0, 0x10),
				Master: 3, HasMaster: true, Vlan: 100, HasVlan: true,
			},
		},
		{
			description: "boundary: NDA_VLAN 0 is present and zero, not absent",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 4, unix.NUD_NOARP, 0, 0),
				rtattr(unix.NDA_VLAN, le16(0)),
			),
			want: NeighInfo{Family: unix.AF_BRIDGE, Ifindex: 4, State: unix.NUD_NOARP, HasVlan: true},
		},
		{
			description: "boundary: a one-byte NDA_VLAN and a three-byte NDA_MASTER leave both presence bits false",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 4, unix.NUD_NOARP, 0, 0),
				rtattr(unix.NDA_VLAN, []byte{0x64}),
				rtattr(unix.NDA_MASTER, []byte{3, 0, 0}),
			),
			want: NeighInfo{Family: unix.AF_BRIDGE, Ifindex: 4, State: unix.NUD_NOARP},
		},
		{
			description: "corner: a duplicate NDA_VLAN and NDA_MASTER keep the first values",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 4, unix.NUD_NOARP, 0, 0),
				rtattr(unix.NDA_VLAN, le16(100)),
				rtattr(unix.NDA_MASTER, le32(3)),
				rtattr(unix.NDA_VLAN, le16(200)),
				rtattr(unix.NDA_MASTER, le32(9)),
			),
			want: NeighInfo{
				Family: unix.AF_BRIDGE, Ifindex: 4, State: unix.NUD_NOARP,
				Master: 3, HasMaster: true, Vlan: 100, HasVlan: true,
			},
		},
		{
			description: "positive: a VXLAN FDB entry's port, VNI, src VNI and via",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 5, unix.NUD_PERMANENT, unix.NTF_SELF, 0),
				rtattr(unix.NDA_DST, v4b(192, 0, 2, 1)),
				rtattr(unix.NDA_PORT, []byte{0x12, 0xb6}),
				rtattr(unix.NDA_VNI, le32(200)),
				rtattr(unix.NDA_SRC_VNI, le32(100)),
				rtattr(unix.NDA_IFINDEX, le32(3)),
			),
			want: NeighInfo{
				Family: unix.AF_BRIDGE, Ifindex: 5, State: unix.NUD_PERMANENT, Flags: unix.NTF_SELF,
				Dst:  v4b(192, 0, 2, 1),
				Port: 4790, HasPort: true, Vni: 200, HasVni: true, SrcVni: 100, HasSrcVni: true, Via: 3, HasVia: true,
			},
		},
		{
			description: "positive: an nhid and both FDB extended attributes",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 5, unix.NUD_PERMANENT, 0, 0),
				rtattr(NdaNhID, le32(7)),
				rtattr(NdaFdbExtAttrs|unix.NLA_F_NESTED, concat(rtattr(NfeaActivityNotify, []byte{3}), rtattr(NfeaDontRefresh, nil))),
			),
			want: NeighInfo{
				Family: unix.AF_BRIDGE, Ifindex: 5, State: unix.NUD_PERMANENT,
				NhID: 7, HasNhID: true, FdbNotify: 3, HasFdbNotify: true, FdbDontRefresh: true,
			},
		},
		{
			description: "boundary: NDA_PORT 0 and VNI 0 are present and zero; the port is big-endian, so 0xffff either way",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 5, unix.NUD_PERMANENT, 0, 0),
				rtattr(unix.NDA_PORT, []byte{0, 0}),
				rtattr(unix.NDA_VNI, le32(0)),
				rtattr(unix.NDA_SRC_VNI, le32(0xffffff)),
			),
			want: NeighInfo{
				Family: unix.AF_BRIDGE, Ifindex: 5, State: unix.NUD_PERMANENT,
				HasPort: true, HasVni: true, SrcVni: 0xffffff, HasSrcVni: true,
			},
		},
		{
			description: "negative: short port, VNI, src VNI, via and nhid leave every presence bit false",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 5, unix.NUD_PERMANENT, 0, 0),
				rtattr(unix.NDA_PORT, []byte{1}),
				rtattr(unix.NDA_VNI, []byte{1, 0, 0}),
				rtattr(unix.NDA_SRC_VNI, []byte{1, 0}),
				rtattr(unix.NDA_IFINDEX, []byte{1}),
				rtattr(NdaNhID, nil),
			),
			want: NeighInfo{Family: unix.AF_BRIDGE, Ifindex: 5, State: unix.NUD_PERMANENT},
		},
		{
			description: "corner: a notify of 0 is present; a zero-length notify and an overrunning nest are not",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 5, unix.NUD_PERMANENT, 0, 0),
				rtattr(NdaFdbExtAttrs, concat(rtattr(NfeaActivityNotify, nil), rtattr(NfeaActivityNotify, []byte{0}))),
			),
			want: NeighInfo{Family: unix.AF_BRIDGE, Ifindex: 5, State: unix.NUD_PERMANENT, HasFdbNotify: true},
		},
		{
			description: "corner: a repeated notify's last copy wins, as in nla_parse",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 5, unix.NUD_PERMANENT, 0, 0),
				rtattr(NdaFdbExtAttrs, concat(rtattr(NfeaActivityNotify, []byte{1}), rtattr(NfeaActivityNotify, []byte{3}))),
			),
			want: NeighInfo{Family: unix.AF_BRIDGE, Ifindex: 5, State: unix.NUD_PERMANENT, FdbNotify: 3, HasFdbNotify: true},
		},
		{
			description: "corner: a nest whose inner attribute overruns it is dropped whole",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 5, unix.NUD_PERMANENT, 0, 0),
				rtattr(NdaFdbExtAttrs, concat(rtattr(NfeaDontRefresh, nil), []byte{9, 0, 1, 0})),
			),
			want: NeighInfo{Family: unix.AF_BRIDGE, Ifindex: 5, State: unix.NUD_PERMANENT},
		},
		{
			description: "corner: VID 4095 decodes as-is; ParseNeigh does not range-check the VID",
			body: concat(
				ndmsgHdr(unix.AF_BRIDGE, 4, unix.NUD_NOARP, 0, 0),
				rtattr(unix.NDA_VLAN, le16(4095)),
			),
			want: NeighInfo{Family: unix.AF_BRIDGE, Ifindex: 4, State: unix.NUD_NOARP, Vlan: 4095, HasVlan: true},
		},
		{
			description: "corner: nested-flagged NDA_DST is still matched (NLA_F_NESTED masked off)",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(unix.NDA_DST|unix.NLA_F_NESTED, v4b(10, 0, 0, 3)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Dst: v4b(10, 0, 0, 3),
			},
		},
		{
			description: "positive: NDA_FLAGS_EXT carrying NTF_EXT_MANAGED lands in FlagsExt",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 4)),
				rtattr(NdaFlagsExt, le32(NtfExtManaged)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Dst:      v4b(10, 0, 0, 4),
				FlagsExt: NtfExtManaged,
			},
		},
		{
			// The row that would catch a single widened flags field. NTF_USE
			// is bit 0 of ndm_flags and NTF_EXT_MANAGED is bit 0 of
			// ext_flags; if the decoder OR-ed the two words together, each
			// would be indistinguishable from the other and the renderer
			// would print `managed` for an entry that only has NTF_USE.
			description: "corner: ndm_flags NTF_USE and ext NTF_EXT_MANAGED are both bit 0 and stay in separate fields",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, unix.NTF_USE, 0),
				rtattr(NdaFlagsExt, le32(NtfExtManaged)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Flags:    unix.NTF_USE,
				FlagsExt: NtfExtManaged,
			},
		},
		{
			description: "positive: every defined ext bit at once, including the one ip neigh never prints",
			body: concat(
				ndmsgHdr(unix.AF_INET6, 3, unix.NUD_PERMANENT, 0, 0),
				rtattr(NdaFlagsExt, le32(NtfExtManaged|NtfExtLocked|NtfExtExtValidated)),
			),
			want: NeighInfo{
				Family: unix.AF_INET6, Ifindex: 3, State: unix.NUD_PERMANENT,
				FlagsExt: NtfExtManaged | NtfExtLocked | NtfExtExtValidated,
			},
		},
		{
			description: "negative: no NDA_FLAGS_EXT leaves FlagsExt zero, which is what ip's ext_flags initializer gives",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, unix.NTF_ROUTER, 0),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 5)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Flags: unix.NTF_ROUTER,
				Dst:   v4b(10, 0, 0, 5),
			},
		},
		{
			description: "boundary: a three-byte NDA_FLAGS_EXT is below the u32 guard and decodes as zero",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(NdaFlagsExt, []byte{0x01, 0x00, 0x00}),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
			},
		},
		{
			// A future kernel widening the attribute must not break the
			// decode of the bits that already exist — the same rule
			// get_rtnl_link_stats_rta applies to an over-long IFLA_STATS64.
			description: "boundary: an eight-byte NDA_FLAGS_EXT decodes its first four and ignores the tail",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(NdaFlagsExt, concat(le32(NtfExtExtValidated), le32(0xdeadbeef))),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				FlagsExt: NtfExtExtValidated,
			},
		},
		{
			// Undefined ext bits are KEPT rather than masked: the decoder's
			// job is to report the wire, and NeighFlagTokens does the
			// selecting. Masking here would make a new kernel flag invisible
			// to a caller that already knows about it.
			description: "corner: ext bits with no NTF_EXT_* name are preserved rather than masked off",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(NdaFlagsExt, le32(0x8000_0000)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				FlagsExt: 0x8000_0000,
			},
		},
		{
			// parse_rtattr keeps the FIRST occurrence, and attrSeen mirrors
			// that for every attribute in this package. NDA_FLAGS_EXT is 15,
			// comfortably under attrSeen's 64-bit ceiling, so it is tracked
			// rather than falling through the `atype >= 64` escape — which is
			// the thing this row would catch if the constant ever grew past
			// it.
			description: "corner: a duplicate NDA_FLAGS_EXT keeps the first value, as parse_rtattr does",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(NdaFlagsExt, le32(NtfExtManaged)),
				rtattr(NdaFlagsExt, le32(NtfExtExtValidated)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				FlagsExt: NtfExtManaged,
			},
		},
		{
			// The claim NeighInfo.FlagsExt's doc makes, tested rather than
			// asserted: there is no HasFlagsExt because absent and
			// present-but-zero are the same to every consumer. This row and
			// the "negative: no NDA_FLAGS_EXT" row above must produce the
			// same FlagsExt, and a presence bit would be the one thing that
			// could tell them apart.
			description: "boundary: a present-but-zero NDA_FLAGS_EXT is indistinguishable from an absent one",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, unix.NTF_ROUTER, 0),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 5)),
				rtattr(NdaFlagsExt, le32(0)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Flags: unix.NTF_ROUTER,
				Dst:   v4b(10, 0, 0, 5),
			},
		},
		{
			// Distinct from the three-byte row: that one has a payload the
			// guard rejects, this one has no payload at all. rtattr emits a
			// bare four-byte header, which the walk must hand over as an
			// empty value rather than skipping or erroring.
			description: "boundary: a zero-length NDA_FLAGS_EXT decodes as zero without erroring the message",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(NdaFlagsExt, nil),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 6)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Dst: v4b(10, 0, 0, 6),
			},
		},
		{
			// NDA_PROBES and NDA_CACHEINFO arrive together on every real
			// entry: neigh_fill_info puts both in one `||` chain
			// (kernel net/core, :2690-2692). Note the WIRE order is
			// probes-then-cacheinfo, the reverse of print_neigh's print
			// order, which is why this row lists them that way.
			description: "positive: NDA_PROBES decodes alongside NDA_CACHEINFO, in the kernel's wire order",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, unix.RTN_UNICAST),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 7)),
				rtattr(unix.NDA_PROBES, le32(3)),
				rtattr(unix.NDA_CACHEINFO, ndaCacheInfoBytes(10, 20, 30, 1)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Type:         unix.RTN_UNICAST,
				Dst:          v4b(10, 0, 0, 7),
				HasCacheInfo: true,
				CacheInfo: NdaCacheInfo{
					Confirmed: 10, Used: 20, Updated: 30, Refcnt: 1,
				},
				Probes: 3, HasProbes: true,
			},
		},
		{
			description: "negative: no NDA_PROBES leaves Probes zero and HasProbes false — absent must stay distinguishable from `probes 0`, which `ip` does print",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 8)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Dst: v4b(10, 0, 0, 8),
			},
		},
		{
			description: "boundary: NDA_PROBES present and zero sets HasProbes — the state that makes `probes 0` render",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 9)),
				rtattr(unix.NDA_PROBES, le32(0)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Dst:    v4b(10, 0, 0, 9),
				Probes: 0, HasProbes: true,
			},
		},
		{
			description: "boundary: a 3-byte NDA_PROBES is refused by the length guard and leaves HasProbes false — stricter than iproute2's unchecked rta_getattr_u32",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 10)),
				rtattr(unix.NDA_PROBES, []byte{0x01, 0x00, 0x00}),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Dst: v4b(10, 0, 0, 10),
			},
		},
		{
			description: "corner: NDA_PROBES = 0xFFFFFFFF decodes unsigned, not as -1",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_INCOMPLETE, 0, 0),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 11)),
				rtattr(unix.NDA_PROBES, le32(0xFFFFFFFF)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_INCOMPLETE,
				Dst:    v4b(10, 0, 0, 11),
				Probes: 4294967295, HasProbes: true,
			},
		},
		{
			description: "corner: NDA_PROBES with no NDA_CACHEINFO decodes the one and not the other (constructed; the kernel sends both or neither)",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				rtattr(unix.NDA_DST, v4b(10, 0, 0, 12)),
				rtattr(unix.NDA_PROBES, le32(7)),
			),
			want: NeighInfo{
				Family: unix.AF_INET, Ifindex: 2, State: unix.NUD_REACHABLE,
				Dst:    v4b(10, 0, 0, 12),
				Probes: 7, HasProbes: true,
			},
		},
		{
			description: "corner: one byte short of the ndmsg header -> ErrNdMsgSmall",
			body:        make([]byte, NdMsgSizeCst-1),
			wantErr:     ErrNdMsgSmall,
		},
		{
			description: "corner: attribute length below the RTAttr header -> walk error",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				[]byte{0x02, 0x00, byte(unix.NDA_DST), 0x00},
			),
			wantErr: ErrRTAttrSmall,
		},
		{
			description: "corner: attribute length beyond the buffer -> walk error",
			body: concat(
				ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0),
				[]byte{0xff, 0x00, byte(unix.NDA_DST), 0x00, 0x00, 0x00, 0x00, 0x00},
			),
			wantErr: ErrRTAttrSmall,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, err := ParseNeigh(tc.body)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ParseNeigh = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// ---- NUD state helpers -------------------------------------------------------

// TestNudStateString covers the NUD_* bitmask renderer: single bits, combined
// bits, the zero state, and unknown bits that must not be silently dropped.
//
// go test ./pkg/xtcpnl/ -run TestNudStateString
func TestNudStateString(t *testing.T) {
	tests := []struct {
		description string
		state       uint16
		want        string
	}{
		{
			description: "positive: NUD_REACHABLE alone",
			state:       unix.NUD_REACHABLE,
			want:        "NUD_REACHABLE",
		},
		{
			description: "positive: NUD_PERMANENT alone",
			state:       unix.NUD_PERMANENT,
			want:        "NUD_PERMANENT",
		},
		{
			description: "positive: NUD_FAILED alone",
			state:       unix.NUD_FAILED,
			want:        "NUD_FAILED",
		},
		{
			description: "positive: two bits render in kernel bit order, not argument order",
			state:       unix.NUD_PERMANENT | unix.NUD_STALE,
			want:        "NUD_STALE|NUD_PERMANENT",
		},
		{
			description: "boundary: zero state is NUD_NONE, not the empty string",
			state:       0,
			want:        "NUD_NONE",
		},
		{
			description: "boundary: every known bit set",
			state: unix.NUD_INCOMPLETE | unix.NUD_REACHABLE | unix.NUD_STALE |
				unix.NUD_DELAY | unix.NUD_PROBE | unix.NUD_FAILED |
				unix.NUD_NOARP | unix.NUD_PERMANENT,
			want: "NUD_INCOMPLETE|NUD_REACHABLE|NUD_STALE|NUD_DELAY|NUD_PROBE|NUD_FAILED|NUD_NOARP|NUD_PERMANENT",
		},
		{
			description: "corner: an unknown bit is reported as a hex remainder",
			state:       0x8000,
			want:        "0x8000",
		},
		{
			description: "corner: a known bit plus an unknown bit keeps both",
			state:       unix.NUD_REACHABLE | 0x8000,
			want:        "NUD_REACHABLE|0x8000",
		},
		{
			description: "corner: all bits set renders every name plus the unknown remainder",
			state:       0xffff,
			want:        "NUD_INCOMPLETE|NUD_REACHABLE|NUD_STALE|NUD_DELAY|NUD_PROBE|NUD_FAILED|NUD_NOARP|NUD_PERMANENT|0xff00",
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := NudStateString(tc.state); got != tc.want {
				t.Errorf("NudStateString(%#x) = %q, want %q", tc.state, got, tc.want)
			}
		})
	}
}

// TestNeighInfoIsReachable covers the usability predicate over ndm_state.
//
// go test ./pkg/xtcpnl/ -run TestNeighInfoIsReachable
func TestNeighInfoIsReachable(t *testing.T) {
	tests := []struct {
		description string
		state       uint16
		want        bool
	}{
		{
			description: "positive: NUD_REACHABLE is usable",
			state:       unix.NUD_REACHABLE,
			want:        true,
		},
		{
			description: "positive: NUD_PERMANENT is usable",
			state:       unix.NUD_PERMANENT,
			want:        true,
		},
		{
			description: "positive: NUD_NOARP is usable",
			state:       unix.NUD_NOARP,
			want:        true,
		},
		{
			description: "negative: NUD_FAILED is not usable",
			state:       unix.NUD_FAILED,
			want:        false,
		},
		{
			description: "negative: NUD_INCOMPLETE is not usable",
			state:       unix.NUD_INCOMPLETE,
			want:        false,
		},
		{
			description: "negative: NUD_STALE is deliberately excluded (kernel will revalidate)",
			state:       unix.NUD_STALE,
			want:        false,
		},
		{
			description: "boundary: zero state is not usable",
			state:       0,
			want:        false,
		},
		{
			description: "corner: NUD_STALE|NUD_PERMANENT is usable on the strength of PERMANENT",
			state:       unix.NUD_STALE | unix.NUD_PERMANENT,
			want:        true,
		},
		{
			description: "corner: NUD_DELAY|NUD_PROBE, both transient, is not usable",
			state:       unix.NUD_DELAY | unix.NUD_PROBE,
			want:        false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			ni := NeighInfo{State: tc.state}
			if got := ni.IsReachable(); got != tc.want {
				t.Errorf("IsReachable(%s) = %v, want %v", NudStateString(tc.state), got, tc.want)
			}
		})
	}
}

// ---- NDA_FLAGS_EXT ----------------------------------------------------------

// TestNdaFlagsExtValue pins the one number in this file that nothing else can
// check.
//
// NdaFlagsExt is hand-declared as 15 because golang.org/x/sys/unix stops its
// NDA_* run at NDA_SRC_VNI = 11, so the compiler cannot catch a miscount and
// neither can any capture: an attribute type that is simply wrong does not
// error, it just never matches, and FlagsExt stays 0 forever while every
// existing test passes. The failure mode is a silent one, so it gets an
// explicit test.
//
// The rows anchor the value from below (four past the last constant x/sys
// does define) and fence it off from its neighbors in the enum. The dangerous
// neighbor is NDA_FDB_EXT_ATTRS at 14: it is a NESTED attribute, so an
// off-by-one would hand the decoder a nested blob whose first four bytes read
// as a perfectly plausible flag word.
//
// go test ./pkg/xtcpnl/ -run TestNdaFlagsExtValue
func TestNdaFlagsExtValue(t *testing.T) {
	// The enum tail x/sys does not carry, from
	// include/uapi/linux/neighbour.h. NDA_SRC_VNI is the last one it does.
	const (
		ndaProtocol     = unix.NDA_SRC_VNI + 1 // 12
		ndaNhID         = unix.NDA_SRC_VNI + 2 // 13
		ndaFdbExtAttrs  = unix.NDA_SRC_VNI + 3 // 14
		ndaFlagsExt     = unix.NDA_SRC_VNI + 4 // 15
		ndaNdmStateMask = unix.NDA_SRC_VNI + 5 // 16
		ndaNdmFlagsMask = unix.NDA_SRC_VNI + 6 // 17
	)

	tests := []struct {
		description string
		got         uint16
		want        uint16
	}{
		{
			description: "positive: NdaFlagsExt is four past NDA_SRC_VNI, the last NDA_* x/sys defines",
			got:         NdaFlagsExt,
			want:        ndaFlagsExt,
		},
		{
			description: "positive: and that derivation is the literal 15",
			got:         NdaFlagsExt,
			want:        15,
		},
		{
			description: "boundary: one below is NDA_FDB_EXT_ATTRS, the nested attribute an off-by-one would decode",
			got:         NdaFlagsExt - 1,
			want:        ndaFdbExtAttrs,
		},
		{
			description: "boundary: one above is NDA_NDM_STATE_MASK, not another flag word",
			got:         NdaFlagsExt + 1,
			want:        ndaNdmStateMask,
		},
		{
			description: "corner: the skipped middle of the tail is NDA_PROTOCOL then NDA_NH_ID",
			got:         NdaFlagsExt - 3,
			want:        ndaProtocol,
		},
		{
			description: "positive: NdaProtocol is NDA_PROTOCOL, one past NDA_SRC_VNI",
			got:         NdaProtocol,
			want:        ndaProtocol,
		},
		{
			description: "corner: NDA_NH_ID sits between them",
			got:         NdaFlagsExt - 2,
			want:        ndaNhID,
		},
		{
			description: "positive: NdaNdmStateMask is NDA_NDM_STATE_MASK, five past NDA_SRC_VNI",
			got:         NdaNdmStateMask,
			want:        ndaNdmStateMask,
		},
		{
			description: "positive: NdaNdmFlagsMask is NDA_NDM_FLAGS_MASK, six past",
			got:         NdaNdmFlagsMask,
			want:        ndaNdmFlagsMask,
		},
		{
			description: "boundary: the flags mask is the last NDA_* type, 17",
			got:         NdaNdmFlagsMask,
			want:        17,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("= %d, want %d", tc.got, tc.want)
			}
		})
	}

	// NdaFlagsExt must not be any attribute type ParseNeigh already handles,
	// or the switch would have two arms that can never both run. The compiler
	// does not check a switch on non-constant cases for duplicates, so this
	// does.
	for _, known := range []uint16{
		unix.NDA_DST, unix.NDA_LLADDR, unix.NDA_CACHEINFO, unix.NDA_IFINDEX,
	} {
		if NdaFlagsExt == known {
			t.Errorf("NdaFlagsExt = %d collides with an attribute ParseNeigh already decodes", known)
		}
	}
}

// TestNtfExtBits pins the NDA_FLAGS_EXT bit values and, more importantly, the
// fact that they are a SEPARATE numbering from the ndm_flags NTF_* set.
//
// go test ./pkg/xtcpnl/ -run TestNtfExtBits
func TestNtfExtBits(t *testing.T) {
	tests := []struct {
		description string
		got         uint32
		want        uint32
	}{
		{
			description: "positive: NTF_EXT_MANAGED is 1<<0",
			got:         NtfExtManaged,
			want:        1,
		},
		{
			description: "positive: NTF_EXT_LOCKED is 1<<1, declared though ip neigh never prints it",
			got:         NtfExtLocked,
			want:        2,
		},
		{
			description: "positive: NTF_EXT_EXT_VALIDATED is 1<<2",
			got:         NtfExtExtValidated,
			want:        4,
		},
		{
			description: "boundary: the three are disjoint, so a combined word decomposes",
			got:         NtfExtManaged | NtfExtLocked | NtfExtExtValidated,
			want:        7,
		},
		{
			// Not a redundant restatement of the row above: this is the
			// collision that makes FlagsExt a separate field. If ndm_flags
			// and ext_flags were ever merged into one word, NTF_USE and
			// NTF_EXT_MANAGED would be the same bit.
			description: "corner: NTF_EXT_MANAGED equals ndm_flags NTF_USE numerically, which is why the words stay apart",
			got:         NtfExtManaged,
			want:        unix.NTF_USE,
		},
		{
			description: "corner: NTF_EXT_LOCKED likewise equals ndm_flags NTF_SELF",
			got:         NtfExtLocked,
			want:        unix.NTF_SELF,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("= %d, want %d", tc.got, tc.want)
			}
		})
	}
}

// FuzzParseNeigh checks ParseNeigh never panics on arbitrary bodies.
//
// go test ./pkg/xtcpnl/ -run FuzzParseNeigh -fuzz FuzzParseNeigh
func FuzzParseNeigh(f *testing.F) {
	f.Add(ndmsgHdr(unix.AF_INET, 2, unix.NUD_REACHABLE, 0, 0))
	f.Add(concat(
		ndmsgHdr(unix.AF_INET, 2, unix.NUD_PERMANENT, 0, 0),
		rtattr(unix.NDA_DST, v4b(10, 0, 0, 1)),
		rtattr(unix.NDA_LLADDR, macb(1, 2, 3, 4, 5, 6)),
	))
	f.Fuzz(func(_ *testing.T, body []byte) {
		_, _ = ParseNeigh(body)
	})
}
