# Kernel 2: l2tp accepts a duplicate session ID in the same UDP tunnel (L2-6)

**Not sent. Current draft (2026-12-17, rebased 2026-12-28): `[RFC PATCH net 0/2]` in this folder, on net `a786e9f71866`.** The code is
the 2026-12-16 fix unchanged (+20/-2, collision-list check that skips a dying session) and the same selftest; the
messages are smaller. The 2026-12-16 `[PATCH net 0/2]` is in [old-v1/](old-v1/). [send.sh](send.sh) is a dry run
only.

What changed from old-v1:

- RFC, no `Fixes:` and no `Cc: stable`: nobody reported this, and the effect seen is confusing state, nothing
  worse. `d18d3f0a24fc` is named in the text.
- The cover says how it was found, lists what may be wrong (that the removal was not intended, the place of the
  check, the dying-session skip, tree and tags) and ends with one question: is a second session with the same ID
  in one UDP tunnel meant to be refused, as before that series?
- Evidence is the ten-row [demo](rework/demo.sh): 10/10 before the series (`39c469188b6d`), 6/10 at
  `d18d3f0a24fc`, 6/10 on net, 10/10 patched ([rework/](rework/README.md)).

Rebase check on 2026-12-28 ([verify/2026-12-28/](verify/2026-12-28/)): both patches apply with `git am` on net
`a786e9f71866`. Seven commits touched `net/l2tp` since `57f37cc793dc`; none changes the collision list or
`l2tp_session_register()`, so the changed lines are the same and only line numbers and index lines differ. The
files on the old base are in [old-base-57f37cc793dc/](old-base-57f37cc793dc/). One of the seven, `21bb17ea170e`,
makes a session hold a module reference; I read the refused-add path against it and the caller's
`l2tp_session_put()` drops that reference as for any other failed register, but I have not tested module unload.
Kernels rebuilt with KASAN and lockdep:

| Check | Stock `a786e9f71866` | Patched |
|---|---|---|
| demo, 10 rows | 6 pass | 10 pass |
| `l2tp_session_id.sh`, 16 cases | 9 pass, 7 fail | 16 pass |
| delete then add in one `ip -batch`, 300 rounds | 0 failures | 0 failures |
| `l2tp.sh` | 12 pass, 4 IPv4 cases fail, as before | the same |
| kernel log | no warning | no warning |
| `checkpatch --strict` ([log](verify/2026-12-28/checkpatch.txt)) | - | 0 errors; MAINTAINERS note for the new test file |
| `git send-email --dry-run` ([log](verify/2026-12-28/dry-run.txt)) | - | 3 mails, no server contacted |

Checks on 2026-12-17, stock and patched kernels built with KASAN and lockdep ([verify/v2/](verify/v2/)):

| Check | Stock | Patched |
|---|---|---|
| demo, 10 rows | 6 pass | 10 pass |
| `l2tp_session_id.sh`, 16 cases | 9 pass, 7 fail | 16 pass |
| delete then add in one `ip -batch`, 300 rounds | 0 failures | 0 failures |
| `l2tp.sh` | 12 pass, 4 IPv4 cases fail (cause in the VM not found) | the same |
| kernel log | no warning | no warning |
| build | no warning | no warning |
| `checkpatch --strict` | - | 0 errors; MAINTAINERS note for the new test file |

Not tested: the pppol2tp socket path (the independent review raised a possible race there for unprivileged
users), L2TPv2. Not done: the lore search for a duplicate (lore refuses automated requests; it needs a browser), a run on real
hardware or a switchdev driver, and any run outside QEMU on x86-64.

**Duplicate search (2026-12-29):** no patch or report for this was found in the archives that could be read
([coverage](../../summary.md#duplicate-search-2026-12-29)); lore still needs a browser. One older commit to know
before sending: `0d0d9a388a85` ("l2tp: Allow duplicate session creation with UDP", Ridge Kennedy, 2020) allows the same
session ID in *different* UDP tunnels on purpose, because applications rely on it. Patch 1 refuses it only within
*one* tunnel, so that use is kept. A reviewer may bring it up.

The sections below are the earlier record and describe old-v1 and old-v0.

Write-up: [kernel-l2tp-duplicate-session-in-tunnel.md](../../kernel-l2tp-duplicate-session-in-tunnel.md). Rank 2 of
the 2026-12-09 findings in [summary.md](../../summary.md).

**Rework attempt (2026-12-16):** a walk of the tunnel list was tried and not adopted; the draft fix stays. Demo table,
runs before and at `d18d3f0a24fc`, and an independent review are in [rework/](rework/README.md). Not sent.

**Status (2026-12-16): reviewed, small rework, ready. Not sent, no review copy mailed.** The sections below the
review are the 2026-12-10 and 2026-12-13 record; the patch files they describe are now in [old-v0/](old-v0/).

`[PATCH net 0/2] l2tp: refuse a duplicate session ID in the same UDP tunnel`, base net `08d0d57c8b4e` (2026-12-10).
Patch 1/2 is the fix, +13/-2 in `net/l2tp/l2tp_core.c`. Patch 2/2 is an optional selftest (see below).

## Critical review (2026-12-16)

Verdict: **ready after a small rework**. The cause, the tag, the tree and the fix all held up; this is the
strongest kernel draft in the queue. Base is now net `11c49aab6956`.

What changed:

1. **A session that is being deleted is not counted as a duplicate.** `l2tp_session_delete()` only marks the
   session dead and queues work (since v6.12); it stays hashed until the work runs. The first draft would return
   `-EEXIST` for an add that directly follows a delete of the same ID, which works today. Not reproduced (300
   delete-and-add batches, 0 failures with [the first draft](verify/qemu-patched-v0.txt)), but the selftest has
   three delete-then-add cases and CI runs slow debug kernels. +6 lines; the first form is in `old-v0/` if a
   reviewer prefers it.
2. **Message:** says which lock protects the collision list walk, and that a dying session is not counted.
3. **`Cc: stable@vger.kernel.org` added** (netdev wants it on `net` fixes; the l2tp fix before this one carried
   it). The old README said netdev adds it; that is out of date.
4. **Cc:** added Willem de Bruijn (now listed for NETWORKING [GENERAL]) and Tom Parkin (reviewer of the commit
   being fixed).
5. **Selftest:** the two "boundary" cases (ID 1 and 4294967295 twice) took the same path as the plain duplicate
   case and are removed: 16 cases.
6. **Cover letter:** the sentence "it is separate so that it can be left out" is removed; it invites dropping the
   test.

| # | Question | Answer |
|---|---|---|
| 1 | A bug a maintainer accepts? | Yes: v6.11 regression, plain commands, two devices for one listed session |
| 2 | Tree and tag | net, `Fixes: d18d3f0a24fc`, `Cc: stable` |
| 3 | What else changes | Nothing: L2TPv2, IP encap and the same ID in other UDP tunnels are unchanged; delete-then-add is unchanged |
| 4 | One thing? | Yes; fix and test are separate patches |
| 5 | Code does what the message says | Yes. `l2tp_nl_cmd_session_create()` has no earlier check, so plain commands reach it; `pppol2tp_connect()` checks first and needs a race. `a75facf4bb3e` (2026-10-29) changes the lookup only |
| 6 | Test fails for the right reason | Stock 7/16 fail ([log](verify/qemu-stock.txt)), patched 16/16 ([log](verify/qemu-patched.txt)); every case starts in a new namespace |
| 7 | Could the run show a problem | KASAN and lockdep on, `W=1 net/l2tp/`: 0 warnings; dmesg clean on all three kernels |
| 8 | Not covered | No data-path test with colliding IDs; pppol2tp sessions not tested; the delete-then-add race is argued from the code, not reproduced |
| 9 | Still current | Rebased from `08d0d57c8b4e` to `11c49aab6956`; lore (l2tp since 2026-11-25): no duplicate |

`l2tp.sh` fails its four IPv4 cases on all three kernels in this guest, stock included (the guest config; the
2026-12-10 run with ESP built in passed 16/16). The patched kernel's `uname` in the logs is an earlier commit of
the same tree.

Tools for this run: `tools/kbuild-gen.sh`, `tools/krun3.sh`, `tools/init3`, `tools/run-l2.sh`.
[checkpatch](verify/checkpatch.txt), [get_maintainer](verify/get_maintainer.txt),
[dry run](verify/dry-run.txt): 3 mails, no server contacted.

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
| [verify/probe.sh](verify/probe.sh), 16 add/delete sequences, QEMU, stock `ip` | stock 7 fail, patched 0 ([stock](old-v0/verify/stock.txt), [patched](old-v0/verify/patched.txt)) |
| The commands in the message | stock: both adds rc 0, two devices, one session listed, two deletes needed ([log](old-v0/verify/message-commands-stock.txt)). Patched: second add `File exists`, rc 2 ([log](old-v0/verify/message-commands-patched.txt)) |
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
| `l2tp_session_id.sh`, QEMU, kernel with patch 1 | 18 pass ([log](old-v0/verify/selftest-patched.txt)) |
| Same, kernel without patch 1 | 9 of 18 fail ([log](old-v0/verify/selftest-stock.txt)) |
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
| [send.sh](send.sh) dry run, no server contacted ([log](old-v0/verify/dry-run.txt)) | 3 mails: cover and selftest to netdev@vger.kernel.org davem@davemloft.net edumazet@kernel.org kuba@kernel.org pabeni@redhat.com horms@kernel.org jchapman@katalix.com gnault@redhat.com shuah@kernel.org linux-kselftest@vger.kernel.org; the fix to the same without Shuah and linux-kselftest |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.

`get_maintainer.pl` on net `d18d88d15a68` also names Tom Parkin (katalix), Willem de Bruijn, Kuniyuki Iwashima, Alice Mikityanska and Hengyu Liang from git history; not added. Kernel 2 goes to the net maintainers, not Stephen or David, so it is outside the two-at-a-time count.
