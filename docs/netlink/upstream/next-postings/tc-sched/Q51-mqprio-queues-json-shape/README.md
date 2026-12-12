# Q51: mqprio's `queues` is `[[offset,last]]`; a count of 0 prints `(0:4294967295)`

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q51.

## The bug

- mqprio prints queues as `(0:3) (4:7)` / `[[0,3],[4,7]]`
  (q_mqprio.c:341-347); taprio prints the same struct as
  `[{"offset":0,"count":4}]`.
- `offset + count - 1` goes through `print_uint`: count 0 at offset 0 is
  `(0:4294967295)`.

## No patch

- The JSON shape is a design decision: changing mqprio to taprio's objects (or
  the reverse) breaks whoever parses either. No single right answer.
- The count-0 value needs a message the kernel refuses to build ("No queues
  for TC", sch_mqprio_lib.c:29). A guard would have to choose what to print
  for an empty range; with Q54's `num_tc` check the garbage entries that
  showed it are gone. Direction if wanted: print `(offset:)` / `[offset]` or
  skip the pair when count is 0.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Real kernel: `"queues":[[0,3],[4,7]]` for mqprio and
      `[{"offset":0,"count":4},...]` for taprio.
- [x] `(0:4294967295)` seen on stock with a crafted record (`q54-tc200`,
      entries past the 16th have count 0).

## Assessment

- Size: needs discussion
- Repro: command (shape); crafted message (count 0)
- Output change: JSON if changed
- Related: Q54

Unsent.
