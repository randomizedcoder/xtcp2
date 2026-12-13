# AC49: tunnel_key csum is `"flag":"csum"`, nofrag is `"nofrag":true`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC49.

## The bug

`tunnel_key_print_flags()` prints NO_CSUM as a string under the key `flag` ("special handling to
preserve csum/nocsum design", per its comment) and NO_FRAG as a bool. Live: `"flag":"csum","nofrag":false`.

## No patch

The comment shows the string was kept on purpose when nofrag was added (8208365db4ad, 2023). A
consistent form means a new key. Direction: add `"csum":true|false` beside `"flag"` and keep `"flag"`
for a release or more, rather than renaming.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock output recorded live.
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice), if changed
- Related: AC48.

Unsent.
