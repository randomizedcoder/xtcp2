# Kernel: a fib rule's action isn't checked against FR_ACT_MAX (KR1)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-17, in workbench breadth wave W14, by the bug-class sweep in
[iproute2-rule-write.md](iproute2-rule-write.md). It is the kernel half of IR1 and IR3.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rulex/`, and their requests are pinned by
`TestWsRulexCorpus`.

## Summary

`fib_nl2rule` copies `frh->action` into the rule without a bound. An action past FR_ACT_MAX (8), or one of the
reserved FR_ACT_RES3/RES4 (4, 5), is acked and stored, and `ip rule show` prints it back. Neither family has a
case for it: every lookup the rule matches fails EINVAL on IPv4, and on IPv6 hits the blackhole entry. ip sends
such actions for the route types `anycast`, `multicast`, `throw`, `nat` and `xresolve` and for any number
up to 255 (IR1), and for the documented `nat` (IR3).

## Code (v7.4-rc4)

- `fib_nl2rule` (net/core/fib_rules.c:639): `nlrule->action = frh->action;`. The only action checks are
  GOTO's target (:653-661). There is no `action > FR_ACT_MAX` check anywhere in fib_rules.c.
- `fib4_rule_action` (net/ipv4/fib_rules.c:111-131): TO_TBL looks the table up; UNREACHABLE is ENETUNREACH,
  PROHIBIT EACCES; `case FR_ACT_BLACKHOLE: default: return -EINVAL;`.
- `__fib6_rule_action` (net/ipv6/fib6_rules.c:203-231): `default:` falls into the BLACKHOLE case,
  `err = -EINVAL; rt = net->ipv6.ip6_blk_hole_entry;`.

## Seen live

Each row adds `198.51.100.0/24 dev d0 table 10` (or `2001:db8:2::/64`), then the rule, then looks the
route up; the lookup's errno is in `netlink_route_get.pcap`.

| row | rule | sent action | rc | readback | lookup |
|---|---|---|---|---|---|
| `ir1-type-blackhole` | `to 198.51.100.0/24 pref 100 blackhole` | 6 | 0 | `blackhole` | EINVAL (intended) |
| `ir1-type-unreachable-v6` | IPv6 `unreachable` | 7 | 0 | `unreachable` | ENETUNREACH (intended) |
| `ir1-type-anycast` | `anycast` | 4 (RES3) | 0 | `anycast` | EINVAL |
| `ir1-type-throw` | `throw` | 9 | 0 | `throw` | EINVAL |
| `ir1-type-throw-v6` | IPv6 `throw` | 9 | 0 | `throw` | EINVAL |
| `ir3-nat` | `nat 192.0.2.1` | 10 | 0 | `lookup main masquerade` | EINVAL |
| `ir1-type-xresolve` | `xresolve` | 11 | 0 | `xresolve` | not looked up |
| `ir1-type-num-200`, `-255` | `type 200`, `type 255` | 200, 255 | 0 | `200`, `255` | not looked up |

## Expected vs actual

- **Expected:** EINVAL with an extack ("Invalid action") for an action the kernel can't run, as it already
  refuses a GOTO without a target.
- **Actual:** the rule is stored and behaves as an unannounced blackhole. A user who writes `throw` expecting
  the route-table meaning ("try the next rule") gets every matching packet dropped.

## Possible fix (not proposed upstream)

In `fib_nl2rule`: `if (frh->action > FR_ACT_MAX || frh->action == FR_ACT_RES3 || frh->action == FR_ACT_RES4)
{ NL_SET_ERR_MSG(extack, "Invalid action"); goto errout_free; }`. Existing rules with such actions can't be
created any more; any already present keep working as now. iproute2's half is IR1/IR3's fix.
