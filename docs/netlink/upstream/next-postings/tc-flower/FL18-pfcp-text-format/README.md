# FL18: pfcp text is `%02x:%llx`, no 0x and no width on the seid

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL18.

## The bug

`flower_print_pfcp_opts()` formats the text as `%02x:%llx`
(`01:123456789`), where geneve is `%04x:%02x:%s`.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Stock (`unshare -rn`, `dev lo`): `pfcp_opts 1:123456789/ff:ffffffffff`
      shows `pfcp_opts 01:123456789/ff:ffffffffff`.

## No patch

Matter of taste. The output is valid input for the parser (the man page
describes both parts as hexadecimal), gtp prints its two fields the same way
(`01:08`), and padding the seid to 16 digits or adding 0x changes text that
scripts may match without fixing a wrong value. The wrong value is in the
JSON and has a patch (FL2).

## Assessment

- Size: needs discussion.
- Repro: command.
- Output change: text if changed.
- Related: FL2.

Unsent.
