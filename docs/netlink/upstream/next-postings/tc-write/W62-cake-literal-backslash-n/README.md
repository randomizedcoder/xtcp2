# W62: cake's overhead and mpu range errors end in a literal `\n`

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W62.

## The bug

tc/q_cake.c:304 and :316 end the `overhead` and `mpu` range messages with
`\\n`, so tc prints a backslash and an `n` and no line break; the shell
prompt follows on the same line.

Fix: `\\n` to `\n` in both. +2/-2.
`Fixes: 714444c0cb26` ("Add support for CAKE qdisc").

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-cake-end-the-overhead-and-mpu-range-errors-with-a.patch`
(subject: `tc: cake: end the overhead and mpu range errors with a newline`).

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root cake overhead 300`
      prints `Illegal "overhead", valid range is -64 to 256\n` with no newline,
      rc 1; `mpu 300` the same for `mpu`.
- [x] Patched: the same text ending in a real newline, rc 1.
- [x] Boundary: `overhead 256 mpu 256` installs on both and reads back
      `overhead 256 mpu 256`; 300 rejected on both.
- [x] checkpatch: clean. `git am` alone on origin/main: ok.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: stderr only (a newline)
- Related: W23 (netem loss message newline).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a `\\n` escape at the end of a C string literal.
Search: `git grep -nF '\\n"' origin/main -- '*.c'` (4 hits).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_cake.c:304, :316 | THIS BUG | ran stock and patched |
| lib/json_writer.c:78 `fputs("\\n")` | different semantics (JSON escape, intended) | by reading |
| lib/utils.c:1414 `strstr(*linep, "\\\n")` | different semantics (line continuation) | by reading |

Result: none (no new sites).
