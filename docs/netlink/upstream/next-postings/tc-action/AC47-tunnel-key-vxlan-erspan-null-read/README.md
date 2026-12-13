# AC47: tunnel_key vxlan GBP and erspan VER/INDEX/DIR/HWID read with no presence check

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC47.

## The bug

`tunnel_key_print_vxlan_options()` and `..._erspan_options()` pass untested table entries to
`rta_getattr_*()`. The kernel always puts them, so only a crafted message reaches it.

Fix: return (print no option) when a needed attribute is missing. +9/-0.
`Fixes: f72c3ad00f3b`, `668fd9b25d9e` (both 2020).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-tunnel_key-check-the-vxlan-and-erspan-option-attr.patch`.

- [x] Crafted records via `tc monitor file`. Stock ASan: SEGV on a NULL read for vxlan with no GBP, erspan with
      no VER, v1 with no INDEX, v2 with no DIR, v2 with no HWID. rc 1.
- [x] Patched ASan: each prints the action without the option line, no report, rc 0.
- [x] Regression: well-formed vxlan, erspan v1 and v2 print as before (crafted and live); live text and `-j`
      readbacks identical to stock.
- [x] checkpatch: clean. Builds with no new warnings.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none
- Related: AC46 (geneve), AC48 (what erspan prints).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a tunnel option nest (vxlan, erspan, ...) whose attributes are read with no presence test (NULL dereference)

Search: presence scan `/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/8f828a6f-94b0-49d6-928e-74962bbb00a2/scratchpad/tc-actB-work/sib-null.py` (every `rta_getattr_*()`, `RTA_DATA()`, `RTA_PAYLOAD()` of `x[NAME]` with no test of `x[NAME]` in the 60 lines before it; tc: 36 hits, ip/bridge/lib/misc/genl: 81); the three sister files read by hand

| Site | Verdict | How checked |
|---|---|---|
| tc/m_tunnel_key.c:611, 632-640 | this patch | - |
| tc/f_flower.c:2724 (vxlan GBP), 2744-2752 (erspan), 2776-2777 (gtp), 2792-2793 (pfcp) | SAME BUG, in no patch drafted on 2026-11-27 (FL10 is geneve only). The tc-flower sibling check is on it: its generator has `sib-vxlan-nogbp`, `sib-erspan-*`, `sib-gtp-*`, `sib-pfcp-noseid` records | by reading; not run here |
| ip/iproute_lwtunnel.c:650 (vxlan GBP), 670-678 (erspan VER, INDEX, DIR, HWID) | SAME BUG, not drafted | ran: `ip monitor file` with crafted RTM_NEWROUTE records on stock ASan: each of no GBP, no VER, ver 1 no INDEX, ver 2 no HWID is a null load and SEGV, rc 1 (`/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/8f828a6f-94b0-49d6-928e-74962bbb00a2/scratchpad/tc-actB-work/sib-lwt.py`) |
| tc/m_tunnel_key.c:655 tunnel_key_print_key_opt() and its callers | already guarded | by reading |

Result: follow-up: ip/iproute_lwtunnel.c:650, 670-678 (another tool); f_flower.c left to the tc-flower set (not widened here: other area's file, and it is being handled there)

Unsent.
