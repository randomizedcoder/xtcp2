# W58: `choke avpkt 0` fails as "failed to calculate EWMA constant"

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W58.

## The bug

choke_parse_opt() (tc/q_choke.c:84) accepts `avpkt 0`; tc_red_eval_ewma()
then computes `(double)qmin/avpkt` (0/0, NaN) and fails with a message that
does not name avpkt. Nothing is installed; only the diagnostic is wrong.

Fix: `|| !avpkt` on the get_size() check, so it is `Illegal "avpkt"`. +1/-1.
`Fixes: a4eca97cff03 ("CHOKe scheduler")`.

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-choke-reject-avpkt-0.patch` (subject: `tc: choke: reject avpkt 0`).

- [x] Stock: `tc qdisc add dev lo root choke limit 1000 bandwidth 10mbit avpkt 0`
      rc 1, `failed to calculate EWMA constant`, nothing installed.
- [x] Patched: `Illegal "avpkt"`, rc 1 (same rc).
- [x] Unchanged: no avpkt (default 1000), `avpkt 1000` (limit 1000p min 83p max 250p ewma 6).
- [x] Boundary: `avpkt 1` accepted on both; `avpkt 0` rejected.
- [x] ASan/UBSan: patched clean; stock ASan reports nothing (floating 0/0).
- [x] checkpatch: clean. `git am` alone: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: diagnostic only
- Related: W21 (sfq avpkt 0 SIGFPE).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: avpkt parsed with no zero check, later used as a divisor.
Search: `git grep -n avpkt origin/main -- tc/q_*.c | grep get_size` (4 hits).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_choke.c:84 | THE BUG | ran stock and patched |
| tc/q_red.c:88 | already guarded (`!avpkt` is "Required parameter missing", q_red.c:135) | by reading |
| tc/q_gred.c:183 | already guarded (`!avpkt` required, q_gred.c:231) | by reading |
| tc/q_sfq.c:122 | SAME BUG, drafted as W21 | cross-reference |

Result: no new site.
