# Posting 13: `ip maddr show` device name from `/proc/net/igmp` (P6)

Write-up: [iproute2-print-json-p1-p14.md](../../iproute2-print-json-p1-p14.md), P6. Tracker row 13 in
[summary.md](../../summary.md). The 2026-11-23 draft is in [old-v0/](old-v0/).

**Status (2026-12-11): drafted and tested 2026-12-11. Not sent, no review copy mailed. My advice is to hold it
(see the decision below).**

`[PATCH iproute2-next] ip: maddr: bound the device name read from /proc/net/igmp`, base iproute2-next `4ee530ba`.
To netdev, Cc David Ahern, Stephen Hemminger. No `Fixes:` tag. One patch, no cover letter.

| Patch | Finding | Change |
|---|---|---|
| [0001](0001-ip-maddr-bound-the-device-name-read-from-proc-net-ig.patch) | P6 | `read_igmp()`: `"%d%s"` becomes `"%d%15s"`; +1/-1 |

## What happens on stock (rechecked 2026-12-11)

- `/proc/net/igmp` prints the name with a colon (`%-10s:`), so a 15-character name is 16 characters and `sscanf`
  writes its NUL at `name[16]`, one byte past `name[IFNAMSIZ]`.
- That byte is the low byte of `addr.flags`, the next member of the same `struct ma_info`. `ip maddr` never sets
  `addr.flags`, so a zero is written over a zero.
- **Nothing is visible on any build**: plain, `-O2 -D_FORTIFY_SOURCE=3`, ASan and UBSan all print the right name
  and exit 0 ([harness](verify/harness.txt)). The write stays inside the object, so the sanitizers do not report it.
- The other two readers (`/proc/net/dev_mcast`, `/proc/net/igmp6`) print the name with no colon (`%-15s`), so 15
  characters fit. They are left alone.
- Since `b8cdda55` (2026-07) `read_igmp()` runs only when the kernel does not report `IFA_MC_USERS`, that is
  before v7.3. On 7.3 and later the names come from netlink.

## Decision for Dave: send or hold

I would **hold** this one. The reasons:

1. No user sees anything, on any kernel or build. Under Stephen's rule it is a tidy-up, not a fix.
2. The code is a fallback for old kernels only.
3. Yuyang Huang is changing this file now: `[PATCH iproute2-next v2 1/1] ipmaddr: read link-layer multicast
   addresses via netlink` (2026-12-01, not applied on `4ee530ba`). It does not touch this line and applies after
   our patch with `git am --3way`, but a second patch on the same file in the same weeks is noise for David.

If it is sent, it is one line and the message says plainly that the output is not affected. It could also ride
along as a "while here" line the next time we have a real change in `ip/ipmaddr.c`.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, patched | 35 warnings, same as stock |
| The struct and conversion in a [harness](verify/harness.c), `%s` and `%15s` | `%s`: 16 characters stored, low byte of `addr.flags` cleared; `%15s`: 15 stored, `addr.flags` untouched; ASan and UBSan silent on `%s` ([log](verify/harness.txt)) |
| [Name table](verify/maddr-names.sh), 15 rows, user namespace (`unshare -rn`, host kernel 7.3.5, netlink path), stock and patched | 0 of 15 fail on both ([stock](verify/names-stock.txt), [patched](verify/names-patched.txt)) |
| Same table with `read_igmp()` forced ([test-only diff](verify/force-procfs-test-only.diff), UBSan builds; strace shows `/proc/net/igmp` opened), stock and patched | 0 of 15 fail on both, no UBSan report ([stock](verify/names-procfs-stock.txt), [patched](verify/names-procfs-patched.txt)) |
| Full text and JSON output on the forced path, stock against patched | identical ([stock](verify/output-procfs-stock.txt), [patched](verify/output-procfs-patched.txt)) |
| Table with dash, busybox sh and bash `--posix`, all four builds | 0 fail ([log](verify/names-summary.txt)) |
| Same table as root in QEMU | same as the user namespace: 0 of 15 rows fail with every build; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| Static analysers on `ip/ipmaddr.c` | 0 new; cppcheck drops one `invalidscanf` line ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | one warning, "unchecked sscanf return value", on the changed line; the line was unchecked before and the patch does not change that |
| shellcheck (`-s sh`) on the table script | clean |
| `git am` on a fresh `4ee530ba` | same tree as tested |
| lore search (`ipmaddr`, `s:maddr`, `read_igmp`, since 2026-06) | no duplicate; Yuyang Huang's netlink series is on the same file (above). Petr Vorel's 2017 "fix igmp parsing when iface is long" added the colon handling |

The commit message has no command to run; its example is the `/proc/net/igmp` line, copied from this kernel.

## Test rows

Each row has a kind, a description and the expected value (the whole device name, or a line count). The table
cannot fail on stock, because the stray byte changes nothing. It is here to show the output is the same, and it
is not offered as a testsuite patch.

| positive | negative | boundary | corner |
|---|---|---|---|
| 1-character name with `dev`, text and JSON, and with no filter; 14-character name with `dev`, text and JSON, and with no filter in JSON | unknown device: empty list; the 15-character name less its last character: empty list | 15-character name with `dev` and with no filter, text and JSON; its IPv4 group is listed under it | 15-character name given without the `dev` word; 14-character name's IPv4 group listed once |

## Sibling sweep

Every `sscanf`/`fscanf` in the tree with an unbounded `%s` or `%[`:

| Site | Bounded by |
|---|---|
| `ip/ipmaddr.c:107` (`dev_mcast`), `:190` (`igmp6`): name | the kernel's `%-15s`, no colon; 15 characters fit. `hexa[256]` is read from `buf[256]` |
| `ip/ipmaddr.c:152` (`igmp`) | **this patch** |
| `lib/names.c:31-38`, `lib/rt_names.c:49-52` | source line and destination are both `NAME_MAX_LEN` (512) |
| `misc/nstat.c:126` | `idbuf[sizeof(buf)]` |
| `ss/summary.c:88` | `buf[256]` into `id[256]` and `rem[256]` |
| `tc/m_ct.c:168` | `strlen(str) >= 32` refused first |
| `tc/m_ematch.c:68`, `:106` | `buf[512]` into `namebuf[512]` |

## Not covered

- The unchecked `sscanf` return values in the three readers. Old behaviour, not touched.
- Not run on a kernel before v7.3, where `read_igmp()` runs without the test-only change.
- No testsuite patch (see "Test rows").

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 1 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

Yuyang Huang's change is now merged (`69369c5c`, link-layer entries via netlink). This patch still applies and `/proc/net/igmp` is still only the fallback for older kernels. Advice unchanged: hold.

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
