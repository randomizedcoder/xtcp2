# 24: unsigned number parsers take a minus sign

**Status (2026-12-08): drafted, review copy mailed to Dave only. Not sent to netdev.**

Target iproute2-next, no `Fixes:` tag (hardening, by Stephen's rule of 2026-12-08). Base `06b62d17`.
This is the follow-up that posting 5's note promises. Earlier record: B105 in
[iproute2-bridge-write.md](../../iproute2-bridge-write.md).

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
