# Posting 23: `ip xfrm monitor nokeys` still prints keys (X12)

Write-up: [iproute2-xfrm-print-paths.md](../../iproute2-xfrm-print-paths.md), X12. The first draft (2026-12-08,
`[PATCH iproute2]` with a `Fixes:` tag, base `06b62d17`) is kept in [old-v0/](old-v0/).

**Not sent. Current draft (2026-12-27): one `[PATCH iproute2]` in this folder, on iproute2 main `dd6815bf`
(v7.4.0).** The code is the 2026-12-11 diff unchanged (+6/-2). The two-patch iproute2-next draft, its cover letter
and its dry-run log are in [old-v1/](old-v1/). [send.sh](send.sh) is a dry run only
([output](verify/dry-run.txt)). Sending needs Dave's explicit word.

## Critical review (2026-12-27)

**Stephen's rules check (2026-12-27).** Read against S1-S8 in [summary.md](../../summary.md#stephens-rules):
fits. S1: a user sees the keys, so `[PATCH iproute2]`. S3: no tag; the commit is named in the text. S5: it
uses the printer `state list nokeys` already uses. S6: the monitor has one call that prints states;
`state get` and `allocspi` take no `nokeys` word. S7: no LLM line. S8: no test sent, no code comment.

**Correction (2026-12-27, later the same day):** the builds of the first run today were **not instrumented**. I passed the sanitizer flags in `CFLAGS_EXTRA`, which the iproute2 Makefile does not read (the compile rule reads `EXTRA_CFLAGS`), so only the runtime was linked. `run-stock.txt` and `run-patched.txt` are from those plain clang builds. Both trees were rebuilt with [build-san.sh](verify/2026-12-27/build-san.sh), the objects checked for `__asan_report` symbols, and the same script run again: [stock](verify/2026-12-27/run-stock-asan.txt), [patched](verify/2026-12-27/run-patched-asan.txt). The output is the same line for line (10 rows fail on stock, 0 on patched) and neither log has an ASan or UBSan report. Row 7 below holds for this second run only.

Verdict: **ready for Dave to read, as one patch for iproute2 main.** No defect found in the code. Three things
changed in the draft: the tree, the test patch and the message.

| # | Question | Answer |
|---|---|---|
| 1 | A bug a maintainer will accept? | Likely. The commit that added the word, `a6af9f2e6195` (2019), says it "adds a nokeys option to ip xfrm ( state show \| monitor )", and the usage text and man page list it for monitor. In the monitor only the report printer got it. |
| 2 | Tree and tag | **Changed to `[PATCH iproute2]` on main**: a user who typed `nokeys` sees keys, and Stephen takes such fixes on main (S1). No `Fixes:` tag (optional by S3); the commit is named in the text instead. Dave can add `Fixes: a6af9f2e6195` if he wants it. |
| 3 | What else changes? | Nothing without `nokeys`. With it, key bytes in NEWSA, UPDSA and DELSA events print as `<<Keys hidden>>`. No exit status, no other line. Expire events take the same call; the kernel's `build_expire()` copies the state without its keys (read in net-next `52ea7895c537`), so nothing changes there. |
| 4 | One thing? | Yes after this review: **the test patch is taken out of the send** and offered below the `---` (S8: no tests unless asked). So there is no cover letter. |
| 5 | Does the code do what the message says? | Yes. `xfrm_state_print_nokeys()` is `__do_xfrm_state_print(n, arg, true)`, the same function with one flag; the prefix words (`Deleted`, `Updated`, `Expired`), the filter and the error paths are shared. Message fixed: the example output now shows all six lines `ip` prints (the old one stopped after the key line), and it names `a6af9f2e6195`. |
| 6 | Does the test fail for the right reason? | Yes, rerun on `dd6815bf`: stock fails the 10 rows that give `nokeys` and listen for SA events, with `shown N hidden 0` where `shown 0 hidden N` is expected; the six other rows pass on both. Patched: 0 of 16 fail. Each row flushes the states first. |
| 7 | Could the run show a problem? | Both builds are ASan and UBSan (clang 21); no report in either log. Compiler warnings: 1 on both builds, the same line. The commit-message commands were run as written: stock prints the key, patched prints `<<Keys hidden>>`. |
| 8 | Not covered | `ip xfrm monitor nokeys file F` (same callback, not rerun today). `ip xfrm state get` prints keys and has no `nokeys` word; not touched. Run in a user namespace on the host kernel 7.3.5 only; the 2026-12-11 QEMU run was not repeated. |
| 9 | Still current? | Applies to main `dd6815bf` and next `f12e5bf3`. `git log dd6815bf -- ip/xfrm_monitor.c ip/xfrm_state.c` shows nothing touching `nokeys` since the draft. Not done: a lore search for a duplicate (lore refuses automated requests). Stephen's scanner fixes landed in `ip/xfrm*` on 2026-12-21, so look at the tree once more on the day of the send. |

Checks today: `git am` on `dd6815bf` clean; code identical to the tested tree (`git diff` empty against the
2026-12-11 commit rebased); [checkpatch](verify/2026-12-27/checkpatch.txt) `--strict` 0 errors, 0 warnings,
0 checks; [stock run](verify/2026-12-27/run-stock.txt), [patched run](verify/2026-12-27/run-patched.txt),
[script](verify/2026-12-27/run.sh); dry run lists netdev, Stephen Hemminger and David Ahern and contacts no
server.

Decisions for Dave: (1) main with no tag, as drafted now, or with `Fixes: a6af9f2e6195`; (2) the optional Cc
(Benedict Wong, Steffen Klassert) is still left off.

The sections below are the 2026-12-11 record of the two-patch draft; file names in them refer to
[old-v1/](old-v1/).

**Status (2026-12-11), superseded by the 2026-12-27 draft above: drafted and tested 2026-12-11. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/2] ip xfrm: monitor: hide keys with nokeys` (one change, then an optional test patch),
base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger. No `Fixes:` tag.

| Patch | Finding | Change |
|---|---|---|
| 1/2 `ip xfrm: monitor: hide the keys of SA events with nokeys` | X12 | the monitor's NEWSA/DELSA/UPDSA/EXPIRE case calls `xfrm_state_print_nokeys()` when `nokeys` was given; that function loses its `static`; +6/-2 in `ip/xfrm.h`, `ip/xfrm_monitor.c`, `ip/xfrm_state.c` |
| 2/2 `testsuite: add an ip xfrm monitor nokeys test` | - | `tests/ip/xfrm/monitor_nokeys.t` (16 rows) |

The code change is the same diff as the first draft; it applied to `4ee530ba` unchanged. The message is rewritten
and the test is new.

## Decisions for Dave

- No patch changes the exit status of any command. Output changes only when `nokeys` is given: key bytes become
  `<<Keys hidden>>`, which is what the word is documented to do.
- **Tag and tree:** this is the one draft in the queue where a real user sees a secret they asked not to see
  (keys in a log or terminal). By Stephen's rule it could carry `Fixes: a6af9f2e6195` and go to `iproute2`. It is
  drafted for iproute2-next with no tag, as the conservative choice. Your call.
- **Optional Cc:** Benedict Wong (author of the `nokeys` option, `a6af9f2e`, 2019, a google.com address that may
  be stale) and Steffen Klassert (xfrm maintainer, kernel side). Neither is in the draft's Cc.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, patch 1 | 35 warnings, the same as stock |
| Testsuite as `testsuite/Makefile` runs it (`unshare -n`, root, QEMU), stock `ip` and patched | same counts as the user namespace run, stock and after each patch; patched passes with dash, busybox sh and bash `--posix`; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| Test in a user namespace (`unshare -rn`, host kernel 7.3.5), dash, stock `ip` | FAILED: 10 of 16 ([log](verify/testsuite-userns.txt)) |
| Same, patched, with dash, busybox sh and bash `--posix` | PASS, 0 of 16 |
| The commands in the message of patch 1, as written ([script](verify/message-commands.sh)) | stock: `enc cbc(aes) 0x0001...0e0f`; patched: `enc cbc(aes) <<Keys hidden>>` ([log](verify/message-commands.txt)) |
| Static analysers on `ip/xfrm_monitor.c`, `ip/xfrm_state.c` | 0 new ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | 1 clean; 2 reports only the execute bit on the `.t` file (the testsuite needs it) and the new-file MAINTAINERS reminder ([log](verify/checkpatch.txt)) |
| shellcheck (`-s sh`) on the test | clean apart from SC2086 (the word splitting is wanted) and SC1091 |
| `git am` of 1-2 on a fresh `4ee530ba` | same tree as tested (`d3e1ef03`) |
| lore search (`xfrm monitor nokeys`, `nokeys iproute2`, `"ip xfrm" monitor keys`, since 2026-06) | no duplicate |
| `git log 4ee530ba -- ip/xfrm_monitor.c` | last change `b468824a` (stdout flush, 2026-04); nothing touches `nokeys` |
| Sibling sweep (`nokeys`, `Keys hidden`, callers of `xfrm_state_print`) | `nokeys` reaches the report printer (`xfrm_monitor.c:183`) and `state list`; the monitor's SA case is the only other printer of keys. Acquire, policy, aevent, mapping and flush events carry no keys |

## Test rows

Each row starts `ip xfrm monitor` with the given words, then adds, updates and deletes one state. The expected
result is the number of SA events printed, of lines showing a key and of lines reading `<<Keys hidden>>`
(`events 3 shown 0 hidden 6`). Two more rows check `ip xfrm state list` the same way. The test calls `ts_skip`
when the kernel cannot add an `hmac(sha256)` + `cbc(aes)` state or an `rfc4106(gcm(aes))` state.

| positive | negative | boundary | corner |
|---|---|---|---|
| `nokeys` with auth and enc; enc alone; auth-trunc and enc; aead; `nokeys all`; `nokeys SA`; `state list nokeys` | no `nokeys` shows the keys (auth and enc; aead; `SA`); `state list` shows them | `nokeys` after the object (`SA nokeys`); `nokeys` twice | `all-nsid nokeys`; `nokeys policy` prints no SA event; `nokeys SA policy` |

The 10 rows that fail on stock are the 10 monitor rows that give `nokeys` and listen for SA events. The six
others (no `nokeys`, `nokeys policy`, the two list rows) pass before and after.

The test takes about 20 seconds: each monitor row waits one second for the monitor to start.

## Not covered

- Expire events (`XFRM_MSG_EXPIRE`) take the same path and are covered by the code change, but the kernel puts
  no key in them, so there is no row.
- `ip xfrm monitor nokeys file F` (a saved dump) was checked by hand for the first draft (2026-12-08), not here.
- The man page lists `nokeys` in the monitor synopsis and says nothing more; no man change.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](old-v1/verify/dry-run.txt)) | 3 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

(The 2026-12-13 files are in old-v1; the current `send.sh` is the one-patch dry run.)
