# AC45: a pedit KEY_EX with no HTYPE or CMD is a NULL dereference

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC45.

## The bug

`pedit_keys_ex_getattr()` calls `rta_getattr_u16()` on `tb[TCA_PEDIT_KEY_EX_HTYPE]` and `..._CMD`
without testing them. The kernel always puts both, so only a crafted message reaches it.

Fix: return -1 when either is missing; `print_pedit()` already prints `Netlink error` for that.
+3/-0. `Fixes: 7c71a40cbd31` (2017).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-pedit-check-that-an-extended-key-has-its-type-and.patch`.

- [x] Crafted records via `tc monitor file`. Stock ASan: `load of null pointer of type '__u16'` then SEGV in
      `pedit_keys_ex_getattr m_pedit.c:581` (no HTYPE) and `:582` (no CMD).
- [x] Patched ASan: `Netlink error`, `Error printing action`, no report. A complete KEY_EX prints as before.
- [x] Regression: live readbacks of all six kinds, text and `-j`, identical to stock.
- [x] checkpatch: clean. Builds with no new warnings.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none
- Related: AC40 (same printer).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an attribute read after parse_rtattr_nested() with no test that it is present (NULL dereference)

Search: presence scan `/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/8f828a6f-94b0-49d6-928e-74962bbb00a2/scratchpad/tc-actB-work/sib-null.py` (every `rta_getattr_*()`, `RTA_DATA()`, `RTA_PAYLOAD()` of `x[NAME]` with no test of `x[NAME]` in the 60 lines before it; tc: 36 hits, ip/bridge/lib/misc/genl: 81)

| Site | Verdict | How checked |
|---|---|---|
| tc/m_pedit.c:581, 582 | this patch (the only two hits in m_pedit.c) | - |
| tc/m_tunnel_key.c:573-640 (9 hits) | same bug, fixed by AC46, AC47 | - |
| tc/m_ct.c:417-429 (3 hits) | same bug, fixed by AC54 | - |
| tc/m_action.c:485 (TCA_FCNT) | same bug, fixed by AC05 | AC05 patch read |
| tc/q_gred.c:436 (TCA_GRED_DPS) | same bug, fixed by tc-aqm Q67 | Q67 subject read |
| tc/f_flower.c:2688-2793 (13 hits) | same bug; geneve fixed by tc-flower FL10, the rest with that set (see AC47) | FL10 patch read |
| tc/em_ipt.c:181, 185, 190 (NFPROTO, MATCH_NAME, MATCH_DATA) | SAME BUG, not drafted | by reading |
| tc/tc_qdisc.c:308, 311 (TCA_KIND) | already guarded (tested earlier in the function, outside the scan window) | by reading |
| ip/, bridge/, misc/ (81 hits: ip/ipaddress.c 19, ip/ipmacsec.c 17, misc/ss.c 10, ip/iproute_lwtunnel.c 9, ...) | tree-wide idiom, not examined one by one except lwtunnel (see AC46, AC47) | scan only |

Result: none to widen in the actions (every action hit is in a drafted patch). Follow-up: tc/em_ipt.c:181-191. Outside tc: tree-wide (81 scan hits): separate cleanup

Unsent.
