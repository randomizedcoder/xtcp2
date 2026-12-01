//go:build gotc_write

// gotc_write builds this for gotc's action writes (gotc 22P). Like
// xtcpnl_tc_write.go it is compiled only behind its tag, so the default
// build of this package cannot lay out an action write.

package xtcpnl

import (
	"errors"

	"golang.org/x/sys/unix"
)

const (
	// tcaReqHdrCst is sizeof(struct nlmsghdr) + sizeof(struct tcamsg),
	// what addattr_l's maxlen counts before an action request's
	// attributes.
	tcaReqHdrCst = NlMsgHdrSizeCst + TcaMsgSizeCst
	// TcActWriteRoomCst is the attribute room of an action write.
	// tc_action_modify, tc_action_gd and tc_act_list_or_flush each build
	// into buf[MAX_MSG] after the tcamsg, and every addattr_l is called
	// with maxlen MAX_MSG, which counts the nlmsghdr and tcamsg too
	// (tc/m_action.c:612-621, 727-736, 773-780): MAX_MSG less 20.
	TcActWriteRoomCst = TcActMaxMsgCst - tcaReqHdrCst
)

// ErrTcActionWriteType is an action write whose type is not RTM_NEWACTION
// or RTM_DELACTION.
var ErrTcActionWriteType = errors.New("xtcpnl: a tc action write is RTM_NEWACTION or RTM_DELACTION")

// BuildTcActionWriteRequest lays out one action write: a struct tcamsg
// (tca_family AF_UNSPEC, three pad bytes) and the attributes attrs writes,
// with at most TcActWriteRoomCst bytes of them. do_action's flags
// (tc/m_action.c:869-914) are the caller's to pass, with the NLM_F_ACK
// rtnl_talk adds:
//
//   - add: RTM_NEWACTION, NLM_F_EXCL|NLM_F_CREATE; attrs is parse_action's
//     TCA_ACT_TAB.
//   - change and replace: RTM_NEWACTION, NLM_F_CREATE|NLM_F_REPLACE.
//   - delete: RTM_DELACTION, 0; attrs is PutTcActDeleteTab.
//   - flush: RTM_DELACTION, NLM_F_ROOT; attrs is PutTcActFlushAttrs.
//
// An attribute that does not fit is ErrAttrNoSpace, where tc's addattr_l
// prints "addattr_l ERROR" and sends what it has: gotc refuses a request
// tc would truncate rather than send it, as BuildTcWriteRequest does.
func BuildTcActionWriteRequest(msgType, flags uint16, seq uint32, attrs func(ab *AttrBuilder) error) ([]byte, error) {
	if msgType != uint16(unix.RTM_NEWACTION) && msgType != uint16(unix.RTM_DELACTION) {
		return nil, ErrTcActionWriteType
	}
	// One allocation holds the builder and its buffer: attrs is a call the
	// compiler cannot see into, so the builder it is handed escapes.
	r := new(tcActWriteBuf)
	r.ab = NewAttrBuilder(r.raw[:])
	if attrs != nil {
		if err := attrs(&r.ab); err != nil {
			return nil, err
		}
	}
	var hdr [TcaMsgSizeCst]byte // tca_family AF_UNSPEC (0), tca__pad1, tca__pad2
	return BuildWriteRequest(msgType, flags, seq, hdr[:], r.ab.Bytes())
}

// tcActWriteBuf is an action write's attribute builder and the buffer it
// writes.
type tcActWriteBuf struct {
	ab  AttrBuilder
	raw [TcActWriteRoomCst]byte
}

// PutTcActDeleteTab writes a delete's TCA_ACT_TAB, as tc_action_gd builds
// it for RTM_DELACTION: at orders 1, 2, ..., each action's KIND (cut to 15
// bytes) and, unless its index is 0, INDEX. `index 0` sends no INDEX, and
// the kernel refuses the delete (W178). There is no 32-action bound: tc
// sends every action named, and the kernel reads the first 32 (W179).
func PutTcActDeleteTab(ab *AttrBuilder, acts []TcActRef) error { return putActRefTab(ab, acts) }

// PutTcActFlushAttrs writes a flush's attributes, as tc_act_list_or_flush
// builds them for RTM_DELACTION: the list's TCA_ACT_TAB{1{KIND}} and
// TCA_ROOT_FLAGS (LARGE_DUMP_ON, and TERSE_DUMP for -br, each in value
// and selector) and, when since is not 0 (`if (msec_since)`), a
// TCA_ROOT_TIME_DELTA the kernel's flush never reads (W180).
func PutTcActFlushAttrs(ab *AttrBuilder, kind string, terse bool, since uint32) error {
	return putActListAttrs(ab, kind, terse, since, since != 0)
}
