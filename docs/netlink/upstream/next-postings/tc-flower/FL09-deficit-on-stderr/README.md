# FL9: `!!!Deficit` goes to stderr from inside a JSON object

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL9.

## The bug

`flower_print_mpls_opts()` prints `!!!Deficit %d, rta_len=%d` with
`fprintf(stderr)` while the `"mpls"` array is open, as `parse_rtattr()` itself
does for every nest.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] By inspection for the MPLS walk (f_flower.c:3014 on `origin/main`).
- [x] The same message from `parse_rtattr()` was seen on stderr while testing
      FL10 with a hand-built record (`!!!Deficit -3, rta_len=32`).

## No patch

Not a defect to fix here. stdout's JSON stays valid; a diagnostic on stderr
for a malformed message is what the library does everywhere
(`lib/libnetlink.c` `parse_rtattr_flags`), and the kernel never sends a
truncated nest. Moving the message into the JSON would be a new convention
for one function.

## Assessment

- Size: XS if anything (nothing proposed).
- Repro: inspection only (crafted message for the library's copy).
- Output change: none.
- Related: FL8 (same function family, has a patch).

Unsent.
