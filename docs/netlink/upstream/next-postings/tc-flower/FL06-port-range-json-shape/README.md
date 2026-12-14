# FL6: `"dst_port"` is a number for a port and an object for a range

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL6.

## The bug

`flower_print_port()` prints `"dst_port":80`; `flower_print_port_range()` opens
an object under the same key: `"dst_port":{"start":100,"end":200}`.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Stock (`unshare -rn`): `dst_port 80` gives `"dst_port":80`;
      `dst_port 100-200` gives `"dst_port":{"start":100,"end":200}`.

## No patch

Changing a JSON key or type that scripts parse; several consistent choices
exist and each breaks someone. Directions: keep `dst_port` for a single port
and move the range to a new key (`dst_port_range`, or `dst_port_min` /
`dst_port_max` after the uapi names), or always print an object. Both shapes
have been in releases since range matching was added, so the least harmful
move is probably to document the two shapes in the man page.

## Assessment

- Size: needs discussion.
- Repro: command.
- Output change: JSON if changed.
- Related: FL23.

Unsent.
