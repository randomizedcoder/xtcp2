# W35: taprio `flags zz` and `txtime-delay zz` fail with no message

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W35.

## The bug

taprio_parse_opt() (tc/q_taprio.c:314-337) handles a `flags` or `txtime-delay`
value that get_u32() rejects with `PREV_ARG(); return -1;` and prints nothing,
so tc exits 1 silently. An unknown word prints a bare `Unknown argument`
without naming it.

Fix: print `taprio: illegal "flags": "zz"` / `taprio: illegal "txtime-delay":
"zz"` (the style of the existing `clockid` message) and `taprio: unknown
argument "bogus"`; drop the two dead `PREV_ARG()`. +5/-3, tc/q_taprio.c only.
`Fixes:` ee000bf21787 (flags), a5e6ee3b3422 (txtime-delay).

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-taprio-name-the-bad-value-in-flags-txtime-delay-a.patch`
(subject: `tc: taprio: name the bad value in flags, txtime-delay and unknown words`).

- [x] Stock (`unshare -rn`, multiqueue dummy d0): `tc qdisc add dev d0 root
      taprio flags zz` rc 1, no output; `txtime-delay zz` rc 1, no output;
      `taprio bogus` rc 1, `Unknown argument`.
- [x] Patched: the three messages above, rc 1 as before. ASan/UBSan clean.
- [x] Regression: `... clockid CLOCK_TAI flags 0x0 max-sdu 0 0` installs on both
      (flags parsed); the duplicate-`flags` message is untouched.
- [x] checkpatch: clean. `git am` alone on origin/main: ok.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: stderr only (new text for three failing commands; rc unchanged)
- Related: W34 (base-time/cycle-time words `break` out of the loop: not touched
  here). W37 (same function; the patches apply independently).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a parse failure that returns -1 with no message, or an unknown-word
message that does not name the word.
Search: `git grep -n -A1 'PREV_ARG();' origin/main -- 'tc/q_*.c'` filtered to a
following `return -1`, and `git grep -nE '"(U|u)nknown argument\\n"' origin/main -- tc/`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_taprio.c:315 flags | THIS BUG | ran stock and patched |
| tc/q_taprio.c:326 txtime-delay | THIS BUG | ran stock and patched |
| tc/q_taprio.c:334 `Unknown argument` | THIS BUG | ran stock and patched |
| other `tc/q_*.c` | no `PREV_ARG(); return -1;` and no bare `Unknown argument` | grep |

Result: none (no new sites). Not swept: every silent `return -1` in tc/ after a
get_*() (would need a per-file read).
