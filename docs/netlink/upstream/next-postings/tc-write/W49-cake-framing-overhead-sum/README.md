# W49: cake framing keywords add to `overhead` with no cap; `raw` survives them

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W49.

## The bug

tc/q_cake.c:192-296: each framing keyword does `overhead += N`, so a repeat
or a combination sums (`ether-vlan ether-vlan` is 8; seven `pppoe-llcsnap`
are 280, past the 256 that `overhead N` enforces at :301-305). `overhead N`
replaces the total, so `ethernet overhead 10` sends 10 and
`overhead 10 ethernet` sends 48. `raw` sets `overhead_override`, which no
later framing word clears: `raw ethernet` reads back `raw overhead 38`.

## No patch

Summing is deliberate for the composable words (`ether-vlan` is documented
as additive, e.g. `ethernet ether-vlan`), so "last wins" is not an option,
and capping the sum or erroring on `raw` + framing changes what accepted
commands install. That needs the cake maintainers.

Direction, if wanted: apply the -64..256 range to the final `overhead`
after the loop (cheap, catches 280), and clear `overhead_override` in the
framing branches (or refuse `raw` with them).

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0), all rc 0:
      `ether-vlan ether-vlan` -> `noatm overhead 8`;
      `ethernet overhead 10` -> `overhead 10 mpu 84`;
      `overhead 10 ethernet` -> `overhead 48 mpu 84`;
      `raw ethernet` -> `raw overhead 38 mpu 84`;
      `pppoe-llcsnap` x7 -> `atm overhead 280`.
      `overhead 300` -> `Illegal "overhead", valid range is -64 to 256\n`
      (literal backslash-n, W62), rc 1.
- [ ] No patch.

## Assessment

- Size: S, needs discussion
- Repro: command
- Output change: none
- Related: W62, W63 (the `overhead N` path), W48, W50

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an accumulating keyword whose cap only the explicit form checks.
Search: `git grep -n -E '\+= [0-9]+;' -- 'tc/q_*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_cake.c framing keywords (`overhead +=`) | the lead | ran stock |
| other tc/q_*.c | no hits outside cake | grep |

Result: no new sites.
