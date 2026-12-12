# Kernel: the vxlan vni filter accepts any 32-bit VNI and loops a wire u32 with no domain check (K45, K52)

**Status:** fixed independently in net-next. No local patch or mail was sent.

**Found:** 2026-12-06, in the gobridge increment 28 capture (28C, `docs/netlink/gobridge-status.md` V127). Kernel
notes K45–K53 for the `bridge vni` writes are in [iproute2-bridge-write.md](iproute2-bridge-write.md); this note is
K45 and K52 there. K45 is seen live; K52 is read from source only, since no test may send the input that triggers it.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`), and torvalds `master` at `55b53566aca7` (2026-12-06), where
`drivers/net/vxlan/vxlan_vnifilter.c`'s latest commit is `599d0e97610f` (already in rc4) and the entry policy, the
`vxlan_vni_add_del` loop and `VXLAN_N_VID` are unchanged. **Seen live:** workbench kernel 7.3.1, `bridge` 7.2.0.

## Resolution (2026-12-08)

Fresh net-next `origin/main` at `fa54bbfafb9e` contains Ali Firas's commit `4d00df6019f8` ("vxlan: vnifilter:
reject VNIs outside the 24-bit space"), committed by Jakub Kicinski on 2026-11-20. It implements both parts of
this report: START and END use a full-range netlink policy capped at `VXLAN_N_VID - 1`, and the range counter is
now `u32`. Policy validation runs before mutation because `599d0e97610f` already attached the nested policy.

The upstream commit message identifies the same `START=0xffffffff` wrap/allocation loop and out-of-domain VNI
storage. This workstream is therefore closed as fixed by someone else; its draft must not be sent.

## Summary

The VXLAN vni filter has no upper bound on a VNI. `IFLA_VXLAN_ID`, the device's own id, is checked against
`VXLAN_N_VID` (2^24) and rejects anything larger with `VXLAN ID must be lower than 16777216`. The vni filter path
checks nothing: `bridge vni add dev vx0 vni 16777216` is acked and reads back (K45), and so is `vni 2147483648`.

Worse, the add and delete handler loops over the VNI range with a signed `int` counter against a `__u32` end
(K52). A range whose end is `0xffffffff`, or a lone VNI of `0xffffffff` on add (the end defaults to the start),
makes `v <= end_vni` true for every `v`: the counter wraps through `INT_MAX` to `INT_MIN` and climbs again, and each
pass allocates a VNI node and per-CPU stats under RTNL. The loop ends only at the rhashtable's element cap (about
2^25 nodes) or when allocation fails — minutes of RTNL-held allocation, a soft-lockup risk and a memory
exhaustion reachable from one netlink message. `bridge` sends exactly this for `vni 4294967295` and, because its
`atoi` is `(int)strtol` with the long clamp, for `vni 99999999999999999999` too.

**No capture row sends it.** `gobridge`'s capture generator refuses any add whose lone VNI is `4294967295`, or whose
range ends above 16777217 or spans more than 64, and any delete with an end of `0xffffffff`
(`tools/nlcapgen/matrix_brvniwrite_test.go`, the K45/K52 safety loop). `gobridge` lays out the request faithfully
but is a dry run, so it never reaches the kernel loop.

## Code (v7.4-rc4)

- **No range policy.** `vni_filter_entry_policy` (vxlan_vnifilter.c:494-499) declares `VXLAN_VNIFILTER_ENTRY_START`
  and `_END` as bare `NLA_U32`. `599d0e97610f` ("validate the VXLAN_VNIFILTER_ENTRY nest") attaches this policy to
  the nest and its own message notes "with the next patch, an out-of-range endpoint" — but no such patch is in
  rc4 or on master, so the endpoint is still unchecked.
- **No `VXLAN_N_VID` check.** `vxlan_vni_add` (vxlan_vnifilter.c:824-847) allocates and inserts a node for the VNI
  with no comparison to `VXLAN_N_VID`, unlike `vxlan_dev_configure`'s check on `IFLA_VXLAN_ID`
  (vxlan_core.c:3595, `VXLAN ID must be lower than 16777216`). So any 24-bit-plus VNI is stored (K45).
- **The loop.** `vxlan_vni_add_del` (vxlan_vnifilter.c:912-940):
  ```c
  int v, err = 0;
  for (v = start_vni; v <= end_vni; v++) {
          ... vxlan_vni_add(...) or vxlan_vni_del(...)
          if (err) goto out;
  }
  ```
  `start_vni` and `end_vni` are `__u32` from the wire. `v` is `int`. With `end_vni == 0xffffffff` the comparison
  `v <= end_vni` promotes `v` to `unsigned`, so it is always true until `v` has cycled through every 32-bit value.
  On add the first error that stops it is the rhashtable cap or `-ENOMEM`; on delete it is the first missing VNI
  (`-ENOENT`), so a delete stops early and is harmless.
- **The cap.** `vxlan_vni_rht_params.max_size` is `VXLAN_N_VID` (vxlan_vnifilter.c:34), and `rhashtable_init`
  raises `max_elems` to `2 * max_size` (lib/rhashtable.c:1151-1156), so the add loop inserts about 2^25 nodes
  before `rhashtable_lookup_insert_fast` returns `-E2BIG` — each with a `netdev_alloc_pcpu_stats`.

## Seen live (K45)

| row | command | readback (`bridge vni show`) |
|---|---|---|
| `brvniwrite/ec-029` | `vni add dev vx0 vni 16777215` | `vx0 16777215` |
| `brvniwrite/ec-030` | `vni add dev vx0 vni 16777216` | `vx0 16777216` (past `VXLAN_N_VID`) |
| `brvniwrite/ec-031` | `vni add dev vx0 vni 16777215-16777217` | `vx0 16777215-16777217` |
| `brvniwrite/ec-032` | `vni add dev vx0 vni 2147483648` | `vx0 2147483648` |

K52 has no row, by design.

## Fix sketch

- Range-check the endpoints in `vni_filter_entry_policy` (or in `vxlan_process_vni_filter` before the loop): reject a
  START or END at or above `VXLAN_N_VID` with an extack, as `IFLA_VXLAN_ID` already does.
- With the endpoints bounded to 24 bits, `v <= end_vni` can no longer run away; a `u32` counter with an explicit
  `v > end_vni` break would also remove the signed-promotion footgun.

## Bug-class candidates (for the user; `bug-classes.md` is untouched)

- A kernel range loop over a wire `u32` with a signed `int` counter and no domain check (K52).
- A uapi value range enforced on one attribute (`IFLA_VXLAN_ID`) but not on another that reaches the same store
  (`VXLAN_VNIFILTER_ENTRY_START`, K45).
