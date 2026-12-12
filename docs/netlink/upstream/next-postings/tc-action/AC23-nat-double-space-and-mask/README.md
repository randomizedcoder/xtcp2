# AC23: nat text starts with a double space; a non-prefix mask prints as a prefix length

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC23.

## The bug

nat prints its kind as `" %s "` after `action order N: `. The prefix length is computed from the lowest set
bit of the mask (`ffs`), so 255.0.255.0 would print `/24`.

## No patch

Two things, neither a small safe fix. The double space is layout that existing readers match (see AC35).
The mask: tc's own parser refuses a non-prefix mask (`nat ingress 10.0.0.0/255.0.255.0 ...` is `Illegal
nat construct`), so only another tool can install one, and printing it honestly needs a new output form
(`addr/mask`), which is a format decision. Direction: print `/len` when the mask is a prefix, else the
dotted mask.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `action order 0:  nat ingress 10.0.0.0/8 192.168.0.1 pass`. The parser refusal was run; the `/24` readback was not (nothing here installs such a mask).

## Assessment

- Size: needs discussion
- Repro: command (space); inspection only (mask)
- Output change: text
- Related: AC35, AC22 (nat's `"type"`), AC21.

Unsent.
