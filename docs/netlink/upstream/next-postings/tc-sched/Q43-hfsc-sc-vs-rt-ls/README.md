# Q43: hfsc prints equal rt and ls curves as one `sc`

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q43.

## The bug

When the RSC and FSC curves are byte-identical, `hfsc_print_class_opt()`
prints one `sc` (q_hfsc.c:260-262); otherwise `rt` and `ls`. JSON therefore
has either an `sc` key or `rt` + `ls`, by value.

## No patch

Working as designed: `sc` on the command line is shorthand that sets both
curves, the kernel stores only RSC and FSC, and the printer folds them back.
Text has always done this. For JSON, always emitting `rt` and `ls` would be
more regular, but it changes keys scripts may read and there are several
consistent choices (always split; split in JSON only; keep). Needs a decision
from the maintainers, not a fix.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Real kernel: a class given `sc rate 1mbit` prints `sc`; one given
      different `rt` and `ls` prints both. Confirms the finding.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON if changed
- Related: Q44 (same printer)

Unsent.
