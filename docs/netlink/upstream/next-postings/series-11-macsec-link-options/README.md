# Series 11: `ip link add ... type macsec` address, port and replay window (MS2, MS4, MS3)

Write-up: [iproute2-macsec.md](../../iproute2-macsec.md). Rank 7 (MS2, MS3) and 12 (MS4) of the 2026-12-09 findings
in [summary.md](../../summary.md).

**Status (2026-12-11): drafted and tested. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/4] ip: macsec: address, port and replay window` (three changes, then an optional test
patch), base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger. No `Fixes:` tag. Optional Cc:
Sabrina Dubroca (macsec author).

| Patch | Finding | Change |
|---|---|---|
| 1/4 `ip: macsec: refuse an address with no port` | MS2 | `get_sci_portaddr()` fails with "expected port after address"; +5/-1 |
| 2/4 `ip: macsec: show the replay window as unsigned` | MS4 | `print_int "%d"` to `print_uint "%u"`, text and JSON |
| 3/4 `ip: macsec: accept a replay window of 4294967295` | MS3 | a `bool window_set` replaces the `-1` sentinel |
| 4/4 `testsuite: add an ip link add type macsec test` | - | `tests/ip/link/add_type_macsec.t`, 25 rows |

## Decisions for Dave

1. **Patch 1 changes a command that exits 0 today.** `ip link add link eth0 ms0 type macsec address MAC` makes a
   device today, with the SCI built from the given address and port 0. With the patch it prints an error and exits
   255. The same shape as series 9 patch 3. It is the one case here a user could meet (the address is silently
   used with a port nobody chose), but Stephen may read it as breaking a working command. It drops out cleanly: 2
   and 3 do not depend on it, and the test loses two rows.
2. **Patches 2 and 3 are the weakest of this batch.** A replay window of 2^31 or more is not a realistic input.
   By Stephen's rule they are tidy-ups for iproute2-next at most. Sending 1 alone, or holding the whole series,
   are both reasonable.
3. **`replay off window N` is left alone.** It exits 0 and the window is not shown; the kernel does not report a
   window while replay protection is off. Refusing it would break a working command for no gain. It is in the test
   as a corner row.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, each patch | no new warnings |
| Test in a user namespace, dash, stock | 5 of 25 fail ([log](verify/testsuite-userns-each-patch.txt)) |
| Same, after patch 1, 2, 3 | 3, 1, 0 |
| Same as root in QEMU, kernel 7.4-rc | same counts: 5, 3, 1, 0; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| Same, patched, busybox sh and bash `--posix` | PASS |
| The commands in the messages, as written ([script](verify/message-commands.sh)) | stock: rc 0 and `sci 0200000000100000`; `window -2147483648`; window 4294967295 refused. Patched: rc 255, no device; `window 2147483648`; `window 4294967295` ([log](verify/message-commands.txt)) |
| Static analysers on `ip/ipmacsec.c` | 0 new ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | 0/4 to 3/4 clean; 4/4 reports only the execute bit and the MAINTAINERS reminder |
| shellcheck `-s sh -S warning` | clean |
| `git am` of 1-4 on a fresh `4ee530ba` | same tree as tested |
| Same pattern elsewhere (`-1` kept in a u32 to mean "not given") | `ip/iplink_can.c:149` (pwm), `ip/xfrm_state.c:310,807` (pcpu_num): seen, not changed, no user-visible case found |
| lore search (`macsec iproute2`, `ipmacsec window`, since 2026-06) | no duplicate |

## Test rows

Each row adds a macsec device with the given options and expects the exit status, the SCI and the replay window
shown (text/JSON).

| Class | Rows |
|---|---|
| positive (5) | no options; `port`; `address` and `port`; `sci`; `replay on window 32` |
| negative (9) | `address` with no port (alone, with another option); address or window not a number; `port 0` (alone, with address); `port 65536`; `port` before `address`; `replay on` with no window; `window` with no `replay` |
| boundary (8) | `port 65535`; window 0, 2147483647, 2147483648, 4294967294, 4294967295, 4294967296; `replay off` |
| corner (3) | `window` before `replay on`; `replay off window 32`; `port 1 replay off` |

Stock fails: the two `address` with no port rows, and windows 2147483648, 4294967294, 4294967295.

## Not covered

- MS1 (big-endian only, lead), MS5 (trailing words ignored), MS6 (column spacing).
- `ip macsec add` (the genetlink side) is not touched.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 5 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
