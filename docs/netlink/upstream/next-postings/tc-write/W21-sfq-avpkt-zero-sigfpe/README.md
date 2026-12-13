# W21: sfq `avpkt 0` dies with SIGFPE

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W21.

## The bug

tc/q_sfq.c:164 computes the default burst as `... / (3 * avpkt)`. With a
burst given, tc_red_eval_ewma() (tc/tc_red.c:59) divides by avpkt in its error
message. red and gred refuse a zero avpkt; sfq defaults it to 1000 and never
checks a given value.

Fix: `if (get_size(&avpkt, *argv) || !avpkt)` in the `avpkt` arm. +1/-1.
`Fixes: 6987ecf0832d` (2012).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-sfq-reject-avpkt-0.patch`.

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root sfq redflowlimit 100000 avpkt 0`
      is killed by SIGFPE (rc 136); with `burst 10` added, the same. Stock
      UBSan build: `q_sfq.c:164:44: runtime error: division by zero` and
      `tc_red.c:59:20: runtime error: division by zero`.
- [x] Patched: `Illegal "avpkt"`, rc 1, for both; no sanitizer report.
- [x] Regression: `avpkt 1000` and no avpkt install and show the same red
      parameters; `avpkt x` is `Illegal "avpkt"`.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: none
- Related: W20 (same parser). choke (tc/q_choke.c) takes `avpkt` unchecked too;
  not looked at further, it is outside this write-up.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Done in [series-1-tc-small-fixes](../../series-1-tc-small-fixes/) (2/4). Result: none (red and gred reject `avpkt 0`, choke does not divide by it; no other integer division by a parsed value in `tc/*.c`).
