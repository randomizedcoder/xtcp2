//go:build goip_write

package goip

import (
	"errors"
	"fmt"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// The buffers iproute_modify and parse_nexthops build an encap in
// (ip/iproute.c:1518 and :1103), and the headers before it.
const (
	routeEncapBufCst  = 1024 // an encap's char buf[1024]
	routeNhBufCst     = 4096 // parse_nexthops' char buf[4096]
	routeReqHdrLenCst = xtcpnl.NlMsgHdrSizeCst + xtcpnl.RtMsgSizeCst
	rtnexthopLenCst   = 8                        // struct rtnexthop
	routeReqLenCst    = routeReqHdrLenCst + 4096 // sizeof(req), iproute_modify's
)

// encap is iproute_modify's encap, where the keyword is.
func (st *routeParseState) encap(args []string, i int) (int, error) {
	e, i, err := lwtEncapArgs(args, i, st.resolve)
	if err != nil {
		return i, err
	}
	as, err := requestEncap(e, unix.RTA_ENCAP, unix.RTA_ENCAP_TYPE, routeReqHdrLenCst+routeAttrsLen(st.w.Attrs), routeReqLenCst)
	if err != nil {
		return i, err
	}
	st.w.Attrs = append(st.w.Attrs, as...)
	return i, nil
}

// requestEncap is lwt_parse_encap into buf[1024], then addraw_l into a request
// of reqLen bytes, used so far. Over buf, ip sends a cut encap; goip refuses.
func requestEncap(e xtcpnl.LwtEncap, encapAttr, typeAttr uint16, used, reqLen int) ([]xtcpnl.RouteAttr, error) {
	as, err := xtcpnl.EncodeLwtEncapAs(e, encapAttr, typeAttr, routeEncapBufCst-xtcpnl.RTAttrSizeCst)
	if errors.Is(err, xtcpnl.ErrAttrNoSpace) {
		return nil, encapBufErr()
	}
	if err != nil {
		return nil, err
	}
	if used+routeAttrsLen(as) > reqLen {
		return nil, fmt.Errorf("%w: addraw_l ERROR: message exceeded bound of %d", ErrInvalidArgument, reqLen)
	}
	return as, nil
}

func encapBufErr() error {
	return fmt.Errorf("%w: rta_addattr_l: Error! max allowed bound %d exceeded", ErrInvalidArgument, routeEncapBufCst)
}

// nhEncap is parse_one_nh's encap: lwt_parse_encap into what is left of
// parse_nexthops' buffer after its rtattr, the hops before this one, this
// hop's rtnexthop and its attributes so far. Over it, ip's parse_one_nh
// fails, which is "Error: cannot parse nexthop" and exit(-1).
func (st *routeParseState) nhEncap(h *xtcpnl.RouteNexthop, args []string, i int, resolve linkResolver) (int, error) {
	e, i, err := lwtEncapArgs(args, i, resolve)
	if err != nil {
		return i, err
	}
	used := xtcpnl.RTAttrSizeCst + st.hopsLen + rtnexthopLenCst + routeAttrsLen(h.Attrs)
	as, err := xtcpnl.EncodeLwtEncap(e, routeNhBufCst-used)
	if errors.Is(err, xtcpnl.ErrAttrNoSpace) {
		return i, fmt.Errorf("%w: rta_addattr_l: Error! max allowed bound %d exceeded\nError: cannot parse nexthop",
			ErrInvalidArgument, routeNhBufCst)
	}
	if err != nil {
		return i, err
	}
	h.Attrs = append(h.Attrs, as...)
	return i, nil
}

// routeAttrsLen is as on the wire: each rtattr header, payload and padding.
func routeAttrsLen(as []xtcpnl.RouteAttr) int {
	n := 0
	for i := range as {
		l := xtcpnl.RTAttrSizeCst + len(as[i].Payload)
		n += l + xtcpnl.FourByteAlignPadding(l)
	}
	return n
}

// routeNexthopLen is h's rtnh_len, which is aligned already: the header and
// whole attributes.
func routeNexthopLen(h *xtcpnl.RouteNexthop) int {
	return rtnexthopLenCst + routeAttrsLen(h.Attrs)
}
