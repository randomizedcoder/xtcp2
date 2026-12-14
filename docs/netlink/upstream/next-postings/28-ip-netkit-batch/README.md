# Posting 28: `ip -batch` with more than one netkit device

Sibling check item 6 in [summary.md](../../summary.md) (2026-11-28): the second netkit line in an `ip -batch` file
fails.

**Status (2026-12-11): drafted and tested 2026-12-11. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/2] ip: netkit: more than one device in a batch file` (one change, then an optional test
patch), base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger, Daniel Borkmann, Nikolay
Aleksandrov (the netkit entry in iproute2 `MAINTAINERS`). No `Fixes:` tag.

| Patch | Change |
|---|---|
| 1/2 `ip: netkit: do not keep options from the previous batch line` | `netkit_parse_opt()` in `ip/iplink_netkit.c`: `seen_mode`, `seen_peer` and `data` are no longer `static`; +2/-2 |
| 2/2 `testsuite: add an ip -batch test for netkit` | `tests/ip/link/add_type_netkit_batch.t` (18 rows) |

## What a user sees

- A batch file with two `link add ... type netkit` lines that both give `mode` (or both give `peer`) stops at the
  second: `Error: duplicate "mode": "l2" is the second value.`, rc 255. `-force` does not help, because
  `duparg()` exits.
- Found while testing, not in the tracker: after a line with `peer`, a `forward`, `blackhole` or `scrub` option on
  a later line with no `peer` is set on the **peer** device, rc 0. `link add b0 type netkit blackhole` gives
  `policy forward peer policy blackhole`.
- After a line with an unknown mode (`mode l9`) under `-force`, the next line with a mode is refused too.

## Why the variables were static

They did not need to be. The function is called once for each device. For the peer part it calls
`iplink_parse()`, which does not call back into `netkit_parse_opt()` (a `type` word there is refused with
`duparg`). Introduced with the link type in `e4956e7f`; veth and vxcan use automatic variables.

The stale `data` pointer: on a later line with no `peer`, stock writes a nest length and three zero words at the
previous line's peer offset in the new request. In the cases tried the request the kernel got was still valid
(the test's "no options on the line after a peer" row passes on stock). Not looked at further; the patch removes
it.

## Decisions for Dave

- None on behaviour: no command that works today changes. Every single-command (non-batch) use is the same.
- `MAINTAINERS` lists `bpf@vger.kernel.org` as the list for netkit. Since 2026-12-13 the headers Cc it, with Daniel and
  Nikolay. Drop it from the three headers if you prefer netdev only.
- The second example in the message (policy set on the peer) is the stronger one. The message leads with the
  `duplicate "mode"` error because that is what a user meets first.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, stock and patch 1 | 35 warnings both, none in `ip/iplink_netkit.c` |
| Testsuite file in a user namespace (`unshare -rn`), stock `ip`, with dash, busybox sh, bash `--posix` | FAILED: 10 of 18 with each shell ([log](verify/testsuite-userns.txt)) |
| Same, after patch 1, three shells | PASS, 0 of 18 |
| As `testsuite/Makefile` runs it (`unshare -n`, root, QEMU) | same counts as the user namespace run, stock and after each patch; patched passes with dash, busybox sh and bash `--posix`; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| The commands in the message, as written ([script](verify/message-commands.sh)) | stock: `duplicate "mode"`, rc 255, only `nk0`; `b0` has `policy forward peer policy blackhole`. Patched: rc 0, both pairs; `b0` has `policy blackhole` ([log](verify/message-commands.txt)) |
| Static analysers on `ip/iplink_netkit.c` | 0 new ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | 1 clean; 2 reports the execute bit on the `.t` file (the testsuite needs it), the new-file MAINTAINERS reminder, and "repeated word: peer" on the row that tests `peer peer` ([log](verify/checkpatch.txt)) |
| shellcheck (`-s sh`) on the test | clean (SC1091 for `lib/generic.sh` not followed) |
| `git am` of 1-2 on a fresh `4ee530ba` | same tree as tested |
| lore search (`netkit batch`, `iplink_netkit`, `netkit duplicate mode`, since 2026-06) | no duplicate |
| Sibling sweep: function-local `static` in `ip/` and `bridge/` ([list](verify/sibling-statics.txt)) | 21 lines; only the two in `netkit_parse_opt()` hold parsed options. The rest are print buffers and one-time caches (`hz`, `initialized`) |

## Test rows

Each row writes a batch file of `link add NAME type netkit ...` lines, runs `ip [-force] -batch`, and compares the
exit status and every pair afterwards (`NAME@PEER,MODE,POLICY/PEER-POLICY,SCRUB/PEER-SCRUB`).

| | Rows | Fail on stock |
|---|---|---|
| positive (9) | one line with mode and peer; one line with policy and scrub for both ends; two lines with no options; two lines with mode and peer; two with peer; two with mode and no peer; policy on the line after a peer; scrub on the line after a peer; policy for both ends on the line after a peer | 6 (all but the first three) |
| negative (4) | mode twice on one line; peer twice on one line; mode twice on the second line; unknown mode on the second line (rc 1, not 255) | 1 (the last) |
| boundary (3) | three lines; `-force` after a line with an unknown mode; `-force` after a line the kernel refuses | 3 |
| corner (2) | no options on the line after a peer; peer on the line after one with no options | 0 |

## Not covered

- A netkit line with no `peer name` gets a peer named `nk%d` by the kernel, so `link add nk0 type netkit` fails
  with `File exists` (the peer takes `nk0` first). Kernel naming, same as veth; not touched. The examples use
  names that avoid it.
- `ip link set ... type netkit` and `change`: the same function, so the same fix; not in the test.
- Not run under ASan or with a sanitizer build.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 3 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org daniel@iogearbox.net razor@blackwall.org bpf@vger.kernel.org |

`bpf@vger.kernel.org` added to the Cc headers on 2026-12-13, as MAINTAINERS asks.

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
