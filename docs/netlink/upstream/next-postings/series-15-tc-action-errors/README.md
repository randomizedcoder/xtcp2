# Series 15: `tc actions` error messages (AC8, AC33)

Write-up: [iproute2-tc-action.md](../../iproute2-tc-action.md). Tracker row 65 in [summary.md](../../summary.md).
Replaces the 2026-11-27 drafts [AC08](../tc-action/AC08-failed-get-unknown-command/) and
[AC33](../tc-action/AC33-police-rate-avrate-no-message/) (old `main`, old message style).

**Status: drafted and tested 2026-12-11. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/3] tc: actions: two error message corrections` (two changes, then an optional test
patch), base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger, Jamal Hadi Salim. No
`Fixes:` tag.

| Patch | Finding | Change |
|---|---|---|
| 1/3 `tc: actions: stop after a failed get or delete` | AC8 | `tc_action_gd()` returns -1, not 1, when the request fails (and on the `Dump terminated` path in the same function); +2/-2 |
| 2/3 `tc: police: say why rate with avrate is refused` | AC33 | `act_parse_police()` prints `'rate' and 'avrate' are not allowed in same action.` before it returns -1; +3/-1 |
| 3/3 `testsuite: add a test for tc action error messages` | - | `tests/tc/action_errors.t` (19 rows) |

What a user sees today:

```
# tc actions get action gact index 99
Error: TC action with specified index not found.
We have an error talking to the kernel
Command "action" is unknown, try "tc actions help".
```

The third line is wrong. A delete of an action that is not there prints it too, and so does a line in a batch.
For AC33, `tc actions add action police rate 1mbit burst 10k avrate 1mbit` prints only `bad action parsing`.

## Decisions for Dave

- **No patch changes a command that exits 0 today, and no exit status changes.** Patch 1 removes one stderr
  line; patch 2 adds one.
- **Patch 2 is message-only and the weaker of the two.** It drops out cleanly; the test would lose 4 rows.
- **AC9 is left out on purpose.** `tc actions get` with no action prints `total acts 0` and exits 0. The old
  [AC09 draft](../tc-action/AC09-get-with-no-action/) makes that an error, so it changes an rc-0 command.
- The old AC33 draft had `Fixes: 45c68379112a`. It is removed, by the 2026-12-08 rule.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, each patch | 35 warnings, the same as stock |
| Testsuite in a user namespace (`unshare -rn`, kernel 7.3.5, dash), stock `tc` | FAILED: 11 of 19 ([log](verify/testsuite-userns.txt)) |
| Same, after patch 1, 2 | 4, then 0 |
| Same, patched, with busybox sh and bash `--posix` | PASS |
| Testsuite as `testsuite/Makefile` runs it (`unshare -n`, root, QEMU) | same counts as the user namespace run, stock and after each patch; patched passes with dash, busybox sh and bash `--posix`; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| The commands in the messages, as written ([script](verify/message-commands.sh)) | stock: the `Command "action" is unknown` line, and no reason for police. Patched: line gone; reason printed. rc 255 in all four ([log](verify/message-commands.txt)) |
| Static analysers on `tc/m_action.c`, `tc/m_police.c` | 0 new ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | 1-2 clean; 3 reports only the execute bit on the `.t` file (the testsuite needs it) and the new-file MAINTAINERS reminder ([log](verify/checkpatch.txt)) |
| shellcheck (`-s sh`) on the test | clean |
| `git am` of 1-3 on a fresh `4ee530ba` | same tree as tested ([hashes](verify/git-am.txt)) |
| lore search (`tc_action_gd`, `"tc actions" get "is unknown"`, `police avrate "not allowed in same action"`, `s:"tc: actions"` since 2026-06) | no duplicate; the only recent hit is our own merged series 1 |
| Sibling sweep on `4ee530ba` | `do_action()` is the only command loop in tc that goes round again on a positive return. The other `return 1` sites (`tc_act_list_or_flush()`, `tc_filter.c`) are returned straight out. Same result as the [2026-11-28 check](../SIBLINGS.md) |

A user namespace cannot add or delete an action with `tc actions add` (the kernel answers EPERM). The test
makes its action through a filter, which works in both, so the rows give the same result with and without
root. As root "delete an action that is not there" reaches ENOENT rather than EPERM; the expected words are
the same.

## Test rows

Each row has a description (`positive:`, `negative:`, `boundary:`, `corner:`) and the expected result: the exit
status, then what tc said on stderr as words (`kernel` the kernel refused the request, `unknown` a word read as
an unknown command, `parse` the action did not parse, `reason` the new police message, `other`, `none`).

| Part | positive | negative | boundary | corner |
|---|---|---|---|---|
| get and delete (11) | get an action that is there (text and JSON) | get one that is not there (text and JSON); delete one that is not there; delete one bound to a filter; get of an unknown kind | get index 0; get index 4294967295 | get with no index; a batch with a failed get and then a good one |
| police (8) | rate with burst; pkts_rate with pkts_burst | rate with avrate; avrate then rate; the same in a filter (rc 1); rate with no burst | rate 8bit with avrate 8bit, the lowest rate that is not 0 | police with nothing |

Stock fails the 7 rows that expect `kernel` alone (it adds `unknown`) and the 4 that expect `reason`.

## Not covered

- AC9 (bare `get` exits 0), see above. AC6 landed in series 1. AC38 (a get above MAX_MSG) is not in this series.
- `police rate 1bit avrate 1bit` is not refused by this check, because 1bit is 0 bytes a second. Old behaviour,
  not touched.
- `tc actions get action gact index 1 get action gact index 2` reads the second `get` as an action kind
  (`non existent action: get`). Old behaviour, not touched.
- The success path of `actions delete` needs root and an unbound action; the test does not cover it.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 4 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org jhs@mojatatu.com |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
