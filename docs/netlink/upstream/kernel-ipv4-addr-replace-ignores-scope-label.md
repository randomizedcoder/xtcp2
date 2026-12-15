# Kernel: IPv4 address replace and change keep the old scope, label, broadcast and flags, and reset metric and proto (AW6)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-14, in workbench breadth wave W11, by the bug-class sweep in
[iproute2-link-addr-write.md](iproute2-link-addr-write.md) (AW6).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0.

## Summary

An `RTM_NEWADDR` with `NLM_F_REPLACE` for an IPv4 address that already exists updates only the metric
(`IFA_RT_PRIORITY`), the protocol (`IFA_PROTO`) and the lifetimes. Everything else the request carries is dropped
without an error:

- the header's scope;
- `IFA_LABEL`;
- `IFA_BROADCAST`;
- `IFA_FLAGS` (noprefixroute, …).

The request is acked. A metric or protocol that the request leaves out is reset to 0, so a replace that only means
to change the scope clears the metric and the prefix route's priority.

This applies to both `ip addr change` (NLM_F_REPLACE) and `ip addr replace` (NLM_F_CREATE|NLM_F_REPLACE).

## Code (v7.4-rc4)

- `inet_rtm_newaddr` (net/ipv4/devinet.c:950-1024) builds a full `in_ifaddr` from the request
  (`inet_rtm_to_ifa`, :872-933: scope :911, flags, label, broadcast, `ifa_rt_priority` :924, `ifa_proto` :927).
- When `find_matching_ifa` (:935-948) finds the address, the replace branch (:992-1019) does the following:
  - frees the new ifa;
  - keeps the existing one;
  - copies across only `new_metric` (through `fib_modify_prefix_metric`, :1006-1009), `new_proto` (:1011) and the
    lifetimes (:1013);
  - sends the notification.
- `new_metric` and `new_proto` are the new ifa's fields, 0 when the request had no attribute.
- **History.** The metric half came with af4d768ad28c ("net/ipv4: Add support for specifying metric of connected
  routes", 2018). Before that the replace branch updated only the lifetimes.

IPv6 (`inet6_addr_modify`, net/ipv6/addrconf.c) applies the flags (noprefixroute included), so the two families
disagree.

## Seen live

Rows under pkg/xtcpnl/testdata/7_3_1/ws/linkaddrx/, on the `d0` dummy:

| row | pre | command | sent (TestWsLinkaddrxCorpus) |
|---|---|---|---|
| `aw6-change-scope-label` | `ip addr add 192.0.2.1/24 dev d0 metric 100 proto 5` | `ip addr change 192.0.2.1/24 dev d0 scope host label d0:x` | `addr 2/24 f=0x0 s=254 2=c0000201 3="d0:x" 1=c0000201` |
| `aw6-replace-noprefixroute` | `ip addr add 192.0.2.1/24 dev d0` | `ip addr replace 192.0.2.1/24 dev d0 noprefixroute` | `… 8=00020000 …` |
| `aw6-replace-brd` | the same | `ip addr replace 192.0.2.1/24 dev d0 broadcast 192.0.2.254` | `… 4=c00002fe …` |

Each is rc 0, and each readback (`ip -d address show dev d0`) is

```
    inet 192.0.2.1/24 scope global d0
       valid_lft forever preferred_lft forever
```

The first row had metric 100 and proto 5 before the change; after it, neither is shown, so both are 0. The scope is
still global, there is no `d0:x` label, no `noprefixroute` and no `brd`.

## Expected vs actual

- **Expected:** the request's scope, label, broadcast and flags applied, or refused with an extack ("ipv4: only
  metric, proto and lifetimes can be changed"). An omitted metric or proto left as it was.
- **Actual:** acked, the four fields kept from the old address, metric and proto reset to 0.

## Possible fixes (kernel side, not proposed upstream)

1. Apply scope, label, broadcast and the writable flags in the replace branch, as IPv6 does for its flags.
2. Or refuse a replace whose scope, label, broadcast or flags differ from the existing address, with an extack.
3. Either way, update metric and proto only when the request carries `IFA_RT_PRIORITY` / `IFA_PROTO`.
