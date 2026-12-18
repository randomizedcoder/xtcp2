# Kernel: a fib rule's fwmark may have bits outside its mask (KR9)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-17, mid-task in workbench breadth wave W14, from the `ir7-mark-outside-mask` capture for IR7
in [iproute2-rule-write.md](iproute2-rule-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rulex/`, and their requests are pinned by
`TestWsRulexCorpus`.

## Summary

FRA_FWMARK and FRA_FWMASK are stored as given. A mark with bits outside the mask can never match those bits: the
rule matches as if they were 0, but reads back with them. The kernel refuses the same shape for the port masks
("Invalid port mask"), the DSCP mask ("Invalid DSCP mask") and the flow label ("Flow label and mask do not
match").

## Code (v7.4-rc4)

`fib_nl2rule` (net/core/fib_rules.c:620-630) stores `mark` and `mark_mask` with no check between them. The
match is `if ((rule->mark ^ fl->flowi_mark) & rule->mark_mask)` (:290). Compare `fib_nl2rule_port_mask`
(:541-566), `fib6_nl2rule_dscp_mask` and `fib6_nl2rule_flowlabel` (net/ipv6/fib6_rules.c), which refuse a
value outside its mask.

## Seen live

- **`rulex/ir7-mark-outside-mask`:** `ip rule add to 198.51.100.0/24 pref 100 table 10 fwmark 0x100/0xff`.
  Sent `10=00010000 16=ff000000`, rc 0, readback `fwmark 0x100/0xff`. The rule matches the marks whose low
  byte is 0, the same as `fwmark 0/0xff` (`rulex/ir7-mark0-mask`).
- **`rulex/ir11-dport-mask-bad`** (the contrast): `dport 81/0xf0`, rc 2, `Error: Invalid port mask.`

## Expected vs actual

- **Expected:** EINVAL, "Invalid fwmark mask", like the other masks.
- **Actual:** accepted; the rule prints a mark it can't match.

## Possible fix (not proposed upstream)

`if (tb[FRA_FWMASK] && (nlrule->mark & ~nlrule->mark_mask)) { NL_SET_ERR_MSG_ATTR(extack, tb[FRA_FWMASK],
"Invalid fwmark mask"); goto errout_free; }`. This is a behaviour change for an old attribute, so it may need to
stay a warning. iproute2's half is IR7's fix.
