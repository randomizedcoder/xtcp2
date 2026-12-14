# Q48: mqprio's line breaks ignore `-oneline`

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q48.

## The bug

The `queues:`, `mode:`, `shaper:` and `fp:` labels start with a literal
`"\n             "` (q_mqprio.c:304, 341, 361-372), so `tc -o qdisc show`
still breaks the mqprio line in four places.

Fix: `print_nl()` before each label and the label without the `\n`; the
single-statement `if` bodies gain braces. +17/-8. `Fixes: e1ac5b06f26d`.

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-mqprio-use-print_nl-for-the-line-breaks.patch`.

- [x] Real kernel (the commands in the message, run as written). Stock `-o`:
      three lines from `head -3`. Patched `-o`:
      `... 0 0 \             queues:(0:0) (1:1) \             mode:dcb\ ...` on one line.
- [x] Without `-o`, text and JSON are byte-identical to stock, for the real
      qdisc and for crafted replies with channel/bw_rlimit and rates. ASan clean.
- [x] checkpatch: clean.

## Assessment

- Size: needs discussion. `tc -o qdisc show` ends every qdisc in `\` with no
  real newline at all, so after this patch the whole listing is one line (the
  stock mqprio newlines were the only ones). That is how every other kind
  already behaves, but it makes the general `-o` behaviour more visible.
- Repro: command
- Output change: text, under `-o` only
- Related: Q50 (the `fp:` block), Q49, Q54, Q65 (same lines; textual conflicts)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a literal `"\n"` inside a `print_*()` / `open_json_array()` format, which `-oneline` cannot turn into `\`.
Search: `git grep -n -E '(print_[a-z0-9_]+|open_json_array)\(PRINT_(ANY|FP),[^;]*"[^"]*\\n' origin/main -- ':!include/uapi'` (131 lines in 38 files; one-line calls only); and live, 36 qdisc setups, `tc -o [-s|-d] {qdisc,class} show | wc -l`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_mqprio.c:304,341,361,363,370,372 | this patch (all six; the `min_rate:` / `max_rate:` labels use a tab, no newline) | ran |
| tc/q_gred.c:469 `"\n vq %u "` | SAME BUG, other qdisc | ran on stock: `tc -o qdisc show` breaks before ` vq 1` |
| tc/tc_class.c:374,378 and tc/tc_util.c:790,799 | SAME BUG in the shared statistics code: every `tc -o -s class show` has hard newlines | ran on stock |
| tc/q_cake.c:638 and the cake tin table | SAME BUG; drafted as tc-aqm Q79 | ran on stock |
| tc/f_matchall.c:134-146 | SAME BUG, other area (filters) | by reading |
| tc/m_gate.c:465-534, m_pedit.c:795,826, m_skbmod.c:230, m_bpf.c:204 | SAME BUG, other area; drafted as tc-action AC61, AC39, AC42, AC26 (m_bpf not drafted) | by reading |
| tipc/link.c (31), ip/iplink_bridge.c (16), dpll/dpll.c (11), genl/ctrl.c (9), ip/iplink_bond.c (5), 23 more files | same idiom, other tools; not classified one by one | - |

Result: tree-wide (131 lines in 38 files, 24 of them in tc/): separate cleanup. Not widened. Follow-up inside tc qdiscs: q_gred.c:469, tc_class.c:374-378, tc_util.c:790-799.
