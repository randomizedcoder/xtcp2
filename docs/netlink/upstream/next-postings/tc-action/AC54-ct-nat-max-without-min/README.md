# AC54: ct nat: a range maximum with no minimum is a NULL dereference

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC54.

## The bug

`ct_print_nat()` does `memcmp(RTA_DATA(min), RTA_DATA(max), n)` after testing only the max, for
IPv4, IPv6 and the port. The kernel puts a max only with its min, so only a crafted message reaches it.

Fix: test the min as well in the three conditions. +3/-3. `Fixes: c8a494314c40` (2019).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-ct-check-the-nat-range-minimum-before-comparing-i.patch`.

- [x] Crafted records via `tc monitor file`. Stock ASan: SEGV in `ct_print_nat` at m_ct.c:417 (v4), :421 (v6),
      :429 (port). rc 1.
- [x] Patched ASan: `nat src`, `nat src`, `nat src addr 10.0.0.1`; no report, rc 0.
- [x] Regression: a full range (crafted and live `nat src addr A-B port P-Q`) prints as before.
- [x] Regression: live readbacks of all six kinds, text and `-j`, identical to stock.
- [x] checkpatch: clean. Builds with no new warnings.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none
- Related: AC57 (same function). Not addressed: the memcmp lengths (4, 16, 2) are not checked against the payloads,
  and equal IPv4 bounds still evaluate the IPv6 test (harmless once the min is tested).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: two attributes compared with memcmp() after testing only one of them

Search: `git grep -n -E 'memcmp\(.*RTA_DATA' origin/main -- ':!include/uapi'` (9 lines); presence scan `/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/8f828a6f-94b0-49d6-928e-74962bbb00a2/scratchpad/tc-actB-work/sib-null.py` (every `rta_getattr_*()`, `RTA_DATA()`, `RTA_PAYLOAD()` of `x[NAME]` with no test of `x[NAME]` in the 60 lines before it; tc: 36 hits, ip/bridge/lib/misc/genl: 81)

| Site | Verdict | How checked |
|---|---|---|
| tc/m_ct.c:417, 422, 429 | this patch (all three) | - |
| ip/ipaddress.c:1099 | already guarded (`!tb[IFLA_ADDRESS] ||` and equal lengths first) | by reading |
| ip/ipaddress.c:1625 | already guarded (IFA_LOCAL tested by the enclosing `if`) | by reading |
| ip/ipfou.c:262, 268 | already guarded; compares with a local buffer | by reading |
| ip/iproute.c:2302 rtattr_cmp() | already guarded (`!rta1 || !rta2 ||` and equal lengths) | by reading |
| misc/arpd.c:409 | different semantics: compared with a database record | by reading |

Result: none

Unsent.
