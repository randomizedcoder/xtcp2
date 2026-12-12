# W12: strtod accepts `inf`, `nan` and hex in rates

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W12. The code is
get_rate()/get_rate64() in lib/utils_math.c, not tc_util.c.

## The bug

`strtod()` takes `inf`, `nan(...)` and hex floats, so `0x10bit` is read as
0x10b followed by the suffix `it`.

## No patch

- `inf` and `nan`: a repeat of W11, whose patch rejects both in get_rate64().
  get_rate() already rejects them (checked: `fq maxrate inf` and `nan` are
  `Illegal "maxrate"`).
- Hex: `0x10bit` is rejected today (`illegal value for "rate"`), which is a
  safe outcome. A plain `0x10` is a well-defined 16 bit/s. Refusing hex would
  mean a pre-check before every strtod() in get_rate, get_size and get_time;
  that is a behaviour change for all of them and needs a decision.

Direction, if wanted: a small helper that rejects a leading `0x`, `inf` and
`nan`, used by the strtod-based parsers in lib/utils_math.c and lib/utils.c.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock (`unshare -rn`): `tbf rate 0x10bit` rc 1 `illegal value`;
      `fq maxrate inf|nan|0x10bit` rc 1 `Illegal "maxrate"`.
- [ ] No patch.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: none
- Related: W11 (fixes the inf/nan part), W10

Unsent.
