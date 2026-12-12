# MO14: `tc monitor bogus` and `tc monitor file` exit 255

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO14.

## The bug

The write-up records the argument errors: an unknown word prints
`Argument "bogus" is unknown, try "tc monitor help".` and exits 255; `file`
with no value is NEXT_ARG's `Command line is not complete`, 255; the parser
is `matches()`, so `fi` is `file`.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock: `tc monitor bogus` gives that line, rc 255. `tc monitor file`
      gives `Command line is not complete. Try option "help"`, rc 255.
      `tc monitor fi /dev/null` is accepted, rc 0.

## No patch

Nothing here is wrong on its own: it is what every tc subcommand does with
an unknown word or a missing value, and `matches()` abbreviations are kept
for compatibility. The one loose end, that the suggested `tc monitor help`
did not show `file`, is fixed by MO1. The `exit(-1)` on an unknown word ends
a `-force` batch like MO16's fopen case, but so does every `invarg()` and
`NEXT_ARG()` in tc, so it is not changed for monitor alone.

## Assessment

- Size: needs discussion (only if the batch behaviour is to change tool-wide)
- Repro: command
- Output change: none
- Related: MO1, MO16

Unsent.
