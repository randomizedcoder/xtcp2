# Posting 23: `ip xfrm monitor nokeys` still prints keys (X12)

Write-up: [iproute2-xfrm-print-paths.md](../../iproute2-xfrm-print-paths.md), X12. The first draft (2026-12-08,
`[PATCH iproute2]` with a `Fixes:` tag, base `06b62d17`) is kept in [old-v0/](old-v0/).

**Status (2026-12-11): drafted and tested 2026-12-11. Not sent, no review copy mailed.**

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
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 3 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
