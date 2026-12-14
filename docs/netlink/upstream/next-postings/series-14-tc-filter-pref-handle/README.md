# Series 14: `tc filter` pref above 65535 in show, handle that is not a number (L40, F5)

Write-up: [iproute2-tc-filter.md](../../iproute2-tc-filter.md), L40 and F5. Tracker rows 47 and 48 in
[summary.md](../../summary.md). Replaces the old drafts [19](../19-tc-filter-show-pref-range/) and
[20](../20-tc-filter-handle-check/): same diffs, rebased, new messages, tests added.

**Status: drafted and tested 2026-12-11. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/3] tc: filter: pref above 65535 in show, handle not a number` (two changes, then an
optional test patch), base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger, Jamal Hadi
Salim. No `Fixes:` tag.

| Patch | Finding | Change |
|---|---|---|
| 1/3 `tc: filter: refuse a pref above 65535 in show` | L40 | `tc_filter_list()` adds `\|\| prio > 0xFFFF`, the test `tc_filter_modify()` and `tc_filter_get()` already have; +1/-1 |
| 2/3 `tc: refuse a handle that is not a number for basic, cgroup and matchall` | F5 | `strtol(handle, NULL, 0)` with a `LONG_MIN`/`LONG_MAX` test becomes `get_u32()`, as in bpf, flow, flower, fw, route; +3/-13 |
| 3/3 `testsuite: add tc filter pref and handle tests` | - | `tests/tc/filter_show_pref.t` (16 rows), `tests/tc/filter_handle.t` (37 rows: 11 for cgroup, 13 each for basic and matchall) |

## Decisions for Dave

1. **Patch 2 refuses commands that exit 0 today.** `handle 1junk`, `handle foo`, `handle 0x`, `handle 1.5`, an
   empty handle and a handle of 2^32 or more are accepted now (the filter gets handle 1, or the low 32 bits) and
   are refused with the patch. These are typos, so an old script is unlikely to depend on them, but it is the
   same shape as series 9 patch 3. It drops out cleanly: patch 1 does not depend on it, and the test patch would
   lose `filter_handle.t`.
2. **Patch 2 also refuses `handle -1`.** Today basic, cgroup and matchall read it as 0xffffffff. `get_u32()`
   refuses it on 64-bit (and accepts it on 32-bit until posting 24 goes in). bpf, flow, flower, fw and route
   already refuse it. It is said in the notes below `---` of patch 2. No test row, because the result depends on
   the word size.
3. **Patch 1 is the safer one.** It changes only `show` with a pref above 65535, which lists the wrong filters
   today (`pref 65536` lists every filter). It is fine to send alone.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, each patch | 35 warnings, as stock; none in the touched files |
| Testsuite in a user namespace (`unshare -rn`, host kernel 7.3.5), stock `tc` | FAILED: filter_show_pref 5 of 16, filter_handle 21 of 37 ([log](verify/testsuite-userns.txt)) |
| Same, after patch 1, then 2 | filter_show_pref 0 from patch 1 on; filter_handle 21, then 0 |
| Same, all three builds, with busybox sh and bash `--posix` | same counts as dash |
| Testsuite as `testsuite/Makefile` runs it (`unshare -n`, root, QEMU) | same counts as the user namespace run, stock and after each patch; patched passes with dash, busybox sh and bash `--posix`; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| The commands in the messages, as written ([script](verify/message-commands.sh)) | stock: `pref 70000` and `pref 65536` list the pref 4464 filter, rc 0; `1junk`, `foo`, `4294967297` add filters with handle 0x1, rc 0. Patched: `invalid preference`, rc 255; `Illegal handle`, rc 1, nothing added ([stock](verify/message-commands-stock.txt), [patched](verify/message-commands-patched.txt)) |
| Wider probe: add, del, get with pref 70000; eight handles on three kinds ([probe.sh](verify/probe.sh)) | add, del and get refuse pref 70000 on stock already (`invalid priority value`, rc 255); only the lines for show and for the bad handles differ ([stock](verify/probe-stock.txt), [patched](verify/probe-patched.txt)) |
| Static analysers on `tc/tc_filter.c`, `tc/f_basic.c`, `tc/f_cgroup.c`, `tc/f_matchall.c` | 0 new; clang 96 to 93 ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | 1-2 clean; 3 reports only the execute bit on the `.t` files (the testsuite needs it) and the new-file MAINTAINERS reminder |
| shellcheck (`-s sh -S warning`) on both tests | clean; at info level it notes the unquoted `$opts` (word splitting is wanted) |
| `git am` of 1-3 on a fresh `4ee530ba` | same tree as tested |
| Sibling sweep on `4ee530ba` | `strtol(handle`: these three files only. `TC_H_MAKE(prio<<16, ...)`: three sites in `tc/tc_filter.c`, the other two already test `prio > 0xFFFF` |
| lore search (`dfn:` on the four files, `tc filter show pref`, `matchall handle strtol`, since 2026-06) | no duplicate. A posted `[PATCH iproute2-next 7/7] tc: put help to stdout and usage to stderr` touches the usage functions of the same files, not these lines; recheck `git am` if it lands first |

## Test rows

Each row has a description (`positive:`, `negative:`, `boundary:`, `corner:`) and the expected result: the exit
status and the handles listed (show) or the handle the new filter has (add). Both tests use a dummy device with
`clsact` and skip when the kernel has no clsact or matchall. filter_handle skips a kind the kernel lacks.

| File | positive | negative | boundary | corner |
|---|---|---|---|---|
| filter_show_pref (16) | no pref; pref 1; 4464; 0x1170; a pref with no filter | 70000; not a number; -1 | 65534; 65535; 65536; 65537; 4294967295; 4294967296 | pref 0 lists every pref; 131073 |
| filter_handle (per kind) | 1; 0x10; 010 | `1junk`; `foo`; `0x`; `1.5` | 4294967295; 4294967296; 4294967297; 0 (kernel chooses; not cgroup) | empty handle; no handle (not cgroup) |

Stock fails: show pref 70000, 65536, 65537, 4294967295, 131073; and for each kind the four negative rows, the
two handles above 2^32 - 1 and the empty handle.

## Not covered

- F6: u32's `get_u32_handle()` (`800.0:1zz` read as `800::1`). A different parser, not the same one-line pattern.
- `bstrtoul()` in `tc/m_ematch.c` and `tc/em_u32.c:84` take trailing junk in ematch numbers (found by the
  2026-11-28 sibling check). Not drafted.
- `limits.h` may now be unused in the three classifier files. Left alone to keep the diff small.
- The error text differs between show (`invalid preference`) and add (`invalid priority value`). Old, not touched.
- Not run in QEMU by this draft; `ktest.sh` for it is in the scratchpad (`w6/ktest.sh`).

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 4 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org jhs@mojatatu.com |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
