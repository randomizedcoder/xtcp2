# FRR and the source VNI: source reading and a test run

Date: 2026-12-20. Scope: what FRR sends in `NDA_SRC_VNI` on a VXLAN device
that is not in `external` mode, and whether either answer to the cover's
question would change what FRR sees. Nothing here was sent anywhere.

Short answer, with the limits listed at the end:

- In the code we read, FRR 10.7.1 sends `NDA_SRC_VNI` on every remote MAC,
  router MAC and flood entry request, and on a per-VNI device the value is
  that device's own VNI.
- In one small EVPN setup, FRR 10.7.1 behaved the same on unmodified net,
  on net with patch 1, and on a test kernel that rejects a *different*
  source VNI. On a test kernel that rejects *any* source VNI without
  `external`, FRR installed nothing and no traffic passed.

## What the source says

Links are to the `frr-10.7.1` tag. The same structure is in the
development tree at `frr-10.9.0-dev-418`.

| Step | Where | What it does |
|---|---|---|
| Attribute | [`rt_netlink.c` 4009-4035][enc] | Adds `NDA_SRC_VNI` for MAC install/delete and for VTEP add/delete when the VNI in the request context is above 0 |
| Remote MAC | [`zebra_evpn_mac.c` 205-233][mac], 274-288 | Takes the VNI from `zebra_vxlan_if_vni_find(zif, zevpn->vni)`; sends nothing if that returns NULL |
| Router MAC | [`zebra_vxlan.c` 1348-1362][rmac], 1412 | Same call with `zl3vni->vni`; the result is not checked for NULL here |
| Lookup | [`zebra_vxlan_if.c` 687][find] | For a per-VNI device, returns the interface's own VNI, or NULL if the asked VNI differs. For a single VXLAN device (SVD) it looks the VNI up in a table |
| Flood entry | [`zebra_evpn.c` 1297, 1317][vtep] | `dplane_vtep_add/delete(zevpn->vxlan_if, ..., zevpn->vni)` |
| Device type | [`if_netlink.c` 496-523][iftype] | `IFLA_VXLAN_COLLECT_METADATA` set means SVD; otherwise per-VNI with `IFLA_VXLAN_ID` |
| FPM | `dplane_fpm_nl.c` 1380-1386 | Same pattern as the router MAC path |

Reading these together: on a device without `external`, the MAC paths can
only send the device's own VNI, because the lookup returns NULL for any
other value. For the flood entry the value is `zevpn->vni`, and the EVPN
instance is created from, and tied to, the interface's own VNI
(`zebra_vxlan_if.c` 456-471). We found no path that sends a different VNI
on such a device. We may have missed one.

SVD devices are in `external` mode, where neither option changes anything.

## What we ran

FRR 10.7.1 from nixpkgs, unmodified, in QEMU. Two VTEPs in network
namespaces on one kernel, joined by a veth underlay. Each has a bridge, a
`vxlan100` device (`id 100 dstport 4789 local <ip> nolearning`, no
`external`), one host behind it, and zebra plus bgpd with an iBGP
`l2vpn evpn` session and `advertise-all-vni`.

Kernels, all on net `3a45af2378af` with the same config:

| Name | Change |
|---|---|
| stock | none |
| patched | patch 1 of the draft (store the device VNI) |
| reject-different | test only: `EINVAL` if the source VNI differs from the device VNI ([diff](verify/frr/proto-rejdiff.diff)) |
| reject-any | test only: `EINVAL` for any source VNI without `external` ([diff](verify/frr/proto-rejall.diff)) |

The two test-only kernels are probes, not proposals.

| Check | Expected | stock | patched | reject-different | reject-any |
|---|---|---|---|---|---|
| BGP EVPN session established | yes | PASS | PASS | PASS | PASS |
| pe1: flood entry to the peer on `vxlan100` | 1 | PASS | PASS | PASS | FAIL (0) |
| pe2: flood entry to the peer on `vxlan100` | 1 | PASS | PASS | PASS | FAIL (0) |
| pe2: remote MAC of h1 installed | 1 | PASS | PASS | PASS | FAIL (0) |
| pe1: remote MAC of h2 installed | 1 | PASS | PASS | PASS | FAIL (0) |
| pe2: `bridge fdb get` of that MAC | found | PASS | PASS | PASS | FAIL |
| h1 pings h2, replies of 3 | 3 | PASS | PASS | PASS | FAIL (0) |
| Remote MAC removed after h1's port is deleted | 0 | PASS | PASS | PASS | PASS |
| Flood entry removed after the session drops | 0 | PASS | PASS | PASS | PASS |
| Neighbour requests refused in zebra's log, not counting not-found on delete | 0 | PASS | PASS | PASS | FAIL (20) |
| **Total** | | 10/10 | 10/10 | 10/10 | 3/10 |

Logs: [stock](verify/frr/frr-net-stock.log),
[patched](verify/frr/frr-net-patched.log),
[reject-different](verify/frr/frr-net-rejdiff.log),
[reject-any](verify/frr/frr-net-rejall.log).
Script: [run-frr.sh](verify/frr/run-frr.sh).

What the runs add to the source reading:

- zebra's debug log shows the flood entry request with `VNI 100`, the
  device VNI.
- zebra's log line for the MAC request does not print the VNI. The
  reject-any kernel refused the MAC requests with "src vni needs external
  mode", so they carry the attribute. The reject-different kernel accepted
  them, so the value was the device VNI.
- On the three passing kernels zebra logged two "No such file or directory"
  replies to `RTM_DELNEIGH`. zebra deletes before it adds; this is the same
  on stock.
- No kernel warning or splat in any run (KASAN and lockdep on).

## Limits

- One setup: a single L2 VNI on a per-VNI device, bridge not VLAN-aware,
  IPv4 underlay, two VTEPs on one kernel.
- Not run: L3 VNI and router MACs, EVPN multihoming, MAC mobility, a
  VLAN-aware bridge, SVD, the FPM path. For these we have only the source
  reading above.
- FRR 10.7.1 only. Older releases and other senders of `NDA_SRC_VNI`
  (Cumulus, SONiC, Open vSwitch, in-house tools) were not looked at.
- The run exercises FRR on entries it adds with the device VNI. It does not
  show the fault in the draft, which needs a *different* source VNI; FRR
  does not send one here.
- The test passes on stock, so it is not evidence that anyone is affected
  by the fault. It is evidence only about what the two options would do to
  FRR in this setup.

## How to repeat

`verify/frr/kbuild-frr.sh` builds the two test-only kernels with
`proto.py`. `run-frr.sh` runs as init's child in the QEMU guest used for
the other tests (`verify/v4/krun.sh`), with `/nix/store` shared so the
nixpkgs FRR 10.7.1 binaries are visible.

[enc]: https://github.com/FRRouting/frr/blob/frr-10.7.1/zebra/rt_netlink.c#L4009-L4035
[mac]: https://github.com/FRRouting/frr/blob/frr-10.7.1/zebra/zebra_evpn_mac.c#L205-L233
[rmac]: https://github.com/FRRouting/frr/blob/frr-10.7.1/zebra/zebra_vxlan.c#L1348-L1362
[find]: https://github.com/FRRouting/frr/blob/frr-10.7.1/zebra/zebra_vxlan_if.c#L687-L718
[vtep]: https://github.com/FRRouting/frr/blob/frr-10.7.1/zebra/zebra_evpn.c#L1297-L1317
[iftype]: https://github.com/FRRouting/frr/blob/frr-10.7.1/zebra/if_netlink.c#L496-L523
