# AC20: vlan and mpls index `action_names[]` with an unchecked action

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC20.

## The bug

`print_vlan()` and `print_mpls()` use `action_names[parm->v_action]` / `[parm->m_action]` as received. A value
past the table reads out of bounds; 0 is a NULL entry.

Fix: check the value against `ARRAY_SIZE(action_names)` and for a NULL entry; print `Unknown vlan action N`
/ `Unknown mpls action N` and return -1. 2 file(s), +10/-0. `Fixes:` 4654173e9083 (2016, vlan) and fb57b0920f06 (2019, mpls).

Patch: `0001-tc-vlan-mpls-check-the-action-before-indexing-its-na.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock, crafted record read with `tc monitor file`: vlan action 9 -> SIGSEGV rc 139 (ASan: global-buffer-overflow m_vlan.c:250); mpls action 9 prints `mpls  eth pipe` (a neighbouring string; ASan: global-buffer-overflow m_mpls.c:234); 0x7fffffff -> SIGSEGV for both; 0 -> `(null)`.
- Patched (plain and ASan): `Unknown vlan action 9` etc., `Error printing action`, rc 0, no ASan report. Action 1 (pop) prints as before.
- checkpatch: clean (no-tree mode did not flag the two `Fixes:` ids).

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none for kernel messages
- Related: AC21 (touches the line just above in both files; the two patches still apply together), AC35, AC30.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a string table indexed with a value taken from a message, with no bound check.

Search: every `const char *name[] = {` table (`git grep -hoE '^(static )?(const )?char ?\* ?(const )?[a-zA-Z_0-9]+(\[[^]]*\]) ?(__maybe_unused)? = '`, 69 names), then `git grep -nE '\bNAME\[[^]]*\]'` for each, dropping loop indexes; also `git grep -nE '\[(rta_getattr|mnl_attr_get)_[a-z0-9]+\(' origin/main -- '*.c'`. about 35 lookup sites read.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_vlan.c:250, m_mpls.c:234 | this patch | ran (crafted) |
| tc/m_vlan.c:180-193, m_mpls.c:70 | different semantics: index set by the parser | by reading |
| tc/m_pedit.c:732 `pedit_htype_str` | already guarded (`ARRAY_SIZE`) | by reading |
| ip/iplink_amt.c:142 `modename[rta_getattr_u32(tb[IFLA_AMT_MODE])]` (two entries) | SAME BUG, another tool | by reading |
| tipc/nametable.c:64 `scope[mnl_attr_get_u32(...)]` (four entries) | SAME BUG, another tool | by reading |
| dcb/dcb_apptrust.c:69, 110, 203 `selector_names[selector]` | different semantics: a u8 index into a 256-entry table; an unknown selector is a NULL string | by reading |
| bridge/link.c:76, 104; ip/ipaddress.c:137, 187, 900; iplink_bond_slave.c:43, 66, 164; iplink_bridge.c:33; iplink_bridge_slave.c:76; iplink_can.c:638; iplink_netkit.c:158-176; iplink_ovpn.c:26; ipmptcp.c:523; ipnetconf.c:118; iproute_lwtunnel.c:146, 332, 422; netshaper.c:163, 181; rdma/sys.c:36; dcb/dcb_app.c:426 | already guarded | by reading |

Result: none in tc. Follow-up: ip/iplink_amt.c:142, tipc/nametable.c:64.

Unsent.
