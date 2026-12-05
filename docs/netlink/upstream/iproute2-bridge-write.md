# iproute2 `bridge` writes: `link set` and `mst set` narrow their numbers, send an empty container, and disagree on errors

**Status (2026-12-05, increment 26, complete):**

- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in
  this directory. No patch, no PR, no sign-off.
- **Settled against the corpus.** 26C (V116) captured 141 `ws/brlinkwrite` rows and settled every lead and kernel
  note: B77–B90 confirmed, K18–K22 confirmed, K23 and K24 corrected, and K25 and K26 new. 26P (V117) checked every
  accepted write against the kernel's own readback dump and found K27 and K28. 26B (DOC039) ran the
  [HEAD check](#head-check): every B lead is still present, and every K note's kernel code is unchanged. K25 and K27
  stand on their own as kernel defects, in [kernel-bridge-setport-partial-apply.md](kernel-bridge-setport-partial-apply.md)
  and [kernel-bridge-learning-sync-ignored.md](kernel-bridge-learning-sync-ignored.md). 26L (V119) ran gobridge beside
  `bridge` on every row live: requests identical on 141 of 141, and `bridge` identical to its corpus on 141 of 141,
  so every lead and K note behaved live as captured; nothing new was found. Later write increments (27 vlan, 28 vni, 29 fdb, 30 mdb) add their sections here.
- **Increment 27 (vlan writes), in progress:** B91–B104 and K29–K43, predicted from source (27X, V120), in
  [their own section](#increment-27-vlan-add-del-set-global-set).
- **Source:**
  - Line numbers are iproute2 **v7.2.0** (`880505966c17`, 2026-08-17): `bridge/link.c` (`brlink_modify`, 332-639;
    `parse_stp_state`, 82-95; `do_link`, 688-708), `bridge/mst.c` (`mst_set`, 164-242; `do_mst`, 244-263) and
    `lib/utils.c` (`__parse_one_of`, 1795-1815; `parse_on_off`, 1830-1836; `nodev`, 844-848), read with
    `git show v7.2.0:<path>`. That is the version the corpus is captured with.
- **How they were found:** in increment 26 ([gobridge.md](../gobridge.md), [gobridge-status.md](../gobridge-status.md)).
  - The numbers continue [iproute2-bridge-monitor.md](iproute2-bridge-monitor.md) (B58–B76, K10–K17) and
    [iproute2-bridge-print-paths.md](iproute2-bridge-print-paths.md) (B1–B57, K1–K9), so B and K stay unique across
    the bridge docs.
  - 26X (V115) read the source for the write groundwork, which refined four predictions before any capture (marked
    "26X").
  - 26C (V116) read the kernel side before the capture, which corrected K24 and named the policy's errno, then ran
    every row twice on one boot. Each entry gives its rows and keeps the prediction where the capture differed.
- **Kernel cross-check:** `net/core/rtnetlink.c` (`rtnl_bridge_setlink`, 5695-5773), `net/bridge/br_netlink.c`
  (`br_set_port_state`, 915-934; `br_setport`, 951; `br_setlink`, 1111), `br_mst.c` (`br_mst_nl_policy`, 297-304;
  `br_mst_process`, 336), `br_stp_if.c` and `br_multicast.c` (`br_multicast_set_port_router`, 4619) at v7.4-rc4
  (`b6a9fa34ce41`), read with `git show`.
- **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/brlinkwrite/`, cited as `brlinkwrite/<id>`. Each row's request is read
  from its `ip.pcap`, and each accepted write has a readback (`bridge -d link show` or `bridge mst show dev d1`).
- **Exit codes**, as the leads use them: `usage()`, `NEXT_ARG()` and `invarg()` call `exit(-1)`, rc 255, which ends a
  batch even under `-force`. A `return -1` from the command is rc 255 alone, and "Command failed" in a batch, which
  `-force` carries past. `parse_on_off`'s failure is a `return -EINVAL`, rc 234 alone, and also carried past by
  `-force`. A kernel NAK is `rtnl_talk` failing, then `return -1`.

## Contents

- [HEAD check](#head-check)
- [Summary](#summary)
- [B77–B80, B83, B87. Narrowed numbers](#b77b80-b83-b87-narrowed-numbers)
- [B81, B82. The containers](#b81-b82-the-containers)
- [B84, B85, B90. Argument errors](#b84-b85-b90-argument-errors)
- [B86, B88. `mst set`'s checks and dispatch](#b86-b88-mst-sets-checks-and-dispatch)
- [B89. Device texts](#b89-device-texts)
- [K18–K28. Kernel notes](#k18k28-kernel-notes)
- [Bug-class candidates](#bug-class-candidates)
- [Increment 27: vlan add, del, set, global set](#increment-27-vlan-add-del-set-global-set)

## HEAD check

Checked 2026-12-05 (26B, DOC039), read-only through the GitHub mirrors.

- **iproute2:** the mirror's `main`, `d7e038f99479` (2026-12-02), as in 25B.
  - `bridge/link.c`, `bridge/mst.c`, `bridge/bridge.c` and `include/uapi/linux/if_bridge.h` are byte-identical to
    v7.2.0.
  - In `lib/utils.c` the change is the `resolve_address` cache and `getcmdline`. `__parse_one_of`, `parse_on_off`,
    `get_u32`, `get_s32`, `nodev`, `matches`, `incomplete_command` and `invarg` are byte-identical.
  - `include/uapi/linux/if_link.h` gains `IFLA_PACING_OFFLOAD` at the end of the `IFLA_*` enum. No `IFLA_BRPORT_*`
    value moves.
  - `lib/libnetlink.c`'s four commits are the ones 25B checked. None touches `rtnl_talk`'s ack handling or
    `nl_dump_ext_ack`'s extack print.

  **Every B lead is still present at HEAD.**
- **Linux:** torvalds `master`, `28a23309c8e4` (2026-12-05).
  - Since v7.4-rc4, `net/bridge/` has `75dc1bad7897` (`netfilter/nf_conntrack_bridge.c`) and `da4a53461d46`
    (`br_mdb.c`, and `br_private.h`'s `BR_SGRP_F_NEW`).
  - `net/core/rtnetlink.c`, `include/uapi/linux/if_bridge.h` and `include/uapi/linux/if_link.h` have no commits.
  - `br_netlink.c`, `br_mst.c`, `br_stp.c`, `br_stp_if.c` and `br_multicast.c` are untouched.

  **Every K note's code is unchanged at HEAD.**

## Summary

**L** is `bridge link set`, **M** is `bridge mst set`.

| Lead | Where (v7.2.0) | Class | What | Pinned by | Status | At HEAD | gobridge |
|---|---|---|---|---|---|---|---|
| B77 | link.c:355, 414-416, 557 | C9, C11 | `mcast_router` is `atoi` into `__s8`: `abc` sends 0, `200` is dropped, `300` sends 44 | ec-074, ec-075, ng-013 | confirmed | present | copied (26W) |
| B78 | link.c:367, 436-438, 578 | C9 | `cost` is `atoi` into `__u32`, sent only when `> 0`: `0` and `x` send nothing, `-1` sends 0xffffffff | ec-067, ec-068, ng-007 | confirmed | present | copied (26W) |
| B79 | link.c:368, 439-441, 581 | C9, C11 | `priority` is `atoi` into `__s16`: `70000` sends 4464; `-1` and `40000` are dropped | ec-069, ec-070, ng-009 | confirmed | present | copied (26W) |
| B80 | link.c:369, 442-454, 584 | C9, C11 | `state` is `strtol` into `__s8` with no range: `200`, `128` and `-1` are dropped, `300` sends 44 | ec-071–ec-073, ng-011, ng-027 | confirmed | present | copied (26W) |
| B81 | link.c:455-466 | C9 | `hwmode` assigns `flags = BRIDGE_FLAGS_SELF`, wiping an earlier `master` | ng-003, ng-004 | confirmed | present | copied (26W) |
| B82 | link.c:543-544, 616 | C9, C11 | `IFLA_PROTINFO` is always sent: `L dev d1` sends an empty nest and exits 0 | ec-065, ng-001 | confirmed | present | copied (26W) |
| B83 | link.c:359, 432-435, 569 | C9 | `mcast_max_groups` is `get_s32`: a negative is dropped; `4294967295` is `invarg` | ec-076, ng-029 | confirmed | present | copied (26W) |
| B84 | utils.c:1795-1815; link.c `return ret` arms | C8, C16 | a bad on/off value returns `-EINVAL`, rc 234, so `-force` carries on | ng-026, ng-033, ng-047 | confirmed | present | copied (26W) |
| B85 | link.c:523-525 | C9, C16 | an unknown word is `usage()`, rc 255, ending a `-force` batch; `mst set` ignores unknown words | ng-025, ng-031, ng-048, ec-088 | confirmed | present | copied (26W) |
| B86 | mst.c:207-211 | C9 | the MSTI check tests `*s` (state), not `*m`: `msti ""` sends MSTI 0, and `state ""` prints "invalid MSTI" | ng-022, ng-041 | confirmed | present | copied (26W) |
| B87 | mst.c:178, 207 | C9, C11 | `msti` is `strtol` into `__u16`: `-1` sends 65535, `70000` sends 4464 | ng-020, ng-021 | confirmed | present | copied (26W) |
| B88 | mst.c:244-249 | C9, C16 | `set` is prefix-matched before `show`, so `bridge mst s` is a set; `do_mst` never zeroes `timestamp` | ec-087; source only for the stamp | confirmed | present | copied (26W); refused by name untagged |
| B89 | link.c:510-514, 534-537; mst.c:204-205 | C10 | three texts for a missing device: `Cannot find bridge device "X"`, `Error: device X does not exist`, `Cannot find device "X"` | ng-035, ng-036, ng-037 | confirmed | present | copied (26W) |
| B90 | link.c:528-531 | C9 | `dev` is checked after the loop: `L cost 5` parses every word, then prints "Device is a required argument." | ng-032, ng-033 | confirmed | present | copied (26W) |

## B77–B80, B83, B87. Narrowed numbers

`brlink_modify` keeps each value in the narrowest signed type that holds its "unset" sentinel (`-1`), and reads it
with `atoi` or `strtol`, neither of which says whether the number fits. The send tests the sentinel with `>= 0`, so a
value that wraps negative is dropped and one that wraps positive is sent as the wrapped value. Nothing is printed
either way. Each value below is read from the row's `ip.pcap`.

- **B77, `mcast_router`** (link.c:355 `__s8 mcast_router = -1`, 414-416 `mcast_router = atoi(*argv)`, 557
  `if (mcast_router >= 0)`):
  - **Trigger:** `bridge link set dev d1 mcast_router abc`; `… mcast_router 200`; `… mcast_router 300`.
  - **Seen:** `abc` sends `IFLA_BRPORT_MULTICAST_ROUTER` 0, rc 0, and the readback has `mcast_router 0`: the port's
    router setting is turned off by a typo (ec-074). `200` sends an empty PROTINFO, rc 0, unchanged at 1 (ec-075).
    `300` sends 44, and `br_multicast_set_port_router` refuses it: `RTNETLINK answers: Invalid argument`, rc 255
    (ng-013).
  - **Status:** confirmed.
- **B78, `cost`** (link.c:367 `__u32 cost = 0`, 436-438 `cost = atoi(*argv)`, 578 `if (cost > 0)`):
  - **Trigger:** `… cost 0`; `… cost x`; `… cost -1`.
  - **Seen:** `0` and `x` send an empty PROTINFO, rc 0, cost still 100 (ec-067, ec-068). `-1` sends 0xffffffff and
    the kernel answers ERANGE, `Numerical result out of range`, rc 255 (ng-007, K22).
  - **Status:** confirmed.
- **B79, `priority`** (link.c:368 `__s16 priority = -1`, 439-441, 581 `if (priority >= 0)`):
  - **Trigger:** `… priority 70000`; `… priority -1`; `… priority 40000`.
  - **Seen:** `70000` sends 0x1170 (4464), ERANGE, rc 255 (ng-009). `-1` and `40000` (-25536 as `__s16`) send an
    empty PROTINFO, rc 0, priority still 32 (ec-069, ec-070).
  - **Status:** confirmed (26X added `40000`).
- **B80, `state`** (link.c:369 `__s8 state = -1`, 442-454, 584 `if (state >= 0)`):
  - **Trigger:** `… state 200`; `… state 128`; `… state -1`; `… state 300`; `… state bogus`.
  - **Seen:** `200`, `128` and `-1` send an empty PROTINFO, rc 0, the port still forwarding (ec-071–ec-073). `300`
    sends 0x2c (44), and `br_set_port_state` refuses it, `Invalid argument`, rc 255 (ng-011). Only `bogus` prints
    `Error: invalid STP port state`, rc 255, with no SETLINK (ng-027). `mst set` checks `state < 0 || state >
    UINT8_MAX` (mst.c:218): its `state -1` and `state 256` are refused by bridge (ng-043, ng-042), where `link set`
    silently drops `-1`.
  - **Status:** confirmed (26X added `128`).
- **B83, `mcast_max_groups`** (link.c:359 `__s32 max_groups = -1`, 432-435 `get_s32`, 569 `if (max_groups >= 0)`):
  - **Trigger:** `… mcast_max_groups -1`; `… mcast_max_groups 4294967295`.
  - **Seen:** `-1` sends an empty PROTINFO, rc 0 (ec-076). `4294967295` is `Error: argument "4294967295" is wrong:
    invalid mcast_max_groups`, rc 255, with no SETLINK (ng-029). The attribute is a u32, so its upper half cannot be
    set. `0` and `9` are sent and acked (ec-045, ec-046).
  - **Status:** confirmed.
- **B87, `msti`** (mst.c:178 `__u16 msti`, 207 `msti = strtol(m, &endptr, 10)`):
  - **Trigger:** `bridge mst set dev d1 msti -1 state 3`; `… msti 70000 state 3`.
  - **Seen:** 0xffff (65535) and 0x1170 (4464) are sent as `IFLA_BRIDGE_MST_ENTRY_MSTI`. The kernel's policy
    (`br_mst_nl_policy`, MSTI 1–4094) refuses both: `Error: integer out of range.`, ERANGE, rc 255 (ng-020, ng-021).
  - **Status:** confirmed. The plan predicted the kernel's answer through K24; it is the policy instead.

**gobridge:** with `gobridge_write`, each narrowing is copied (26W), pinned by `TestGobridgeLinkWrite`'s and
`TestGobridgeMstWrite`'s boundary rows and by the corpus replay; the default build refuses `link set` and `mst set`
by name.

## B81, B82. The containers

- **B81, `hwmode` wipes `master`** (link.c:455-466):
  - `hwmode` sets `flags = BRIDGE_FLAGS_SELF` where `self` and `master` OR into it (467-470).
  - **Trigger:** `bridge link set dev d1 master hwmode vepa`; `… hwmode vepa master`.
  - **Seen:** the first sends `IFLA_BRIDGE_FLAGS` 2 (SELF alone) and `IFLA_BRIDGE_MODE` 1, so the request goes only
    to the dummy's missing `ndo_bridge_setlink`: `Operation not supported`, rc 255 (ng-003). The reverse order sends
    FLAGS 3: `rtnl_bridge_setlink` runs the bridge's half first, then fails on SELF (ng-004), so whatever the master
    half applied stays applied (K25's shape). A bad mode prints `Mode argument must be "vepa" or "veb".`, rc 255
    (ng-028).
  - **Status:** confirmed.
- **B82, an empty PROTINFO** (link.c:543-544, 616):
  - `addattr_nest(IFLA_PROTINFO | NLA_F_NESTED)` runs whatever was given.
  - **Trigger:** `bridge link set dev d1`; `bridge link set dev d1 self`.
  - **Seen:** a 4-byte `IFLA_PROTINFO` with `NLA_F_NESTED` and nothing in it; `br_setlink` parses it, sets nothing,
    and acks, rc 0 (ec-065). With `self`, the empty nest goes beside `IFLA_AF_SPEC` (ng-001). Every boundary row that
    narrows to nothing (ec-067–ec-073, ec-075, ec-076) is the same empty request, acked.
  - `IFLA_AF_SPEC` (623-633) is sent only with a mode or flags, and without `NLA_F_NESTED`, where `mst set`'s
    `MST_ENTRY` sets it by hand (mst.c:234) and its `IFLA_BRIDGE_MST` does not: three conventions in one tool, all
    seen in the corpus.
  - **Status:** confirmed.

## B84, B85, B90. Argument errors

- **B84, on/off failures return** (lib/utils.c:1795-1815; every `if (ret) return ret;` arm of link.c:379-507):
  - **Trigger:** `bridge link set dev d1 hairpin maybe`; `-force -batch` with that line, then
    `link set dev d1 hairpin on`.
  - **Seen:** `Error: argument of "hairpin" must be one of "off", "on", not "maybe"`, rc 234 (ng-026). In the batch,
    `Command failed b.txt:1`, then the second line's SETLINK (`IFLA_BRPORT_MODE` 1) is sent and acked, rc 1 (ng-047).
  - **Status:** confirmed.
- **B85, unknown words** (link.c:523-525 `else usage();`):
  - **Trigger:** `bridge link set dev d1 bogus on`; `… help`; in a `-force` batch, the first then a good line.
  - **Seen:** the full usage text, rc 255, no SETLINK (ng-025, ng-031). The batch ends at line 1 with no SETLINK at
    all (ng-048). `bridge mst set dev d1 bogus msti 5 state 3` ignores `bogus` and sets (ec-088).
  - **Status:** confirmed.
- **B90, `dev` last** (link.c:528-531):
  - **Trigger:** `bridge link set cost 5`; `bridge link set cost 5 hairpin maybe`.
  - **Seen:** "Device is a required argument.", rc 255 (ng-032); in the second the hairpin error wins, rc 234 (ng-033).
  - **Status:** confirmed.

## B86, B88. `mst set`'s checks and dispatch

- **B86, the MSTI check reads the state** (mst.c:207-211):
  - `if (!(*s != '\0' && *endptr == '\0'))` follows `strtol(m, &endptr, 10)`; `*s` should be `*m`.
  - **Trigger:** `bridge mst set dev d1 msti "" state 3`; `… msti 5 state ""`.
  - **Seen:** the first sends MSTI 0, which the kernel's policy refuses: `Error: integer out of range.`, ERANGE,
    rc 255 (ng-022). Without the policy, MSTI 0 would be the CST's. The second prints "Error: invalid MSTI" for a valid
    MSTI, rc 255, no SETLINK (ng-041). A real bad MSTI gets the same text (ng-040).
  - **Status:** confirmed (26X added the second trigger).
- **B88, `mst s`** (mst.c:244-249):
  - `do_mst` tests `matches(*argv, "set")` before `show`, so `s` is set; `vlan s` (vlan.c) is show.
  - `do_mst` never zeroes `timestamp`, unlike the five shows B64 lists, so `-t -batch` with `mst show` then a
    monitor line keeps the stamps. That half is source only: no row runs a monitor after `mst` (26B adds an extension
    line on B64).
  - **Trigger:** `bridge mst s dev d1 msti 5 state 3`.
  - **Seen:** a set: MSTI 5 state 3 sent and acked, and the readback has d1 forwarding in MSTI 5 (ec-087). gobridge
    already matches this in the default build: it is refused as `bridge mst set`
    (`TestGobridgeWriteRefusedUntagged`, "corner: mst s is set").
  - **Status:** confirmed.

## B89. Device texts

- link.c:534-537: the port is looked up with `ll_name_to_index` and a miss prints `Cannot find bridge device "X"`.
- link.c:510-514: a `backup_port` miss prints `Error: device X does not exist`.
- mst.c:204-205: a miss is `nodev(d)`, `Cannot find device "X"` (lib/utils.c:844-848), as every show prints.
- **Trigger:** `bridge link set dev nosuch cost 5`; `bridge link set dev d1 backup_port nosuch`;
  `bridge mst set dev nosuch msti 5 state 3`.
- **Seen:** the three texts, each rc 255, each after `ll_link_get`'s RTM_GETLINK draws the kernel's ENODEV, and none
  sends a SETLINK (ng-035, ng-036, ng-037).
- **Status:** confirmed.

## K18–K28. Kernel notes

linux v7.4-rc4 (`b6a9fa34ce41`), each against its rows.

- **K18, confirmed:** `self` on a dummy port: `rtnl_bridge_setlink` (rtnetlink.c:5695-5773) calls the device's own
  `ndo_bridge_setlink`, which a dummy lacks: EOPNOTSUPP, `Operation not supported` (ng-001, ng-002; `hwmode` is
  `self`).
- **K19, confirmed:** `mab on` without `locked on`: `br_setport` refuses with EINVAL and the extack "Bridge port must
  be locked and have learning enabled when MAB is enabled" (ng-005). With `locked on learning on mab on` in one
  request it is accepted, because the check is on the flags after the whole request is applied (ec-034).
- **K20, confirmed:** `mst set` with MST off: `br_mst_process` refuses with EBUSY. The extack is set with
  `NL_SET_ERR_MSG_MOD`, so bridge prints `Error: bridge: Can't modify MST state when MST is disabled.` (ng-018).
- **K21, confirmed:** a state while kernel STP runs: EBUSY (ng-014). A state on a port that is down: ENETDOWN, and
  `disabled` too, because the port is not running at all; the "only disabled is allowed" arm is for a running port
  without carrier (ng-015, ng-016; `br_set_port_state`, br_netlink.c:915-934).
- **K22, confirmed:** `br_stp_set_path_cost` (ERANGE above 65535, ng-006, ng-007) and `br_stp_set_port_priority`
  (ERANGE above 63, ng-008, ng-009). `br_set_port_state` refuses a state above 4 with EINVAL (ng-010, ng-011) and
  `br_multicast_set_port_router` a type above 3 with EINVAL (ng-012, ng-013).
- **K23, corrected:** predicted "EINVAL or EOPNOTSUPP". `bridge link set dev br0 cost 5` sends no flags, so
  `rtnl_bridge_setlink` looks for br0's master, finds none, and answers EOPNOTSUPP (ng-017). With `self` the bridge's
  own `br_setlink` runs: it has no port, so it skips PROTINFO (`if (p && protinfo)`, br_netlink.c:1134) and acks,
  rc 0, with the cost dropped (ec-066).
- **K24, corrected:** predicted ENOENT. `br_mst_set_state` walks the port's VLANs for the MSTI and sets none when no
  VLAN maps to it, then returns 0: `msti 4094` is acked and nothing changes (ec-090). MSTI 0 and anything above 4094
  never get there: `br_mst_nl_policy` refuses them with ERANGE (ng-019–ng-022), as it does a state above 4 (ng-023,
  ng-024).
- **K25, new: a refused write is partly applied.** `br_setport` applies every port flag (hairpin, learning, flood,
  locked, …) first, then the cost, priority and state, returning at the first range error. `link set dev d1 hairpin
  on cost 70000` is refused with ERANGE, yet the `-d link show` after it in the batch has `hairpin on`
  (ng-049). Nothing tells the caller which half landed. B81's reverse order (ng-004) is the same shape one level up,
  in `rtnl_bridge_setlink`'s master-then-self sequence. Unchanged at HEAD; written up on its own in
  [kernel-bridge-setport-partial-apply.md](kernel-bridge-setport-partial-apply.md).
- **K26, new (documented behavior):** a VLAN moved into an MSTI that no other VLAN of the port is in starts
  `disabled` on every port (`br_mst_vlan_sync_state`, br_mst.c:136-154, says so in a comment). The `brmst` fixture's
  d1 is `disabled` in MSTI 5 before any `mst set` (ec-090's readback), so mapping a VLAN to a fresh MSTI stops its
  traffic until a state is set.

- **K27, new (26P): `learning_sync` is accepted and ignored by a software bridge.** `br_setport` has no
  `br_set_port_flag` for `IFLA_BRPORT_LEARNING_SYNC`, and `br_port_fill_attrs` never reports it. In v7.4-rc4 the
  attribute is read only by `ndo_dflt_bridge_getlink` (rtnetlink.c:5507, a driver's `self` dump) and set by the
  prestera and mlxsw switchdev drivers. `bridge link set dev d1 learning_sync on` therefore sends
  `IFLA_BRPORT_LEARNING_SYNC` 1 to the bridge, which acks with no extack and stores nothing, and `bridge -d link show`
  cannot show it either way (ec-011, ec-012: `TestWsBrLinkWrite` finds the attribute absent from the readback). The
  deprecated nested parse (`nla_parse_nested_deprecated`) is what lets an attribute the setter never looks at through
  without complaint. Unchanged at HEAD; written up on its own in
  [kernel-bridge-learning-sync-ignored.md](kernel-bridge-learning-sync-ignored.md).
- **K28, new (26P): `state blocking` does not stick on a bridge without STP.** `br_set_port_state` sets blocking, then
  calls `br_port_state_selection` (br_stp.c), which treats a designated port as one to forward:
  `br_make_forwarding` moves a blocking port to forwarding at once when `stp_enabled` is `BR_NO_STP`. The write is
  acked and the readback says forwarding (ec-055, ec-056). `listening` and `learning` stay as set, because
  `br_make_forwarding` acts only on a blocking port. Documented by the code, not a defect: recorded so that a
  readback of 3 after a write of 4 is not mistaken for a decoder fault.

## Bug-class candidates

For the user's review; [bug-classes.md](bug-classes.md) is untouched.

- **An always-sent empty container** (B82): a nest opened before knowing whether anything goes in it.
- **C narrowing that wraps or drops silently** (B77, B79, B80, B87): `atoi` or `strtol` stored in a type narrower than
  the input, with a sign test standing in for "set". These rows show it (ec-069–ec-075, ng-009, ng-011, ng-013,
  ng-020, ng-021).
- **A refusal after a partial apply** (K25, kernel side): validation interleaved with mutation.

## Increment 27: vlan add, del, set, global set

**Status (2026-12-05, 27X): predicted.** Every lead and kernel note below has been read in source and is a prediction
until a `ws/brvlanwrite` row (27C) confirms, corrects or drops it.

- **Source:** iproute2 **v7.2.0** `bridge/vlan.c`: `parse_tunnel_info` (63-96), `vlan_modify` (156-264),
  `vlan_option_set` (266-401), `vlan_global_option_set` (403-575), `vlan_global` (1325) and `do_vlan` (1343-1372),
  with `lib/utils.c`'s `get_u8`/`get_u16`/`get_u32`/`get_u64` (base 0) and `parse_on_off`. The local clone's `main`,
  `d7e038f9`, has `bridge/vlan.c`, `bridge/link.c` and `lib/utils.c` unchanged from v7.2.0.
- **Requests:** `add` sends RTM_SETLINK and `del` RTM_DELLINK, an `ifinfomsg` (PF_BRIDGE) with `IFLA_AF_SPEC` (no
  NLA_F_NESTED) holding an optional `IFLA_BRIDGE_FLAGS` u16 and then either `IFLA_BRIDGE_VLAN_INFO` (one entry, or
  a RANGE_BEGIN and a RANGE_END entry) or `IFLA_BRIDGE_VLAN_TUNNEL_INFO` nests (ID u32, VID u16, FLAGS u16; no
  NLA_F_NESTED), never both. `set` and `global set` send RTM_NEWVLAN, a `br_vlan_msg` with one
  `BRIDGE_VLANDB_ENTRY|NESTED` or `BRIDGE_VLANDB_GLOBAL_OPTIONS|NESTED`, its options in command-line order.
- **Notation:** **A** is `vlan add`, **D** `vlan del`, **S** `vlan set`, **G** `vlan global set`. Exit codes as at the
  top of this doc.

### Summary (increment 27)

| Lead | Where (v7.2.0 vlan.c) | Class | What (predicted) | Pinned by | Status | At HEAD | gobridge |
|---|---|---|---|---|---|---|---|
| B91 | 169-195, 228 | C9, C2 | `vid` is `atoi` into `short`: `A … vid 70000` prints `Invalid VLAN ID "4464"`; `vid 65536` sends vid 0 | 27C | predicted | present | refused (27X) |
| B92 | 169, 217 | C9 | the `-1` "unset" sentinel is a value input can produce: `A … vid 65535` prints `Device and VLAN ID are required arguments.` | 27C | predicted | present | refused (27X) |
| B93 | 228, 315, 455 | C9, C11 | a negative `short` passes `vid >= 4096`: `vid 40000` is sent, and only the kernel refuses it | 27C | predicted | present | refused (27X) |
| B94 | 186-191 | C9 | a leading `-` makes a range: `A … vid -5` sends range 0–5 | 27C | predicted | present | refused (27X) |
| B95 | 190-194 | C9 | `atoi` garbage: `vid abc` is 0, `vid 10abc` is 10, `vid 10-20-30` is 10–20; vid 0 and 4095 are never refused by the client | 27C | predicted | present | refused (27X) |
| B96 | 169-194 | C9, C16 | a repeated `vid` keeps the earlier range: `vid 5-8 vid 3` sends 3–8; `vid 5-8 vid 10` prints `Invalid VLAN range "10-8"` | 27C | predicted | present | refused (27X) |
| B97 | 416, 460-464 | C9, C11 | G's `vid_end` is function-scoped: `vid 5-10 vid 20` sends ID 5, RANGE 10, ID 20, RANGE 10; S sends two ENTRY_INFO | 27C | predicted | present | refused (27X) |
| B98 | 206-211, 251-256 | C9, C11 | `tunnel_info` replaces VLAN_INFO: pvid and untagged dropped silently; `id 100-200` on one vid drops the end id; a vid range with one id sends end id 0 | 27C | predicted | present | refused (27X) |
| B99 | 74-81 | C10 | the tunnel error names the start token: `tunnel_info id 5-abc` prints `Error: argument "5" is wrong: invalid tun id` | 27C | predicted | present | refused (27X) |
| B100 | 211-213, 382, 557 | C9 | `help` in A, D and S is a prefix match that swallows the next word and never prints usage; G needs the exact word | 27C | predicted | present | refused (27X) |
| B101 | 211-213, 382 | C9 | unknown words are ignored: `S dev d1 vid 10 stat forwarding` sends an option-less ENTRY and exits 0 | 27C | predicted | present | refused (27X) |
| B102 | 333-341 | C9, C11 | `state` is strtol into u8: `256` sends 0, `-2` sends 254; only `-1` and a bad name print `Error: invalid STP state` | 27C | predicted | present | refused (27X) |
| B103 | 347-371 | C8, C16 | one command, two error paths: `neigh_suppress yes` is -EINVAL (234, `-force` carries on), `mcast_router 300` is invarg (255, ends the batch); S's `mcast_max_groups` is get_u32 where link set's is get_s32 | 27C | predicted | present | refused (27X) |
| B104 | get_u8/u16/u32/u64 | C9 | base 0: `mcast_router 010` sends 8, `msti 0x10` sends 16 | 27C | predicted | present | refused (27X) |

**Extended, not new:** B89 gains a fifth device text, S and G's `Cannot find network device "X"` (they look the
device up inline, before the vid; A and D check it after the loop). B88 and B21: `bridge vlan s` is show where
`bridge mst s` is set, and `vlan global se` is usage (255).

### K29–K43. Kernel notes (increment 27, predicted)

linux v7.4-rc4 (`b6a9fa34ce41`); torvalds `master` unchanged for `net/bridge/` and `net/core/rtnetlink.c`'s bridge
paths since 26B.

- **K29:** `br_dellink` passes a NULL extack to `br_afspec` (br_netlink.c:1185): `D dev d1 vid 4095` gets a bare
  EINVAL where A gets `Vlan id is invalid`. Stands alone if confirmed (`kernel-bridge-dellink-drops-extack.md`).
- **K30:** deleting a vid the port does not have is acked: `nbp_vlan_delete`'s ENOENT is ignored (br_netlink.c:724-731;
  br_vlan.c:856, 1387). Stands alone if confirmed (`kernel-bridge-vlan-del-missing-acked.md`).
- **K31:** `A dev br0 vid 10` without `self` is EOPNOTSUPP (as K23); `master self` on a port with no
  `ndo_bridge_setlink` is partly applied (K25's upper level, rtnetlink.c:5736-5756).
- **K32:** A on a bridge with `vlan_filtering 0` is accepted (no BROPT_VLAN_ENABLED check on the add path).
- **K33:** tunnel mappings (br_netlink_tunnel.c:239-335; br_vlan_tunnel.c:71): vid 4095 is ERANGE where VLAN_INFO
  gives EINVAL; a port without `vlan_tunnel` is a bare EINVAL; the same mapping again is EEXIST; ranges of different
  lengths are a bare EINVAL.
- **K34:** S on a missing vid is ENOENT `Vlan range start doesn't exist, can't process options`; a hole inside a range
  is ENOENT with the earlier vids applied (br_vlan_options.c:318-332).
- **K35:** `state 5` is `Invalid vlan state`; with kernel STP, EBUSY `Can't modify vlan state when using kernel STP`;
  with MST, EBUSY `Can't modify vlan state directly when MST is enabled` (br_vlan_options.c:122-138).
- **K36:** per-vid options are written in a fixed order and a later failure leaves the earlier ones applied, with no
  notification: `S dev br0 vid 10 state 3 neigh_suppress on` writes the state, then fails with `Can't set
  neigh_suppress for non-port vlans` (br_vlan_options.c:213-298, 338). Extends K25.
- **K37:** `mcast_router 3` on a bridge vlan, or above 3 anywhere, is a bare EINVAL; an unchanged value still notifies
  (br_vlan_options.c:244; br_multicast.c:4571-4675).
- **K38:** `mcast_max_groups` without per-vlan snooping is `Multicast snooping disabled on this VLAN`, and the value is
  left out of the dump while snooping is off (br_vlan_options.c:250-254, 87).
- **K39:** `neigh_suppress` or `neigh_forward_grat` 2 is ERANGE `integer out of range`, from the policy
  (br_vlan.c:2201-2212).
- **K40:** G on a port is `Global vlan options can only be set on bridge device`; a range with a missing vid is
  ENOENT with the earlier vids applied (br_vlan_options.c:694-736).
- **K41:** G `msti N` with `mst_enabled 0` is accepted; `msti 4096` is ERANGE (br_mst.c:156-189; policy 663-679).
- **K42:** G's multicast options with `mcast_vlan_snooping 0` are accepted and stored; `mcast_snooping 1
  mcast_igmp_version 4` is a bare EINVAL after the snooping was written (br_vlan_options.c:557-658;
  br_multicast.c:4884-4910). Extends K25.
- **K43:** `mcast_query_interval` and `mcast_startup_query_interval` out of bounds are clamped silently, so the
  readback differs from the request (br_multicast.c:4925-4963). Stands alone if the readback shows it.

### Bug-class candidates (increment 27)

For the user's review; [bug-classes.md](bug-classes.md) is untouched.

- **An "unset" sentinel that valid input can produce** (B92).
- **Parse state scoped wider than its keyword**, leaking between repeats of that keyword (B96, B97).
- **A kernel delete path that drops the extack its add path sets** (K29).
