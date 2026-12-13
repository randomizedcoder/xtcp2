# AC43: pedit text says `val` where JSON says `"cmd":"set"`; unknown htype is `unknown(N)`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC43.

## The bug

Deliberate: the comment at m_pedit.c:834 says text keeps `val` "to keep backward compatibility"
and JSON reports the true name. Confirmed live: `key #0  at 8: val 02000000` and `"cmd":"set"`.
A crafted htype 9 prints `unknown(9)+8`.

## No patch

Not a slip but a documented choice, and 55 tdc patterns match `: val` / `: add`. Changing text to
`set` would break them. Direction, if wanted at all: leave text alone and document the difference in
tc-pedit(8); for the unknown htype, keep the string but add the number as a JSON field.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock output recorded (live for `val`/`set`; crafted record for `unknown(9)`).
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text, if changed
- Related: AC67, AC42.

Unsent.
