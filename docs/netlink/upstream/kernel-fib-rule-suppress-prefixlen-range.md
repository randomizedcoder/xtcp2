# Kernel: suppress_prefixlength past the address width is accepted (KR4)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-17, in workbench breadth wave W14, by the bug-class sweep in
[iproute2-rule-write.md](iproute2-rule-write.md). It is the kernel half of IR10.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rulex/`, and their requests are pinned by
`TestWsRulexCorpus`.

## Summary

FRA_SUPPRESS_PREFIXLEN is any u32. Past 32 (IPv4) or 128 (IPv6) it suppresses every lookup result, the same as
32/128, and reads back as given.

## Code (v7.4-rc4)

`fib_nl2rule` (net/core/fib_rules.c:642-645) stores `nla_get_u32(tb[FRA_SUPPRESS_PREFIXLEN])`; the policy is
`NLA_U32`. `fib4_rule_suppress` (net/ipv4/fib_rules.c:163) suppresses when `result->prefixlen <=
rule->suppress_prefixlen`; `fib6_rule_suppress` (net/ipv6/fib6_rules.c:298) the same.

## Seen live

- **`rulex/ir10-suppl-200`:** `… table 10 sup_pl 200`. Sent `14=c8000000`, rc 0, readback
  `suppress_prefixlength 200`.
- **`rulex/ir10-suppl-200-v6`:** the same on IPv6.

## Expected vs actual

- **Expected:** EINVAL above the family's address width.
- **Actual:** accepted.

## Possible fix (not proposed upstream)

Bound it in each family's `configure` by `ops->addr_size * 8`. Low: the effect equals the bound.
