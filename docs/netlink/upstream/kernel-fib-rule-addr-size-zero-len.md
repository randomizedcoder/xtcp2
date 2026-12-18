# Kernel: FRA_SRC/FRA_DST size is checked only for a non-zero prefix length (KR2)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-17, in workbench breadth wave W14, by the bug-class sweep in
[iproute2-rule-write.md](iproute2-rule-write.md). It is the kernel half of IR4.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rulex/`, and their requests are pinned by
`TestWsRulexCorpus`.

## Summary

`fib_nl2rule` checks FRA_SRC's (FRA_DST's) length against the family's address size only when `src_len`
(`dst_len`) is non-zero. At /0 an attribute of any size is accepted and ignored. ip without `-6` sends an
IPv6 `from ::/0` in an IPv4 rule (IR4), which the kernel stores as an IPv4 match-all.

## Code (v7.4-rc4)

`fib_nl2rule` (net/core/fib_rules.c:579-593): `if (frh->src_len) if (!tb[FRA_SRC] || frh->src_len >
(ops->addr_size * 8) || nla_len(tb[FRA_SRC]) != ops->addr_size) { NL_SET_ERR_MSG(extack, "Invalid source
address"); …`, and the same for FRA_DST. The policy has no length for either attribute.
`fib4_rule_configure` reads FRA_SRC only when `frh->src_len` is set.

## Seen live

- **`rulex/ir4-from-v6-zero`:** `ip rule add from ::/0 pref 100 table 10`. Sent family 2, `sl=0`,
  `2[16]` (16 bytes). rc 0, readback `100: from all lookup 10`.
- **`rulex/ir4-from-v6-nofamily`** (the contrast): `from 2001:db8:2::/64`, `sl=64`, the same 16 bytes.
  rc 2, `Error: Invalid source address.`

## Expected vs actual

- **Expected:** a present FRA_SRC/FRA_DST of the wrong size refused whatever the prefix length, as the /64 one
  is.
- **Actual:** accepted and dropped at /0.

## Possible fix (not proposed upstream)

Check `nla_len(tb[FRA_SRC]) != ops->addr_size` whenever the attribute is present, outside the `src_len` test.
Low: the stored rule is what a /0 means anyway.
