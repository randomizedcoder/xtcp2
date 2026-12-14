# Posting 26: `bridge mst show` on a bridge with MST off (B10)

Write-up: [iproute2-bridge-print-paths.md](../../iproute2-bridge-print-paths.md), B10. Tracker row 31 in
[summary.md](../../summary.md).

**Status (2026-12-11): drafted and tested 2026-12-11. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/2] bridge: mst: show on a bridge with MST off` (one change, then an optional test patch),
base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger, Ido Schimmel, Nikolay Aleksandrov,
`bridge@lists.linux.dev`. No `Fixes:` tag.

| Patch | Finding | Change |
|---|---|---|
| 1/2 `bridge: mst: do not end the dump at a port with no MST state` | B10 | `print_msts()` returns 0, not -1, for a message with no `IFLA_AF_SPEC`; +1/-1 |
| 2/2 `testsuite: add a bridge mst show test` | - | `tests/bridge/mst/show.t` (17 rows) |

What a user sees today: on any bridge with MST off (the default), `bridge mst show` prints "Dump terminated" and
exits 255, in text and with `-j`, with and without `dev`. With MST on, a port in no VLAN does the same, and the
ports after it are not shown.

## Decisions for Dave

None. No command that exits 0 today changes: every changed case exits 255 today. `bridge vlan show` already
skips such a message (`bridge/vlan.c:707`), and the commit message says so.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build with patch 1 | 35 warnings, the same as stock |
| Test in a user namespace (`unshare -rn`, host kernel 7.3.5), stock `bridge` | FAILED: 10 of 17 ([log](verify/testsuite-userns.txt)) |
| Same, patched, with dash, busybox sh and bash `--posix` | PASS, 0 of 17 |
| Same, with mawk and busybox awk in place of gawk | patched 0, stock 10 with each |
| Testsuite as `testsuite/Makefile` runs it (`unshare -n`, root, QEMU) | same counts as the user namespace run, stock and after each patch; patched passes with dash, busybox sh and bash `--posix`; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| The commands in the message, as written ([script](verify/message-commands.sh)) | stock: "Dump terminated", 255; patched: header only, 0 ([log](verify/message-commands.txt)) |
| Static analysers on `bridge/mst.c` | 0 new ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | 1 clean; 2 reports only the execute bit on the `.t` file (the testsuite needs it) and the new-file MAINTAINERS reminder ([log](verify/checkpatch.txt)) |
| shellcheck (`-s sh`) on the test | SC2086 (info) twice, on `$MST`, which is split into words on purpose; nothing else |
| `git am` of 1-2 on a fresh `4ee530ba` | same tree as tested |
| Sibling sweep: other readers of `IFLA_AF_SPEC` in `bridge/` and `ip/` | none returns an error for a missing attribute |
| lore search (`bridge mst show`, `mst "Dump terminated"`, `dfn:bridge/mst.c`, since 2026-06) | no duplicate |
| `git log 4ee530ba -- bridge/mst.c` | nothing touches these lines since `dae3e5de` added them |

## Test rows

Each row makes a bridge with MST on or off, two ports, puts each port in the VLANs listed, and runs the command.
Expected is the exit status and the ports shown with their MSTIs (`rc 0: d0=0,3 d1=3`; `-` for an empty table;
JSON as printed).

| positive | negative | boundary | corner |
|---|---|---|---|
| MST on, both ports in a VLAN; a port in two MSTIs; `dev d1`; JSON | MST off (text, JSON, `dev d0`, ports in another VLAN); a device that is not there (255) | MST on and no port in a VLAN; only the first port in one; only the last port in one (text and JSON) | `dev` is the port in a VLAN, the port in none, the bridge; no bridge at all |

Stock fails the four MST-off rows, the four boundary rows and the first two corner rows.

## Not covered

- B4: after a dump that really fails, `mst show` exits 255 where the other bridge objects exit 1. Not touched.
- B11: "BUG: broken MST entry" has no newline. Not touched.
- B3: the "Cannon send dump request" typo. Not touched.
- The `dev` filter is still tested after the `IFLA_AF_SPEC` check. With `return 0` the order no longer matters, so
  it is left as it is to keep the diff to one line.
- `[PATCH iproute2-next 2/2] bridge: add cfm command` on lore (another contributor) has its own "Dump terminated"
  path; not looked at.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 3 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org idosch@nvidia.com razor@blackwall.org bridge@lists.linux.dev |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
