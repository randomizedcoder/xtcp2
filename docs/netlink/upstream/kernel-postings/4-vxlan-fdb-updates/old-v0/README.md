# 4: vxlan: fdb update refusals (K63 append/no-op, K69 src_vni)

**Superseded 2026-12-16 by the critical review: see [../README.md](../README.md).**

**Status (2026-12-16): drafted, verified, held — no mail sent.** A
four-patch `[PATCH net]` series on the net tip `b6a9fa34ce41`
(v7.4-rc4): three refusals with extacks and a selftest. Covers the
append-on-unicast and replace-of-nexthop-entry parts of K63
([kernel-vxlan-fdb-update-existing.md](../../../kernel-vxlan-fdb-update-existing.md))
and all of K69
([kernel-vxlan-fdb-src-vni-unreachable.md](../../../kernel-vxlan-fdb-src-vni-unreachable.md)).

**The third K63 part — the refused replace that had already written the
state and flags — is deliberately not in the series**: the lore walk
found it in flight twice. bsdhenrymartin's pending "vxlan: reject
adding a remote to a nexthop fdb entry" v5 (2026-10-28) carries the
same move of the non-unicast REPLACE rejection, and 5/8 of
alishmery18's vnifilter memcg series ("vxlan: leave FDB state and
flags unchanged when an update fails", 2026-11-14) fixes the same bug;
neither is in net v7.4-rc4 nor the net-next tip `a53bed0517b2`
([verify/lore-search.txt](verify/lore-search.txt)). Drafted locally as
`9a06ce97f7f7`, then dropped from the branch and recorded in the K63
report; do not send it while either is pending.

## The fixes

1. **`0001` — append on a unicast entry** (K63, `Fixes:
   6681712d67ee` 2013): refuse `NLM_F_APPEND` on a unicast MAC with
   extack, as a replace of a non-unicast entry is refused; the bottom
   `vxlan_fdb_append()` call no longer needs its own condition.
2. **`0002` — replace of a nexthop entry with a remote** (K63,
   `Fixes: 1274e1cc4226` 2020): refuse `NLM_F_REPLACE` without `nhid`
   on an entry with `f->nh`, as the replace of an entry without a
   nexthop by a request with one is refused. Complementary to
   bsdhenrymartin's pending guard, which is APPEND-only.
3. **`0003` — src_vni on a non-external device** (K69, `Fixes:
   3ad7a4b141eb` 2017): in `vxlan_fdb_parse()`, accept `NDA_SRC_VNI`
   on a non-`VXLAN_F_COLLECT_METADATA` device only when it equals the
   device's vni, where it changes nothing; this keeps the insert and
   the lookup key from disagreeing.
4. **`0004` — selftest** `tools/testing/selftests/net/
   test_vxlan_fdb_update.sh`: the three refusals (entry unchanged
   after each) and the three working forms.

## Verification

- `verify/qemu-stock.txt`, `verify/qemu-patched.txt` — two builds of
  the net tip `b6a9fa34ce41` (patched = base + the four patches),
  KVM boots running the selftest with iproute2 7.2.0. Stock: the
  three refusal tests fail (append acked and ignored; nexthop replace
  an acked no-op that keeps `nhid 10`; the src_vni 300 entry stored
  and unreachable), the three regression tests pass. Patched: 6/6
  pass, and the extacks are reported (`Cannot append to a unicast fdb
  entry.`, `Cannot replace a nexthop fdb entry with a remote.`,
  `src_vni is only supported on external devices.`).
- `verify/checkpatch.txt` (`--strict`: clean, the new-file MAINTAINERS
  note on 4/4 only), `verify/get_maintainer.txt`,
  `verify/lore-search.txt` (including the in-flight overlaps).
- `tools/` — `kbuild.sh` (both builds), `krun.sh` (the boot + run),
  and `init` (the initramfs /init: mounts the store and scratch over
  9p, runs the selftest, then replays the corpus commands to show the
  extacks and the fdb dump).

Worktree: `/tmp/jw/kvx` (branch `vxlan-fdb-fixes`, `6c8a1d77ac30`).

Still open before any send: `git send-email --dry-run` with
[email-draft.txt](email-draft.txt) as the cover, then the user's send
decision — plus the two-open-postings rule (the tcp_diag patch and
bundle B are in review upstream).
