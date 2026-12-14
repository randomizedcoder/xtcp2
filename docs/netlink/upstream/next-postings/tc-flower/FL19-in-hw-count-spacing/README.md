# FL19: `in_hw_count` has one leading space

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL19.

## The bug

After `print_nl()` + `"  in_hw"`, the count is printed as
`" in_hw_count %u"` on the same line: `  in_hw in_hw_count 2`. The write-up
lists it as a spacing difference from the sibling flag lines.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] By inspection only (f_flower.c:3342 on `origin/main`). `in_hw` needs an
      offloading device; none here, and netdevsim was not tried. Nothing run.

## No patch

Not confirmed as a bug. The single space is the separator between two words
on one line (`in_hw in_hw_count 2`); the count has no `print_nl()` of its own,
so it is not a mis-indented line. Putting it on its own line would change
text that offload test scripts match (the kernel selftests grep `in_hw`),
for no gain. JSON is unaffected either way.

## Assessment

- Size: n/a.
- Repro: inspection only.
- Output change: text if changed.
- Related: none.

Unsent.
