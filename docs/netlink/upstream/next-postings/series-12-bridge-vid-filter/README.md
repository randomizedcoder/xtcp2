# Series 12: bridge show filter VLAN ID and `tunnelshow -s` (B5, B22)

Write-up: [iproute2-bridge-print-paths.md](../../iproute2-bridge-print-paths.md), B5 and B22. Tracker rows 33 and
38 in [summary.md](../../summary.md).

**Status: drafted and tested 2026-12-11. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/3] bridge: show filter VLAN ID and tunnelshow -s` (two changes, then an optional test
patch), base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger, Ido Schimmel, Nikolay
Aleksandrov, `bridge@lists.linux.dev`. No `Fixes:` tag.

| Patch | Finding | Change |
|---|---|---|
| 1/3 `bridge: check the VLAN ID given to the show filters` | B5 | `atoi()` to `get_unsigned(..., 10)` plus `>= 4096` at the four show filters: `vlan show`/`tunnelshow` and `vlan global show` (`bridge/vlan.c`), `mdb show` (`bridge/mdb.c`), `fdb show vlan` (`bridge/fdb.c`); +12/-4 |
| 2/3 `bridge: vlan: show the tunnels for tunnelshow with -s` | B22 | `vlan_show()` takes the tunnel path for `tunnelshow` with or without `-s`; +1/-1 |
| 3/3 `testsuite: add bridge show filter and tunnelshow -s tests` | - | `tests/bridge/vlan/show_vid.t` (28 rows), `tests/bridge/vlan/tunnelshow_stats.t` (13 rows) |

## Decisions for Dave

1. **Patch 1 refuses commands that exit 0 today.** `vid abc`, `vid 5x`, `vid ""`, `vid 0x5` (all shown
   unfiltered or as the leading digits today), and `vid -1`, `vid 4096` and above (header only today) now print
   `Error: argument "abc" is wrong: invalid VLAN ID` and exit 255. A script that passes a correct number sees no
   change: `vid 0` is still "no filter", `vid 010` is still 10 (base 10, as `atoi()`), `vid 4095` still matches
   nothing.
2. **Earlier work on the list.** William Gonzalez posted `[PATCH] bridge: vlan: reject reserved VLAN ID 4095`
   (2026-05-11) and `[PATCH] bridge: tighten VLAN parsing` (2026-08-01, 136 lines, a `get_vlan()` helper in
   `lib/utils.c` for every bridge VLAN argument). Stephen refused the second for having no commit message and no
   sign-off, and said the idea was good. In May he had asked for `atoi()` to go and suggested `get_u16()` or a
   shared helper. Nothing followed since August and nothing is in the tree. Our patch 1 is the show-filter part
   only. The note below `---` in 1/3 names that thread; delete the paragraph if you would rather not. Stephen may
   ask for the helper instead of four open-coded checks.
3. **Patch 2 changes what `-s vlan tunnelshow` prints** (statistics today, tunnels after). No one can want the
   present output from a command named tunnelshow, but it is a change in output for the same command line.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, stock and each patch | 35 warnings each, none new ([static](verify/static.txt)) |
| Testsuite in a user namespace (`unshare -rn`, host kernel 7.3.5), stock `bridge`, dash | FAILED: show_vid 14 of 28, tunnelshow_stats 9 of 13 ([log](verify/testsuite-userns.txt)) |
| Same, after patch 1, then patch 2 | show_vid 0 from patch 1 on; tunnelshow_stats 9, then 0 |
| Same, patched, with busybox sh and bash `--posix` | PASS |
| Testsuite as `testsuite/Makefile` runs it (`unshare -n`, root, QEMU) | same counts as the user namespace run, stock and after each patch; patched passes with dash, busybox sh and bash `--posix`; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| Existing `tests/bridge/vlan/show.t` and `tunnelshow.t`, stock and patched | PASS both ([log](verify/existing-tests.txt)) |
| The commands in the messages, as written ([script](verify/message-commands.sh)) | stock: `vid abc` is rc 0 and unfiltered in all five commands; `-s vlan tunnelshow` prints statistics. Patched: `invalid VLAN ID`, rc 255; tunnels ([log](verify/message-commands.txt)) |
| Static analysers on `bridge/vlan.c`, `fdb.c`, `mdb.c` | 0 new (clang-tidy and clang each lose 4 lines) |
| `checkpatch.pl --no-tree --strict` | 1-2 clean; 3 reports only the execute bit on the `.t` files (the testsuite needs it) and the new-file MAINTAINERS reminder ([log](verify/checkpatch.txt)) |
| shellcheck (`-s sh`) on both tests | clean (only the SC1091 note for `lib/generic.sh`) |
| `git am` of 1-3 on a fresh `4ee530ba` | same tree as tested (`d8eadb75`) |
| lore search (`bridge vlan atoi`, `bridge tunnelshow`, bridge `vid filter` since 2026-06) | no open duplicate; see decision 2 |
| Sibling sweep (`= atoi(*argv)` over the tree) | the bridge add/del/get/flush VLAN arguments, `bridge/link.c` (`mcast_router`, `cost`, `priority`), `bridge/vni.c`, `ip/iplink.c:904` (`index`). None is a show filter; left alone, see below |

## Test rows

Each row has a description (`positive:`, `negative:`, `boundary:`, `corner:`) and the expected result: for
show_vid the exit status and the number of lines printed (header not counted), for tunnelshow_stats the exit
status, what was printed (`tunnels`, `stats`, `none`) and the number of lines with a tunnel id.

| File | positive | negative | boundary | corner |
|---|---|---|---|---|
| show_vid (28) | no vid; vid 5 with `vlan show`, `-d`, `-s`, `tunnelshow`, `global show`, `mdb show`, `fdb show vlan` | `abc` in each of the seven forms; `5x`; `-1`; empty | 1, 4094, 4095 (accepted, nothing shown), 4096 and 65541 (refused); `fdb show vlan 4096` | `vid 0` is no filter; `010` is 10; `0x5` refused; a vid the port does not have |
| tunnelshow_stats (13) | tunnelshow alone, with `-s`, `-s dev`, `-s vid`, `-d`, `-s -d`, `-s -j`; `-s vlan show` still prints statistics | `-s tunnelshow` on a device that is not there | tunnel id 1 and 16777215 with `-s` | a port with no tunnel; `-s` given twice |

## Not covered

- The write paths still use `atoi()`: `bridge vlan add/del/set`, `vlan global set`, `fdb add/del/get/flush vlan`,
  `mdb add/del/get/flush vid` (B91-B95, B116 in [iproute2-bridge-write.md](../../iproute2-bridge-write.md)). B116
  is held for the FDB flush follow-up series ([next-3](../../kernel-postings/next-3/)). Keeping them out keeps this
  patch to the show filters.
- `vid 0 vid 5` still escapes the duplicate check (the first value leaves the filter at 0), and in a `-batch`
  file a second `vid` line is still a duplicate (B28, B29). The filter is a static with 0 as "not set".
- `vid 4095` is accepted and matches nothing; the tree's own add path accepts 4095 too.
- The `-s tunnelshow` header: after patch 2 it is the plain tunnelshow header and output; `-s` is ignored there.
  The man page says nothing either way and is not changed.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 4 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org idosch@nvidia.com razor@blackwall.org bridge@lists.linux.dev |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
Series 12 rerun on `69369c5c` in a user namespace: same counts, stock 14 of 28 and 9 of 13, patched 0 ([log](verify/testsuite-userns-69369c5c.txt)).
