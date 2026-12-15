# Posting 25: `ip link change ... type vti` moves the tunnel to another device

From the 2026-11-28 sibling check in [summary.md](../../summary.md) ("New findings worth a draft first", item 2).

**Status (2026-12-11): drafted and tested. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/2] ip: vti: keep the tunnel's device on change` (one change, then an optional test patch),
base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger. No `Fixes:` tag. If asked: the u8 read
came with `9f1370c0` (2017, "netlink route attribute cleanup").

| Patch | Change |
|---|---|
| 1/2 `ip: vti: keep the tunnel's device on change` | `IFLA_VTI_LINK` read with `rta_getattr_u32()` instead of `rta_getattr_u8()` in `ip/link_vti.c` and `ip/link_vti6.c`; +2/-2 |
| 2/2 `testsuite: add an ip link change type vti test` | `tests/ip/link/change_type_vti.t`, 22 rows |

## The bug

`ip link change X type vti ...` first reads the tunnel's options, then sends them all back with the changes. The
bound device's ifindex is read as a u8. With the device at ifindex 257, any change (for example `ikey 6`) binds the
tunnel to ifindex 1, which is `lo`. At 256 or 65536 the tunnel is left with no device. Exit status 0 each time.

Who meets it: a host with more than 255 interfaces created since boot (containers, veth pairs), which then changes
a vti tunnel that was added with `dev`.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build (`nix run path:.#build`) | 35 warnings stock, 35 patched |
| Test in a user namespace (`unshare -rn`), dash | stock 8 of 22 fail, patched 0 ([log](verify/testsuite-userns.txt)) |
| Same as root in QEMU, kernel 7.4-rc, as `testsuite/Makefile` runs it | same: stock 8 of 22 fail, patched 0; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| Same, patched, busybox sh and bash `--posix` | PASS |
| The commands in the message, as written ([script](verify/message-commands.sh)) | stock: `v0@lo`, `dev lo`; patched: `v0@d0`, `dev d0` ([log](verify/message-commands.txt)) |
| Static analysers on the two files | 0 new ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | 0/2 and 1/2 clean; 2/2 reports only the execute bit on the `.t` file (the testsuite needs it) and the new-file MAINTAINERS reminder |
| shellcheck `-s sh -S warning` | clean |
| `git am` of 1-2 on a fresh `4ee530ba` | same tree as tested |
| Same pattern elsewhere (`rta_getattr_u8` on a link or ifindex attribute, whole tree) | only these two sites |
| lore search (`IFLA_VTI_LINK`, `link_vti rta_getattr_u8`) | no duplicate |

## Test rows

Each row binds a vti or vti6 tunnel to a dummy device with a given ifindex, runs `ip link change`, and expects the
exit status and the device the tunnel is bound to afterwards. 11 rows for each of vti and vti6.

| Class | Rows |
|---|---|
| positive | change ikey with the device at ifindex 100; change to another device; change ikey and device |
| negative | change to a device that is not there (refused, device kept) |
| boundary | ifindex 255, 256, 257, 65536, 2147483647 |
| corner | change with no options; tunnel with no device |

Stock fails the four boundary rows above 255, for both types.

## Not covered

- The row "change with no options" passes on stock too: `ip` sends nothing to change in that case.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 3 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
