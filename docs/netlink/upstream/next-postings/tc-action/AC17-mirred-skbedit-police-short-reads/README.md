# AC17: mirred, skbedit and police read attributes without checking their length

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC17.

## The bug

`print_mirred()` and `print_skbedit()` cast PARMS to the struct and read BLOCKID (u32) and FLAGS (u64) with
no length check; `print_police()` reads AVRATE the same way. A short attribute is read past its end.

Fix: treat a short PARMS as missing; skip a short BLOCKID, FLAGS or AVRATE. 3 file(s), +10/-5.

Patch: `0001-tc-mirred-skbedit-police-check-lengths-before-readin.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock, crafted record read with `tc monitor file`: an 8-byte mirred PARMS prints `mirred (unknown to device *) pass / index 7 ref 0 bind 0` from the bytes after it; a 1-byte BLOCKID prints `to blockid 1`; a 1-byte AVRATE prints `avrate 8bit`. ASan reports nothing: the reads stay inside the 16K receive buffer.
- Patched (plain and ASan): `Missing mirred parameters` / `Missing skbedit parameters`; the short BLOCKID falls back to `to device *`; the short AVRATE and FLAGS are not printed.
- Regression: live `-s actions ls` of mirred (incl. `redirect blockid 22`), skbedit (incl. `inheritdsfield`) and police byte-identical to stock.
- Not run live: avrate (the kernel refused it here).
- checkpatch: clean. No `Fixes:`: five lines of five origins, three of them import era.

## Assessment

- Size: S
- Repro: crafted message
- Output change: none for kernel messages
- Related: AC21 (the same check for the other nine printers; split so neither patch needs the other), AC18, AC14 (adjacent line in m_police.c: the two patches conflict textually on the AVRATE line).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an attribute's payload is read as a struct or a fixed-width integer with no length check.

Search: a script over every `.c` (`x = RTA_DATA(attr)` with no `RTA_PAYLOAD(attr)` in the function up to eight lines later): 148 sites in 45 files (tc 55, ip 63, misc 19, bridge 8); `git grep -nE 'rta_getattr_(u|s|be)[0-9]+\(' origin/main -- '*.c'` (1123 calls, none of which checks the length itself). All tc/m_*.c hits were read.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_mirred.c:316, 330; m_skbedit.c:199, 235; m_police.c:318 | this patch | ran (crafted) |
| PARMS in gact, vlan, mpls, csum, nat, simple, connmark, ctinfo, sample, skbmod, tunnel_key, ife, ct, gate, bpf | SAME BUG, drafted: AC21 (widened today to all fifteen) | cross-reference; ran |
| tc/m_pedit.c:767, 771 | SAME BUG, drafted: AC40 | cross-reference |
| `struct tcf_t *tm = RTA_DATA(tb[..._TM])` in 18 action printers | SAME BUG, 18 sites, one line each | by reading |
| tc/m_action.c:161, 414 (`nla_bitfield32`), 553 (`TCA_ROOT_COUNT`) | SAME BUG, no drafted patch (L28 in the filter write-up) | by reading |
| tc/m_ct.c:483-485 | drafted: AC56 | cross-reference |
| tc/q_mqprio.c:358, 367; q_netem.c:717, 719; q_taprio.c:570; f_flower.c:2634 | not mine to classify (tc-sched, tc-aqm, tc-flower sets) | - |

Result: none added here (mirred, skbedit and police have no further unchecked read except their TM). Follow-up: the TM attribute in 18 action printers (tree-wide within tc/m_*.c: separate cleanup, e.g. one check in a helper), and tc/m_action.c:161, 414, 553. Outside the actions the idiom is tree-wide (148 struct casts, 1123 `rta_getattr_*` calls).

Unsent.
