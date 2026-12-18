# Kernel: rule_exists ignores FIB_RULE_INVERT (KR3)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-17, in workbench breadth wave W14, by the bug-class sweep in
[iproute2-rule-write.md](iproute2-rule-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rulex/`, and their requests are pinned by
`TestWsRulexCorpus`.

## Summary

`rule_exists`, the NLM_F_EXCL duplicate check, compares every selector but `flags`. A rule and its inverse
(`not`) at the same pref, table and selectors count as the same rule, so the second add is EEXIST.
`rule_find`, used by delete, doesn't compare `flags` either (read from the code, not captured), so
`ip rule del not from X` can remove a `from X` rule.

## Code (v7.4-rc4)

- `rule_exists` (net/core/fib_rules.c:779-842) compares action, table, pref, the interface names, mark and
  mask, tun_id, l3mdev, the uid and port ranges and masks, ip_proto and proto, then calls `ops->compare`.
  No `r->flags != rule->flags`.
- `fib4_rule_compare` (net/ipv4/fib_rules.c:370-) and `fib6_rule_compare` compare the addresses, DSCP and
  realms, not `frh->flags`.
- `rule_find` (:439-) is the same for delete.

## Seen live

- **`rulex/kr3-dup`** (control): `ip rule add from 198.51.100.0/24 pref 100 table 10` twice. Second:
  rc 2, `RTNETLINK answers: File exists`.
- **`rulex/kr3-not-dup`:** the same rule first, then `ip rule add not from 198.51.100.0/24 pref 100
  table 10`. Sent `f=0x2`. rc 2, `RTNETLINK answers: File exists`; the readback holds only the first rule.

## Expected vs actual

- **Expected:** the inverted rule is a different rule and is added.
- **Actual:** EEXIST.

## Possible fix (not proposed upstream)

`if (r->flags != rule->flags) continue;` in `rule_exists`, and the same in `rule_find` when the request
carries flags. Low: two rules that between them match everything are rarely wanted at one pref.
