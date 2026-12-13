# Kernel 1: matchall add is announced with handle 0 and no options

Write-up: [iproute2-tc-monitor.md](../../iproute2-tc-monitor.md), kernel note K23.

## The bug

`mall_change()` (`net/sched/cls_matchall.c:233`) ends with `*arg = head;`.
`head` is `tp->root` read at entry, and the function returns `-EEXIST` when it
is set, so at that line it is always NULL. `tc_new_tfilter()` passes that
pointer to `tfilter_notify()`, and `mall_dump()` returns early for a NULL
filter. Every `RTM_NEWTFILTER` event (and `NLM_F_ECHO` reply) for a matchall
add therefore has handle 0 and no `TCA_OPTIONS`. The filter itself is
installed correctly; only the notification is wrong.

Fix: `*arg = new;`, as `cls_basic`, `cls_flower`, `cls_bpf` do. +1/-1.
`Fixes: fd62d9f5c575` (2017-01-31; `git blame` on the `if (head) return
-EEXIST` test and the `*arg` assignment's origin).

## Status (2026-11-27, v7.4-rc4 `b6a9fa34ce41`)

Patch: `0001-net-sched-cls_matchall-return-the-new-filter-from-ma.patch`,
`[PATCH net]`.

- [x] Tested under QEMU/KVM with two builds of v7.4-rc4 (defconfig +
      kvm_guest + matchall/clsact/gact/dummy built in), tc from iproute2
      `origin/main`, `tc monitor` running while adding filters:
      - stock: `added filter dev d0 ingress protocol ip pref 10 matchall chain 0`
        (no handle, no options); the same for a second filter with
        `handle 0x7 classid 1:10`. A `basic` filter in the same run is
        announced in full.
      - patched: `... matchall chain 0 handle 0x1`, `not_in_hw`, and the gact
        action; the second shows `handle 0x7 flowid 1:10`.
      - `tc filter show` is the same on both.
- [x] The message's example was run as written.
- [x] `checkpatch.pl --strict`: 0 errors, 0 warnings, 0 checks.
- [x] Regenerated on the `net` tip `28a371228d4e`; `cls_matchall.c` is the
      same there as in v7.4-rc4. net-next not checked.
- [x] `git send-email --dry-run` OK; review copy mailed to Dave only.
- [ ] Not tested with offload hardware (`mall_replace_hw_filter`); the change
      does not touch that path.

## Assessment

- Size: XS obvious.
- Security: none. Wrong notification content only; adding a filter needs
  `CAP_NET_ADMIN`. No report to security@kernel.org.
- To netdev; Cc Jamal Hadi Salim, Jiri Pirko (TC subsystem), David Miller,
  Eric Dumazet, Jakub Kicinski, Paolo Abeni, Simon Horman (MAINTAINERS in
  `net`), Shuah Khan and linux-kselftest (3/3), and the `Fixes:` authors
  Yotam Gigi (1/3) and Thomas Graf (2/3), as `get_maintainer.pl` lists.
  2026-11-28 second review: Willem de Bruijn removed (NETWORKING [SOCKETS],
  not net/sched); the Fixes authors added. One Cc list for all four mails. No `Assisted-by` or other LLM line.
- A kernel `[PATCH net]` waits for the 24-hour repost rule and the netdev
  process (`Documentation/process/maintainer-netdev.rst`); a selftest may be
  asked for.

**2026-11-27 (later):** the message now leads with the code change. The QEMU
test was not re-run after the regeneration, since the code is unchanged.

**2026-11-27 (evening): now a two-patch series**, `[PATCH net 0/2] net/sched:
cls_matchall: fix the add notification`: `0000-cover-letter.patch`, `0001-*`
(the fix) and `0002-selftests-tc-testing-check-the-echoed-matchall-add.patch`
(tdc test `e3c7` in `filters/matchall.json`: `tc -echo filter add ... matchall`
piped to `grep "matchall.*handle 0x7"`, the same shape as test `33f4`). Cc adds
Shuah Khan and linux-kselftest.

- [x] The test command, under QEMU: stock v7.4-rc4 rc 1 (echo has no handle),
      patched rc 0.
- [x] `tdc.py -e e3c7` on the unpatched host kernel 7.3.3 (user namespace):
      runs and reports `not ok ... exited with 1, expected 0`, as it should.
- [ ] Not run: `tdc.py` on a patched kernel (only the raw command was), and
      the full matchall category (my user-namespace setup fails after the
      first netns).
- [x] checkpatch `--strict` clean on both; dry run OK; review copies mailed to
      Dave only.

Unsent.

## Sibling check (2026-11-28, net `28a371228d4e`): now three patches

Pattern: a classifier's `->change()` that does not return the new filter in `*arg`.
Search: `grep -n '\*arg = ' net/sched/cls_*.c` against the ten `*_change()` handlers.

| Site | Verdict | How checked |
|---|---|---|
| `cls_matchall.c` `mall_change()` | bug (`*arg = head`, always NULL) | QEMU |
| `cls_cgroup.c` `cls_cgroup_change()` | **same bug**: never sets `*arg` | QEMU: add and replace echo no handle, no action |
| basic, bpf, flow, flower, fw, route | return the new filter | by reading; basic also run in QEMU |
| `cls_u32.c` | returns the new node, or the new hash table for a table create | by reading |

Result: widened to `[PATCH net 0/3] net/sched: fix the add notification of
matchall and cgroup`: 1 matchall fix (unchanged), 2 `cls_cgroup: *arg = new;`
(+1, `Fixes: f400923735ec`, the 2008 commit that added the classifier), 3 tdc
tests `e3c7` (matchall) and `b9d4` (cgroup, new) in one selftest patch.

- [x] QEMU, v7.4-rc4 plus both fixes: the cgroup and matchall add echo
      `handle 0x7` and the action; both test commands rc 0. Stock: both rc 1.
- [x] The command quoted in patch 2's message was run as written on stock and patched.
- [x] checkpatch `--strict`: no errors; patches 1 and 2 have only the expected
      out-of-tree `Fixes:`-id warnings. `git send-email --dry-run` OK (4 mails).
- [ ] Not run: `tdc.py` itself for `b9d4`; `tdc.py` on a patched kernel; the offload path.
- Not fixed here, already noted as filter K2: `tc filter get ... cgroup` still
  fails (`cls_cgroup_get()` returns NULL). `tc filter replace` of a matchall
  filter answers EEXIST; not looked into.

Unsent. Review copies of the three-patch version mailed to Dave only (2026-11-28).

## tdc.py and offload checks (2026-11-28, late)

Kernels built at the `net` tip `28a371228d4e`, stock and with the three
patches, with `tools/testing/selftests/tc-testing/config` (all `=y`), booted
in QEMU; stock iproute2 `tc`. Scripts in [tools/](tools/) (they use
session scratch paths; adjust before reuse).

- [x] `tdc.py -e e3c7 b9d4`: stock `not ok` both ("Command exited with 1,
      expected 0"); patched `ok` both.
- [x] `tdc.py -f tc-tests/filters/matchall.json`: stock 25/26 (only `e3c7`
      fails), patched 26/26.
- [x] `tdc.py -f tc-tests/filters/cgroup.json`: stock 56/57 (only `b9d4`
      fails), patched 57/57.
- [x] Dummy device: matchall `skip_hw` echo has `handle 0x1`, flags and
      action when patched (bare line on stock); `skip_sw` fails the same on
      both (EOPNOTSUPP); cgroup add and replace echo `handle 0x7` and the
      action when patched.
- [x] netdevsim with `hw-tc-offload on`: the block callback is called and
      refuses matchall, so the filter is `not_in_hw`; the echo has the handle
      when patched; `skip_sw` fails the same on both ("offload type not
      supported"). No BUG/WARNING/refcount lines in dmesg.
- [ ] A successful hardware offload (`in_hw`) was not run: no driver here
      accepts matchall. `*arg = new` comes after `mall_replace_hw_filter()`
      has returned 0, on the common success path.

## Sent (2026-11-29)

**SENT 2026-11-29 16:42 PST** to netdev and linux-kselftest (Cc the TC, networking and kselftest maintainers and the `Fixes:` authors): `[PATCH net 0/3] net/sched: fix the add notification of matchall and cgroup`, cover Message-ID `20261130004241.4025907-1-…`, applied and checkpatch-clean on the `net` tip `fad0d57b12f6`. Willem de Bruijn (NETWORKING maintainer per `get_maintainer.pl` at that tip) was added to Cc just before sending. Awaiting review.
If a v2 is needed: new thread, `v2` in the subject, and wait 24 hours (netdev rule).

**After the send (2026-11-29):** `yotamg@mellanox.com` bounces (550, address gone): drop it from any v2. `netdev-bot` replied on the cover asking how the issue was discovered; it wants a reply on the thread, not a repost. The user replied on the thread themselves (2026-11-29).

## Applied (2026-12-06)

**LANDED in net-next** (posted for `net`), applied by Willem de Bruijn: 1/3 `951a67a0612e`, 2/3 `8dff40e7d68d`, 3/3 `714c569c7d23`. Same diffs as sent, by patch-id. No v2 needed.
