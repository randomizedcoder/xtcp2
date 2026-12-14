# Series 16: `tc filter get` on a block, and the pfcp seid in JSON (FL22, FL2)

Write-up: [iproute2-tc-flower.md](../../iproute2-tc-flower.md), FL22 and FL2. Tracker row 66 in
[summary.md](../../summary.md). Replaces the 2026-11-27 drafts
[FL22](../tc-flower/FL22-block-get-wants-parent/) and [FL02](../tc-flower/FL02-pfcp-seid-truncated-in-json/)
(old base, `[PATCH iproute2]`, `Fixes:` tags).

**Status (2026-12-11): drafted and tested 2026-12-11. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/3] tc: get on a block, and the pfcp seid in JSON` (two one-line changes, then an optional
test patch), base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger, Jamal Hadi Salim. No
`Fixes:` tag.

| Patch | Finding | Change |
|---|---|---|
| 1/3 `tc: filter: do not ask for a parent in get on a block` | FL22 | `tc_filter_get()` skips the "Must specify filter parent" check when a block is given; +1/-1. Covers `tc filter get block` and `tc chain get block` (same line) |
| 2/3 `tc: flower: print the whole pfcp seid in JSON` | FL2 | `flower_print_pfcp_opts()` uses `print_u64()` for the seid; +1/-1 |
| 3/3 `testsuite: add tc filter get on a block and flower pfcp_opts tests` | - | `tests/tc/filter_get_block.t` (18 rows), `tests/tc/flower_pfcp.t` (11 rows) |

The two fixes are in different files and do not depend on each other. Either can go alone.

## Decisions for Dave

- **No patch changes a command that exits 0 today.** Patch 1 makes a refused command (rc 255) work. Patch 2
  changes a JSON number only where it was wrong.
- **Patch 2 is seen by every pfcp user of `-j`, not only with a large seid:** a filter with no mask given shows
  the mask as `"seid":4294967295` on stock, and `18446744073709551615` with the patch. A script that compares the
  mask against 4294967295 would see a change. A seid below 2^32 prints as before.
- **Cc:** the old FL02 draft also had Michal Swiatkowski (author of the pfcp_opts code, `976dca372e4c`). Not on
  the Cc list here; add if wanted.
- Patch 1 is the stronger of the two: the usage text shows `tc filter get block BLOCK_INDEX` and it has never
  worked without a parent that is then thrown away.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, each patch | no new warnings (35, as stock) |
| Tests in a user namespace (`unshare -rn`, host kernel 7.3.5, dash), stock `tc` | FAILED: filter_get_block 8 of 18, flower_pfcp 8 of 11 ([log](verify/testsuite-userns.txt)) |
| Same, after patch 1, 2, 3 | filter_get_block 0 from patch 1 on; flower_pfcp 8, then 0 from patch 2 on |
| Same, patched, with busybox sh and bash `--posix` | PASS |
| Testsuite as `testsuite/Makefile` runs it (`unshare -n`, root, QEMU) | same counts as the user namespace run, stock and after each patch; patched passes with dash, busybox sh and bash `--posix`; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| The commands in the messages, as written ([script](verify/message-commands.sh)) | stock: "Must specify filter parent" twice; `"seid":591751049` and mask `4294967295`. Patched: the filter and `chain chain 5` printed; `"seid":4886718345` and mask `1099511627775` ([log](verify/message-commands.txt)) |
| Static analysers on `tc/tc_filter.c`, `tc/f_flower.c` | 0 new ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | 1-2 clean; 3 reports only the execute bit on the `.t` files (the testsuite needs it) and the new-file MAINTAINERS reminder |
| shellcheck (`-s sh`) on both tests | clean |
| `git am` of 1-3 on a fresh `4ee530ba` | same tree as tested |
| lore search (`tc filter get block`, `pfcp seid`, `flower pfcp_opts`, since 2026-06) and `git log 4ee530ba` on both files | no duplicate |
| Sibling sweep | none new. The other "Must specify" checks in `tc_filter.c` (protocol, priority, type, handle) apply to a block too; modify and show already allow a block. `seid` is the only 64-bit value in `f_flower.c` passed to `print_uint()`. The 2026-11-28 sweep ([FL02 README](../tc-flower/FL02-pfcp-seid-truncated-in-json/README.md)) lists the same pattern in devlink and rdma; not in this series |

The pfcp rows ran on the host kernel in a user namespace: `pfcp_opts` on a flower filter needs cls_flower only, no
pfcp device.

## Test rows

Each row has a description (`positive:`, `negative:`, `boundary:`, `corner:`) and the expected result: for
filter_get_block the exit status and the filter (`pref P chain C handle H`) or chain printed; for flower_pfcp the
exit status of the add, the text `pfcp_opts`, and the key and mask seid in JSON.

| File | positive | negative | boundary | corner |
|---|---|---|---|---|
| filter_get_block (18) | filter get on a block (chain 0, chain 5); chain get on a block; filter and chain get on a device with a parent | handle, pref, block or chain not there (rc 2); a device with no parent (filter, chain); neither device nor block | block 4294967295; block 0 and 4294967296 refused | a block with a parent as well; a block and a device; no handle |
| flower_pfcp (11) | seid 1 with no mask; 0x123456789 with a mask; seid and mask below 2^32 | seid not hexadecimal | seid 0xffffffff, 0x100000000, 0xffffffffffffffff; 0x10000000000000000 refused | seid 0; 0x100000001 (low half equal to seid 1); a mask with only the high half set |

On stock the filter_get_block rows that fail are every get on a block that should reach the kernel (5 filter, 2
chain, and block 4294967295). The flower_pfcp rows that pass on stock are the one with seid and mask below 2^32
and the two refused seids.

## Not covered

- Found while writing the test, not in this series and not written up: `pfcp_opts 1:` (empty seid) and
  `pfcp_opts 1` (no seid) are accepted, rc 0, and install seid `ffffffffffffffff`. A parser finding for the tc
  flower write-up; check the W-drafts in `tc-write/` for a duplicate before calling it new.
- FL21 (same function as patch 1) and FL1, FL18 (beside patch 2) are separate findings, not touched.
- `tc filter get block N` still needs `protocol`, `pref`, the kind and `handle`, as on a device.
- The get prints `filter protocol all pref 1 ...` with no `block N` in the line. Not changed.
- devlink and rdma have 64-bit values through `print_uint()` too (see the sibling row). Other tools, other
  maintainers.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 4 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org jhs@mojatatu.com |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
