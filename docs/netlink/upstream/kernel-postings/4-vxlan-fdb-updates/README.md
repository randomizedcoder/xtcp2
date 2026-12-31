# Kernel 4: vxlan FDB updates (K63, K69)

See [the source VNI history and test results](history.md) for why lookup changed in Linux 6.16
and how the proposed change affects FDB flushing, and [the FRR notes](frr.md) for what FRR sends.

**Sent to netdev 2026-12-21 14:25 PST** — [RFC PATCH net-next 0/2](rfc-net-next/0000-cover-letter.patch)
([lore](https://lore.kernel.org/netdev/20261221222554.1077961-1-dave.seddon.ca@gmail.com/), seen on lore by Dave 2026-12-21), based on net-next `73726e7bf8e6`. Dave approved the send; net-next was
closed until 2027-01-04, which still allows RFCs, so replies may be slow. The send log is
[verify/v6/send.txt](verify/v6/send.txt). [send.sh](send.sh) does a dry run only. The 2026-12-19 `net` files are
in [old-v4/](old-v4/) and the 2026-12-18 files in [old-v3/](old-v3/).

## Reply of 2026-12-25

Ido Schimmel (vxlan maintainer, author of the rhashtable conversion) answered the cover's question on
2026-12-25 05:49 PST, read from Dave's mailbox the same day:

> c) do nothing, unless there is a real use case for configuring a src_vni
> that differs from the device's VNI when the device is not in external
> mode. Such entries only used to work because the driver ignored the
> bogus src_vni during lookup, so I don't consider this a regression worth
> fixing unless someone is actually affected by it.

So neither (a) nor (b) is wanted. This matches the first line of "What I may have wrong" in the cover: we have
no report from a real deployment. No reply from the other recipients so far. Nothing has been sent in answer.

**Closed 2026-12-25.** Dave decided to do nothing: no reply and no v2. Reopen only if a real user of a different
`src_vni` on a device without "external" turns up.

The C change (+5/-2) and the selftest are the same as in old-v4. See
[Moved to net-next](#moved-to-net-next-2026-12-20) for what changed in the text and the runs on net-next.

- **One question.** The cover asks which is preferred: store the device VNI (patch 1), or reject a source VNI
  that differs from the device VNI. The flush change is named as the cost of the first, not as the question.
- **What I may have wrong.** Three lines: no report from a real deployment, FRR run in one small setup only,
  and `net` against `net-next`.
- **Cover revised 2026-12-20.** Only the FRR lines changed, after the [FRR run](frr.md). Patches 1 and 2 are
  unchanged. A second review copy with the new lines went to Dave only later that day.
- **Tree, 2026-12-20.** Dave decided to ask: the last "What I may have wrong" line now ends "Should it go
  to net-next instead?" in place of "It may be net-next material." Later that day Dave chose net-next as the
  base, so the line now ends "Should it go to net instead?".
- **Selftest guard, 2026-12-20.** Dave chose the stricter form, which is what patch 2 already has: it stops
  with a failure if `vx` cannot be created. No change to patch 2.
- **Cc added 2026-12-20.** Dave asked for one more Cc, `magomedov.murat@gmail.com`, on all three mails. It is
  not from `get_maintainer.pl`. The [dry run](verify/v6/dry-run.txt) lists it.
- **References.** The cover ends with seven numbered links (lore for the list messages), so a reviewer or
  a review tool can check the history. The lore links were built from Message-IDs read in git `Link:` tags and
  on marc.info, because lore refuses automated readers. Dave opened all seven in a browser on 2026-12-19:
  each shows the message or code named.
- **Packets.** The cover and patch 1 now say what happens to a frame: three pings to the MAC get no reply.
- **Testing.** The paragraph that excused 13 failures in `fdb_flush.sh` is gone; the new VM has bridge VLAN
  filtering. The existing tests pass on both kernels. Only the new `test_src_vni` fails on stock net.

## Moved to net-next (2026-12-20)

Dave chose net-next as the base on 2026-12-20: the draft is not called a fix, has no `Fixes:` tag and changes
behaviour. The cover still asks, now the other way round ("Should it go to net instead?").

Changed in the mails: the subject prefix; in the cover the ping table rows (net-next at `73726e7bf8e6`), the
NIC sentence (now "Earlier, on net at 3a45af2378af"), the FRR line (the reject test kernel ran on net only),
the tree line and the testing paragraph; in patch 1 the three places that named net. The diff of both patches
is unchanged. The NIC runs were **not** repeated on net-next.

Runs on net-next in QEMU with KASAN and lockdep, 2026-12-20 and 2026-12-21 ([verify/v6/](verify/v6/)):

| Run | net-next `73726e7bf8e6` | net-next with the draft |
|---|---|---|
| Example: first get | [not found](verify/v6/example-nn-stock.txt) | [found](verify/v6/example-nn-patched.txt) |
| Forwarding rows ([fwd.sh](verify/v4/fwd.sh)) | [3 of 7](verify/v6/fwd-nn-stock.txt) | [7 of 7](verify/v6/fwd-nn-patched.txt) |
| FRR 10.7.1, 10 rows | [10 of 10](verify/v6/frr-nn-stock.log) | [10 of 10](verify/v6/frr-nn-patched.log) |
| `test_vxlan_fdb_changelink.sh` | [4 pass, the new check fails](verify/v6/selftest-nn-stock.txt) | [5 pass](verify/v6/selftest-nn-patched.txt) |
| `fdb_flush.sh` | 167 pass, same log | 167 pass, same log |
| `test_vxlan_vnifiltering.sh` | 27 pass, same log | 27 pass, same log |
| `test_vxlan_under_vrf.sh` | 3 pass, same log | 3 pass, same log |
| `test_vxlan_nolocalbypass.sh` | 6 pass, same log | 6 pass, same log |
| `fib_nexthops.sh`, two FDB group tests | 50 pass, same log | 50 pass, same log |
| `forwarding/vxlan_bridge_1d.sh` | [44 pass](verify/v6/selftest-nn-stock-fwd.txt) | [44 pass](verify/v6/selftest-nn-patched-fwd.txt) |
| `forwarding/vxlan_bridge_1q.sh` | 50 pass, same log | 50 pass, same log |
| `test_vxlan_mdb.sh` | [650 pass](verify/v6/selftest-nn-stock-mdb.txt) | [650 pass](verify/v6/selftest-nn-patched-mdb.txt) |

No log has a WARNING, BUG, KASAN or lockdep report. Both kernels built with no warnings. The patched image
was built from `666981573353`, an earlier commit of the same tree as the mails (`dbafa0360f98`); only the
commit messages differ, so `uname` in the patched logs shows that hash.

**Runs that were discarded.** On 2026-12-20 the two forwarding scripts failed some unicast and learning checks
on net-next, on the unmodified kernel (14 checks) and on the patched one (9). Those runs shared the host with
a second test VM, and the host ran out of memory the next morning. Run one VM at a time on 2026-12-21, the same
scripts pass 94 of 94 on net `3a45af2378af`
([log](verify/v6/selftest-net-stock-fwd-control.txt)), on net-next and on patched net-next. An earlier
`test_vxlan_mdb.sh` attempt stopped with "File exists" because it ran after the forwarding scripts in the same
VM; alone it passes. Two other attempts skipped tests because the `mausezahn` store path had been
garbage-collected.

Other checks: [`checkpatch --strict`](verify/v6/checkpatch.txt) 0 errors, 0 warnings, 0 checks; `git am` of the
files in `rfc-net-next/` on `73726e7bf8e6` gives the tested tree (rechecked 2026-12-21, net-next had not
moved); [dry run](verify/v6/dry-run.txt) of three mails, no server contacted. Scripts:
[kbuild-v6.sh](verify/v6/kbuild-v6.sh), [run-v6.sh](verify/v6/run-v6.sh).

## Checks after PR #479

The [QEMU rerun](verify/v4/review-rerun.txt) used the same stock and patched kernels with the revised
selftest and forwarding script. Both guests preserved an existing `vx` entry on a name collision.
With capture enabled, the forwarding test requires three packets to the intended remote and zero to
the fallback. The learning check counts both received frames before checking the FDB. Stock passed
3/7 and patched passed 7/7. The NIC logs below were rerun on 2026-12-19 with these checks: the host
(7.3.5) and the stock net guest passed 3/7, with 0 packets to the intended remote and 3 to the fallback;
the patched net guest passed 7/7. `checkpatch.txt` and `dry-run.txt` were regenerated from the revised
patches.

Run `TCPDUMP=$(command -v tcpdump) bash fwd.sh` as root from `verify/v4/` for all seven checks over
veth. Omitting `TCPDUMP` skips the capture check. A failed row returns a nonzero status.
For PCI passthrough on the original lab host, `sh nic-guest.sh TAG BZIMAGE INITRD` needs a
self-contained initramfs with the guest init and current copies of `example.sh` and `fwd.sh`.
The images are external inputs. The guest takes both PCI functions in [k3a-nic.xml](verify/v4/k3a-nic.xml)
for the run. The helper validates both files before creating its temporary libvirt volumes.

## Original tests on 2026-12-19

Scripts and full logs are in [verify/v4/](verify/v4/). The forwarding test is [fwd.sh](verify/v4/fwd.sh): seven
rows, each with a description and an expected value. The control-plane example is [example.sh](verify/v4/example.sh).

| Kernel | Where | Example: first get | Forwarding rows passed | Pings answered with `src_vni 300` |
|---|---|---|---|---|
| Parent of `1f763fa808e9` | QEMU, veth | found | [7 of 7](verify/v4/fwd-before-1f763fa808e9.txt) | 3 of 3 |
| `1f763fa808e9` | QEMU, veth | not found | [3 of 7](verify/v4/fwd-at-1f763fa808e9.txt) | 0 of 3 |
| net `3a45af2378af` | QEMU, veth | not found | [3 of 7](verify/v4/fwd-net-stock.txt) | 0 of 3 |
| net with the draft | QEMU, veth | found | [7 of 7](verify/v4/fwd-net-patched.txt) | 3 of 3 |
| NixOS 7.3.5 (host) | ConnectX-4 Lx, two ports cabled | not found | [3 of 7](verify/v4/nic-host.log) | 0 of 3 |
| net `3a45af2378af` | same NIC, passed to a guest | not found | [3 of 7](verify/v4/nic-guest-net-stock.log) | 0 of 3 |
| net with the draft | same NIC, passed to a guest | found | [7 of 7](verify/v4/nic-guest-net-patched.log) | 3 of 3 |

On the affected kernels the VXLAN device dropped the three frames on transmit. With a default all-zero entry
to another remote as well, the three frames went to that remote. The three control rows passed on every kernel.

The NIC is an mlx5 device. It carried the encapsulated packets and nothing more. Only `mlxsw` listens for VXLAN
FDB switchdev events, so **the offload path is still untested**.

Selftests in QEMU with KASAN and lockdep, unmodified net and net with the draft:

| Selftest | Unmodified net | Net with the draft |
|---|---|---|
| `test_vxlan_fdb_changelink.sh` | [4 pass, the new check fails](verify/v4/selftest-net-stock-changelink.txt) | [5 pass](verify/v4/selftest-net-patched-changelink.txt) |
| `fdb_flush.sh` | [167 pass](verify/v4/selftest-net-stock-flush.txt) | [167 pass](verify/v4/selftest-net-patched-flush.txt) |
| `test_vxlan_vnifiltering.sh` | 27 pass, same log | 27 pass, same log |
| `test_vxlan_mdb.sh` | [650 pass](verify/v4/selftest-net-stock-mdb.txt) | [650 pass](verify/v4/selftest-net-patched-mdb.txt) |
| `test_vxlan_under_vrf.sh` | [3 pass](verify/v4/selftest-net-stock-rest.txt) | [3 pass](verify/v4/selftest-net-patched-rest.txt) |
| `test_vxlan_nolocalbypass.sh` | 6 pass, same log | 6 pass, same log |
| `fib_nexthops.sh`, two FDB group tests | 50 pass, same log | 50 pass, same log |
| `forwarding/vxlan_bridge_1d.sh` | 44 pass, same log | 44 pass, same log |
| `forwarding/vxlan_bridge_1q.sh` | 50 pass, same log | 50 pass, same log |

No log has a WARNING, BUG, KASAN or lockdep report. Both kernels built with no warnings.

Other checks: [`checkpatch --strict`](verify/v4/checkpatch.txt) 0 errors, 0 warnings, 0 checks; `git am` on
`3a45af2378af` gives the tested tree; [dry run](verify/v4/dry-run.txt) of three mails, no server contacted.
The [thread reading](history.md#what-the-list-threads-say) found no stated rule and no duplicate.

FRR 10.7.1 was run on 2026-12-20 with one L2 VNI ([notes](frr.md)): the same 10 of 10 on stock, on the
patched kernel and on a test kernel that rejects a different source VNI; 3 of 10 on a test kernel that
rejects any source VNI. The cover's FRR lines were
rewritten from this on 2026-12-20.

Dave ran the [lore searches](history.md#lore-searches-2026-12-20) on 2026-12-20: no duplicate by subject.

Not done: any switchdev hardware.

## Earlier review copy (2026-12-18)

The revised `test_vxlan_fdb_changelink.sh` passed 4 of 5 checks on stock net and all 5 with the fix in QEMU.
Only the new test failed on stock net. Using net-tools `netstat` resolved the three earlier multicast failures.
The new test also caught a simulated replace that did nothing and one that returned an error after the change.
Both patches applied with `git am` and passed `checkpatch --strict`. All three messages passed the email dry run.

**Dave's two decisions (2026-12-18), applied to this draft:** it is not called a fix (patch 1 is "vxlan: use the
device VNI for an FDB entry added with a source VNI", no `Fixes:` tag, no "fix" in the text), and the cover has a
single AI disclosure sentence naming both assistants. Nothing else in the three mails changed. Rechecked:
`checkpatch --strict` clean, `git am` on `57f37cc793dc`, dry run, and the test in my QEMU VM (new test fails on stock
net, passes with patch 1).

**Correction:** commit `4befb84c0` (PR #478) overwrote the three files in `net/` with an older text by mistake. This
commit puts the draft above back, with the two decisions applied.

**Review copy, 2026-12-18:** the three mails were sent to Dave only, at his request, with the `To:` and `Cc:` headers
removed (one recipient, checked in a dry run first). A first copy, sent a little earlier, was the older text and
should be ignored. Nothing went to the list or to a maintainer.

**Review copy, 2026-12-20:** the three mails were sent with `git send-email` to Dave's own address only, with the
`To:` and `Cc:` headers removed from the copies, so that he can read them in his mail client. No list and no
maintainer received anything. The draft was not sent at that point.

**Branch state, 2026-12-19:** the linux clone's `k3a-v5` still carried the December 17 selftest (37 lines, `45faeea12336`)
while the mails above carry the 47-line version, whose commit (`9c3c1246`) lived only in the scratchpad worktree that
a reboot clears. The branch was reset to `11b2d729ce84` (patch 1, already identical to the mail) and patch 2 was applied
with `git am`, preserving the author and date. The tip `9393696ff10a` now matches
[old-v4/0002](old-v4/0002-selftests-net-vxlan-test-src_vni-without-external-mo.patch) line for line; regenerating the series
would change only the `From` SHA lines in the mails.

## Earlier review of the 2026-12-17 draft (2026-12-18)

The notes and logs below refer to the first revision on December 18, before the shorter cover and the extra
return value check. The December 17 files are in [old-v2/](old-v2/) and the December 16 files in [old-v1/](old-v1/).

Dave passed on a review of commit `f712569a0`. Each finding was checked here before it was taken; the runs are in
[verify/v3/](verify/v3/) (four kernels: before and at `1f763fa808e9`, net stock, net patched with KASAN and lockdep).

| Finding | Checked | Done |
|---|---|---|
| Patch 1 example: the message said the second add fails with EEXIST, but the example ran it after a delete, where an add would succeed | True: reading the message | Example reordered (add, get, second add, show, del, show) and the output copied from the runs. On stock the del removes the second entry and leaves the first |
| Patch 2: the test passes when replace does nothing | True: with the replace line changed to `true` the old test passes on the patched kernel (`mutant-old.sh`) | The test now checks that the remote changed and that no entry is left after the del; the same mutant fails (`mutant-new.sh`). +36 lines, was +31 |
| Patch 1 claimed mlxsw "would now accept" the add | Not tested: no hardware | Now says only that the change reaches the mlxsw VNI check and that no driver was tested |
| No `Fixes:` tag | The regression was run at `1f763fa808e9` (10/10 before, 5/10 at), and the netdev rules ask for the tag on a fix | **Not taken (Dave, 2026-12-18): err on the side of caution and do not call it a fix.** No `Fixes:`, no stable tag; the commit is named in the text and the cover asks whether the tags are wanted |
| Cover: drop "this may matter to nobody" and the FRR sentence | Agreed: neither is something we ran | Removed; the cover says there is no production report |
| A dynamic all-zero MAC entry with another source VNI now survives link down | True: removed on link down before `1f763fa808e9` and on stock, kept with the patch; a permanent one is kept everywhere | Added to the list of differences in patch 1 |
| AI assistance disclosure | `Documentation/process/generated-content.rst` on net-next asks for it in the cover or changelog; the `Assisted-by:` trailer is gone (`1e035297ffda`) | **One sentence in the cover, no trailer (Dave, 2026-12-18: a single disclosure)** |

Checks on the 2026-12-18 files: `checkpatch --strict` 0 errors, 0 warnings on both patches; `git am` on
`57f37cc793dc`; `git send-email --dry-run` ([verify/v3/dry-run.txt](verify/v3/dry-run.txt)). The demo, `fdb_flush.sh`
and `fib_nexthops.sh` were not rerun: the C change is the same as on 2026-12-17.

## The 2026-12-17 rewrite (now in old-v2/)

**The draft then: `[RFC PATCH net 0/2]`, on net `57f37cc793dc`.** It is the
parse-only fix of the 2026-12-16 draft (+5/-2) with a smaller message, plus one test added to the existing
`test_vxlan_fdb_changelink.sh` (31 lines) instead of a new file. The 2026-12-16 `[PATCH net 0/2]` is in
[old-v1/](old-v1/).

What changed from old-v1:

- RFC, no `Fixes:` and no `Cc: stable`: nobody reported this. `1f763fa808e9` is named in the text, and the cover
  asks whether tags or net-next are wanted.
- The cover says how it was found (a tool, no production report), that bridge(8) documents `src_vni` for external
  mode only and that FRR is not affected, lists three ways the fix differs from the pre-v6.16 behaviour, and ends
  with one question: ignore the source VNI, or refuse a value that differs from the device VNI?
- Evidence is the ten-row [demo](rework/demo.sh): 10/10 before `1f763fa808e9`, 5/10 at it, 5/10 on net, 10/10
  patched ([rework/](rework/README.md)).

Checks on 2026-12-17, stock and patched kernels built with KASAN and lockdep ([verify/v2/](verify/v2/)):

| Check | Stock | Patched |
|---|---|---|
| demo, 10 rows | 5 pass | 10 pass |
| `test_vxlan_fdb_changelink.sh` | new case fails; 3 multicast cases fail (VM netstat cannot list groups) | new case passes; same 3 fail |
| `fdb_flush.sh` | 154 pass, 13 fail (VM kernel has no VLAN support) | the same |
| `fib_nexthops.sh` FDB cases | 50 pass | 50 pass |
| kernel log | no warning | no warning |
| build | no warning | no warning |
| `checkpatch --strict` | - | 0 errors; warnings are from the wrapped Cc header and from piping two patches |

Not done: the lore search for a duplicate (lore refuses automated requests; it needs a browser), a run on real
hardware or a switchdev driver, and any run outside QEMU on x86-64.

The sections below are the earlier record and describe old-v1 and old-v0.

**Status (2026-12-16): reviewed and reworked. Not sent, no review copy mailed.**

**Rework attempt (2026-12-16):** a shared key helper was tried and not adopted; the parse-only fix stays. Demo table,
runs before and at `1f763fa808e9`, and an independent review are in [rework/](rework/README.md).

**Nexthop replace (2026-12-16):** now a question, not a queued patch: [net-next/question.txt](net-next/question.txt).
The six-line patch stays in [net-next/](net-next/) in case it is wanted. `98fc57d16744` added a refusal in this
area and `7308ef8b4a67` removed it because FRR relied on the old result, so asking comes first. Not sent.

**Rebase check (2026-12-28):** still a question, not queued. The patch in [net-next/](net-next/) applies with
`git am` on net-next `52ea7895c537` with no change to the file (`drivers/net/vxlan` has no commit since
`23a60e911818`). Kernels rebuilt with KASAN and lockdep ([verify/2026-12-28/](verify/2026-12-28/)):
`fib_nexthops.sh` fdb group cases 54 pass and 2 fail on stock (the case the patch adds, IPv4 and IPv6), 56 pass
patched; no kernel warning. `test_vxlan_fdb_changelink.sh` fails its three multicast cases on both, as before
(the guest's busybox `netstat` cannot list groups).

**Related patches (duplicate search, 2026-12-29):** no patch for this case, a *unicast replace*, was found. Two open
series touch the same function; neither is in net `c169d9028775` or net-next `52ea7895c537`.

- Henry Martin, "vxlan: reject adding a remote to a nexthop fdb entry"
  ([v5](https://www.spinics.net/lists/netdev/msg1249445.html), 2026-10-28): refuses an *append* on a multicast or
  all-zero entry. Ido Schimmel's [answer](https://www.spinics.net/lists/netdev/msg1249841.html) (2026-10-29): "Simply
  forbid the creation of a multicast / all-zeroes FDB that points to an FDB nexthop in vxlan_fdb_update_create().
  This is net-next material." That would not change our unicast case. It does show where Ido wants such a check:
  when the entry is created, not when it is updated. Our patch checks at update, one more reason to ask first.
- Ali Firas, "vxlan: leave FDB state and flags unchanged when an update fails"
  ([net-next v5 5/8](https://www.spinics.net/lists/netdev/msg1260106.html), 2026-11-15): moves the state and flags
  write after the steps that can fail. Our replace returns 0, so it stays as it is. If this lands, the patch here
  may need a rebase, and its sentence "The state and the flags of the request are written to the entry before that"
  must be read again.

The 2026-12-16 draft was one `[PATCH net 0/4]` series of three refusals and a selftest. The critical review split
it into three things with three different answers. The old draft is in [old-v0/](old-v0/).

| Part | Now | Tree | Verdict |
|---|---|---|---|
| K69 source VNI on a device without `external` | [old-v1/](old-v1/): fix + selftest, 2 patches | net, `Fixes: 1f763fa808e9` | **rework, ready** |
| K63 replace of a nexthop entry with a remote | [net-next/](net-next/): 1 patch with its test | net-next, no `Fixes:` | **retarget, ready**; send after the `net` series |
| K63 append on a unicast entry | no patch | - | **held, question first** |
| K63 state and flags written before a refusal | no patch | - | **not ours**: two other series carried it, neither applied |

Findings: [kernel-vxlan-fdb-update-existing.md](../../kernel-vxlan-fdb-update-existing.md) (K63),
[kernel-vxlan-fdb-src-vni-unreachable.md](../../kernel-vxlan-fdb-src-vni-unreachable.md) (K69).

## Critical review (2026-12-16)

What was wrong with the old draft, most serious first:

1. **K69 had the wrong cause, the wrong tag and the wrong fix.** It blamed the 2017 commit that added `src_vni`
   and added a new `-EINVAL`. The entry was reachable until v6.16: `1f763fa808e9` ("vxlan: Convert FDB table to
   rhashtable", 2025-04) made the lookup key on the device's VNI while the add kept storing the request's
   `src_vni`. Before it, `vxlan_find_mac_rcu()` on such a device compared the MAC only. This is a regression, so
   the fix restores the old result (use the device's VNI as the key) and refuses nothing.
2. **A new refusal there would have been one step from breaking FRR.** FRR sends `NDA_SRC_VNI` with every remote
   MAC (`zebra/rt_netlink.c`, `netlink_neigh_update_msg_encode`), on per-VNI devices too, where it equals the
   device's VNI. The old draft allowed that case; the new fix has no refusal at all.
3. **The two K63 refusals are not `net` material.** Ido Schimmel said so twice on the sibling patch ("vxlan:
   reject adding a remote to a nexthop fdb entry", 2026-10-21 and 2026-10-29): no crash or leak means net-next, and
   the test belongs in `fib_nexthops.sh`. The old draft had `net`, `Fixes:` tags from 2013 and 2020, and a new
   test file.
4. **Refusals in this function have broken user space before.** `98fc57d16744` (reject dynamic nexthop entries,
   2026-09) broke FRR EVPN multihoming and was undone by `7308ef8b4a67` (2026-10-30). Any new refusal needs the
   FRR check done first.
5. **The unicast append refusal changes 13-year-old behaviour.** `bridge fdb append <unicast MAC>` creates the
   entry the first time and is acked without change after that. A script that runs it twice with the same remote
   works today and would fail with `-EOPNOTSUPP`. Held; see below.
6. **Cc list.** Ido Schimmel, Nikolay Aleksandrov, Petr Machata and Simon Horman were missing. There is no VXLAN
   entry in `MAINTAINERS`; they are the reviewers of this code.
7. **Message errors in the old K69 patch.** "Only the bulk flush can remove it" (deleting the device also does);
   "append and replace collide" (only when no normal entry exists); the delete path shares the parse, so the old
   patch also changed `fdb del ... src_vni X` from a delete to `-EINVAL` without saying so.
8. **Old selftest.** No `require_command`, no cleanup between cases, one `grep` that depended on test order.

The nine questions, for what is ready now:

| # | Question | `net/` source VNI | `net-next/` nexthop replace |
|---|---|---|---|
| 1 | A bug a maintainer accepts? | Yes: v6.16 regression, plain commands, entry unusable | Likely: acked request that does nothing, and the opposite request is already refused |
| 2 | Tree and tag | net, `Fixes: 1f763fa808e9` | net-next, no `Fixes:` (Ido's position on the sibling) |
| 3 | What else changes | A flush by `src_vni` now matches the device's VNI for such entries; said in the message | `vxlan_fdb_external_learn_add()` gets `-EOPNOTSUPP` for a MAC with a nexthop entry; said in the message |
| 4 | One thing? | Fix and test are separate patches | One patch with its test, as `98fc57d16744` did |
| 5 | Code does what the message says | Yes; no other path stores a foreign VNI on such a device | Yes; a replace with neither `dst` nor `nhid` was already `-EINVAL` |
| 6 | Test fails for the right reason | Stock 2/6 fail, patched 6/6; each case makes its own device | Stock 2 fail (IPv4, IPv6), patched 56/56 |
| 7 | Could the run show a problem | KASAN and lockdep on, `W=1` on `drivers/net/vxlan`: 0 warnings, dmesg clean | same |
| 8 | Not covered | Transmit is not tested with traffic (`fdb get` uses the same lookup); switchdev offload | mlxsw: the changed return of the external-learn path is not run |
| 9 | Still current | net `11c49aab6956`, lore: no duplicate | net-next `23a60e911818`, lore: no duplicate |

## net/: `[PATCH net 0/2] vxlan: fix FDB entries added with a source VNI`

- `0001`: in `vxlan_fdb_parse()`, use the request's source VNI only in collect metadata mode. +5/-2.
- `0002`: `tools/testing/selftests/net/test_vxlan_fdb_src_vni.sh`, six cases.
- Stock ([log](verify/qemu-net-stock.txt)): the entry is not found by get or delete, and the MAC gets a second
  entry. Patched ([log](verify/qemu-net-patched.txt)): 6/6.
- `fdb_flush.sh` and the FDB cases of `fib_nexthops.sh` (50) give the same results on both kernels.
  `test_vxlan_fdb_changelink.sh` fails its three multicast cases on both because the guest's busybox `netstat`
  has no `--groups`; its FDB case passes.

## net-next/: `[PATCH net-next] vxlan: refuse to replace a nexthop FDB entry with a remote`

- One guard in `vxlan_fdb_update_existing()`, next to the two nexthop guards already there, and three cases in
  each of `ipv4_fdb_grp_fcnal` and `ipv6_fdb_grp_fcnal`.
- Stock ([log](verify/qemu-nn-stock.txt)): the replace is acked. Patched ([log](verify/qemu-nn-patched.txt)):
  refused with an extack, entry unchanged.
- FRR: zebra deletes the entry before it changes a MAC between a nexthop group and a single VTEP
  (`zebra_evpn_mac.c`, `old_es_present != new_es_present`), so it does not send this request in normal use.
- Do not send together with the `net` series; net-next closes for the merge window soon (v7.4-rc6 now).

## Held: append on a unicast entry

`vxlan_fdb_update_existing()` appends a remote only for a multicast or all-zero MAC, since 2013. For a unicast
MAC the append is acked and the remote is dropped. A refusal is a behaviour change with no way to tell who relies
on it. If it is ever sent, the softer form is: refuse only when the remote is not already the entry's remote, so
a repeated identical append still succeeds. Ask the vxlan reviewers before writing it. FRR is not affected either
way (it appends only to the all-zero MAC).

## Not ours: state and flags written before a refusal

"vxlan: reject adding a remote to a nexthop fdb entry" v5 (2026-10-28) was answered by Ido with a different
approach and has had no v6. "vxlan: leave FDB state and flags unchanged when an update fails" (5/8 of the
vnifilter memcg series, 2026-11-14) was not applied. Neither is in net or net-next today. Not drafted here: after
K25, a failed request that has changed something is known rtnetlink behaviour and not a strong case alone.

## Checks

| Check | Result |
|---|---|
| Build, 4 kernels (net and net-next, stock and patched), KASAN + PROVE_LOCKING | 0 warnings; `W=1 drivers/net/vxlan/` 0 warnings |
| dmesg after each run | no WARNING, BUG or lockdep report |
| `checkpatch.pl --strict` ([log](verify/checkpatch.txt)) | clean; new-file MAINTAINERS note on the selftest |
| `get_maintainer.pl` ([log](verify/get_maintainer.txt)) | recipients are in the patch headers; `Cc: stable` on the `net` fix |
| `git am` of the files here on the two tips | same trees as tested |
| `git send-email --dry-run` ([net](verify/dry-run-net.txt), [net-next](verify/dry-run-net-next.txt)) | 3 mails and 1 mail, no server contacted |
| lore (vxlan since 2026-12-01, `1f763fa808e9`, `src_vni`, nexthop fdb replace) | no duplicate |

Tools: [tools/](tools/) (`kbuild-k3.sh`, `krun3.sh`, `init`, `run-net.sh`, `run-nn.sh`); paths are session
scratch paths. Kernel worktrees: branches `k3-srcvni` (net) and `k3-vxlan-nn` (net-next) in `~/Downloads/linux`.
