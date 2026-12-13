# W16: fq percent `maxrate`/`defrate` go through the 32-bit get_percent_rate()

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W16.

## The bug

tc/q_fq.c:113,171 use get_percent_rate() (32-bit), so 100% of a 400G link is
refused with `Illegal "maxrate"`.

## No patch

Not a defect. `maxrate` and `defrate` are `unsigned int` in fq_parse_opt()
and TCA_FQ_FLOW_MAX_RATE / TCA_FQ_FLOW_DEFAULT_RATE are u32 bytes per second,
so a rate above 2^32-1 bytes/s cannot be sent; the non-percent path
(get_rate()) refuses it the same way. The write-up says as much ("the limit is
real").

Direction, if wanted: none in tc; a wider limit needs a new kernel attribute.

## Status (2026-11-27, origin/main 35033e47)

- [ ] By inspection. Not run: it needs a device that reports a speed of
      more than about 34 Gbit/s, which the test namespace does not have.

## Assessment

- Size: n/a
- Repro: inspection only
- Output change: none
- Related: W15 (same parser), W9 (percent rates)

Unsent.
