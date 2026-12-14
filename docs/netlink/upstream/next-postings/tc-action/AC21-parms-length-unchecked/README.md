# AC21: fifteen printers cast their PARMS with no length check; simple prints an unterminated string

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC21.

## The bug

gact, vlan, mpls, csum, nat, simple, connmark, ctinfo, sample, skbmod, tunnel_key, ife, ct, gate and bpf cast
`RTA_DATA(tb[..._PARMS])` to the struct without `RTA_PAYLOAD`; gact does the same with `TCA_GACT_PROB`. simple prints
`TCA_DEF_DATA` with `%s` and no NUL check.

Fix: treat a short PARMS, and a string with no NUL in its payload, as missing (the existing error paths; a short `TCA_GACT_PROB` prints the zero default, as an absent one does). 15 file(s), +34/-17.

Patch: `0001-tc-actions-check-the-parameter-length-before-printin.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock, crafted record read with `tc monitor file` with an 8-byte PARMS for each kind: every one prints fields from the bytes that follow, e.g. simple `index 7 ref 26984 bind 0` (26984 is "hi", the string after it). sample already refuses (its RATE is missing). ASan reports nothing: the reads stay inside the 16K receive buffer, so an unterminated `AAAA` printed as `Simple <AAAA>`.
- Patched (plain and ASan): `Missing <kind> parameters` (ctinfo: `[NULL ctinfo action parameters]`), `Missing simple string`; a well-formed simple record prints as before.
- The six added kinds (2026-11-28), 8-byte PARMS: stock prints the following bytes as fields (gact `action 6488092 ... ref 1145258561 bind 1145258561`, and the same for tunnel_key, ife, ct, gate, bpf); a 2-byte `TCA_GACT_PROB` prints `random type netrand 6488092`. Patched, plain and ASan: `Missing <kind> parameters` (ct: `[NULL ct parameters]`), and `random type none pass val 0`. Full-size records of the six print as on stock; live `actions ls` of tunnel_key, ife, ct, gate and bpf (text, `-j`, `-o`, `-br`, `-s -d`) byte-identical.
- Regression: live `actions ls` of 13 kinds in text, `-j`, `-o`, `-br`, `-s -d` and `filter show` byte-identical to stock.
- checkpatch: clean. No `Fixes:`: fifteen origins.

## Assessment

- Size: S
- Repro: crafted message
- Output change: none for kernel messages
- Related: AC17 (mirred, skbedit, police), AC20 (adjacent lines in m_vlan.c and m_mpls.c; the two apply together), AC27 (textual conflict in m_ctinfo.c: apply one, fix up the other), AC58 (same in m_ct.c, the line after the changed test). With AC17 (mirred, skbedit, police) and AC40 (pedit) every action's PARMS is then checked. Behaviour change: an empty `TCA_DEF_DATA` printed `Simple <>` and is now refused.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an action printer casts its parameter attribute to a struct with no length check.

Search: `git grep -nE 'PARMS|TCA_POLICE_TBF|RTA_PAYLOAD' origin/main -- 'tc/m_*.c'`, and the script described under AC17 (`x = RTA_DATA(attr)` with no `RTA_PAYLOAD(attr)` nearby).

| Site | Verdict | How checked |
|---|---|---|
| tc/m_gact.c:179 PARMS, 184 PROB | SAME BUG | ran (crafted): `action 6488092 ... ref 1145258561` |
| tc/m_tunnel_key.c:706 | SAME BUG | ran (crafted) |
| tc/m_ife.c:235 | SAME BUG | ran (crafted) |
| tc/m_ct.c:508 | SAME BUG | ran (crafted) |
| tc/m_gate.c:467 | SAME BUG | ran (crafted) |
| tc/m_bpf.c:171 | SAME BUG | ran (crafted) |
| tc/m_mirred.c:316, m_skbedit.c:199 | SAME BUG, drafted: AC17 | cross-reference |
| tc/m_pedit.c:767, 771 | SAME BUG, drafted: AC40 | cross-reference |
| tc/m_police.c:288 | already guarded | by reading |
| the TM attribute in 18 printers; tc/m_action.c:161, 414, 553 | SAME BUG, other attributes: see AC17's follow-up | by reading |

Result: widened (+6 printers, 7 sites: gact PARMS and PROB, tunnel_key, ife, ct, gate, bpf). The widened patch conflicts textually with AC27 (m_ctinfo.c, as before) and AC58 (m_ct.c); each applies alone.

Unsent.
