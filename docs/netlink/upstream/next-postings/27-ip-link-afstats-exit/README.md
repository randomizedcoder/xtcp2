# Posting 27: `ip link afstats` exits 0 on error (P4)

Write-up: [iproute2-print-json-p1-p14.md](../../iproute2-print-json-p1-p14.md) (P4). Tracker row 22 in
[summary.md](../../summary.md).

**Status (2026-12-11): drafted and tested 2026-12-11. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/2] ip: link: return the afstats error` (one change, then an optional test patch), base
iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger. No `Fixes:` tag.

| Patch | Finding | Change |
|---|---|---|
| 1/2 `ip: link: return the afstats error` | P4 | `do_iplink()` returns what `iplink_afstats()` returns instead of 0; +2/-4 |
| 2/2 `testsuite: add an ip link afstats exit status test` | - | `tests/ip/link/afstats.t` (13 rows) |

What a user sees: `ip link afstats dev nosuch` prints `Device "nosuch" does not exist.` and exits 0. With the
patch it exits 1, the same as `ip link show dev nosuch`. In a batch file the line is now reported as
`Command failed FILE:1`.

## Decisions for Dave

None that block. Two things to know:

- No command that works today changes. Only commands that already print an error change their exit status
  (0 to 1 for a missing device).
- The two dump error paths in `iplink_afstats()` (`Cannot send dump request`, `Dump terminated`) return 1, which
  `ip` turns into exit status 255. I left them alone to keep the diff to one line of logic. They could not be
  triggered here, so the 255 is from reading the code, not from a run.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, stock and patch 1 | 35 warnings both, none new |
| Testsuite in a user namespace (`unshare -rn`), stock `ip`, dash, busybox sh, bash `--posix` | FAILED: 5 of 13 with each shell ([log](verify/testsuite-userns.txt)) |
| Same, patched | PASS, 0 failed, each shell |
| Testsuite as `testsuite/Makefile` runs it (`unshare -n`, root, QEMU) | same counts as the user namespace run, stock and after each patch; patched passes with dash, busybox sh and bash `--posix`; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| The commands in the message, as written ([script](verify/message-commands.sh)) | stock: afstats 0, show 1. Patched: 1 and 1 ([log](verify/message-commands.txt)) |
| Static analysers on `ip/iplink.c` | 0 new ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | 1: two CHECKs for `argc-1, argv+1`, which is how every neighbouring line in `do_iplink()` is written; 2: only the execute bit on the `.t` file and the MAINTAINERS reminder |
| shellcheck (`-s sh`) on the test | clean |
| `git am` of 1-2 on a fresh `4ee530ba` | same tree as tested |
| Sibling sweep (calls of `xxx(argc-1, argv+1);` with the result dropped, in ip, bridge, tc, misc, devlink, rdma, dcb, vdpa, tipc, genl) | only this one (`do_help()` returns void) |
| lore search (`afstats`, `iplink_afstats`, since 2026-06) | no duplicate. One hit, Stephen's 2026-08 `ip: follow Linux convention for help vs usage` (1/7), changes `usage()` in the same function, not the return; it is not in `4ee530ba` |

## Test rows

Each row has a description and the expected exit status.

| positive | negative | boundary | corner |
|---|---|---|---|
| all devices; one device; one device with `-j` | a device that is not there (text and `-j`); `dev` with no name (255); an unknown word (255) | a 15 character name (0); a 16 character name (1); an empty name (1) | `dev` given twice (255); batch file with one device (0); batch file with a device that is not there (1) |

The five rows that fail on stock: the missing device (text, `-j`, batch), the 16 character name, the empty name.

## Not covered

- The output of `afstats` itself. It prints only MPLS statistics, and MPLS is not available in the user
  namespace used here, so every successful row prints nothing (`[]` with `-j`).
- The dump error paths (see above).

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 3 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

checkpatch `--strict` asks for spaces in `argc-1, argv+1`; kept as in the surrounding lines.

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
