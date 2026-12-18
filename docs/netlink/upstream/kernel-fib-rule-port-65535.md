# Kernel: port 65535 can't be matched by a fib rule (KR8)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-17, mid-task in workbench breadth wave W14, while reading `fib_nl2rule_port_mask` for IR11 in
[iproute2-rule-write.md](iproute2-rule-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rulex/`, and their requests are pinned by
`TestWsRulexCorpus`.

## Summary

`fib_rule_port_range_valid` requires `end < 0xffff`. A `sport` or `dport` of 65535, or a range ending
there, is refused as "Invalid dport range", so no rule can match the highest port. 65534 is accepted.

## Code (v7.4-rc4)

include/net/fib_rules.h:171-175: `return a->start != 0 && a->end != 0 && a->end < 0xffff && a->start <=
a->end;`. `nla_get_port_range` (net/core/fib_rules.c:238-) refuses a range that fails it. The bound dates from
`bfff4862653b` ("net: fib_rules: support for match on ip_proto, sport and dport", 2018-02-28). Nothing in that
commit or the uapi header says why 0xffff is excluded; `start != 0` is the "unset" marker, and 0xffff isn't
used as one.

## Seen live

- **`rulex/kr8-dport-65534`:** `ip rule add pref 100 table 10 ipproto tcp dport 65534`. Sent
  `24=fefffeff`, rc 0, readback `dport 65534`.
- **`rulex/kr8-dport-65535`:** `… dport 65535`. Sent `24=ffffffff`, rc 2, `Error: Invalid dport range.`

## Expected vs actual

- **Expected:** 65535 is a valid port and is accepted.
- **Actual:** refused.

## Possible fix (not proposed upstream)

`a->end <= 0xffff` (always true for a u16, so drop the term). Check the selftests
(tools/testing/selftests/net/fib_rule_tests.sh) for a case that relies on the refusal first.
