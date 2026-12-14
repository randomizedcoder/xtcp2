# MO4: `tc -j monitor` prints text, rc 0

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO4.

## The bug

`do_tcmonitor()` never calls `new_json_obj()`, so the printers take their
text branch. `ip monitor` and `bridge monitor` do not call it either (no
`json` in ip/ipmonitor.c or bridge/monitor.c).

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock: `tc -j monitor file cap.bin` (an rtmon capture) prints the same
      text as without `-j`, rc 0.
- [x] Experiment, not a patch: with `new_json_obj(json)` before
      `rtnl_from_file()`/`rtnl_listen()` and `delete_json_obj()` after the
      file, the capture's 16 qdisc, class, filter and chain events print as
      one valid JSON array (parsed with python).
- [x] Same experiment with `-ts`: invalid JSON. `print_timestamp()` writes
      `"timestamp_short":...` outside any object.
- [ ] Not run: action events under the experiment (the test namespace may
      not create actions), a live `-j` monitor.

## No patch

No small safe fix; it needs a decision. The options:

- Open a JSON array as above. That also needs the stamp moved inside each
  event's object, MO8, and AC4/AC5 (the action words and the flush line are
  `fprintf`); a live monitor never prints the closing `]`.
- Or refuse `-j` for monitor, which turns rc 0 into a failure for scripts
  that pass `-j` today.

ip and bridge monitor have the same gap, so it is one question for all three.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice)
- Related: MO8, MO9 (AC4, AC5), MO2

Unsent.
