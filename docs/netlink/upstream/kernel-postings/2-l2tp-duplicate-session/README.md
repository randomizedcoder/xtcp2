# Kernel 2: l2tp accepts a duplicate session ID in the same UDP tunnel (L2-6)

Write-up: [kernel-l2tp-duplicate-session-in-tunnel.md](../../kernel-l2tp-duplicate-session-in-tunnel.md). Rank 2 of
the 2026-12-09 findings in [summary.md](../../summary.md).

**Status (2026-12-10): drafted and tested. Not sent, no review copy mailed.**

`[PATCH net 0/2] l2tp: refuse a duplicate session ID in the same UDP tunnel`, base net `08d0d57c8b4e` (2026-12-10).
Patch 1/2 is the fix, +13/-2 in `net/l2tp/l2tp_core.c`. Patch 2/2 is an optional selftest (see below).

## Cause and tag

Until v6.11, `l2tp_session_register()` searched the tunnel's own session hash first and returned EEXIST.
`d18d3f0a24fc` ("l2tp: replace hlist with simple list for per-tunnel session list", James Chapman, 2024-06-20,
v6.11-rc1) removed that search. L2TPv2 and IP-encap L2TPv3 are still covered by the IDR key; UDP-encap L2TPv3 goes
to `l2tp_session_collision_add()`, which only refuses an IP-encap neighbour. Hence
`Fixes: d18d3f0a24fc`. No `Cc: stable` line in the draft; netdev adds stable from the Fixes tag when applied to net.

## Fix

`l2tp_session_collision_add()` takes the tunnel (the new session's `->tunnel` is not set yet) and returns -EEXIST
if the IDR session or any session on its collision list is in that tunnel. The list is walked under
`pn->l2tp_session_idr_lock`, which every add and delete of a collision list entry holds.

## Recipients

To netdev. Cc from `get_maintainer.pl` on the patch: David S. Miller, Eric Dumazet (`edumazet@kernel.org`), Jakub
Kicinski, Paolo Abeni, Simon Horman, Guillaume Nault; plus James Chapman as author of the Fixes commit. There is
no L2TP entry in `MAINTAINERS`, and James's last commit is 2024-12, so his address may bounce. Rerun
`get_maintainer.pl` on the day.

## Checks (2026-12-10)

| Check | Result |
|---|---|
| Build, net `08d0d57c8b4e`, defconfig + kvm_guest + L2TP/KASAN/PROVE_LOCKING, stock and patched | no errors, no l2tp warnings |
| [verify/probe.sh](verify/probe.sh), 16 add/delete sequences, QEMU, stock `ip` | stock 7 fail, patched 0 ([stock](verify/stock.txt), [patched](verify/patched.txt)) |
| The commands in the message | stock: both adds rc 0, two devices, one session listed, two deletes needed ([log](verify/message-commands-stock.txt)). Patched: second add `File exists`, rc 2 ([log](verify/message-commands-patched.txt)) |
| KASAN / lockdep / WARN in dmesg after the run | none, stock or patched |
| `checkpatch.pl --strict` | clean |
| lore search (`l2tp session collision`, `l2tp_session_collision_add`, since 2026-06) | no duplicate |

## Not done

- No data-path test with colliding session IDs across tunnels; the probe checks create, list and delete only.
- The selftest was run by hand in the guest, not through `make run_tests` or NIPA's runner.

## Tools

[tools/](tools/): `kbuild.sh` (both kernels), `krun.sh` (boot and run), `ktest.sh` (guest script, also runs the
series 7 and 8 probes), `init` (initrd). They use session scratch paths; adjust before reuse.

## Selftest patch (added 2026-12-10)

Patch 2/2, `selftests: net: add an l2tp session ID test`, adds `tools/testing/selftests/net/l2tp_session_id.sh` and
its `Makefile` line. It has no `Fixes:` tag and patch 1 does not depend on it, so it can be dropped. It adds two
recipients from `get_maintainer.pl`: Shuah Khan and linux-kselftest (on 2/2 and the cover letter only). The config
options it needs (`CONFIG_L2TP`, `_V3`, `_IP`, `_ETH`) are already in `selftests/net/config`.

18 cases, each a new namespace with UDP tunnels 1-3 and IP tunnel 9. Each has a description and an expected
string: the exit status of every add/del step, then the sessions and devices left.

| Rows | Cases |
|---|---|
| positive (4) | one session; two IDs in one tunnel; one ID in two and in three UDP tunnels |
| negative (8) | one ID twice in a UDP tunnel, in the first/second/third of several, and after a delete; twice in an IP tunnel; IP-tunnel ID in a UDP tunnel and the reverse |
| boundary (2) | session ID 1 and 4294967295, each twice |
| corner (4) | refused add then one delete; then a second delete; delete then re-add; all sessions with one ID deleted then added |

| Check | Result |
|---|---|
| `l2tp_session_id.sh`, QEMU, kernel with patch 1 | 18 pass ([log](verify/selftest-patched.txt)) |
| Same, kernel without patch 1 | 9 of 18 fail ([log](verify/selftest-stock.txt)) |
| Existing `l2tp.sh` (kernel rebuilt with VETH, INET_ESP, GCM) | 16 pass, with and without patch 1 (same logs) |
| KASAN / lockdep / WARN in dmesg | none |
| shellcheck | clean |
| `checkpatch.pl --strict` | 1/2 clean; 2/2 only the MAINTAINERS reminder for a new file |
| `git am` of 1-2 on a fresh `08d0d57c8b4e` | same tree as tested |

The "stock" kernel here is the patched tree with patch 1 reverse-applied, so its `uname` ends in `-dirty`.
New tools: `tools/kbuild-veth-esp.sh` (rebuild with veth and ESP) and `tools/ktest-tests.sh` (guest script that runs
the three new tests and `l2tp.sh`).

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on net `d18d88d15a68` | clean |
| Build | not rebuilt (no change to net/l2tp since the tested base other than `83adde8bf05c`, `3bf0ed569563`) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 3 mails: cover and selftest to netdev@vger.kernel.org davem@davemloft.net edumazet@kernel.org kuba@kernel.org pabeni@redhat.com horms@kernel.org jchapman@katalix.com gnault@redhat.com shuah@kernel.org linux-kselftest@vger.kernel.org; the fix to the same without Shuah and linux-kselftest |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.

`get_maintainer.pl` on net `d18d88d15a68` also names Tom Parkin (katalix), Willem de Bruijn, Kuniyuki Iwashima, Alice Mikityanska and Hengyu Liang from git history; not added. Kernel 2 goes to the net maintainers, not Stephen or David, so it is outside the two-at-a-time count.
