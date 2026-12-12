# W9: a percent rate on a device with no speed gives three messages

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W9.

## The bug

`htb rate 10%` on a dummy: read_prop() (lib/utils.c:53) cannot read
`/sys/class/net/DEV/speed` (the kernel returns EINVAL), prints two lines, and
htb adds `Illegal "rate"` and its usage.

## No patch

Present on origin/main, but the command fails as it should and the first
line does say the speed is unknown. What remains is wording, and there are
several reasonable choices (one line or two, in read_prop() or in
parse_percent_rate(), with or without the errno).

Direction, if wanted: have parse_percent_rate() print one line, "device DEV
has no known speed; a percent rate cannot be used", and drop the "Failed to
parse" line for this case.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock (`unshare -rnm`, sysfs mounted, dummy d0):
      `tc class add dev d0 parent 1: classid 1:1 htb rate 10%` prints
      `property "speed" in file /sys/class/net/d0/speed is currently unknown`,
      `Failed to parse /sys/class/net/d0/speed`, `Illegal "rate"`, usage; rc 1.
- [ ] No patch, nothing else run.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text (if changed)
- Related: posting 16 (read_prop double fclose) touches the same function

Unsent.
