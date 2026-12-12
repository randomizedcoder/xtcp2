# FL7: `eth_type` uses its own names; the header and `vlan_ethtype` use ll_proto_n2a

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL7.

## The bug

`flower_print_eth_type()` knows ipv4, ipv6, arp and rarp and prints anything
else as `%04x` with no 0x. The filter header and `vlan_ethtype` use
`ll_proto_n2a()`.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Stock (`unshare -rn`): a `protocol mpls_uc` flower filter prints
      `filter protocol mpls_uc ...` then `eth_type 8847` (JSON
      `"eth_type":"8847"`); an ip one prints `eth_type ipv4`.
- [x] Stock: `protocol 802.1q ... vlan_ethtype ip` prints `vlan_ethtype ip`
      then `eth_type ipv4`; `protocol 0x88b5` prints `protocol [34997]` then
      `eth_type 88b5`.

## No patch

No clearly right answer, and any change rewrites the most common line of
flower output (`eth_type ipv4` would become `ip` with `ll_proto_n2a`), in text
and JSON. A narrower option, keeping the four names and printing the rest as
`0x%04x`, is unambiguous but still changes `"eth_type":"8847"`. Needs a
maintainer decision; not drafted.

## Assessment

- Size: needs discussion.
- Repro: command.
- Output change: text and JSON if changed.
- Related: FL23.

Unsent.
