# W22: netem `duplicate P C` does not send the correlation

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W22.

## The bug

tc/q_netem.c:402-414: the `duplicate` arm reads the optional correlation into
`cor.dup_corr` but does not `++present[TCA_NETEM_CORR]`, as the delay, loss,
reorder and corrupt arms do (227, 255, 375, 390). TCA_NETEM_CORR (582) is sent
only when one of those has a correlation.

Fix: add the increment. +1/-0. `Fixes: 40076f622e0a` (2007), which added
`present[]` and missed this arm.

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-netem-send-the-duplicate-correlation.patch`.

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root netem duplicate 10% 25%`
      rc 0; `tc qdisc show dev lo` has `duplicate 10%`, no correlation.
- [x] Patched: shows `duplicate 10% 25%`. Same under ASan/UBSan.
- [x] Regression: `duplicate 10%` alone unchanged;
      `delay 10ms 1ms 5% duplicate 10% 25%` unchanged (it worked);
      `duplicate 10% 2x` still `Illegal "duplicate"`;
      `duplicate 10% 25% loss 1%` now shows the 25% too.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: none (the kernel now gets the value that was typed)
- Related: W23, W25 (same file; the patches do not overlap)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Done in [series-1-tc-small-fixes](../../series-1-tc-small-fixes/) (1/4). Result: none (delay, loss, reorder and corrupt already set `present[TCA_NETEM_CORR]`).
