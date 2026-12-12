# Q41: hfsc's `work` and `rtwork` JSON keys appear only once nonzero

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q41.

## The bug

`hfsc_print_xstats()` prints `work` and `rtwork` only when nonzero
(q_hfsc.c:129-134), so the JSON `stats` key set depends on traffic. The
write-up lists it as latent; one ARP through the class shows it.

Fix: `if (st->work != 0 || is_json_context())`, same for rtwork: JSON always
has both, text is unchanged. +2/-2. `Fixes: 3ebe6ec196b6` (2026-03); its
author is on Cc.

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-hfsc-always-print-work-and-rtwork-in-JSON.patch`.

- [x] Real kernel: hfsc on an up dummy with an address, one `ping` to an
      absent neighbour. Stock JSON before: `"period":0,"level":0`; after:
      `"period":1,"work":98,"rtwork":98,"level":0`. Patched before:
      `"period":0,"work":0,"rtwork":0,"level":0`; after: as stock.
- [x] Text output identical to stock in both states. ASan clean.
- [x] checkpatch: clean.

## Assessment

- Size: needs discussion (taste: a stable key set against keeping JSON and
  text in step). The other choice is to leave it.
- Repro: command
- Output change: JSON (two keys now always present)
- Related: Q40, Q42 (same file)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a JSON key that is printed only when its value is nonzero.
Search: script over a one-statement-per-line copy of every .c on origin/main: `if (x)`, `if (x != 0)` or `if (x > 0)` directly followed by `print_*(PRINT_ANY, ...`. 130 statements tree-wide (tc 73, ip 47, devlink 5, bridge 4, lib 1); 41 in tc/q_*.c, about 25 of them a test of the value (the rest test `show_details`, `show_raw` or an attribute pointer).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_hfsc.c:129,132 work, rtwork | this patch | ran |
| tc/q_hfsc.c:109 default | same idiom (third part of Q40, left alone there) | ran |
| tc/q_fq.c:549-605 fastpath, retrans, ce_mark, flows_plimit, pkts_too_long, alloc_errors, horizon_drops, horizon_caps, band0-2_drops (11) | same idiom | by reading |
| tc/q_codel.c:170,187; q_netem.c:892; q_pie.c:221; q_fq_codel.c:246; q_cake.c:570,573; q_sfq.c:224; q_gred.c:456 | same idiom | by reading |
| ip/, devlink/, bridge/ (56 statements) | not classified one by one | - |

Result: tree-wide (about 25 value tests in tc/q_*.c alone, fq has 11): separate cleanup, not widened. It is the common idiom for statistics, which supports the "needs discussion" size above.
After the Q40 widening (2026-11-28) this patch no longer applies on top of Q40 (line 135 is context here); it still applies alone.
