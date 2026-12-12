# AC16: a pps-only policer prints `rate 0bit burst 0b mtu 4Gb`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC16.

## The bug

`print_police()` prints rate, burst and mtu unconditionally, so a packet-rate policer shows a zero byte rate.

## No patch

This output is intended and pinned: the commit that added pps policing, cf9ae1bd3118 ("police: add
support for packet-per-second rate limiting"), shows exactly this line in its message, and the kernel
selftest matches it (`police 0x1 rate 0bit burst 0b mtu (4Gb|4096Mb) pkts_rate 1000 pkts_burst 200`,
tdc police.json). Hiding the zero rate would break that test. Recorded only.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `action police pkts_rate 1000 pkts_burst 10` -> `police 0x3 rate 0bit burst 0b mtu 4Gb pkts_rate 1000 pkts_burst 10`.
- tdc grep as above.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text, if ever changed
- Related: AC14.

Unsent.
