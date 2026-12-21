# Why a VXLAN FDB entry can appear in a dump but fail a lookup

Research for the [source VNI RFC](rfc-net-next/0000-cover-letter.patch) (K69), December 2026.
The kernel source read for this research is [net at `57f37cc793dc`][core].

**The lookup changed in Linux 6.16.** We added a forwarding database (FDB)
entry with `src_vni 300` on a VXLAN device with VNI 100 and no `external`
flag. Both versions stored 300. Before the change, lookup matched the MAC
address alone. After the change, the kernel looked for the MAC and 100.
That is why `bridge fdb show` listed an entry that `bridge fdb get` could
not find.

The history explains how this happened. The open question is whether to keep
accepting these requests and use the device VNI, as the draft does, or to
reject a different source VNI. The choice also affects which entries a flush
removes.

## How the design changed

### January 2017 — One FDB could serve several VNIs

Roopa Prabhu's [netdev proposal][mail17] and [Linux commit `3ad7a4b141eb`][linux17]
explain the reason for adding `NDA_SRC_VNI`. Previously, each VXLAN device
had its own FDB and supplied the source VXLAN network identifier (VNI).
Prabhu wanted to avoid creating a device for every VNI. In a shared FDB,
the same MAC could appear on two VNIs. The bridge could supply the VNI
for each packet so that the driver could choose the right entry.

The driver kept two lookup rules. An `external` device
(`VXLAN_F_COLLECT_METADATA`) used the MAC and source VNI. A device with a
single VNI used the MAC alone. The driver accepted and stored a supplied
source VNI in both modes. It only reported that value in an FDB dump in
metadata mode, and only when nonzero. The remote VNI (`NDA_VNI`) was a
separate setting for the destination.

[Jonathan Toppins][salt] and [Prabhu][salt-reply] discussed which salt to
use for the hash. In February, Joe Stringer [reported an Open vSwitch test
failure][ovs] with VNI zero. [Prabhu explained the assumption][ovs-reply] and
[removed the receive check][zero]. That exchange concerned incoming packets
on a metadata device. It leaves the question about FDB adds on a single-VNI
device open.

### March 2019 — The bridge command documented the intended use

Prabhu added the option to set `src_vni` in [iproute2 commit `c5b176e5`][ip19].
The [patch sent to netdev][mail19] added this sentence to `bridge(8)` for FDB adds.

> Used only when the vxlan device is in external or collect metadata mode.

The manual also says that omitting the option uses the VNI configured on the
device. It gives no error rule for a different value on a single-VNI device.

### October 2023 — A flush could match the stored source VNI

Amit Cohen [extended FDB flushing to VXLAN][mail23]. [Linux commit
`a0f89d5e68b6`][flush] made the filter compare a nonzero source VNI directly
with the stored value. Petr Machata and Ido Schimmel reviewed the change.
The [iproute2 flush documentation][ip23] describes the filter for VXLAN
devices generally. The [new selftest][flush-test] used an `external` device
so that the dump would show `src_vni`.

This matters for the example above. Before Linux 6.16, a lookup by MAC found
the entry, yet a flush by source VNI matched 300. The supplied value already
had an observable effect.

### April 2025 — A larger FDB needed faster lookups

Ido Schimmel's [15-patch series][series25] addressed slower lookups as more
entries shared a fixed table of 256 buckets. The [last patch][mail25] gave
packet-rate measurements and switched to a table that can resize
(`rhashtable`). Petr Machata and [Nikolay Aleksandrov][review25] reviewed
the changes.

Two consecutive commits separate the preparation from the change in behaviour.

1. [`f13f3b4157dd`][key] grouped the MAC and source VNI in one key structure.
   Its message says “No functional changes intended.” Lookup still compared
   only the MAC on a single-VNI device.
2. [`1f763fa808e9`][convert] used the full key for insertion and lookup.
   On a single-VNI device, lookup supplied the device VNI. Insertion still
   used the value from the request.

**Our interpretation** is that the conversion exposed a difference that had
existed since 2017. The performance rationale is documented. The messages
reviewed here give no reason to make an accepted entry unreachable. The
statement about functional changes belongs to the first commit only.

## What the list threads say

We read the cited threads to the end on 2026-12-19 using the openwall
archive. Lore refuses automated readers, so Dave ran the lore searches at the end
of this section are still to be run by hand.

1. **Did anyone say what a single-VNI device should do with a different
   source VNI?** Not found. The 2017 patch stored the value and looked up
   by MAC alone, without comment. [Prabhu's cover letter][cover17] says
   “No change to the normal default mode of one vxlan netdev per vni.”
   The 2019 manual sentence above states the intended use only. We did
   not read the 2017 v1 cover or every patch in that series.
2. **Did the 2025 series or its review mention the two keys?** Not found
   in the 22 messages. Patch 14 says “No functional changes intended.”
   The change in lookup appears only in the diff of patch 15.
3. **How did maintainers treat a new rejection in 2026?** Schimmel
   [suggested rejecting][doubt26] dynamic entries with a nexthop ID and
   wrote “I doubt anyone is relying on this behavior.” FRR did rely on
   it. After Frey's report, Schimmel's [removal][undo-mail] says that
   “traffic towards the corresponding MACs is flooded to all the remote
   VTEPs.” Later patches that added rejections were asked “what are the
   consequences of allowing it?” and [pointed to net-next][nn1]
   ([second example][nn2]).
4. **Has this been reported already?** We found no patch or report.
   The openwall netdev indexes from September to 19 December 2026 and
   `git log` on net since `1f763fa808e9` have nothing on this. Two
   automated reviews ([first][bot1], [second][bot2]) of the nexthop
   patches describe the same code. Neither raises the source VNI.
5. **What does FRR send?** In FRR 10.7.1 the remote MAC, router MAC
   and flood entry paths all send the VXLAN interface's own VNI on a
   single-VNI device. On 2026-12-20 we ran FRR 10.7.1 with one L2 VNI:
   it behaved the same on stock, on the patched kernel and on a test
   kernel that rejects a different source VNI. See [the FRR notes](frr.md).

Our reading of these answers is cautious. Nobody decided the single-VNI
case, so either approach in the table below is open. The 2026 exchange
shows that a new rejection carries a risk that is hard to see in advance.
Rejecting the attribute outright broke FRR in our run. Rejecting only a
different value did not, in the one setup we ran.

On 2026-12-19 we also searched message bodies in the [marc.info netdev
archive][marc], because lore refuses automated readers. No message from
April 2025 onward reports this.

| Search (message body) | Read back to | Result |
|---|---|---|
| `src_vni` | February 2025 | no match |
| `NDA_SRC_VNI` | the last page (2012) | no match |
| `vxlan_fdb_parse` | November 2024 | no match |
| `vxlan fdb get` | September 2026 (4 of 38 pages) | no match so far |

The only replies we found to the 2025 series there are to patch 12, and
they concern locking ([Abeni][marc-abeni], [Schimmel][marc-ido]). We
found no reply to [patch 15][marc-15], the conversion itself.

This is a second archive, not lore. A report worded without any of
these terms would not be found.

### Lore searches, 2026-12-20

Dave ran four searches on lore netdev in a browser and sent screenshots
of the result lists. We judged them by subject line, then read the
automated reviews that matched most terms on openwall.

| Search | Dates | Results seen | Duplicate by subject |
|---|---|---|---|
| `vxlan src_vni` | 2025-04-01 on | first 20 (back to 2026-09-22) | none |
| `NDA_SRC_VNI` | 2025-04-01 on | all 14 | none |
| `vxlan_fdb_parse` | 2025-04-01 on | first 20 (back to 2026-09-03) | none |
| `"fdb get" vxlan` | 2025-06-01 on | all 6 | none |

Five automated reviews in those lists mention the source VNI. None
describes a stored VNI that differs from the lookup VNI:

- [2026-09-30][bot3]: `NDA_VNI` and `NDA_SRC_VNI` are not checked
  against the 24-bit range. Related, but about values of 2^24 and up.
- [2026-09-09][bot4]: `vxlan_fdb_parse()` accepts any `NDA_SRC_VNI`
  without consulting the VNI filter. Related, but about VNI filtering;
  its example uses equal VNIs.
- [2026-12-01][bot5]: the delneigh netlink spec lacks `src-vni`. The
  author replied that he did not need it. Unrelated.
- [2026-11-01, 1/2][bot6] and [2/2][bot7]: nexthop entries. Unrelated.

Limits: two searches were read on the first page only, and for the
other hits we read subjects, not bodies.

The lists also show a net-next series that changes the vxlan FDB calls,
["net: Report requester's port ID in FDB notifications"][portid] (v3 of
2026-12-04). It is in net-next (merge `7c05ce42a238`, 2026-12-11) and
does not change `vxlan_fdb_parse()`. Both draft patches apply with
`git am` on net-next `da33363d4e38` (2026-12-15). Later on 2026-12-20
the draft was moved to net-next `73726e7bf8e6`, which has that series,
and built and tested there ([logs](verify/v6/)).

## What the tests show

The [first report in this repository](../../kernel-vxlan-fdb-src-vni-unreachable.md)
came from testing bridge commands with `nlcapgen`. The [reproducer](verify/v3/example.sh)
uses `ip` and `bridge` alone. Here are the main steps in a fresh test namespace.

```sh
ip link add vx0 type vxlan id 100 dstport 4789 nolearning
mac=02:00:00:00:0b:01
bridge fdb add "$mac" dev vx0 self dst 192.0.2.1 src_vni 300
bridge fdb get "$mac" dev vx0 self
bridge fdb add "$mac" dev vx0 self dst 192.0.2.2
bridge fdb show dev vx0
bridge fdb del "$mac" dev vx0 self
bridge fdb show dev vx0
ip link del vx0
```

On the affected kernels, the second add creates an entry under the device
VNI. The delete then removes that second entry. The original entry pointing
to `192.0.2.1` remains. The dump walks the entries and omits the source VNI
on this device, so it does not show why the two keys differ.

The [ten checks](rework/demo.sh) each start with a fresh device. The two
flush probes also use fresh devices and are separate from the score.
The table links to the QEMU logs. The older runs used earlier versions of
the selftest. The C change in the patched net run matches the draft.

| Kernel | First get | Second add | Flush that removes the first entry | Checks passed |
|---|---|---|---|---|
| [Before conversion](verify/v3/run-before-1f763fa808e9.txt) | Found | File exists | `src_vni 300` | [10/10](rework/demo-before-1f763fa808e9.txt) |
| [At conversion](verify/v3/run-at-1f763fa808e9.txt) | Missed | Accepted | `src_vni 300` | [5/10](rework/demo-at-1f763fa808e9.txt) |
| [Unmodified net](verify/v3/run-net-stock.txt) | Missed | Accepted | `src_vni 300` | [5/10](verify/v2/run-stock.txt) |
| [Net with the draft change](verify/v3/run-net-patched.txt) | Found | File exists | `src_vni 100` | [10/10](verify/v2/run-patched.txt) |

The five checks that changed covered get, delete, a second add, the entry
count after that add and the count after replace. All five controls passed
on every kernel. They covered an omitted or matching source VNI and separate
entries on an external device. The [draft selftest][test-patch] also checks
that replace succeeds and changes the destination.

## What the draft changes beyond lookup

[Patch 1][patch] keeps the attribute length check. In `vxlan_fdb_parse()` it
uses the device VNI unless the device is external. This makes the VNI stored
by `vxlan_fdb_alloc()` agree with the one used by `vxlan_find_mac_rcu()`.
The remote VNI and external mode keep their existing rules.

- **Filtered flush.** The table shows why the draft changes which filter
  matches. An unfiltered flush still removes the entry.
- **Link down.** The [default entry rule][default] checks for an all-zero
  MAC and the device VNI. When the link goes down, `vxlan_stop()` skips that
  entry. In the linked runs, a dynamic all-zero entry with the mismatch
  disappeared before the conversion and on unmodified net. With the draft it
  stayed. A permanent all-zero entry stayed on all four kernels.
- **Hardware offload.** [VXLAN notifications and replay][core] use the
  stored VNI. [The mlxsw driver][mlxsw] checks both source and remote VNIs
  against the device VNI. Changing the stored value can affect those checks.
  We did not test switch hardware.

## What happens to a packet

The transmit path uses the same lookup, so we tested it on 2026-12-19.
The [forwarding test](verify/v4/fwd.sh) sends three pings to the MAC over
the VXLAN device. On the affected kernels the device dropped all three.
With a default all-zero entry as well, the frames went to that entry's
remote. Before the conversion and with the draft, all three were answered.

We saw the same result with two cabled ConnectX-4 Lx ports carrying the
VXLAN packets. That NIC uses the mlx5 driver, which takes no VXLAN FDB
events, so this says nothing about offload. The [test notes](README.md)
have the table of kernels and the selftest results.

## Compatibility and the remaining decision

[FRRouting 10.7.1][frr] sends `NDA_SRC_VNI` when it installs or deletes a
MAC entry with a positive VNI. That shows why rejecting every use
of the attribute could affect clients. On a single-VNI device the value we
saw and read is the device VNI ([FRR notes](frr.md)).

A separate case illustrates the risk of new errors. In September 2026,
[Linux commit `98fc57d16744`][reject] restricted dynamic FDB entries with a
nexthop ID. After [Sascha Frey's report][report], Schimmel [removed the
restriction][undo] in October and changed how those entries age. The
[review thread][review26] explains that FRR used dynamic entries for
multihomed hosts. Rejecting those entries caused traffic to be flooded.
We have no production report for the source VNI mismatch.

| Approach | Consequence |
|---|---|
| Use the device VNI when parsing, as in the draft | Keeps the add working and restores lookup. Changes the stored VNI and the behaviours above. |
| Reject only a different source VNI | Makes the mismatch clear to the caller. A previously successful request now fails. |
| Keep the supplied value separately from the lookup key | Could preserve earlier flush behaviour. Would require deciding which value each user of the stored VNI should see. Untested. |
| Build both keys with a [shared helper](rework/helper-wip.diff) | [Passed 10/10](rework/demo-helper.txt) with the same flush change. The [earlier review](rework/README.md) preferred the smaller parser change. |

The history supports using the device VNI for lookup. The question for
maintainers is narrower. **Should a single-VNI device keep accepting this
add and store its own VNI, even though that changes which flush matches?**

Further research could change that recommendation. Look for requests
from Open vSwitch and other clients that send a different source VNI or
rely on flushing by it. If that use exists, test a separate stored value
against the same four sets of results.

[core]: https://git.kernel.org/pub/scm/linux/kernel/git/netdev/net.git/tree/drivers/net/vxlan/vxlan_core.c?id=57f37cc793dcbf3dc40dd35493c128e2577eadd2
[mail17]: https://lists.openwall.net/netdev/2017/02/01/34
[linux17]: https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git/commit/?id=3ad7a4b141ebd6091494913672d7166d5c2764e4
[salt]: https://lists.openwall.net/netdev/2017/01/31/287
[salt-reply]: https://lists.openwall.net/netdev/2017/02/01/13
[ovs]: https://lists.openwall.net/netdev/2017/02/11/32
[ovs-reply]: https://lists.openwall.net/netdev/2017/02/11/34
[zero]: https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git/commit/?id=98eb253cbde7e860fad83fa759058269ca69916d
[ip19]: https://git.kernel.org/pub/scm/network/iproute2/iproute2.git/commit/?id=c5b176e5ba1f51336350b4ad36039aaef9f4af07
[mail19]: https://lists.openwall.net/netdev/2019/03/04/28
[mail23]: https://lists.openwall.net/netdev/2023/10/13/120
[flush]: https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git/commit/?id=a0f89d5e68b6b8d688517c993222ef626c6cc041
[ip23]: https://git.kernel.org/pub/scm/network/iproute2/iproute2.git/commit/?id=69b0310e82c670d7172a1a9f80b2167669ef4c45
[flush-test]: https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git/commit/?id=96eece6933304b09af6849a66f123a00c5a53313
[series25]: https://lore.kernel.org/netdev/20250415121143.345227-1-idosch@nvidia.com/
[review25]: https://lists.openwall.net/netdev/2025/04/15/309
[mail25]: https://lists.openwall.net/netdev/2025/04/15/232
[key]: https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git/commit/?id=f13f3b4157dd9a05a5b651dfd15a4efa2df06f67
[convert]: https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git/commit/?id=1f763fa808e92a67feea8364ef80ca3065d74702
[patch]: net/0001-vxlan-use-the-device-VNI-for-an-FDB-entry-added-with.patch
[test-patch]: net/0002-selftests-net-vxlan-test-src_vni-without-external-mo.patch
[default]: https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git/commit/?id=77b613efcc81a66665370f2fd6c7538747db7130
[mlxsw]: https://git.kernel.org/pub/scm/linux/kernel/git/netdev/net.git/tree/drivers/net/ethernet/mellanox/mlxsw/spectrum_switchdev.c?id=57f37cc793dcbf3dc40dd35493c128e2577eadd2#n3750
[frr]: https://github.com/FRRouting/frr/blob/frr-10.7.1/zebra/rt_netlink.c#L4009-L4035
[reject]: https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git/commit/?id=98fc57d167446b95b4e719815fe79edef93f8e7a
[report]: https://lore.kernel.org/netdev/20261028142928.GA8406@techfak.de/
[undo]: https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git/commit/?id=7308ef8b4a6779a39f68d053c19b53a5c584a663
[review26]: https://lists.openwall.net/netdev/2026/10/31/34
[cover17]: https://lists.openwall.net/netdev/2017/02/02/24
[doubt26]: https://lists.openwall.net/netdev/2026/09/01/291
[undo-mail]: https://lists.openwall.net/netdev/2026/10/30/264
[nn1]: https://lists.openwall.net/netdev/2026/10/21/285
[nn2]: https://lists.openwall.net/netdev/2026/10/29/123
[bot1]: https://lists.openwall.net/netdev/2026/10/11/60
[bot2]: https://lists.openwall.net/netdev/2026/10/22/87
[bot3]: https://lists.openwall.net/netdev/2026/09/30/136
[bot4]: https://lists.openwall.net/netdev/2026/09/09/39
[bot5]: https://lists.openwall.net/netdev/2026/12/01/548
[bot6]: https://lists.openwall.net/netdev/2026/11/01/56
[bot7]: https://lists.openwall.net/netdev/2026/11/01/57
[portid]: https://lists.openwall.net/netdev/2026/12/04/432
[marc]: https://marc.info/?l=linux-netdev
[marc-abeni]: https://marc.info/?l=linux-netdev&m=174531190710792&w=2
[marc-ido]: https://marc.info/?l=linux-netdev&m=174541053210888&w=2
[marc-15]: https://marc.info/?l=linux-netdev&m=174471890328717&w=2
