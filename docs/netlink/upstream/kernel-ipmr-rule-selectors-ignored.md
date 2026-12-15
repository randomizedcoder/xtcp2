# Kernel: ipmr and ip6mr rules accept selectors they ignore (MU2)

**Status:** question drafted ([q1](kernel-postings/q1-ipmr-rule-selectors/), 2026-12-15), held — not submitted to netdev.

**Found:** 2026-12-09, in workbench breadth wave W2 (the mrule capture family). The id is MU2 in
`iproute2-mroute-mrule.md`.

**Code checked:** linux v7.4-rc4. **Seen live:** workbench kernel 7.3.1, ip 7.2.0.

## Summary

A multicast routing rule (`RTNL_FAMILY_IPMR`, `RTNL_FAMILY_IP6MR`) accepts `tos` (and, through raw netlink, a
source or destination prefix) and silently throws it away. The stored rule matches everything. Two rules that
differ only in those fields compare equal, so the second add is EEXIST, and a delete naming one deletes the other.

## Code (v7.4-rc4)

- `ipmr_rule_configure` (net/ipv4/ipmr.c:207-212) returns 0 without looking at `frh->src_len`, `frh->dst_len`,
  `frh->tos`, `FRA_SRC` or `FRA_DST`.
- `ipmr_rule_match` (ipmr.c:202-205) returns 1: the selectors would play no part even if they were stored.
- `ipmr_rule_compare` (ipmr.c:214-218) returns 1, so `fib_nl_newrule`'s duplicate check and `fib_nl_delrule`'s
  lookup treat every ipmr rule with the same generic fields (pref, table, iif, oif, mark...) as the same rule.
- `ipmr_rule_fill` (ipmr.c:220-227) reports `src_len`, `dst_len` and `tos` as 0.
- ip6mr is the same (net/ipv6/ip6mr.c:189-205 and its fill).
- The IPv4 and IPv6 unicast rule ops (`fib4_rule_configure`, `fib6_rule_configure`) store and match these
  fields, and refuse what they can't honour. The multicast ops should refuse them with an extack rather than
  accept and drop them.

## Trigger

In a fresh network namespace:

```
ip mrule add tos 0x10 table 13 pref 400     # rc 0
ip mrule show                               # "400:	from all lookup 13" - no tos
ip mrule add tos 0x08 table 13 pref 400     # RTNETLINK answers: File exists, rc 2
```

ip refuses `from`/`to` for mrule before sending (MU1 in `iproute2-mroute-mrule.md`), so ip can only reach this
through `tos`. A raw RTM_NEWRULE with FRA_SRC behaves the same, per the code above. That was not run.

## Pinning rows

- `mrule/tos-ignored`: rc 0, and the readback shows no tos.
- `mrule/dup-tos`: EEXIST for a rule that differs only in tos.

## goip

goip sends what ip sends and prints the kernel's reply. It matches ip, and this is not goip's to fix.
