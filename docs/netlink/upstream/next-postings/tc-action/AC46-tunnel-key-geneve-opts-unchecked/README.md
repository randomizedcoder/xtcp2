# AC46: tunnel_key geneve options: missing child is a NULL read, odd DATA walks off the list

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC46.

## The bug

`tunnel_key_print_geneve_options()` reads CLASS, TYPE and DATA untested, then steps
`data_len + 20` bytes with `while (rem)`. A missing child is `rta_getattr_*(NULL)`; a DATA length
that is not a multiple of 4 leaves the walk unaligned and `rem` can go negative.
The kernel puts all three and wants DATA in multiples of 4, so only a crafted message reaches it.

Fix: break when a child is missing, step by `RTA_ALIGN(data_len)`, loop `while (rem > 0)`.
+7/-3. `Fixes: 6217917a3826` (2018).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-tunnel_key-check-the-geneve-option-attributes-bef.patch`.

- [x] Crafted records via `tc monitor file`. Stock ASan: SEGV for no CLASS, no TYPE, no DATA
      (`m_tunnel_key.c:572-575`); 3-byte and 5-byte DATA give misaligned `struct rtattr` reports in
      `parse_rtattr`, `!!!Deficit 3, rta_len=0`, then a NULL read. rc 1.
- [x] Patched ASan: missing child prints `geneve_opts` with no option; odd DATA prints
      `0102:80:008800,0102:80:00400076` and `0102:80:0088000000`. No reports, rc 0.
- [x] Regression: two well-formed options (crafted and live `geneve_opts A,B`) print as before; live text and `-j`
      readbacks of all six kinds identical to stock.
- [x] checkpatch: clean. Builds with no new warnings.

## Assessment

- Size: S
- Repro: crafted message
- Output change: none for anything the kernel sends
- Related: AC47 (vxlan, erspan). Not fixed: `parse_rtattr` runs over everything left, so an option missing TYPE can
  still borrow a later one's. f_flower has a similar walk; not looked at.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: the geneve option walk: CLASS/TYPE/DATA read with no presence test, stepped by `data_len + 20` with `while (rem)`

Search: `git grep -n -E 'while \((rem|len|remaining)\)|rem -= |offset \+= .*len' origin/main -- ':!include'`; `git grep -n 'hexstring_n2a(' origin/main`; presence scan `/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/8f828a6f-94b0-49d6-928e-74962bbb00a2/scratchpad/tc-actB-work/sib-null.py` (every `rta_getattr_*()`, `RTA_DATA()`, `RTA_PAYLOAD()` of `x[NAME]` with no test of `x[NAME]` in the 60 lines before it; tc: 36 hits, ip/bridge/lib/misc/genl: 81)

| Site | Verdict | How checked |
|---|---|---|
| tc/m_tunnel_key.c:571-580 | this patch | - |
| tc/f_flower.c:2686-2695 (flower_print_geneve_opts, a copy) | same bug, fixed by tc-flower FL10 with the same three changes | FL10 patch read |
| ip/iproute_lwtunnel.c:617-625 (lwtunnel_print_geneve_opts, a copy) | SAME BUG, not drafted | ran: `ip monitor file` with a crafted RTM_NEWROUTE on stock ASan: no TYPE is `load of null pointer of type '__u8'` and SEGV; a 3-byte DATA is `misaligned address ... struct rtattr` in parse_rtattr and rc 1 (`/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/8f828a6f-94b0-49d6-928e-74962bbb00a2/scratchpad/tc-actB-work/sib-lwt.py`) |
| tc/q_gred.c:313 (`offset += len`) | different semantics: write side | by reading |

Result: follow-up: ip/iproute_lwtunnel.c:617-625 (another tool, `ip`; same fix shape as this patch and FL10). Exactly three copies of this walk exist

Unsent.
