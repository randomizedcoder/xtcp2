# W46: gred `ecn`/`harddrop` before `setup` are dropped silently

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W46.

## The bug

tc/q_gred.c:142-147: `setup` hands the rest of argv to init_gred() and
returns, refusing only if `ok` is set. `limit`, `min` and the other per-VQ
words bump `ok`; `ecn` and `harddrop` only set a local `flags`, so
`gred ecn setup vqs 4 default 1` installs without ecn and says nothing, while
`gred limit 1k setup ...` is `Illegal "setup"`. Since f7a8749affbe (per-DP
flags, 2018); before it `ecn` there was `What is "ecn"?`.

Fix: refuse `setup` when `ok || flags`. +1/-1, tc/q_gred.c only.
`Fixes: f7a8749affbe`. Chosen over carrying the flags into init_gred()
because before `setup` they are the per-VQ flags, and turning them into the
qdisc-wide ones would be a guess at intent.

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-gred-reject-ecn-or-harddrop-before-setup.patch`
(subject: `tc: gred: reject ecn or harddrop before setup`).

- [x] Stock (`unshare -rn`, dummy d0): `gred ecn setup vqs 4 default 1` and
      `gred harddrop setup vqs 4 default 1` rc 0, read back
      `vqs 4 default 1 limit 1514000b` (no flag).
- [x] Patched: `Illegal "setup"`, rc 1, nothing installed. Same under
      ASan/UBSan, no reports.
- [x] Unchanged: `setup vqs 4 default 1 ecn harddrop` reads back
      `... ecn harddrop`; `limit 1k setup ...` still `Illegal "setup"`;
      `gred ecn` alone still prints usage, rc 1; per-VQ
      `qdisc change ... gred ecn vq 1 limit 100k min 10k max 30k avpkt 1k
      bandwidth 10mbit` still sets `ecn` on vq 1, rc 0.
- [x] checkpatch: clean. `git am` alone on `base`: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: none (an error for a command whose flag was being dropped)
- Related: W45 (init_gred), K47

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: options parsed before a keyword that hands off to another parser
and returns, without being passed on or refused.
Search: `git grep -n -E 'return [a-z_]+\(qu, argc' -- tc` (1 hit), and the
flag-only branches (`flags |=` without `ok++`) in the same function.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_gred.c:147 `return init_gred(...)` | the lead (fixed) | ran stock and patched |
| tc/q_gred.c gred_parse_opt other words | different: all bump `ok` | by reading |

Result: no new sites.
