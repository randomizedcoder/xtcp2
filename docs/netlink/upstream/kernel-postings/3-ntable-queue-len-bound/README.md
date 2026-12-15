# 3: bound NDTPA_QUEUE_LEN and NDTPA_QUEUE_LENBYTES (RT5)

**Status (2026-12-14): drafted, verified, held — no mail sent.** The
bound ("a policy maximum, net-next", the 2026-12-10 decision) and a
selftest pass as a two-patch series on the net-next tip `933099928a74`.
Two QEMU builds ran the selftest: **stock fails the wrap case**
(`queue 4294967295` accepted, readback `queue 1183684765`; the value
and 0 cases pass), **patched 3/3 pass**, the refused change leaving the
stored value unchanged. checkpatch `--strict` 0/0 (1/2) and 0/1
(new-file MAINTAINERS, 2/2); the lore NNTP window back to November and
the git history find no duplicate.

Source finding: [kernel-neigh-queue-len-unbounded.md](../../kernel-neigh-queue-len-unbounded.md) (RT5), the
workbench ntable capture family.

## The fix

`NLA_POLICY_FULL_RANGE` on the two policy entries — the same bound the
sysctl applies (`unres_qlen_max` = `INT_MAX / SKB_TRUESIZE(ETH_FRAME_LEN)`)
and, for `NDTPA_QUEUE_LENBYTES`, `INT_MAX`, the value actually stored.
The plain `NLA_POLICY_MAX` cannot hold either bound: its `.u.max` is an
`s16`, so the file's own `struct netlink_range_validation` pattern (the
`nl_ntbl_parm_ms_range` entries just above) is the one used.

## Verification

- `verify/qemu-stock.txt`, `verify/qemu-patched.txt` — the selftest
  (`tools/testing/selftests/net/ntable_queue.sh`, added by 2/2) under
  both builds, with the refused/accepted readbacks printed.
- `verify/checkpatch.txt`, `verify/get_maintainer.txt`,
  `verify/lore-search.txt`.
- `tools/` — `kbuild.sh` (both builds), `krun.sh` (the boot + run), and
  `init` (the initramfs /init: mounts the store and scratch over 9p and
  runs the selftest with iproute2 7.2.0 and jq 1.8.2).

Still open before any send: nothing blocking; `git send-email --dry-run`
with `email-draft.txt` as the cover, then the user's send decision. The
`NDTPA_QUEUE_LENBYTES` bound itself is covered by source review only
(iproute2 cannot send that attribute), as recorded in the finding.
