# AC29: csum JSON is one comma-joined string; text uses `\tindex`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC29.

## The bug

`"csum":"iph, tcp"` (or `"?empty"`) is a string built for the text form, not an array. The index line is
`\tindex %u` where most kinds print `\t index`.

## No patch

Turning the string into an array changes a JSON type that scripts may parse, and several consistent
shapes exist (array of names, one bool per flag). Direction: keep `"csum"` as it is and add an array under
a new key. The missing space is layout (mirred has the same `\tindex`); see AC35.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `csum (iph, tcp) action pass` / `\tindex 9 ref 1 bind 1`; `"csum":"iph, tcp"`.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice)
- Related: AC35, AC21.

Unsent.
