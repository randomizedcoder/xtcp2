# Kernel: IPv6 RTM_NEWADDR ignores IFA_LABEL, IFA_BROADCAST, IFA_ANYCAST and the header scope (AW7)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-14, in workbench breadth wave W11, by the bug-class sweep in
[iproute2-link-addr-write.md](iproute2-link-addr-write.md) (AW7).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0.

## Summary

`inet6_rtm_newaddr` acks a request carrying any of the following, and ignores each one:

- `IFA_LABEL`;
- `IFA_BROADCAST`;
- `IFA_ANYCAST`;
- a scope in the ifaddrmsg header.

The address is added with the scope its type implies, and no label. Nothing tells the caller that part of the
request was dropped. IPv4 applies all four, so the same `ip addr add … label X scope host` gives different results
per family.

It also ignores `IFA_F_OPTIMISTIC` when optimistic DAD is off (net/ipv6/addrconf.c:5105-5106). That is documented
sysctl behaviour, so it is not counted here.

## Code (v7.4-rc4)

- **The parse is lenient.** `inet6_rtm_newaddr` (net/ipv6/addrconf.c:5011-5140) parses with
  `nlmsg_parse_deprecated` (:5027) against `ifa_ipv6_policy` (:4825-4833). The policy has no entries for
  IFA_LABEL, IFA_BROADCAST or IFA_ANYCAST, and the deprecated (non-strict) parse does not refuse unknown types.
- **Only some attributes are read.** The function reads IFA_ADDRESS / IFA_LOCAL (:5035), the prefix length (:5040),
  IFA_RT_PRIORITY (:5041), IFA_PROTO (:5044), IFA_FLAGS (:5047), IFA_CACHEINFO (:5060) and the index (:5091).
  `ifm->ifa_scope` is never read.
- **The scope comes from the address.** `inet6_addr_add` sets `cfg->scope = ipv6_addr_scope(cfg->pfx)` (:3090).
- **History.** The IPv6 address code has never taken a label or scope from netlink. The lenient parse is why
  nothing reports it.

## Seen live

Rows under pkg/xtcpnl/testdata/7_3_1/ws/linkaddrx/, on the `d0` dummy (addrgenmode none):

| row | command | sent (TestWsLinkaddrxCorpus) |
|---|---|---|
| `aw7-v6-label-scope` | `ip -6 addr add 2001:db8::1/64 dev d0 label d0:x scope host nodad` | `addr 10/64 f=0x2 s=254 2[16] 3="d0:x" 1[16]` |
| `aw7-v6-anycast` | `ip -6 addr add 2001:db8::1/64 anycast 2001:db8::2 dev d0 nodad` | `addr 10/64 f=0x2 s=0 2[16] 5[16] 1[16]` |

Each is rc 0, and each readback (`ip -d address show dev d0`) is
`inet6 2001:db8::1/64 scope global nodad`, with no label and no anycast.

An explicit IPv6 `broadcast ADDR` is also sent by ip (ip/ipaddress.c:2477-2494) and dropped the same way. No row
sends it; that case is from the source only.

## Expected vs actual

- **Expected:** EINVAL or EOPNOTSUPP with an extack for attributes IPv6 does not support. For the scope, either
  honour it or refuse one that differs from the address's own.
- **Actual:** acked, and the attributes and scope are dropped.

## Possible fixes (kernel side, not proposed upstream)

1. Add IFA_LABEL, IFA_BROADCAST and IFA_ANYCAST to `ifa_ipv6_policy` as `NLA_REJECT` with a message, so a
   request carrying them is refused with an extack. Requests that send them now would then fail, so this needs
   care with existing users; an extack warning is the softer option.
2. Refuse an `ifa_scope` that is non-zero and differs from `ipv6_addr_scope(pfx)`.
