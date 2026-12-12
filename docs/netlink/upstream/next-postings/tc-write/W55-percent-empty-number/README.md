# W55: `classic_protection %` installs 0%: parse_percent accepts an empty number

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W55.

## The bug

parse_percent() (tc/tc_util.c:173) never checks that strtod() consumed
anything, so `%` and `""` parse as 0. The write-up puts the lead in
q_dualpi2.c; the cause is the shared helper, so netem's gemodel/state
loss probabilities (and parse_percent_rate) take it too: `netem loss
gemodel %` installs `p 0%`.

Fix: `if (p == str) return -1;` in parse_percent(). +2/-0. No Fixes tag:
the missing check goes back to the 2004 import in netem.

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-parse_percent-reject-a-percentage-with-no-number.patch`
(subject: `tc: parse_percent: reject a percentage with no number`).

- [x] Stock: `tc qdisc add dev lo root dualpi2 classic_protection %` rc 0,
      `tc -d qdisc show`: `classic_protection 0%`; same for `classic_protection ''`.
      `netem loss gemodel %` rc 0, shows `loss gemodel p 0% r 100% ...`.
- [x] Patched: `Illegal "classic_protection"` rc 1; `Illegal "loss gemodel p"` rc 1.
- [x] Unchanged: `classic_protection 0`, `0%`, `10`, `100%`; `netem loss 1%`
      (random loss uses get_percent, unaffected); `netem delay 1ms`.
- [x] Boundary: `100%` accepted, `101%` rejected, same on both; `0` accepted, `%` rejected.
- [x] ASan/UBSan: patched clean; stock reports nothing.
- [x] checkpatch: clean. `git am` alone: ok.
- [ ] `rate %` through parse_percent_rate() not run (needs a device with a speed).

## Assessment

- Size: XS (all parse_percent() callers now refuse a number-less percentage)
- Repro: command
- Output change: none
- Related: W12 (strtod accepting inf/nan/hex), W24.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: strtod()/strtol() with no `end == start` check.
Search: `git grep -n 'parse_percent(' origin/main` (5 callers) and the strtod list in W10's sibling check.

| Site | Verdict | How checked |
|---|---|---|
| tc/tc_util.c:173 parse_percent() | THE BUG | ran stock and patched |
| tc/q_dualpi2.c:144 classic_protection | covered by the fix | ran |
| tc/q_netem.c:265, :313 (state/gemodel) | covered by the fix, widened | ran gemodel |
| tc/q_netem.c:102 get_percent() | covered by the fix (`loss %` is caught earlier as `Unknown loss parameter`) | ran |
| tc/tc_util.c:208 parse_percent_rate() | covered by the fix | by reading |
| tc/q_cake.c:301,313 strtol empty | SAME BUG, drafted as W63 | cross-reference |

Result: widened (netem state/gemodel probabilities); same fix.
