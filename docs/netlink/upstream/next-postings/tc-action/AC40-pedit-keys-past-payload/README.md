# AC40: pedit prints `nkeys` keys whatever the PARMS payload holds

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC40.

## The bug

`print_pedit()` casts PARMS or PARMS_EX to `struct tc_pedit_sel` with no length check and walks
`sel->nkeys` keys. A short attribute, or one with fewer keys than nkeys, prints the bytes after it.
The kernel always dumps nkeys keys, so only a crafted message reaches it.

Fix: check the payload holds the struct and nkeys keys, else `Truncated pedit parameters` and -1.
+9/-0. No `Fixes:` (the cast is from the 2005 import).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-pedit-check-the-parameters-length-before-printing.patch`.

- [x] Crafted records via `tc monitor file`. Stock: PARMS with nkeys 5 and one key prints keys #1-#4 from the
      previous record (`at 1094795585: val 41414141`); an 8-byte PARMS prints `keys 65` and 65 such keys. rc 0.
- [x] Patched (plain and ASan): both, and PARMS_EX with nkeys 5, print `Truncated pedit parameters`,
      `Error printing action`; rc 0 (monitor ignores the printer's result).
- [x] ASan reports nothing on stock: `rtnl_from_file()` reads into a 16K stack buffer, so the over-read
      stays inside it. With a live socket the buffer is heap; not tried.
- [x] Regression: live readbacks of all six kinds, text and `-j`, identical to stock.
- [x] checkpatch: clean. Builds with no new warnings.

## Assessment

- Size: S
- Repro: crafted message
- Output change: none for anything the kernel sends
- Related: AC45 (KEYS_EX children), AC41 (nkeys 0).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a PARMS attribute cast to its struct with no length check (here followed by a walk of `nkeys` keys)

Search: `git grep -n -E 'RTA_(DATA|PAYLOAD)\(tb\[TCA_[A-Z_0-9]*(PARMS|PARMS_EX|TBF)\]\)' origin/main -- tc`; `git grep -n -E 'nkeys|->num_tc|qopt->bands|_LEN\]\)' origin/main -- tc lib ip bridge`

| Site | Verdict | How checked |
|---|---|---|
| tc/m_bpf.c:171, m_ct.c:508, m_gate.c:467, m_ife.c:235, m_tunnel_key.c:706 | SAME BUG (the cast; no walk). In no drafted patch | ran: 8-byte PARMS via `tc monitor file` on stock prints e.g. `bpf default-action 1094795585`, `ref 1094795585` (0x41414141 from the previous record) |
| tc/m_gact.c:179 | SAME BUG; L28 in iproute2-tc-filter.md, not drafted | ran, same record: `gact action 1094795585` |
| vlan, mpls, csum, nat, simple, connmark, ctinfo, sample, skbmod | same bug, fixed by AC21 | AC21 patch read |
| mirred, skbedit, police | same bug, fixed by AC17 (police already guarded) | AC17 patch read |
| tc/f_u32.c:1256, 1336 (`sel->nkeys` keys past TCA_U32_SEL) | SAME BUG, the walk; L5 in iproute2-tc-filter.md, not drafted | by reading |
| tc/em_nbyte.c:110; q_cbs, q_htb, q_etf, q_gred, q_red, q_choke, q_tbf, q_sfb PARMS | already guarded | by reading |
| lib/bpf_legacy.c:346 (OPS_LEN instructions) | same shape, fixed by AC63 | - |

Result: follow-up: the five printers above belong with AC21 ("nine printers", in the AC01-AC39 set), same fix shape. Not widened here so that AC40 stays one pedit fix and the two sets do not both take them. A tested diff (+10/-5; stock vs patched plain and ASan with the crafted records; live readbacks text and `-j` identical) is at `/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/8f828a6f-94b0-49d6-928e-74962bbb00a2/scratchpad/tc-actB-work/sib-parms-five.diff` (scratch; it only adds `|| RTA_PAYLOAD(tb[..._PARMS]) < sizeof(*parm)` to each printer's existing missing-parameters test). It touches lines next to AC58 (m_ct.c) and AC59 (m_gate.c). Also follow-up: gact (L28), f_u32 (L5).

Unsent.
