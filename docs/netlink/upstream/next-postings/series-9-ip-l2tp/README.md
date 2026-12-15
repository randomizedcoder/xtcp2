# Series 9: `ip l2tp` show, add and del (L2-2, L2-7, L2-3)

Write-up: [iproute2-l2tp.md](../../iproute2-l2tp.md). Rank 4 of the 2026-12-09 findings in
[summary.md](../../summary.md). L2-1 (the show filters do nothing) is not in this series. The kernel finding L2-6
is [kernel 2](../../kernel-postings/2-l2tp-duplicate-session/).

**Status (2026-12-11): drafted and tested. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/4] ip l2tp: show, add and del corrections` (three changes, then an optional test patch),
base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger. No `Fixes:` tag.

| Patch | Finding | Change |
|---|---|---|
| 1/4 `ip l2tp: do not show the previous session's cookie` | L2-2 | `get_response()` clears `cookie_len`, `peer_cookie_len`, `reorder_timeout`, `ifname` before each reply; +6 |
| 2/4 `ip l2tp: stop when the tunnel cannot be added` | L2-7 | `do_add()` returns when `create_tunnel()` fails; +2 |
| 3/4 `ip l2tp: refuse a session_id with del tunnel` | L2-3 | `do_del()` chooses by the `tunnel`/`session` word and refuses `del tunnel ... session_id N`; +8/-4 |
| 4/4 `testsuite: add ip l2tp tests` | - | `tests/ip/l2tp/show_cookie.t` (12 rows), `tests/ip/l2tp/add_del.t` (18 rows) |

## Decision for Dave: patch 3

Patch 3 changes a command that exits 0 today. `del tunnel tunnel_id 1 session_id 2` deletes session 2; with the
patch it prints an error and exits 1. I chose to refuse rather than delete the tunnel, because deleting the tunnel
would make an old script remove more than it did before. Stephen may still read it as breaking a working command.
It is the most debatable of the three and drops out cleanly: patches 1 and 2 do not depend on it, and the test
patch would lose three rows.

Unchanged by patch 3: `del tunnel session ...` (both words) still deletes the session; `session_id 0` is still the
same as no `session_id`.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, each patch | no new warnings; `ip/ipl2tp.c` compiles clean |
| Testsuite as `testsuite/Makefile` runs it (`unshare -n`, root, QEMU, kernel 7.4-rc5), stock `ip` | FAILED: show_cookie 7 of 12, add_del 5 of 18 ([log](verify/testsuite-qemu.txt)) |
| Same, after patch 1, 2, 3 | show_cookie 0 from patch 1 on; add_del 5, then 3, then 0 |
| Same, patched, with busybox sh and bash `--posix` | PASS |
| Same tests in a user namespace (`unshare -rn`), all four builds | same counts ([log](verify/testsuite-userns-each-patch.txt)) |
| show_cookie.t with gawk, mawk and busybox awk | PASS patched, 7 fail stock with each |
| The commands in the messages, as written ([script](verify/message-commands.sh)) | stock: cookie repeated on session 2; add rc 0 and session 3 added; del rc 0 and session 2 gone. Patched: no cookie; rc 2, no session 3; rc 1, session 2 kept ([stock](verify/message-commands-stock.txt), [patched](verify/message-commands-patched.txt)) |
| Reorder timeout and interface name carried over ([carry.sh](verify/carry.sh) with [l2tp-genl.py](verify/l2tp-genl.py)) | stock: timeout 500 and `l2tpeth0` shown on the sessions after; patched: neither ([stock](verify/carry-stock.txt), [patched](verify/carry-patched.txt)) |
| Static analysers on `ip/ipl2tp.c` | 0 new |
| `checkpatch.pl --no-tree --strict` | 1-3 clean; 4 reports only the execute bit on the `.t` files (the testsuite needs it) and the new-file MAINTAINERS reminder |
| shellcheck (`-s sh`) on both tests | clean |
| `git am` of 1-4 on a fresh `4ee530ba` | same tree as tested |
| lore search (`ipl2tp`, `l2tp iproute2`, `"ip l2tp" cookie`, since 2026-06) | no duplicate |

`ip l2tp` cannot set a reorder timeout or add a session with no interface, so the testsuite covers the cookies
only. The other two fields were checked by hand with the netlink sender above.

## Test rows

Each row has a description (`positive:`, `negative:`, `boundary:`, `corner:`) and the expected result: for
show_cookie the cookies shown per session (`1=C/P 2=-/-`), for add_del the exit status and the number of tunnels
and sessions afterwards.

| File | positive | negative | boundary | corner |
|---|---|---|---|---|
| show_cookie (12) | one session with no cookie; with both; two with both | no cookie after a session with both (text and JSON); no peer cookie after one; no cookie after one; the same across two tunnels | 4 byte after 8 byte; 8 byte after 4 byte | cookie, none, cookie; none, cookie, none |
| add_del (18) | add tunnel; add session; add both in one command; del session; del tunnel; del tunnel session | add a tunnel that exists (alone, with a new session, with an existing session); del tunnel with a session_id (there, not there); del a session or tunnel that is not there | del tunnel with session_id 0 (deletes the tunnel) and 4294967295 (refused) | add both with the session refused; del session with no session_id; del tunnel with no tunnel_id |

## Not covered

- L2-1: the `show` filters (`tunnel_id`, `session_id`) do nothing. Separate change, larger.
- A blank line is printed after a session with no cookie or timeout. Old behaviour, not touched.
- No sibling sweep yet for other `ip` objects that keep per-reply state in a shared struct. Do it before sending.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 5 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
