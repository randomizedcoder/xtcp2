# W48: `autorate-ingress` and `bandwidth` cancel each other by word order

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W48.

## The bug

tc/q_cake.c:117-130: `bandwidth` and `unlimited` set `autorate = 0`;
`autorate-ingress` sets 1. The later word wins and the earlier one is lost
with no message: `autorate-ingress bandwidth 10Mbit` sends AUTORATE 0, the
reverse order sends 1.

## No patch

`bandwidth X autorate-ingress` (an initial rate, then autorate) is
documented usage and must keep working. Whether the other order should also
enable autorate, or be an error, is a semantic choice; changing it alters
what an accepted command installs.

Direction, if wanted: drop `autorate = 0` from `bandwidth` (so only
`unlimited` or an explicit word clears it), or reject `autorate-ingress`
followed by `bandwidth` with a message.

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0): `cake autorate-ingress bandwidth 10Mbit`
      rc 0, reads back `bandwidth 10Mbit diffserv3 ...` (no autorate);
      `cake bandwidth 10Mbit autorate-ingress` reads back
      `bandwidth 10Mbit autorate-ingress ...`.
- [ ] No patch.

## Assessment

- Size: XS, needs discussion
- Repro: command
- Output change: none
- Related: W49, W50 (other order-dependent cake words)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: one keyword silently clears a setting made by another.
Search: assignments to the same variable from two branches in
`tc/q_cake.c` (`grep -n 'autorate\|overhead =\|atm =\|target =\|interval =' tc/q_cake.c`).

| Site | Verdict | How checked |
|---|---|---|
| autorate via bandwidth/unlimited/autorate-ingress | the lead | ran stock |
| overhead/atm via framing keywords and `overhead N` | SAME KIND, drafted as W49 | ran stock |
| interval/target via `rtt` and presets | SAME KIND, drafted as W50 | ran stock |

Result: no new sites (both siblings already leads).
