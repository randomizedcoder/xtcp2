# Q42: `tc -s class show` prints a blank line after every hfsc and htb class

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q42.

## The bug

`hfsc_print_xstats()` ends with `print_string(PRINT_FP, NULL, "%s", _SL_)`
(q_hfsc.c:136) and `print_class()` prints its own newline after the xstats.

Fix: delete the line in `hfsc_print_xstats()` and (widened 2026-11-28) the last
`print_nl()` of `htb_print_xstats()` (q_htb.c:378). +0/-2, two files. No `Fixes:` tag: the
trailing newline is from the 2004 import (it was `fprintf(f, "\n")` before
the JSON conversion).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-hfsc-htb-do-not-end-the-class-stats-with-a-blank-.patch`.

- [x] Real kernel (the commands in the message, run as written). Stock: an
      empty line after each class's ` period 0  level N` line. Patched: none.
      rc 0 both.
- [x] `-j -s` unchanged; `-s qdisc show` unchanged (the hfsc qdisc has no
      xstats). Under `-o` the stats line loses its trailing `\`. ASan clean.
- [x] checkpatch: clean.
- [x] Widened 2026-11-28: the new sites were run stock against patched, plain and
      ASan; see "Sibling check" below. checkpatch clean on the new patch.

## Assessment

- Size: needs discussion (20-year-old text layout; a blank-line change)
- Repro: command
- Output change: text
- Related: Q40, Q41 (same file)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a qdisc's `print_xstats()` / `print_opt()` ends with its own line break and the caller (`print_class()`, `print_qdisc()`) prints another, giving a blank line.
Search: script over tc/q_*.c, m_*.c, f_*.c for a function whose last statement before `return` / `}` is `print_nl()`, `_SL_` or a `"\n"` print; and live, 36 qdisc setups (32 kinds), `tc [-s|-d] {qdisc,class} show | grep -c '^$'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_hfsc.c:136 | this patch | ran |
| tc/q_htb.c:378 `htb_print_xstats()` | SAME BUG, same fix: WIDENED | ran: stock prints an empty line after each htb class under `-s`, patched none |
| tc/q_dualpi2.c:527 | SAME BUG; drafted as tc-aqm Q86 | ran on stock |
| tc/q_mqprio.c:313, tc/q_taprio.c (three places) | SAME BUG in print_opt; drafted as Q50 and Q58 | ran |
| tc/q_cake.c statistics (`tc -s qdisc show` ends in a blank line) | same symptom; tc-aqm Q79 rewrites these lines and leaves that blank line | ran on stock |
| tc/tc_class.c:374,378 | different site: the caller prints `"\n"` after xstats even when the printer printed nothing, so `tc -s class show` on a tbf, cbs, red or dualpi2 class is the class line and an empty line | ran on stock |
| tc/m_*.c (20 action printers end in `print_nl()`) | different semantics: an action printer ends its own line | by reading |

Result: widened (+1 site: q_htb.c:378). New subject `tc: hfsc, htb: do not end the class stats with a blank line`, 2 files, +0/-2. Follow-up: tc/tc_class.c:374-378, cake.

Re-run for the widened patch (plain and ASan): the commands in the message as written, and an htb qdisc with two classes. Stock: an empty line after each class; patched: none. `-j -s` byte-identical (md5); `-o -s` loses the trailing `\`; `tc -s qdisc show` on htb unchanged; checkpatch clean; `git am` alone on origin/main.
Note: the blank line between htb classes is the older and far more widely seen layout; if that half is contested, the hfsc half is the earlier one-line patch (kept in the scratchpad as `tc-sched-sib/old-Q42-0001-*.patch`).
After the Q40 widening this patch no longer applies on top of Q40 (line 135 is context here); it still applies alone, and with Q55 (other function of q_htb.c) in either order.
