//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"net/netip"
	"strings"

	"golang.org/x/sys/unix"
)

// lib/utils.c's address parsers at iproute2 v7.2.0, as far as the filter
// writes reach them: get_prefix_1 (u32's ip and ip6 selectors), get_addr
// (flow's addend, tunnel_key, ct, pedit) and get_netmask with mask2bits. goip has its own port
// (internal/goip/inet_prefix.go), tied to goip's types; gotc may not
// import goip.

// inetPrefix is inet_prefix: the family, the address bytes in network
// order (4 or 16; none for all and any) and bitlen, -1 for a plain address
// and -2 for default, all and any before get_prefix_1 sets it.
type inetPrefix struct {
	family uint8
	data   [16]byte
	bitlen int
	// anyAll is all or any, whose bytelen __get_addr_1 sets to 0 whatever
	// the family (default's is the family's).
	anyAll bool
}

// afBitLen is af_bit_len for the families here.
func afBitLen(f uint8) int {
	switch f {
	case unix.AF_INET6:
		return 128
	case unix.AF_INET:
		return 32
	}
	return 0
}

// getAddr1 is __get_addr_1 outside AF_PACKET and AF_MPLS (no filter write
// asks for either): default, all and any are the unspecified address of
// the family asked for; an argument with a ':' is inet_pton(AF_INET6);
// anything else is get_addr_ipv4. ok false is its -1.
func getAddr1(name string, family uint8) (inetPrefix, bool) {
	switch name {
	case "default":
		return inetPrefix{family: family, bitlen: -2}, true
	case "all", "any":
		return inetPrefix{family: family, bitlen: -2, anyAll: true}, true
	}
	if strings.IndexByte(name, ':') >= 0 {
		if family != unix.AF_UNSPEC && family != unix.AF_INET6 {
			return inetPrefix{}, false
		}
		a, err := netip.ParseAddr(name)
		if err != nil || a.Zone() != "" || !a.Is6() {
			return inetPrefix{}, false
		}
		return inetPrefix{family: unix.AF_INET6, data: a.As16(), bitlen: -1}, true
	}
	if family != unix.AF_UNSPEC && family != unix.AF_INET {
		return inetPrefix{}, false
	}
	p := inetPrefix{family: unix.AF_INET, bitlen: -1}
	if !getAddrIPv4(p.data[:4], name) {
		return inetPrefix{}, false
	}
	return p, true
}

// familyNameVerbose is utils.c family_name_verbose: "any valid" for
// AF_UNSPEC, else family_name.
func familyNameVerbose(family uint8) string {
	switch family {
	case unix.AF_UNSPEC:
		return "any valid"
	case unix.AF_INET:
		return "inet"
	case unix.AF_INET6:
		return "inet6"
	case unix.AF_PACKET:
		return "link"
	case unix.AF_MPLS:
		return "mpls"
	case unix.AF_BRIDGE:
		return "bridge"
	}
	return "???"
}

// getAddr is get_addr (utils.c:738): getAddr1, or its message and exit(1),
// which ends a -force batch too. A parser's own message for a bad address
// after it can never print (flow's addend W104, tunnel_key W250, ct W279).
func (r *runner) getAddr(arg string, family uint8) (inetPrefix, error) {
	a, ok := getAddr1(arg, family)
	if !ok {
		r.errf("Error: %s address is expected rather than \"%s\".\n", familyNameVerbose(family), arg)
		return inetPrefix{}, exitCode(1)
	}
	return a, nil
}

// byteLen is inet_prefix's bytelen as __get_addr_1 sets it: 4 or 16 for
// an address, af_byte_len(family) for default, which is 0 for AF_UNSPEC
// (tunnel_key's and ct's 0-byte addresses, W251, W281), and 0 for all and
// any in any family (flower's, W368).
func (p inetPrefix) byteLen() int {
	if p.anyAll {
		return 0
	}
	return afBitLen(p.family) / 8
}

// getAddrIPv4 is get_addr_ipv4: up to four parts split on '.', each
// strtoul base 0 and at most 255 ("010" is 8, "10.8" is 10.8.0.0).
func getAddrIPv4(ap []byte, cp string) bool {
	for i := range 4 {
		n, rest, ok := strtoul(cp, 0)
		if n > 255 || !ok {
			return false
		}
		ap[i] = byte(n)
		if rest == "" {
			return true
		}
		if i == 3 || rest[0] != '.' {
			return false
		}
		cp = rest[1:]
	}
	return true
}

// getPrefix1 is get_prefix_1: an address, then after a '/' a prefix
// length or a dotted mask (get_netmask) no longer than the family's.
// default, all and any take no '/' and are /0.
func getPrefix1(arg string, family uint8) (inetPrefix, bool) {
	addr, plen, slash := strings.Cut(arg, "/")
	p, ok := getAddr1(addr, family)
	if !ok {
		return inetPrefix{}, false
	}
	bitlen := afBitLen(p.family)
	switch {
	case slash:
		if p.bitlen == -2 {
			return inetPrefix{}, false
		}
		n, ok := getNetmask(plen)
		if !ok || int(n) > bitlen {
			return inetPrefix{}, false
		}
		bitlen = int(n)
	case p.bitlen == -2:
		bitlen = 0
	}
	p.bitlen = bitlen
	return p, true
}

// getNetmask is get_netmask: get_unsigned base 0, or a dotted-quad mask
// that mask2bits accepts.
func getNetmask(arg string) (uint32, bool) {
	if v, ok := getUnsigned(arg, 0); ok {
		return v, true
	}
	a, ok := getAddr1(arg, unix.AF_INET)
	if !ok || a.family != unix.AF_INET {
		return 0, false
	}
	b := mask2bits(binary.BigEndian.Uint32(a.data[:4])) // fkind.go's
	if b < 0 {
		return 0, false
	}
	return uint32(b), true
}
