# 24: unsigned number parsers take a minus sign

**Not sent. Redrafted 2026-12-29 as `[RFC PATCH iproute2-next]` on `f12e5bf3`; it also applies to main `dd6815bf`.**
Dave, 2026-12-29: this is a correctness issue, so improve the selftest that relies on it. Sending is Dave's decision;
[send.sh](send.sh) is a dry run only. Earlier record: B105 in [iproute2-bridge-write.md](../../iproute2-bridge-write.md).

**Order:** [kernel posting 8](../../kernel-postings/8-netdevsim-devlink-size/) first. It changes the one selftest line that
passes `' -1'`. Older copies of that selftest would still fail with a new devlink; the notes say so.

## State (2026-12-29)

- The code is the same as before (+5/-5). New: the RFC tag, and notes that name the selftest. The old note said "I found
  no such use", which was wrong; that file is in [old-2026-12-13/](old-2026-12-13/).
- The notes ask one question: should `-1` stay accepted as the maximum for 64-bit options?
- Table of 43 inputs, rerun ([logs](verify/2026-12-29/)): 64-bit stock 8 fail, patched 0; 32-bit stock 10, patched 0.
- `resource_test` on netdevsim in a VM: passes with stock devlink, fails with this patch and the current selftest,
  passes with this patch and kernel posting 8 ([logs](../../kernel-postings/8-netdevsim-devlink-size/verify/2026-12-29/)).
- A wider search for negative numbers in the kernel selftests and `Documentation/` found no second line that reaches these
  parsers. One value (`pedit ... sport set -200`) was not fully traced.
- `git am` clean on next and main; checkpatch 0/0/0; dry run: 1 mail to netdev, Stephen Hemminger, David Ahern.

What changes in the review below: rows 1, 3 and 8 are answered by the selftest patch and the question; row 7 is done
(32-bit table and checkpatch rerun). Still open: the static analysers were not rerun, lore was not searched, and scripts
outside the kernel tree cannot be checked.

## Critical review (2026-12-27). Result then: not ready, the draft breaks a kernel selftest

**Stephen's rules check (2026-12-27).** Fits S2 (iproute2-next, no "fix", no tag), S5 (the shared parsers,
not the callers), S7 and S8. That does not change the result above: not ready, because of the selftest.

**Not sent.** The patch does what it says, but its note says "I found no such use" of `-1` as the
maximum, and that is wrong. The earlier search covered the iproute2 man pages and testsuite only.

`tools/testing/selftests/drivers/net/netdevsim/devlink.sh` line 471 (Linux 7.4-rc4) runs
`devlink ... resource set $DL_HANDLE path IPv4/fib size ' -1'` to put the resource size back to the
maximum. `size` is read by `get_u64()`. Stock parses it; patched answers
`" -1" is not a number or not within range` ([log](verify/2026-12-27/devlink-selftest-line.txt)).
The selftest was not run (no netdevsim on the host); only the parse step was.

| # | Question | Answer |
|---|---|---|
| 1 | A bug a maintainer accepts? | Doubtful for `get_u64()`: a kernel selftest uses `-1` on purpose. For the 32-bit and smaller helpers on a 64-bit build, `-1` is already refused; what changes is `-0`, 20-digit negatives, and 32-bit builds. |
| 2 | Tree and tag | iproute2-next, no `Fixes:`. Unchanged. |
| 3 | What else changes | Every negative input to the five helpers is refused. One known user breaks (above). |
| 4 | One thing? | Yes, but `get_u64()` is a different case from the other four and should be split or dropped. |
| 5 | Code matches message? | Yes. `git am` on `f12e5bf3` is clean; `lib/utils.c` has not changed in these functions on next or on main (`dd6815bf`). |
| 6 | Test fails for the right reason? | Yes: 43 rows, stock 8 fail, patched 0 (64-bit, rerun today). `cmd.sh` gives the same output as the kept logs. |
| 7 | Could the run show a problem? | ASan+UBSan builds ([build-san.sh](verify/2026-12-27/build-san.sh); the first builds today were not instrumented and were redone), no report. The 32-bit table, checkpatch and the static analysers were not rerun today. |
| 8 | Not covered | Out-of-tree scripts. Kernel `Documentation/` and selftests were searched with one regular expression; the other hits (`cbs locredit`, `bond_slave prio`, `flow addend`, `pedit offset`, dpll `phase-adjust`) use signed parsers or strip the sign first. |
| 9 | Still current? | Applies. Lore not searched (403 to agents). The README's "about 1070 call sites" is not what I count today: 657 lines call the five helpers directly. |

Choices for Dave:

1. **Park it.** The gain on a 64-bit build without `get_u64()` is small (`-0` and wrapped 20-digit negatives).
2. **Smaller patch:** the four helpers without `get_u64()`, as an RFC that asks whether it is wanted.
3. **Question only:** ask whether `get_u64("-1")` as the maximum is relied on, and name the selftest.

My suggestion is 1 or 3. No new patch was written.

## Finding

`get_unsigned()`, `get_u64()`, `get_u32()`, `get_u16()` and `get_u8()` in `lib/utils.c` call `strtoul()` or
`strtoull()`, which negate a number that has a minus sign and report no error.

| Input | Stock, 64-bit | Stock, 32-bit |
|---|---|---|
| `get_u64("-1")` | 2^64-1 | 2^64-1 |
| `get_u32("-1")` | refused | 4294967295 |
| `get_u32("-18446744073709551611")` | 5 | refused |
| `get_u8("-4294967295")` | refused | 1 |
| `get_u32("-0")` | 0 | 0 |

Real command: `ip link add br0 type bridge mcast_membership_interval -1` exits 0 and sends 2^64-1.

## Patch

Each helper refuses a string that contains `-`. A `-` anywhere but the sign position was already refused as a
trailing character, so `strchr()` is enough. +5/-5 in one file.

## Results

| Check | Stock | Patched |
|---|---|---|
| `verify/helpers_test.c`, 43 rows, 64-bit | 8 fail | 0 fail |
| same, 32-bit (`pkgsi686Linux.gcc`) | 10 fail | 0 fail |
| `verify/cmd.sh`: bridge `mcast_membership_interval -1` | rc 0, set | refused, rc 255 |
| build | 0 warnings | 0 warnings |
| static (clang, clang-tidy, cppcheck, gcc analyzer) on `lib/utils.c` | | 0 new |
| checkpatch `--strict` | | clean |

`helpers_test.c` includes the five functions extracted from a tree by `extract.py`:
`python3 extract.py TREE/lib/utils.c > t.h; gcc -DHELPERS='"t.h"' helpers_test.c`.

## Open points before a send

- **Behaviour change in every caller** (about 1070 call sites). `-0` is refused too. A script that passes `-1`
  to a 64-bit option to mean "maximum" breaks. None found in the man pages or the testsuite; the note below
  `---` says so.
- **Not changed:** `get_time_rtt()` (covered by Andrii Tereshchenko's 2/9, below) and about 55 direct
  `strtoul()` callers (bridge fdb/mdb `vni` and `port`, `lib/rt_names.c`, tc handles and classids, ematch
  `bstrtoul()`, devlink, `ss`). Not surveyed one by one.
- **Not changed:** the helpers test `errno == ERANGE` without clearing `errno` first (B105).
- **Duplicate check (2026-12-08):** no posting on lore for the sign in these helpers. Stephen's `c99a85a7`
  (2026-04) refuses negatives in the `strtod()` parsers, which is a precedent.
- Send only after posting 5, and with two postings open at most.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 1 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
