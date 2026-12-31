package render

import (
	"fmt"
	"strconv"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// Numeric is `ip -N`: each lookup here is an n2a function of ip that tests
// the global numeric and then prints the number in its own format. The a2n
// functions, which read arguments, do not test it.
type Numeric bool

// decimal is v's name, or v itself under -N.
func (n Numeric) decimal(v uint32, name func() string) string {
	if n {
		return strconv.FormatUint(uint64(v), 10)
	}
	return name()
}

func (n Numeric) scopeName(v uint8) string {
	return n.decimal(uint32(v), func() string { return scopeName(v) })
}

func (n Numeric) routeProtoName(v uint8) string {
	return n.decimal(uint32(v), func() string { return routeProtoName(v) })
}

func (n Numeric) routeTypeName(v uint8) string {
	return n.decimal(uint32(v), func() string { return routeTypeName(v) })
}

func (n Numeric) routeTableName(v uint32) string {
	return n.decimal(v, func() string { return routeTableName(v) })
}

func (n Numeric) groupName(v uint32) string {
	if n {
		return groupNumber(v)
	}
	return groupName(v)
}

// addrProtoName is rtnl_addrprot_n2a, whose number is C's %#x: 0 is "0".
func (n Numeric) addrProtoName(v uint8) string {
	switch {
	case !bool(n):
		return addrProtoName(v)
	case v == 0:
		return "0"
	}
	return fmt.Sprintf("%#x", v)
}

// inetProtoName is inet_proto_n2a, whose number has a prefix.
func (n Numeric) inetProtoName(v uint8) string {
	if n {
		return inetProtoNumPrefixCst + strconv.Itoa(int(v))
	}
	return InetProtoN2A(v)
}

// linkTypeName is ll_type_n2a.
func (n Numeric) linkTypeName(li *xtcpnl.LinkInfo) string {
	if n {
		return bracketed(li.Type)
	}
	return li.TypeName()
}

// llProtoName is ll_proto_n2a, for an id in host order.
func (n Numeric) llProtoName(v uint16) string {
	if n {
		return bracketed(v)
	}
	return xtcpnl.LLProtoN2A(v)
}

func bracketed(v uint16) string { return "[" + strconv.Itoa(int(v)) + "]" }
