# AC63: bpf prints OPS_LEN instructions whatever the OPS payload holds

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC63.

## The bug

`bpf_print_ops()` (lib/bpf_legacy.c) prints `len` `struct sock_filter`s from OPS with no check
against its length; the action (m_bpf.c) and the filter (f_bpf.c) both call it. The kernel sends
exactly OPS_LEN instructions, so only a crafted message reaches it.

Fix: return when `RTA_PAYLOAD(bpf_ops) < len * sizeof(*ops)`. +1/-1.
`Fixes: 1d129d191a3a` (2015, the commit that moved the code to its own file).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-bpf-check-the-bytecode-attribute-s-length-before-pri.patch`.

- [x] Crafted records via `tc monitor file`, action and filter: OPS_LEN 5 over one instruction. Stock prints
      `'5,6 0 0 4294967295,16705 65 65 1094795585,...'` (four instructions from the previous record). rc 0.
- [x] Patched (ASan): no bytecode printed for those; a matching count prints as before (crafted, live action,
      live `filter ... bpf bytecode`, text and `-j`).
- [x] ASan reports nothing on stock, for the reason given in AC40 (stack buffer in `rtnl_from_file`).
- [x] Regression: live readbacks of all six kinds, text and `-j`, identical to stock.
- [x] checkpatch: clean. Builds with no new warnings.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none for anything the kernel sends
- Related: AC64. m_bpf.c and f_bpf.c are the only callers.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a count from one attribute used to walk another attribute's payload with no comparison of the two

Search: `git grep -n -E 'nkeys|->num_tc|qopt->bands|_LEN\]\)' origin/main -- tc lib ip bridge`; `git grep -n 'bpf_print_ops' origin/main`; `git grep -n -E 'memcpy\([^,]+, RTA_DATA' origin/main -- ':!include'`

| Site | Verdict | How checked |
|---|---|---|
| lib/bpf_legacy.c:346 | this patch; both callers (tc/m_bpf.c:177, tc/f_bpf.c:238) go through it | - |
| tc/m_pedit.c:808 (`sel->nkeys`) | same shape, fixed by AC40 | - |
| tc/f_u32.c:1336 (`sel->nkeys`, and `pf->kcnts[i]` under -s) | SAME BUG; L5 in iproute2-tc-filter.md, not drafted | by reading |
| ip/ipseg6.c:61-71 (SECRETLEN bytes copied out of SECRET) | SAME BUG (bounded at 63, not by SECRET's payload; no presence test either) | by reading |
| tc/em_nbyte.c:110 (`nb->len`) | already guarded | by reading |
| tc/q_mqprio.c:336, q_taprio.c:572 (`num_tc`), q_prio.c, q_multiq.c (`bands`) | fixed-size arrays inside the struct; mqprio/taprio lengths are tc-sched Q54 | Q54 subject read |
| ip/ipl2tp.c:361 (L2SPEC_LEN), ip/ipmacsec.c ICV_LEN | different semantics: printed, not used as a count | by reading |

Result: follow-up: tc/f_u32.c:1336 (known as L5), ip/ipseg6.c:61-71 (another tool)

Unsent.
