# AC48: erspan JSON always has index, dir and hwid

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC48.

## The bug

`tunnel_key_print_erspan_options()` zeroes what the version does not use and prints all four:
live, v1 is `{"ver":1,"index":12,"dir":0,"hwid":0}` and v2 `{"ver":2,"index":0,"dir":1,"hwid":7}`.
Text is `erspan_opts 1:12:0:0`, which is also the input syntax.

## No patch

Dropping the unused keys from JSON changes what scripts see, and the text form must keep all four
fields because it is what `erspan_opts` takes. Direction: under JSON only, print `index` for v1 and
`dir`/`hwid` for v2; leave text alone. f_flower prints erspan options the same way and should follow.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock output recorded live (text and `-j`).
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice), if changed
- Related: AC47 (same function, patched).

Unsent.
