# Kernel: an IPv6 rule accepts FRA_FLOW (realms) and drops it (KR5)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-17, in workbench breadth wave W14, by the bug-class sweep in
[iproute2-rule-write.md](iproute2-rule-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rulex/`, and their requests are pinned by
`TestWsRulexCorpus`.

## Summary

FRA_FLOW (`realms`) is an IPv4 rule attribute (`tclassid`). An IPv6 rule with it is acked, and the realm is
gone from the readback.

## Code (v7.4-rc4)

FRA_FLOW is in the shared `fib_rule_policy` (net/core/fib_rules.c:855, `NLA_U32`). Only
`fib4_rule_configure` reads it (net/ipv4/fib_rules.c:334-337). `fib6_rule_configure`
(net/ipv6/fib6_rules.c:426-) never looks at it and doesn't refuse it.

## Seen live

- **`rulex/kr5-v6-realms`:** `ip -6 rule add from 2001:db8:2::/64 pref 100 realms 5 table 10`. Sent
  `11=05000000`, rc 0. Readback `100: from 2001:db8:2::/64 lookup 10 proto unspec`: no `realms`.
- **`rulex/ir2-r`** (IPv4 control): `realms 5` reads back.

## Expected vs actual

- **Expected:** EOPNOTSUPP or EINVAL with an extack ("realms are IPv4 only"), as IPv6 routes do for `tos`.
- **Actual:** silently dropped. Like IPv6 routes' `realm` (K11's extra in
  [kernel-ipv6-route-nat-type-unicast.md](kernel-ipv6-route-nat-type-unicast.md)).

## Possible fix (not proposed upstream)

In `fib6_rule_configure`: `if (tb[FRA_FLOW]) { NL_SET_ERR_MSG_ATTR(extack, tb[FRA_FLOW], "Realms are not
supported for IPv6 rules"); goto errout; }`.
