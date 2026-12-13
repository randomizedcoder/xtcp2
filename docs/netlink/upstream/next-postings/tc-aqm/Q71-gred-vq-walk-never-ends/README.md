# Q71: a gred VQ entry with `rta_len` 0 makes tc loop forever

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q71.

## The bug

`gred_parse_vqs()` (tc/q_gred.c:301-313) walks `TCA_GRED_VQ_LIST` by hand:
`offset += RTA_LENGTH(RTA_PAYLOAD(entry))`, which is the entry's `rta_len`,
with no `RTA_OK()` check. `rta_len` 0 never advances (endless
"Failed to parse Virtual Queue entry" on stderr); 1-3 advances by 1-3 bytes
and reads misaligned headers. The kernel never sends this.

Fix: test `RTA_OK(entry, rem - offset)` at the top of the loop, report and
`break`. +5/-0. `Fixes: fdaff63c6a4e` (2018).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-gred-stop-the-virtual-queue-walk-at-a-malformed-e.patch`.

- [x] Crafted gred message, VQ list = good entry, `rta_len` 0 header, good
      entry; `tc -s monitor file`. Stock (plain and ASAN): prints the two
      stderr lines without end (killed by `timeout 5`/`head`).
- [x] Second message, list ending in a 2-byte `rta_len`: stock also loops;
      UBSAN reports misaligned `struct rtattr` access.
- [x] Patched (plain and ASAN), both messages: one `!!!Deficit` line (from
      `parse_rtattr`), `ERROR: Malformed Virtual Queue list`, the qdisc
      prints, rc 0, no sanitizer report.
- [x] Regression: well-formed crafted message as stock; live output of 15
      qdisc setups identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none (a new stderr line for the bad list only)
- Related: Q88 changes the `parse_rtattr` call two lines below (rebase
  needed if both go in). Q67-Q70, Q72 are in the same file.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a hand-written walk over a list of attributes that advances by a length from the message without `RTA_OK()`

Search: `git grep -nE 'RTA_DATA\(\w+\) *\+ *\w+|\+= *(RTA_ALIGN|NLA_ALIGN|RTA_LENGTH)\('`; `git grep -nE 'while \((rem|len|remaining|alen|l)\b[^)]*\)|for \(.*(rem|len) *> *0'`; `git grep -c RTA_NEXT`

| Site | Verdict | How checked |
|---|---|---|
| tc/q_gred.c:301-312 | SAME BUG | in the patch |
| tc/q_ets.c:232-234, 261-263 | SAME BUG | by reading; drafted as Q64 |
| tc/f_flower.c:2686-2696 (`while (rem)`, step `data_len + 20`) | SAME BUG | by reading; drafted as FL10 |
| tc/m_tunnel_key.c:571-581 | SAME BUG | by reading; drafted as AC46 |
| ip/iproute_lwtunnel.c:617-626 (`lwtunnel_print_geneve_opts`) | SAME BUG | by reading; P12 in iproute2-print-json-bugs.md, no drafted patch found |
| the 19 files that walk with `RTA_OK()`/`RTA_NEXT()` (bridge, ip, lib, misc/ss, tc/m_gate, m_pedit, q_mqprio, q_taprio, f_flower) | already guarded | grep: every file has as many `RTA_OK` as `RTA_NEXT` |
| ip/iproute.c:163,703, misc/ss.c:1928,3119,3265,3274 | different: fixed-size records, bounded by `len` | by reading |

Result: follow-up: ip/iproute_lwtunnel.c:617 (another tool, needs a different fix). Not widened; the other tc sites have their own drafts.

Unsent.
