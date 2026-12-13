# FL5: ICMP type/code masks print in decimal (`8/15`), other masks as `/0x..`

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL5.

## The bug

`flower_print_masked_u8()` (ICMP type and code, arp_op, the old MPLS keys)
prints the mask as `/%d`; `print_masked_*` fields print `/0x%x`.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Stock (`unshare -rn`): `flower ip_proto icmp type 8/15 code 0` shows
      `icmp_type 8/15`, JSON `"icmp_type":"8/15"`.
- [x] Stock: `type 8/0xf` is refused, `Illegal "icmp type"`, rc 1: the
      parser takes only a decimal mask.

## No patch

Matter of taste with no single right answer. The decimal mask is what tc's
own parser accepts for these fields, so the output round-trips today;
switching to `/0x%x` would need the parser changed first and changes a JSON
string scripts may match. If anything is done, it belongs with FL23 (give
these fields a numeric value and a `*_mask` key through `print_masked_u8`),
as one decision for the whole filter.

## Assessment

- Size: needs discussion.
- Repro: command.
- Output change: text and JSON if changed.
- Related: FL4 (patch for the tcp_flags mask), FL23.

Unsent.
