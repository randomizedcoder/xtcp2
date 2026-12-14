# FL23: JSON types differ from field to field

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL23.

## The bug

`mpls_label` is a number, `mpls_tc`/`mpls_bos`/`mpls_ttl` are strings;
`icmp_type` is a string with the mask inside it; `spi` is a hex string
without 0x; each `*_mask` is a hex string beside a numeric value.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Stock (`unshare -rn`, `-j`):
      `"mpls_label":100,"mpls_tc":"3","mpls_bos":"1","mpls_ttl":"64"`;
      `"icmp_type":"8/15","icmp_code":"0"`;
      `"ip_tos":16,"ip_tos_mask":"f0","spi":"1234"` (for spi 0x1234).

## No patch

Changing JSON types that scripts parse, with several consistent choices and
no single fix: it is one decision per helper (`flower_print_masked_u8`,
`print_hex` for masks and spi), each used by other fields and, in tc_util.c,
by other tools. A direction, if wanted: route the u8 fields through
`print_masked_u8()` from tc_util.c so they become `"icmp_type":8,
"icmp_type_mask":"f"` like ip_tos; that also settles FL5. It breaks any
consumer that reads the current strings, so it needs the maintainers' view
first. The hex-string masks without 0x are tree-wide `print_hex` behaviour,
not flower's.

## Assessment

- Size: needs discussion.
- Repro: command.
- Output change: JSON if changed.
- Related: FL5, FL6, FL7.

Unsent.
