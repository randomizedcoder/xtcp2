# iproute2 `bridge` writes: `link set` and `mst set` narrow their numbers, send an empty container, and disagree on errors

**Status (2026-12-05, increment 26, complete):**

- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in
  this directory. No patch, no PR, no sign-off.
- **Drafted (2026-12-15):** B110 as a one-patch `[PATCH iproute2]` fix on main `ee771593` —
  [posting 30](next-postings/30-bridge-vni-list-overflow/), unsent.
- **Settled against the corpus.** 26C (V116) captured 141 `ws/brlinkwrite` rows and settled every lead and kernel
  note: B77–B90 confirmed, K18–K22 confirmed, K23 and K24 corrected, and K25 and K26 new. 26P (V117) checked every
  accepted write against the kernel's own readback dump and found K27 and K28. 26B (DOC039) ran the
  [HEAD check](#head-check): every B lead is still present, and every K note's kernel code is unchanged. K25 and K27
  stand on their own as kernel defects, in [kernel-bridge-setport-partial-apply.md](kernel-bridge-setport-partial-apply.md)
  and [kernel-bridge-learning-sync-ignored.md](kernel-bridge-learning-sync-ignored.md). 26L (V119) ran gobridge beside
  `bridge` on every row live: requests identical on 141 of 141, and `bridge` identical to its corpus on 141 of 141,
  so every lead and K note behaved live as captured; nothing new was found. Later write increments (27 vlan, 28 vni, 29 fdb, 30 mdb) add their sections here.
- **Increment 27 (vlan writes), complete:** B91–B106 and K29–K44, settled against 230 `ws/brvlanwrite` rows
  (27C, V121; 27W, V123), in [their own section](#increment-27-vlan-add-del-set-global-set). K29, K30 and K44 stand on their
  own, in [kernel-bridge-dellink-drops-extack.md](kernel-bridge-dellink-drops-extack.md),
  [kernel-bridge-vlan-del-missing-acked.md](kernel-bridge-vlan-del-missing-acked.md) and
  [kernel-bridge-vlan-interval-readback-overflow.md](kernel-bridge-vlan-interval-readback-overflow.md).
- **Increment 28 (vni writes), in progress:** B107–B113 and K45–K53, settled against 107 `ws/brvniwrite` rows
  (28C, V127) in [their own section](#increment-28-vni-add-del). B110 is a stack overflow in `vni_modify` (rc 134);
  K52 (a kernel range loop over a wire u32) is source only; K53 is a 7.3.1 fdb duplicate fixed by `b0e75977c688`.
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
- [Increment 28: vni add, del](#increment-28-vni-add-del)
- [Increment 29: fdb add, append, replace, del, flush](#increment-29-fdb-add-append-replace-del-flush)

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
  - **Extended in increment 27:** `vlan set`'s `state` is the same strtol, stored as a u8 rather than tested for a
    sign: `256` stores `disabled` and `-2` sends 254, where `link set` drops both (B102; `ws/brvlanwrite` ec-078,
    ng-046).
- **B83, `mcast_max_groups`** (link.c:359 `__s32 max_groups = -1`, 432-435 `get_s32`, 569 `if (max_groups >= 0)`):
  - **Trigger:** `… mcast_max_groups -1`; `… mcast_max_groups 4294967295`.
  - **Seen:** `-1` sends an empty PROTINFO, rc 0 (ec-076). `4294967295` is `Error: argument "4294967295" is wrong:
    invalid mcast_max_groups`, rc 255, with no SETLINK (ng-029). The attribute is a u32, so its upper half cannot be
    set. `0` and `9` are sent and acked (ec-045, ec-046).
  - **Status:** confirmed.
  - **Extended in increment 27:** `vlan set`'s `mcast_max_groups` is `get_u32`, so `4294967295` is sent and stored
    there (ec-073) and `-1` is invarg (ng-068): one keyword, two parsers (B103).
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
  - **Extended in increment 27:** `vlan set` and `vlan global set` open their nest before the loop too, so a
    request with nothing but the vid is sent and acked (B101; `ws/brvlanwrite` ec-079, ec-113).

## B84, B85, B90. Argument errors

- **B84, on/off failures return** (lib/utils.c:1795-1815; every `if (ret) return ret;` arm of link.c:379-507):
  - **Trigger:** `bridge link set dev d1 hairpin maybe`; `-force -batch` with that line, then
    `link set dev d1 hairpin on`.
  - **Seen:** `Error: argument of "hairpin" must be one of "off", "on", not "maybe"`, rc 234 (ng-026). In the batch,
    `Command failed b.txt:1`, then the second line's SETLINK (`IFLA_BRPORT_MODE` 1) is sent and acked, rc 1 (ng-047).
  - **Status:** confirmed.
  - **Extended in increment 27:** `vlan set`'s `neigh_suppress` and `neigh_forward_grat` return the same 234, beside
    `get_u8` arms that `invarg` (255): in a `-force` batch the first carries on and the second ends it (B103;
    `ws/brvlanwrite` ng-069, ng-099, ng-100).
- **B85, unknown words** (link.c:523-525 `else usage();`):
  - **Trigger:** `bridge link set dev d1 bogus on`; `… help`; in a `-force` batch, the first then a good line.
  - **Seen:** the full usage text, rc 255, no SETLINK (ng-025, ng-031). The batch ends at line 1 with no SETLINK at
    all (ng-048). `bridge mst set dev d1 bogus msti 5 state 3` ignores `bogus` and sets (ec-088).
  - **Status:** confirmed.
  - **Extended in increment 27:** the vlan writes side with `mst set`: an unknown word is ignored, and a prefix of
    `help` (in global set, `help` itself) swallows the next word instead of printing usage (B100, B101;
    `ws/brvlanwrite` ec-031, ec-080, ec-030, ng-025).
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
  - **Extended in increment 27:** `do_vlan` tests `show` before `set`, so `bridge vlan s` is show and `bridge vlan se`
    is set (`ws/brvlanwrite` ec-081), the opposite of `mst s`.
  - **Extended in increment 29:** `do_fdb` tries `add`, `append`, `replace` and `delete` as prefixes in that order,
    then `get` and the show words, then `flush` exactly. So `fdb a` is add (not append), `fdb ap` append, `fdb r`
    replace and `fdb d` delete (`ws/brfdbwrite` ec-032–ec-034, ec-026), while `fdb fl` is unknown (ng-090).

## B89. Device texts

- link.c:534-537: the port is looked up with `ll_name_to_index` and a miss prints `Cannot find bridge device "X"`.
- link.c:510-514: a `backup_port` miss prints `Error: device X does not exist`.
- mst.c:204-205: a miss is `nodev(d)`, `Cannot find device "X"` (lib/utils.c:844-848), as every show prints.
- **Trigger:** `bridge link set dev nosuch cost 5`; `bridge link set dev d1 backup_port nosuch`;
  `bridge mst set dev nosuch msti 5 state 3`.
- **Seen:** the three texts, each rc 255, each after `ll_link_get`'s RTM_GETLINK draws the kernel's ENODEV, and none
  sends a SETLINK (ng-035, ng-036, ng-037).
- **Status:** confirmed.
- **Extended in increment 27:** a fifth text. `vlan set` and `vlan global set` look the device up inline and print
  `Cannot find network device "nosuch"` (`ws/brvlanwrite` ng-071, ng-096); `vlan add` and `del` print
  `Cannot find bridge device "nosuch"` after the loop (ng-031). Each is rc 255 after the kernel's ENODEV.
- **Extended in increment 29:** `fdb flush` prints `Cannot find bridge device "X"` for any device, a vxlan or a
  dummy included, and `Cannot find bridge port device "X"` for `brport`, which also fires for a real port whose
  ifindex is 65536 (B115). `fdb add … via nosuch` prints `Cannot find device "nosuch"` and **exits** (B122)
  (`ws/brfdbwrite` ng-050, ng-051, ng-083, ng-038).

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

**Status (2026-12-05, 27W): settled against the corpus; gobridge copies every lead.** 27X (V120) predicted B91–B104 and K29–K43 from source. 27C
(V121) captured 227 `ws/brvlanwrite` rows twice on one boot, identical in rc, stderr, stdout, readbacks and request
bytes. **B91–B104 are confirmed.** B98's entry gains a case (`ng-045`), and two leads are new: B105 (`get_u64` and a
wrapped negative) and K44 (an interval that reads back as another number). **K29–K38 and K40–K42 are confirmed.** K43
is corrected: the clamp is logged by `br_info`, so it is not silent, but the caller is still not told. K39 is source
only, because `parse_on_off` can send only 0 or 1. Three of 27C's own rows were predicted wrong and corrected after
the first batch: `ng-015`, `ng-044` and `ng-045`. Their observations are in the entries below. 27W (V123) cloned the
four writes in gobridge, which replays all 230 rows byte for byte, and found B106 while modelling `addattr_l`'s
bound; three rows (`ec-122`–`ec-124`), captured twice on one boot, confirm it. 27L (V124) ran gobridge beside `bridge`
on every row live: requests identical on 230 of 230, and `bridge` identical to its corpus on 230 of 230, so every lead
and K note behaved live as captured; nothing new was found.

- **Source:** iproute2 **v7.2.0** `bridge/vlan.c`: `parse_tunnel_info` (63-96), `vlan_modify` (156-264),
  `vlan_option_set` (266-401), `vlan_global_option_set` (403-575), `vlan_global` (1325) and `do_vlan` (1343-1372),
  with `lib/utils.c`'s `get_u8`/`get_u16`/`get_u32`/`get_u64` (319-410, base 0), `matches` (909) and `parse_on_off`
  (1830). The local clone's `main`, `d7e038f9`, has `bridge/vlan.c`, `bridge/link.c` and `lib/utils.c` unchanged from
  v7.2.0.
- **Requests:** `add` sends RTM_SETLINK and `del` RTM_DELLINK, an `ifinfomsg` (PF_BRIDGE) with `IFLA_AF_SPEC` (no
  NLA_F_NESTED) holding an optional `IFLA_BRIDGE_FLAGS` u16 and then either `IFLA_BRIDGE_VLAN_INFO` (one entry, or
  a RANGE_BEGIN and a RANGE_END entry) or `IFLA_BRIDGE_VLAN_TUNNEL_INFO` nests (ID u32, VID u16, FLAGS u16; no
  NLA_F_NESTED), never both. `set` and `global set` send RTM_NEWVLAN, a `br_vlan_msg` with one
  `BRIDGE_VLANDB_ENTRY|NESTED` or `BRIDGE_VLANDB_GLOBAL_OPTIONS|NESTED`, its options in command-line order. In
  27C's pcaps: 52 SETLINK, 19 DELLINK and 102 NEWVLAN requests, all REQUEST|ACK.
- **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/brvlanwrite/`, cited as `ec-NNN` (accepted) and `ng-NNN` (refused). Each
  accepted write has one readback: `bridge vlan show`, `bridge vlan tunnelshow dev vx0`, `bridge -d vlan show` or
  `bridge vlan global show dev br0`.
- **Notation:** **A** is `vlan add`, **D** `vlan del`, **S** `vlan set`, **G** `vlan global set`. Exit codes as at the
  top of this doc.

### HEAD check (increment 27)

Checked 2026-12-05 (27B, DOC040), read-only: iproute2 in the local clone with `git show`, linux on the GitHub mirror.

- **iproute2:** the mirror's `main`, `d7e038f99479` (2026-12-02).
  - `bridge/vlan.c`, `bridge/link.c`, `bridge/bridge.c` and `include/uapi/linux/if_bridge.h` are byte-identical to
    v7.2.0.
  - In `lib/utils.c`, `get_u8`, `get_u16`, `get_u32`, `get_u64`, `matches`, `parse_on_off` and `invarg` are
    byte-identical; the file's changes are 25B's (`resolve_address`, `getcmdline`).
  - In `lib/libnetlink.c`, `addattr_l` gained `cf4eec51` (zero its alignment padding). The bound test and its
    message are unchanged, so B106 stands. `rtnl_talk_error` and `nl_dump_ext_ack` are byte-identical. The sequence
    counter and socket commits (`9a5e7be5`, `255cac0a`, `9bfcf248`) change no request byte the leads depend on.

  **Every B lead of increment 27 (B91–B106) is still present at HEAD.**
- **Linux:** torvalds `master`, `8e5ca834ee39` (2026-12-05). Since v7.4-rc4 there are no commits to
  `net/bridge/br_netlink.c`, `br_netlink_tunnel.c`, `br_vlan.c`, `br_vlan_options.c`, `br_multicast.c`,
  `net/core/rtnetlink.c`, `kernel/time/time.c`, `br_mst.c`, `br_vlan_tunnel.c` or `include/linux/netdevice.h`
  (`ndo_bridge_dellink`, K29). `br_private.h`'s one commit, `da4a53461d46` (26B's `BR_SGRP_F_NEW`), leaves
  `br_vlan_valid_id` alone.

  **Every K note's code (K29–K44) is unchanged at HEAD.**

### Summary (increment 27)

| Lead | Where (v7.2.0) | Class | What | Pinned by | Status | At HEAD | gobridge |
|---|---|---|---|---|---|---|---|
| B91 | vlan.c:169-195, 228 | C9, C2 | `vid` is `atoi` into `short`: `vid 70000` prints `Invalid VLAN ID "4464"`; `vid 65536` sends vid 0 | ng-017, ng-076, ng-004 | confirmed | present | copied (27W) |
| B92 | vlan.c:169, 217, 393, 567 | C9 | the `-1` "unset" sentinel is a value input produces: `vid 65535` prints `Device and VLAN ID are required arguments.` in A, S and G | ng-018, ng-074, ng-095 | confirmed | present | copied (27W) |
| B93 | vlan.c:228, 315, 455 | C9, C11 | a negative `short` passes `vid >= 4096`: `vid 40000` is sent as 40000 and only the kernel refuses it | ng-003, ng-049 | confirmed | present | copied (27W) |
| B94 | vlan.c:186-191, 301-306 | C9 | a leading `-` makes a range: `vid -5` sends 0–5 | ng-005, ng-051 | confirmed | present | copied (27W) |
| B95 | vlan.c:190-194 | C9 | `atoi` garbage: `vid abc` sends 0, `vid 50abc` adds 50, `vid 50-60-70` adds 50–60; vid 0 and 4095 reach the kernel | ng-006, ec-022, ec-023, ng-001, ng-002 | confirmed | present | copied (27W) |
| B96 | vlan.c:169-194 | C9, C16 | A's range state outlives its `vid`: `vid 5-8 vid 3` adds 3–8; `vid 50-58 vid 60` prints `Invalid VLAN range "60-58"` | ec-029, ng-023 | confirmed | present | copied (27W) |
| B97 | vlan.c:416, 460-464; 297, 320-324 | C9, C11 | G's `vid_end` is function-scoped: `vid 5-10 vid 20` sends ID 5, RANGE 10, ID 20, RANGE 10, refused `End vlan id is less than or equal to start vlan id`; S sends two ENTRY_INFO and the kernel keeps the last | ng-082, ec-082, ec-117 | confirmed | present | copied (27W) |
| B98 | vlan.c:206-211, 239-242, 251-256 | C9, C11 | `tunnel_info` replaces VLAN_INFO: pvid and untagged dropped silently on one vid, the end id dropped on one vid, end id 0 sent for a vid range with one id; but `pvid` on a range is still refused by the VLAN_INFO check | ec-042, ec-043, ng-038, ng-045 | confirmed (ng-045 new) | present | copied (27W) |
| B99 | vlan.c:74-81 | C10 | the tunnel error names the start token: `id 5-abc` prints `Error: argument "5" is wrong: invalid tun id` | ng-033 | confirmed | present | copied (27W) |
| B100 | vlan.c:210-213, 384-387, 558-561 | C9 | `help` in A, D and S is a prefix match that swallows the next word: `add help dev d1 vid 50` loses `dev`, `vid 50 h untagged` loses `untagged`, `vid 10 help state 3` sets nothing; G's is exact (`h` ignored, `help` swallows) | ng-025, ec-030, ec-083, ec-114, ec-115 | confirmed | present | copied (27W) |
| B101 | vlan.c:210-213, 384-387 | C9 | unknown words are ignored, and S and G send an option-less request, acked: `set … vid 10 stat forwarding`, `global set … vid 10 bogus 1` | ec-079, ec-080, ec-113, ec-116, ec-031 | confirmed | present | copied (27W) |
| B102 | vlan.c:333-341 | C9, C11 | `state` is strtol into u8: `256` stores disabled, `-2` sends 254 (`Invalid vlan state`); only `-1`, `""` and a bad name print `Error: invalid STP state` | ec-078, ng-046, ng-062, ng-063, ng-064 | confirmed | present | copied (27W) |
| B103 | vlan.c:347-371 | C8, C16 | one command, two error paths: `neigh_suppress yes` is -EINVAL (234, `-force` carries on), `mcast_router 300` is invarg (255, ends the batch); S's `mcast_max_groups` is get_u32 where link set's is get_s32 | ng-069, ng-065, ng-099, ng-100 | confirmed | present | copied (27W) |
| B104 | utils.c get_u8/u16/u32/u64 | C9 | base 0: `mcast_router 010` sends 8 (EINVAL), `msti 0x10` stores 16, `mcast_max_groups 0x10` stores 16, `tunnel_info id 0x10` maps 16 | ng-058, ec-106, ec-074, ec-038 | confirmed | present | copied (27W) |
| B105 | utils.c:319-410 | C9 | `strtoul` and `strtoull` take a sign: `mcast_membership_interval -1` sends 2^64-1 (K44), and get_u8/get_u32 turn `-18446744073709551615` into 1; `get_u64` also tests a stale `errno` | ec-110, ec-076, ec-077 | new (27C) | present | copied (27W) |
| B106 | vlan.c:403-561; libnetlink.c addattr_l | C11, C8 | an option past `addattr_l`'s bound is dropped with `addattr_l ERROR: message exceeded bound of N` and the request sent without it, rc 0: set's bound is 1048, global set's options 1024 but its vid 1048 | ec-122, ec-123, ec-124 | new (27W) | present | copied (27W) |

**Extended, not new:**

- **B106, extended in W11:** `ip link set ... type macvlan macaddr set` ignores the same `addattr_l` bound;
  100 MACs send a truncated list with rc 0, LW5 in
  [iproute2-link-addr-write.md](iproute2-link-addr-write.md#lw5-macaddr-set-past-the-1024-byte-bound-sends-a-truncated-list-and-exits-0).
- **B106, extended in W12:** `ip nexthop add` ignores the same bound for `id`, `hw_stats` and `type`: after a
  126-member group they are dropped and ip exits 0 (NH5 in
  [iproute2-neigh-nexthop-write.md](iproute2-neigh-nexthop-write.md#nh5-past-1048-bytes-id-hw_stats-and-type-are-dropped-and-ip-exits-0)).
- **B110, extended in W12:** `ip nexthop`'s resilient group nest has the same `addattr_nest` failure: at exactly
  1048 bytes, `rta_type |=` and `addattr_nest_end` touch `req`+1048 to +1051 (ASan: a stack-buffer-overflow in
  `ipnh_modify`). NH6 in
  [iproute2-neigh-nexthop-write.md](iproute2-neigh-nexthop-write.md#nh6-at-exactly-1048-bytes-the-resilient-nest-writes-past-req).
- **B110, extended in W13:** `ip route`'s `parse_nexthops` writes each hop's `rtnexthop` into `buf[4096]` before
  any bound check, so the 512th bare `nexthop dev d0` writes past it (ASan: a stack-buffer-overflow `memset`;
  stock ip aborts under FORTIFY). RT1 in
  [iproute2-route-write.md](iproute2-route-write.md#rt1-parse_nexthops-writes-past-buf4096-at-the-512th-bare-hop).
- **B103, extended in W12:** `ip nexthop`'s `hw_stats` returns `parse_on_off`'s `-EINVAL`, so a bad value exits
  22 where every other error exits 255 (NH7 in
  [iproute2-neigh-nexthop-write.md](iproute2-neigh-nexthop-write.md#nh7-hw_stats-maybe-exits-22-where-the-other-errors-exit-255)).
- **B89** gains a fifth device text: S and G print `Cannot find network device "nosuch"` (ng-071, ng-096). They look
  the device up inline as the loop reads `dev`; A and D look it up after the loop (`Cannot find bridge device`,
  ng-031).
- **B88 and B21:** `bridge vlan s` is show, while `bridge mst s` is set. `bridge vlan se` is set (ec-081), and
  `vlan global se` is vlan usage (ng-098).

### B91–B96. Narrowed and unchecked vids

- **Where:** `vlan_modify` keeps `vid` and `vid_end` in `short` and fills them with `atoi` (vlan.c:169-194). The
  client's checks are `vid >= 4096` and, for a range, `vid_end == -1 || vid_end >= 4096 || vid >= vid_end`
  (228-243). `vlan_option_set` (297-324) and `vlan_global_option_set` (437-464) repeat the parse with the same
  types.
- **Seen:** `vid 70000` truncates to 4464, which the client refuses and prints (ng-017, ng-076). `vid 65536`
  truncates to 0 and `vid 40000` to −25536, both of which pass the client's check. The kernel then refuses them with
  `Vlan id is invalid` (ng-004, ng-003, ng-049). `vid 65535` is −1, the "not given" sentinel, so bridge says the vid
  is missing (ng-018, ng-074, ng-095). `strchr` finds a leading `-`, so `vid -5` is the range 0–5 (ng-005, ng-051).
  `atoi` stops at the first non-digit (ec-022: vid 50; ec-023: 50–60; ng-006: vid 0). In A, the range flag and
  `vid_end` stay set when `vid` is given again (ec-029: 3–8; ng-023: `"60-58"`).
- **Extended (PR #403 review):** the same leak holds for `tunnel_info`. `parse_tunnel_info` writes `tun_id_end` only
  for a range (vlan.c:73-81), so `vid 10-12 tunnel_info id 100-102 tunnel_info id 100` keeps end id 102 and maps
  10–12 to 100–102. No corpus row: seen on the host (bridge 7.2.0, glibc 2.44, an unprivileged netns), where
  `tunnelshow` reads `10-12 100-102`. gobridge first reset the end to 0; fixed, pinned by `TestGobridgeVlanModify`'s
  "a repeated tunnel_info keeps the end id".
- **gobridge:** copied (27W, `vlan_write.go`), each pinned by a `TestGobridgeVlan*` row.
- **At HEAD:** present (`d7e038f9`, vlan.c unchanged).
- **Fix sketch:** parse with `get_u16`, refuse anything outside 1–4094 and anything after the digits, and keep the
  range state local to one `vid` word.

### B97. A range end that outlives its keyword

- **Where:** `vlan_global_option_set` declares `vid_end` at function scope (vlan.c:416) and emits `GOPTS_RANGE`
  whenever it is not −1 (460-464). `vlan_option_set` scopes it to the `vid` arm (297), but appends a new ENTRY_INFO
  for each `vid` word.
- **Seen:** `global set dev br0 vid 5-10 vid 20` sends ID 5, RANGE 10, ID 20, RANGE 10. The kernel keeps the last of
  each and refuses with `End vlan id is less than or equal to start vlan id` (ng-082). With no range, the last ID
  wins (ec-117: vid 20 changes, vid 10 does not). In S, `vid 10 vid 20 state 1` sets only vid 20 (ec-082).
- **Extended (PR #403 review):** a range word always assigns `vid_end`, and an end of `65535` narrows to −1, B92's
  sentinel, which clears it: `global set dev br0 vid 10-20 vid 40000-65535` sends ID 10, RANGE 20, ID 40000 and no
  second RANGE. No corpus row: seen on the host with strace (the GLOBAL_OPTIONS nest is 28 bytes). gobridge first
  kept the earlier end; fixed, pinned by `TestGobridgeVlanGlobalSet`'s "a 65535 end clears vid_end".
- **gobridge / HEAD:** copied (27W); present.

### B98, B99. `tunnel_info`

- **Where:** `vlan_modify` sends TUNNEL_INFO *instead of* VLAN_INFO when `tunnel_info` was given (251-256).
  `add_tunnel_info_range` sends a BEGIN/END pair only when the vid is a range (113-127).
- **Seen:** on one vid, `pvid untagged` is dropped (ec-042), and so is the end of `id 1010-1020` (ec-043). A vid
  range with one id sends the END entry with id 0, which the kernel refuses with a bare EINVAL (ng-038). The
  pvid-in-range check still reads the VLAN_INFO flags, so `vid 11-12 tunnel_info id 1011-1012 pvid` is refused
  before anything is sent (ng-045). 27C had predicted this row accepted. `parse_tunnel_info` writes `'\0'` over the
  `-` and then reports `*argv`, the start, for an error in either half (ng-033: `"5"`). `tunnel_info` with no `id`
  is `tunnel id expected` (ng-035).
- **gobridge / HEAD:** copied (27W); present.

### B100, B101. `help` and unknown words

- **Where:** the final `else` of each loop (vlan.c:210-213, 384-387, 558-561) is `if (matches(*argv, "help") == 0)
  NEXT_ARG();` in A, D and S, and `strcmp` in G. Nothing else is refused.
- **Seen:** the "help" word and the word after it are skipped, and no usage is printed (ng-025, ec-030, ec-083). As
  the last word, `help` is NEXT_ARG's `Command line is not complete` (ng-026). In G only `help` itself does this
  (ec-114, ec-115). A typo is ignored: S and G then send a request with nothing but the vid, and it is acked
  (ec-079, ec-080, ec-113, ec-116).
- **gobridge / HEAD:** copied (27W); present.
- **Extended in increment 29:** `fdb flush`'s `help` is exact and is `NEXT_ARG()` alone, so it swallows the next
  word in a destructive command: `fdb flush dev br0 help permanent` drops the filter and flushes every master
  entry (B117, `ws/brfdbwrite` ec-120). `fdb add`'s help is a prefix match in the address branch and prints the
  usage (ng-059, ng-060).

### B102–B105. Option values

- **B102:** `state` is `strtol`, else `parse_stp_state`, stored with `addattr8` (vlan.c:333-341). `256` stores
  `disabled` (ec-078). `-2` sends 254, refused by the kernel (ng-046). `-1`, `""` and `bogus` print `Error: invalid
  STP state` (ng-062–ng-064).
- **B103:** `neigh_suppress` and `neigh_forward_grat` return `parse_on_off`'s −EINVAL: rc 234, and under `-force` the
  next line runs (ng-069, ng-070, ng-099). Every `get_u*` failure is `invarg`: rc 255, and the batch ends (ng-065,
  ng-100, ng-101).
- **B104:** every number is parsed with base 0 (ng-058, ec-106, ec-074, ec-075, ec-038). With glibc 2.38 or later,
  whose C23 `strtol`/`strtoul` iproute2's `_GNU_SOURCE` selects, base 0 also reads `0b`: `mcast_router 0b10` is 2,
  while `0b2` and a bare `0b` are refused. The parse therefore depends on the libc bridge is built against. No corpus
  row: seen on the host (bridge 7.2.0, glibc 2.44). gobridge's `strtoMag` first lacked `0b` (PR #403 review); fixed
  for the vlan and link writes alike, pinned by `TestGobridgeCNumbers` and `TestGobridgeVlanSet`.
- **B105, new:** `get_u64` (utils.c:319-339) is `strtoull` with no sign check, so `-1` is 2^64−1 (ec-110, which then
  shows K44). `get_u8`, `get_u16` and `get_u32` check the result against their maximum, which catches `-1`
  (ng-066, ng-068, ng-091), but `strtoul("-18446744073709551615")` is 1, which passes (ec-076: `mcast_max_groups`
  1; ec-077: `mcast_querier` 1). `get_u64`'s overflow test, `res == ULLONG_MAX && errno == ERANGE`, never clears
  `errno` first. Source only: no row triggers a stale `errno`.
- **gobridge / HEAD:** copied (27W); present. Fix sketch: refuse a leading `-` in `get_u*`, and set `errno = 0`
  before `strtoull`.
- **Extended in increment 29:** `fdb_modify` mixes the paths in one command too: `via nosuch` is `exit(nodev())`,
  which ends a `-force` batch, while `dev nosuch` is `return nodev()`, which lets it carry on, and `dst foo` exits 1
  (B121, B122; `ws/brfdbwrite` ng-091, ng-092, ng-093).

### B106. An option past the request's bound is dropped, and the request sent

- **Where:** `vlan_option_set` (vlan.c:266-401) and `vlan_global_option_set` (403-575) build into
  `struct { nlmsghdr; br_vlan_msg; char buf[1024]; }`. Every `addattr8/16/32/64` there goes through `addattr_l`
  (lib/libnetlink.c), which, when `NLMSG_ALIGN(nlmsg_len) + RTA_ALIGN(len) > maxlen`, prints `addattr_l ERROR:
  message exceeded bound of %d` and returns −1. No caller in either function checks the −1, so the loop goes on and
  `rtnl_talk` sends what fitted. set passes `sizeof(req)`, 1048, everywhere. global set passes `sizeof(req)` for the
  vid (`GOPTS_ID`, `GOPTS_RANGE`) but a bare `1024` for every option (465-557), so its options stop 24 bytes sooner
  than its vids. Repeats are what reach the bound: each keyword may be given again, and each repeat adds an
  attribute (B97, B101).
- **Seen (27W):** each row's request decodes to what the arithmetic says, and bridge exits 0.
  - `brvlanwrite/ec-122`: `set dev d1 vid 10`, then 126 `neigh_suppress on`, then `state 2`. The 126 options fit
    (1044 bytes), the state does not, and one `bound of 1048` line is printed. The readback has `neigh_suppress on`
    and `state forwarding`.
  - `ec-123`: `global set dev br0 vid 10`, then 123 `mcast_querier 1`, then `mcast_snooping 0`. The 123 fit (1020
    bytes), the snooping does not (`bound of 1024`), and vid 10 keeps `mcast_snooping 1`.
  - `ec-124`: the same with 124 queriers and then `vid 20`. The 124th querier is dropped, but `GOPTS_ID` 20 fits
    under 1048. The kernel takes the last ID, so the querier lands on vid 20, and vid 10 is untouched.
- **Why it matters:** a script that builds a long option list gets rc 0, a message it may not read, and a
  configuration missing its last options; with `vid` late in the list, the options go to another vlan.
- **gobridge:** copied (27W): `vlanOpts.add` keeps C's running length and both bounds, and prints the same line
  (`TestGobridgeVlanSet` and `TestGobridgeVlanGlobalSet` "B106" rows; the corpus rows replay byte for byte).
- **At HEAD:** present (`d7e038f9`: vlan.c unchanged; `addattr_l` unchanged).
- **Fix sketch:** check `addattr*`'s return and fail the command, or size the request for the worst case; global set
  should pass `sizeof(req)` for its options too.

### K29–K44. Kernel notes (increment 27)

linux v7.4-rc4 (`b6a9fa34ce41`). On torvalds `master` at `8e5ca834ee39` (2026-12-05), `br_netlink.c`, `br_vlan.c`,
`br_vlan_options.c`, `br_netlink_tunnel.c`, `br_multicast.c`, `net/core/rtnetlink.c` and `kernel/time/time.c` have
no commits since rc4.

- **K29, confirmed:** `br_dellink` passes a NULL extack to `br_afspec` (br_netlink.c:1185), and
  `ndo_bridge_dellink` has no extack argument. `del dev d1 vid 4095` gets a bare EINVAL (ng-008, ng-009), where
  add gets `Vlan id is invalid` (ng-001, ng-002). Written up in
  [kernel-bridge-dellink-drops-extack.md](kernel-bridge-dellink-drops-extack.md).
- **K30, confirmed:** deleting a vid the port lacks is acked: `br_vlan_info` ignores `nbp_vlan_delete`'s ENOENT
  (br_netlink.c:724-731). Seen in ec-024, ec-025, and the batch ec-119. Written up in
  [kernel-bridge-vlan-del-missing-acked.md](kernel-bridge-vlan-del-missing-acked.md).
- **K31, confirmed:** `add dev br0 vid 50` without `self` (ng-010) and `del dev br0 vid 10` (ng-011) are
  EOPNOTSUPP: br0 has no master. `self` on a dummy port is EOPNOTSUPP too (ng-012). `master self` on d1 applies the
  master half and then fails (ng-013). The batch ng-102's `vlan show` lists vid 50 on d1 after the refusal.
  `self master` on br0 runs the master half first, which fails (ng-015); 27C had predicted it accepted. Added to
  [kernel-bridge-setport-partial-apply.md](kernel-bridge-setport-partial-apply.md).
- **K32, confirmed:** with `vlan_filtering 0` an add and a delete are accepted and stored (ec-034, ec-035).
- **K33, confirmed:** on the tunnel path, vid 4095 is ERANGE (ng-040) where VLAN_INFO gives EINVAL. A port without
  `vlan_tunnel` (ng-042) and a vid not on the port (ng-041) are bare EINVALs, and so are ranges of different lengths
  (ng-039). A mapped vid is EEXIST whether the id differs (ng-043) or is the same one (ng-044; 27C had predicted that
  row accepted). Tunnel id 0 is stored as a mapping (ec-040).
- **K34, confirmed:** S on a vid the port lacks is ENOENT `Vlan range start doesn't exist, can't process options`
  (ng-048). A hole inside a range is ENOENT `Vlan in range doesn't exist, can't process options`, and the vids
  before it keep the new state: the batch ng-103 shows 10–12 `learning`.
- **K35, confirmed:** `state 5` and `state -2` are `Invalid vlan state` (ng-047, ng-046). With kernel STP the answer
  is EBUSY `Can't modify vlan state when using kernel STP` (ng-059); with MST it is EBUSY `Can't modify vlan state
  directly when MST is enabled` (ng-060).
- **K36, confirmed:** per-vid options are applied in a fixed order, and a later failure leaves the earlier ones
  applied: `set dev br0 vid 10 state 2 neigh_suppress on` fails `Can't set neigh_suppress for non-port vlans`, and
  the batch ng-104's show has br0 vid 10 `learning`.
- **K37, confirmed:** `mcast_router 3` on the bridge's own vlan, `4` and `010` (8) are bare EINVALs (ng-056–ng-058).
  The note's "an unchanged value still notifies" is source only (br_vlan_options.c:244 sets `changed` regardless).
- **K38, confirmed:** `mcast_max_groups` with per-VLAN snooping off is `Multicast snooping disabled on this VLAN`
  (ng-055). With snooping off, the `-d` dump leaves out `mcast_n_groups` and `mcast_max_groups` (every `brv`
  readback); with it on, they are there (ec-070). On the bridge's own vlan the answer is `Can't set mcast_max_groups
  for non-port vlans` (ng-054).
- **K39, source only:** the policy's `NLA_POLICY_MAX(NLA_U8, 1)` for `NEIGH_SUPPRESS` and `NEIGH_FORWARD_GRAT`
  (br_vlan.c:2210-2211) cannot be reached from `bridge`, whose `parse_on_off` sends only 0 or 1.
- **K40, confirmed:** G on a port is `Global vlan options can only be set on bridge device` (ng-080). A missing vid
  is ENOENT `Vlan in range doesn't exist, can't process global options` (ng-081). In a range, the vids before the
  hole are written: the batch ng-106 shows 10–12 `mcast_snooping 0`.
- **K41, confirmed:** `msti 5` with `mst_enabled 0` is accepted and stored (ec-103). `msti 4095` is accepted
  (ec-105), and `msti 4096` is ERANGE `integer out of range` (ng-084).
- **K42, confirmed:** G's multicast options are accepted with `mcast_vlan_snooping 0` (ec-102). `mcast_snooping 0
  mcast_igmp_version 4` is a bare EINVAL, after the snooping was written (batch ng-105). IGMP 1 and 4 and MLD 3 are
  bare EINVALs (ng-085–ng-087). `mcast_snooping 2` stores 1 (ec-111).
- **K43, corrected:** predicted "clamped silently". The query and startup query intervals are clamped
  (`br_multicast_set_query_intvl`, br_multicast.c:4920-4942): 0 reads back as 100 (ec-107, ec-109), and 2^64−1 as
  8640000 (ec-108). Each clamp logs a `br_info` line, so it is not silent, but the ack says nothing to the caller.
  This is documented behaviour, recorded so that a readback differing from the request is not taken for a decoder
  fault.
- **K44, new (27C):** the other four intervals (last member, membership, querier, query response) are stored
  unchecked through `clock_t_to_jiffies`, which saturates. `jiffies_to_clock_t` then overflows `x * TICK_NSEC` on an
  HZ=1000 kernel, so `mcast_membership_interval -1` reads back as 1844674407370 (ec-110). Written up in
  [kernel-bridge-vlan-interval-readback-overflow.md](kernel-bridge-vlan-interval-readback-overflow.md).

### Bug-class candidates (increment 27)

For the user's review; [bug-classes.md](bug-classes.md) is untouched.

- **An "unset" sentinel that valid input can produce** (B92).
- **Parse state scoped wider than its keyword**, leaking between repeats of that keyword (B96, B97).
- **A kernel delete path that drops the extack its add path sets** (K29).
- **Unsigned parsers that take a sign** (B105): `strtoul` and `strtoull` negate, so a range check on the result is
  the only guard.
- **An attribute builder's failure printed and ignored** (B106): the request goes out without the attribute, rc 0;
  the C11 class with a C8 exit status.

## Increment 28: vni add, del

**Status (2026-12-06, 28C): settled against the corpus.** 28X (V126) predicted B107–B113 and K45–K51 from source.
28C (V127) captured 107 `ws/brvniwrite` rows twice on one boot (kernel 7.3.1, `bridge` 7.2.0). The two batches were
identical in rc, stderr, stdout and readbacks on 107 of 107, and in every request and errno with seq and pid masked.
**B107–B109 and B111–B113 are confirmed.** **B110 is corrected:** the overflow starts at item 91, not 90, and it
crashes `bridge` (a stack-protector abort, rc 134). **K45–K51 are confirmed**, and two notes are new: K52 (source
only) and K53 (seen on 7.3.1, fixed in v7.4-rc1).

27C's rows were predicted as "refused by iproute2" for bridge's own refusals. All 27 were wrong in the same way.
`do_vni` runs `ll_init_map` (vni.c:388) before it reads a word, so every vni command dumps links first and gets
that dump acked. Bridge's own refusals are therefore "ack-then-fail", never "no request sent". That is not a bug, but
it means gobridge's refusals also come after one dump. K50's bare EOPNOTSUPP is named ENOTSUP by Go (the same
number).

- **Source:** iproute2 **v7.2.0** `bridge/vni.c`: `parse_vni_filter` (45-80), `vni_modify` (82-147), usage
  (33-37) and `do_vni` (386-411). Also `lib/libnetlink.c`'s `addattr_l`/`addattr_nest`/`addattr_nest_end`
  (1374-1421) and `lib/utils.c`'s `get_addr` (738-746). The local clone's `main`, `d7e038f9`, has `bridge/vni.c`
  and `lib/libnetlink.c` unchanged from v7.2.0. Kernel citations are Linux v7.4-rc4 (`b6a9fa34ce41`)
  `drivers/net/vxlan/vxlan_vnifilter.c` unless stated. The guest ran 7.3.1. vxlan was reworked between the two
  (`7e9e6844befc`, `b0e75977c688`, `599d0e97610f`), and K53 is the one row whose outcome that changes.
- **Requests:** `add` sends RTM_NEWTUNNEL, and `del` or `delete` sends RTM_DELTUNNEL. The header is a `tunnel_msg`
  (8 bytes: PF_BRIDGE, two reserved fields, ifindex). After it comes one `VXLAN_VNIFILTER_ENTRY|NLA_F_NESTED` per
  comma item, each holding `ENTRY_START` (u32), `ENTRY_END` (u32, only when non-zero) and `ENTRY_GROUP` (4 bytes) or
  `ENTRY_GROUP6` (16 bytes). The flags are REQUEST, and rtnl_talk adds ACK.
- **Notation:** **A** is `vni add` and **D** is `vni del`. Exit codes are as at the top of this doc. `get_addr`'s
  failure exits 1. The required check's `return -1` gives 255 but lets `-force` carry on.

### Summary (increment 28)

| Lead | Where (v7.2.0) | Class | What | Pinned by | Status | gobridge |
|---|---|---|---|---|---|---|
| B107 | vni.c:57-66; usage :33-37 | C9 | `vni` is `atoi` into `__u32` with no client check. `vni 0`, `vni abc` and `vni 4294967296` send START 0, which the kernel refuses (`vni start nor end found in vni entry`). `vni 16777216` and `vni 2147483648` are accepted (K45). `vni 10abc` and `vni +10` add 10, and `vni -5` adds 0–5. The usage says `VNI := 0-16777215`, yet a lone 0 is refused and 16777216 is accepted | ng-001, ng-002, ng-003, ec-030, ec-032, ec-033, ec-041, ec-039 | confirmed | copied (28W) |
| B108 | vni.c:57-72 | C9, C11 | END is sent only when non-zero, so `vni 10-0` and `vni 10-` add 10 alone, and `vni 0-0` is a lone START 0 (refused). `vni 20-10` is sent reversed and acked, and nothing is added (K46). `vni 10-20-30` adds 10–20 | ec-034, ec-035, ec-036, ng-004, ec-037, ec-038 | confirmed | copied (28W) |
| B109 | vni.c:45-77, 33-37; bridge.8 | C9, C10 | the comma list is undocumented. `vni 10,20-22,30` sends three nests. Empty items are skipped (`10,,20`, `,10,`), and `vni ,` sends none (`vxlan: No vnis found to process`) | ec-003, ec-042, ec-043, ec-019, ng-005 | confirmed | copied (28W) |
| B110 | vni.c:68-75; libnetlink.c:1374-1421 | C8, C11 | the nest is bounded by `sizeof(req)` (1048) but its children by 1024. Items 84–90 each print `addattr_l ERROR: message exceeded bound of 1024` and go out as empty nests. The kernel applies the first 83 and refuses the first empty one (K47). **Item 91's nest fails too, and `addattr_nest_end` writes a zero `rta_len` at `req`+1048, 2 bytes past `req`. `bridge` sends the request, then aborts with `*** stack smashing detected ***` (SIGABRT, rc 134)** | ec-044, ng-023, ng-024, ng-025, ng-053 | corrected (91, not 90; it crashes) | copied (28W) |
| B111 | vni.c:51-54, 108-121 | C9, C11 | `group` and `remote` send the same attribute. `remote 239.1.1.60` is accepted and reads back as the group. `remote any`/`all`/`default` send an attribute of type 0 (`Unknown attribute type`). `group any` and `group 0.0.0.0` give `invalid group address`, while `remote 0.0.0.0` and `remote ::` are sent and set no group | ec-014, ng-011, ng-006, ng-007, ng-008, ng-033, ng-034, ec-046, ec-047 | confirmed | copied (28W) |
| B112 | utils.c:738-746 | C8, C16 | a bad address exits 1 (`Error: any valid address is expected rather than "foo".`), a third rc beside 255 and -1, and it ends a `-force` batch. `get_addr_ipv4`'s inet_aton forms are taken: `remote 10.2` is 10.2.0.0, and `remote 010.0.0.1` is 8.0.0.1 | ng-035–ng-040, ng-049, ec-048, ec-049 | confirmed | copied (28W) |
| B113 | vni.c:98-147 | C9, C10 | a bad address exits before the required check (`vni add group foo`, rc 1). Unknown words are skipped (`grup 239.1.1.1`, `h`). A second `vni`, or `group`/`remote` twice, is duparg (`vni`, `destination`). A second `dev` is not: the last one wins. The group goes into every nest, and `help` anywhere prints usage | ng-037, ec-045, ec-050, ng-041, ng-042, ng-043, ec-051, ec-007, ng-044, ng-045 | confirmed | copied (28W) |

**Extended (PR #408 review), B107:** a negative overflow is `strtol`'s `LONG_MIN`, which `(int)` truncates to 0.
So `vni 10--99999999999999999999` sends START 10 and no END (bridge 7.2.0 on the host: a 36-byte request, rc 0).
A positive overflow is `LONG_MAX`, which truncates to −1 (0xffffffff). gobridge's `atoi` clamped every overflow to
`LONG_MAX`, so it sent END 4294967295 here. It now keeps the sign (V131).

**Batches:** the required check's `return -1` lets `-force` carry on. The second line is sent and acked, then
`Command failed b.txt:1` and rc 1 (ng-048). duparg's exit 255 ends the batch (ng-050), and so does get_addr's exit 1
(ng-049).

**Extended, not new:**

- **B89** gains a sixth device text, `Cannot find vxlan device "nosuch"`, which comes after `ll_link_get`'s GETLINK
  is answered ENODEV (ng-022). The type is never checked, so `dev d1` (a dummy) is sent and the kernel refuses it
  (ng-021, K50).
- **B21 and B88:** `vni a` and `vni delet` are unknown commands (exact match, ng-046, ng-047), and `vni delete`
  is `del` (ec-018).

### B110. The vni list overflows `req` on the stack

- **Where:** `vni_modify` (vni.c:82-147) builds into `struct { nlmsghdr; tunnel_msg; char buf[1024]; } req`, which
  is 1048 bytes. `parse_vni_filter` (45-80) calls `addattr_nest(n, sizeof(req), VXLAN_VNIFILTER_ENTRY|NLA_F_NESTED)`
  for each comma item. Each child (`addattr32`, `addattr_l`) gets a bare `1024`, and `addattr_nest_end` follows.
  None of the return values is checked.
- **Arithmetic:** with START-only items, the request is 24 + 12k bytes. Items 1–83 fit: 1020 bytes. From item 84,
  the nest header (4 bytes) still fits under 1048, but START does not fit under 1024. Each of items 84–90 is an empty
  4-byte nest with one `bound of 1024` line, and item 90 ends at exactly 1048. At item 91, `addattr_nest` fails
  (`bound of 1048`) without adding anything, and returns `NLMSG_TAIL(n)`, which is `req`+1048. `addattr_nest_end`
  then writes that "nest's" `rta_len` (a zero `unsigned short`) there, 2 bytes past the end of `req`.
- **Seen (28C):**
  - `ec-044` (83 items): rc 0, and 100–182 read back.
  - `ng-023` (84 items): one `bound of 1024` line. The 1024-byte request is sent, the kernel applies 83, and it
    refuses the empty nest with `vni start nor end found in vni entry`, rc 255. The same happens in a `-force` batch
    whose second line shows 100–182 (ng-053).
  - `ng-024` (90 items): seven `bound of 1024` lines, a 1048-byte request, and the same refusal.
  - `ng-025` (91 items): eight `bound of 1024` lines, one `bound of 1048`, the same 1048-byte request sent and
    refused, then `*** stack smashing detected ***: terminated`, SIGABRT and rc 134. The guest's core has
    `__stack_chk_fail` ← `vni_modify` ← `main`.
- **Without a device:** the list is parsed before the device lookup. So locally, `bridge vni add dev nosuch vni
  $(seq -s, 100 190)` (host `bridge` 7.2.0, glibc 2.44) prints the same nine lines and `Cannot find vxlan device
  "nosuch"`, then aborts (rc 134, the same backtrace). With fewer than 91 items it exits 255 without a crash. The
  minimal reproducer is 91 single-vni items.
- **Why it matters:** an out-of-bounds stack write reached from an argument. The stack protector catches this
  layout, but only at return, after the request has been sent and partly applied. On a build without the
  protector, the 2 bytes land on whatever follows `req`.
- **Nondeterministic (28L):** the crash is not reliable. Run live twice over the 91-item row, the same `bridge`
  7.2.0 binary aborted once (SIGABRT, rc 134, a core) and once returned 255 with no crash and no core — the 2-byte
  write landed on padding that run. The request bytes and the `addattr_l`/extack output were identical both times;
  only whether the canary tripped differed. The 28C corpus caught the rc-134 outcome.
- **gobridge (28W):** gobridge lays out the exact bytes bridge sends (items 1–83 full, 84–90 empty) and prints the
  same `bound of 1024`/`bound of 1048` lines. It does not write out of bounds; instead, at the item whose nest
  header no longer fits, it reproduces bridge's observable end — the `*** stack smashing detected ***: terminated`
  line and exit 134 (as its `errSegv`/`errAbort` siblings reproduce other crashes) — after the request is sent and
  acked. gobridge does this deterministically, where `bridge` itself is nondeterministic (above): the request bytes
  are the point, and those match every run. `TestGobridgeVniBound`'s 83/84/90/91-item rows and the `ng-023`–`ng-025`
  corpus rows pin it.
- **Extended (PR #408 review):** each child is tried on its own against 1024, so a refused START does not end
  the nest. A 4-byte type-0 attribute (`remote any`, B111) still fits where an 8-byte START does not. On the host
  (`bridge` 7.2.0, `unshare -rn`, strace), 63 items with `remote any` print one `bound of 1024` line. The request is
  1024 bytes, and its last nest (`08000180 04000000`) is the type-0 group alone. At 64 items, START and the group
  each print a line, three lines in all, and the request is 1028 bytes with an empty last nest. gobridge had
  skipped the group once START was refused, which sent 1020 bytes at 63 items. It now matches both byte for byte
  (V131).
- **At HEAD:** present (`d7e038f9`: vni.c and libnetlink.c unchanged). The upstream check is in 28B.
- **Fix sketch:** pass one bound (`sizeof(req)`) to the nest and its children, and fail the command when
  `addattr_nest` or a child fails. `addattr_nest` returning `NLMSG_TAIL` on failure invites this in every caller.
  Returning NULL, and having `addattr_nest_end` accept NULL, would make the failure safe.

### K45–K53. Kernel notes (increment 28)

- **K45, confirmed (:942-1000; vxlan_core.c:3595):** a VNI ≥ 2^24 is accepted. The vnifilter path never checks
  `VXLAN_N_VID`, which `IFLA_VXLAN_ID` does (`VXLAN ID must be lower than 16777216`). `A vni 16777216` (ec-030),
  `16777215-16777217` (ec-031) and `2147483648` (ec-032) are acked and read back. The entry policy (:494-499) is
  a bare `NLA_U32`. `599d0e97610f`'s message speaks of a following patch that rejects "an out-of-range endpoint",
  but it is not in v7.4-rc4 or on master. The wide range is source only (K52). K45 and K52 stand on their own in
  [kernel-vxlan-vnifilter-vni-unbounded.md](kernel-vxlan-vnifilter-vni-unbounded.md).
- **K46, confirmed (:959-970, 912-922):** a reversed range is acked and changes nothing (ec-037). `0-5` adds VNI 0,
  which reads back as `0-5` (ec-040, ec-039). START 0 alone is refused (ng-001, ng-004).
- **K47, confirmed (:1076-1081, 920-937):** a list or range stops at the first error and leaves the earlier vnis
  applied. A `10-20` with 15 in use on vx1 gets EEXIST `VNI in use` (ng-017), and 10–14 stay (ng-051). D `20-25`
  gets ENOENT at 23 (ng-018), and 20–22 are gone (ng-052). B110's empty nest gets EINVAL after 83 adds (ng-053).
  Contrast K30: the bridge acks a delete of a missing vid. This is another case of
  [kernel-bridge-setport-partial-apply.md](kernel-bridge-setport-partial-apply.md)'s shape, recorded there.
- **K48, confirmed (:820-832, 571-640):** re-adding an existing vni with no group clears its group. Vni 30 had
  239.1.1.30, and `A vni 30` reads back with none (ec-022). A new group replaces the old one (ec-023), and re-adding
  a vni that had no group changes nothing (ec-024). `vxlan_process_vni_filter` always passes its zeroed `group`, so
  "not given" and "cleared" are the same request.
- **K49, confirmed (:985-991):** the multicast check runs for delete too. `D vni 10 group 239.1.1.1` on vx0 (no
  lower device) gets EINVAL `Local interface required for multicast remote group` (ng-012). With a lower device,
  D deletes the vni whatever group is given (ec-021).
- **K50, confirmed (:1050-1074; lib/nlattr.c:625):** the refusals. A vxlan without `vnifilter` gets a bare
  EOPNOTSUPP (`RTNETLINK answers: Operation not supported`, ng-019, ng-020). A dummy gets `vxlan: The device is
  not a vxlan device` (ng-021). No entries gets `vxlan: No vnis found to process` (ng-005), and a type-0 attribute
  gets `Unknown attribute type` (ng-006).
- **K51, confirmed (:521-564, 581-618):** a unicast `remote` installs an all-zero MAC fdb entry (`dst 10.0.0.50
  vni 50 src_vni 50 via d9 self permanent`, ec-015), and delete removes it (ec-026).
- **K52, new, source only (:912-940; lib/rhashtable.c:1151-1156):** `vxlan_vni_add_del` loops `for (v =
  start_vni; v <= end_vni; v++)` with `int v` against a `__u32` end. With an END of 0xffffffff, or a lone START of
  0xffffffff on add (END defaults to START), `v <= end_vni` is always true. `v` wraps through 0, and each pass adds
  one vni, allocating a node and per-CPU stats and sending a notification, all under RTNL. It stops only on an
  error. On add, the first error is the rhashtable's `max_elems`, which is 2 × `VXLAN_N_VID` = 2^25 nodes (E2BIG),
  or an allocation failure. `bridge vni add dev vx0 vni 4294967295` sends exactly that, and so does `vni
  99999999999999999999` (glibc's `strtol` clamps to LONG_MAX, and the int truncation gives -1). A delete stops at
  the first missing vni (ENOENT). **No row sends it:** `TestBrVniWriteSpace` refuses any add whose lone vni is
  4294967295, or whose range ends above 16777217 or is wider than 64. With K45, it stands on its own in
  [kernel-vxlan-vnifilter-vni-unbounded.md](kernel-vxlan-vnifilter-vni-unbounded.md).
- **K53, new (v7.3 vxlan_vnifilter.c `vxlan_vni_update_group`; fixed by `b0e75977c688`):** on 7.3.1, re-adding a
  vni with a different `remote` appends the new default fdb destination but leaves the old one. Vni 40 had remote
  10.0.0.40. After `A vni 40 remote 10.0.0.41`, `bridge fdb show dev vx1` lists both `dst 10.0.0.40 vni 40` and
  `dst 10.0.0.41 vni 40` (ec-027), so BUM traffic for vni 40 is sent to both. In v7.3, `oldrip` is set only when
  there is no new remote. `b0e75977c688` ("vxlan: update default fdb entries when the lower device changes",
  v7.4-rc1) sets it whenever an existing vni is updated, and v7.4-rc4 has the fix. That commit carries no `Fixes:`
  tag or stable Cc. This is a note only, since it is fixed upstream; gobridge sends the same request either way.

### Bug-class candidates (increment 28)

bug-classes.md is left untouched; these are for the user.

- A nest bounded by the buffer while its children are bounded by a smaller constant. Once the nest itself fails,
  `addattr_nest_end` writes past the buffer (B110).
- An address family's `AF_UNSPEC` used as an attribute type (B111).
- A kernel range loop over a wire u32 with an `int` counter and no domain check (K45, K52).

## Increment 29: fdb add, append, replace, del, flush

**Status (2026-12-06, 29B): write-up complete; 29C captured, 29W copied.** B114–B127 and K54–K67 were predicted from source in 29X. 29C's
`ws/brfdbwrite` (241 rows on kernel 7.3.1, `bridge` 7.2.0) pins each one. All the iproute2 leads are confirmed, and
B120 is corrected. Among the kernel notes, K64 gains a family check, K63 needed reachable entries to be seen, and
the capture found two notes the source survey missed: **K68** (the bridge accepts broadcast and multicast MACs)
and **K69** (a vxlan entry added with `src_vni` on a non-metadata device can't be reached; stand-alone doc
[kernel-vxlan-fdb-src-vni-unreachable.md](kernel-vxlan-fdb-src-vni-unreachable.md)). Row IDs below are
`ws/brfdbwrite/<id>`.

- **Source:** iproute2 **v7.2.0** `bridge/fdb.c`: usage (36-55), `fdb_add_ext_attrs` (423-449),
  `fdb_modify` (451-627), `fdb_flush` (747-944) and `do_fdb` (946-979). Also `lib/utils.c`'s `get_addr` and
  `family_name_verbose`, and glibc's `getservbyname` for `port`. The local clone's `main`, `d7e038f9`, has
  `bridge/fdb.c` unchanged from v7.2.0. Kernel citations are Linux v7.4-rc4 (`b6a9fa34ce41`):
  `net/core/rtnetlink.c`, `net/bridge/br_fdb.c` and `drivers/net/vxlan/vxlan_core.c`.
- **Requests:**
  - **fdb_modify:**
    - `add` sends RTM_NEWNEIGH with CREATE|EXCL, `append` CREATE|APPEND, and `replace` CREATE|REPLACE. `delete`
      (a prefix match, so `d` and `del` too) sends RTM_DELNEIGH with no flags. rtnl_talk adds REQUEST|ACK.
    - The header is a 12-byte `ndmsg`: PF_BRIDGE, state, flags, ifindex. The state starts at NUD_NOARP, and
      NUD_PERMANENT is ORed in unless PERMANENT or REACHABLE is already set. The flags get NTF_SELF unless SELF
      or MASTER was given.
    - The attributes, in order: LLADDR, DST, VLAN (u16), NH_ID, PORT (be16), VNI, SRC_VNI, IFINDEX (`via`), and
      then, after the `dev` lookup, `NDA_FDB_EXT_ATTRS|NLA_F_NESTED` {ACTIVITY_NOTIFY u8, DONT_REFRESH flag}.
  - **fdb_flush:** one RTM_DELNEIGH with REQUEST|BULK (`NLM_F_BULK` 0x200) and rtnl_talk's ACK. The attributes, in
    order: IFINDEX (brport), VLAN, SRC_VNI, NH_ID, VNI, PORT, DST, NDM_FLAGS_MASK (u8, 17), NDM_STATE_MASK (u16, 16).
  - Both requests use a 256-byte buffer, which no input can overflow: every attribute is fixed-width, and the
    largest set is about 120 bytes.
- **Notation:** **M** is fdb_modify (**A** add, **P** append, **R** replace, **D** del); **F** is fdb_flush. Exit
  codes are as at the top of this doc. `invarg`, `duparg2`, `usage` and `exit(nodev)` exit 255 and end a `-force`
  batch; `get_addr` exits 1 and ends it too; `return -1` gives 255 but lets `-force` carry on.

### HEAD check (increment 29)

- **iproute2:** the local clone's `main` is `d7e038f9`, which is also the GitHub mirror's HEAD (`iproute2/iproute2`,
  2026-12-02). `bridge/fdb.c` has no commit after v7.2.0 (its newest, `b468824a`, is in v7.2.0), so B114–B127 are
  all present. `lib/utils.c` gained `552d9842`, `e11870d5` and `fde561a2` (the hostname cache, realloc and
  getcmdline leaks), none touching `get_addr`, `family_name`, `invarg`, `duparg2` or `get_u32`.
  `lib/libnetlink.c`'s `addattr_l` zero-padding (`cf4eec51`) changes no byte fdb sends: `fdb_modify`'s and
  `fdb_flush`'s `req` is zero-initialized, so LLADDR's and the notify byte's padding was already zero.
- **Kernel:** torvalds `master` at `292ac9b693fa` (2026-12-06). The newest commit to each file is already in
  v7.4-rc4 (`b6a9fa34ce41`): `net/bridge/br_fdb.c` `8f8a20dc7bf0`, `net/core/rtnetlink.c` `ebff14be20c3`,
  `drivers/net/vxlan/vxlan_core.c` `7308ef8b4a67`. So K54–K69 are present at HEAD as cited.

### Summary (increment 29)

| Lead | Where (v7.2.0) | Class | What | Pinned by | Status | gobridge |
|---|---|---|---|---|---|---|
| B114 | fdb.c:476, 539-543, 598-599 | C9, C11 | M `vlan` is `atoi` into a `short`, with no range check. `vlan 65535` is −1, so no VLAN is sent: the entry lands on vid 0, which the bridge copies into every VLAN (K55). `vlan 70000` sends 4464. `vlan -1` sends nothing. The duparg2 runs before NEXT_ARG and tests `vid >= 0`, so `vlan 10 vlan 20` is refused but `vlan 65535 vlan 20` is not | ec-053, ec-055, ec-056, ng-003, ng-004, ng-061 | confirmed: `vlan 65535` lands on vid 0 and its copies on vid 1 and 10 (ec-053); `65546` is vid 10 (ec-056); `70000` → `Error: invalid vlan id.` (ng-003) | copied (29W); refused by name untagged |
| B115 | fdb.c:762, 829-833, 893-900, 915-916 | C1, C11 | F `brport_ifidx` is a `short`. A brport whose ifindex is ≥ 32768 goes negative, so NDA_IFINDEX is **not sent** and the flush covers the whole bridge. Ifindex 65536 is 0, which reads as `Cannot find bridge port device`; 65537 is 1, which sends lo's ifindex | ec-094, ec-095, ng-047, ng-083 | confirmed: `brport pa` (ifindex 32768) flushed the static entries of pa, pb, pc **and d1**, where `brport d1` flushed d1's alone (ec-095 against ec-094); `pb` (65536) → `Cannot find bridge port device "pb"` (ng-083); `pc` (65537) → `Error: bridge: Flush device is not a bridge or bridge port.` (ng-047) | copied (29W); refused by name untagged |
| B116 | fdb.c:762, 834-838, 903-906, 917-918 | C1, C10, C11 | F `vlan` is a `short`. `vlan 65535`, `40000` and `-5` are negative, so no VLAN filter is sent and **every VLAN is flushed**. The `vid >= 4096` check prints the truncated value: `vlan 70000` → `Invalid VLAN ID "4464"` | ec-123–ec-126, ng-039, ng-040, ng-081, ng-082 | confirmed: `vlan 40000 static` flushed static entries on vid 0, 1 and 10 (ec-123); `65546` flushed vid 10 only (ec-126); `70000` → `Invalid VLAN ID "4464"` (ng-082); `vlan 0`/`4095` → `Error: integer out of range.` | copied (29W); refused by name untagged |
| B117 | fdb.c:873-874 | C9 | F `help` is `NEXT_ARG()` and nothing else: it swallows the next word silently. `flush dev br0 help permanent` drops the `permanent` filter. M's `help` prints usage | ec-120, ng-080 | confirmed: `help permanent` flushed every non-self entry, locals included (ec-120) | copied (29W); refused by name untagged |
| B118 | fdb.c:793-795 | C9 | F `dynamic` is `ndm_state &= ~NUD_NOARP \| NUD_PERMANENT`, which by precedence never clears PERMANENT. `permanent dynamic` sends state PERMANENT with mask NOARP\|PERMANENT, which matches nothing (K60). The masks are asymmetric too: `static` masks NOARP\|PERMANENT, `nostatic` NOARP only | ec-118, ec-119, ec-136 | confirmed: `permanent dynamic` and `dynamic permanent` both ack and flush nothing (ec-118, ec-119) | copied (29W); refused by name untagged |
| B119 | fdb.c:494-506, 855-866, 604-608 | C9, C10 | `port` is `strtoul` in base 0 (`0x12b5`, `011`). Any trailing text sends the word to `getservbyname(…, "udp")`, so the result depends on the host's `/etc/services`: `port vxlan` is 4789. `port 0` and `port ""` give 0, which is never sent. The error has a stray `\n` (a blank line) | ec-077–ec-083, ng-071–ng-073, ng-088 | confirmed: `port vxlan` → 4789 and `port domain` → 53 from the guest's `/etc/services` (ec-082, ec-083); `port 0` sends no PORT (ec-077) | copied (29W); refused by name untagged |
| B120 | fdb.c:490-493, 572-575, 845-848 | C9, C10 | the `nhid` exclusion tests only `dst`, `port` and `vni`: `nhid 5 via d5` and `nhid 5 port 0` pass the client, and the kernel refuses the first. `nhid 0` is never sent. The error texts differ: `"id" value is invalid` (M), `"nid" value is invalid` (F) | ec-067, ng-022, ng-028, ng-068–ng-070, ng-087 | confirmed: `nhid 10 via d5` passes the client and the kernel refuses it (ng-028); **corrected:** `nhid 0` alone is not sent, so the add has neither DST nor NH_ID and gets a bare EINVAL (ng-022, vxlan_core.c:1263) | copied (29W); refused by name untagged |
| B121 | fdb.c:484-489, 595-596; utils.c get_addr | C9, C11 | `dst any`/`all` send a 0-byte NDA_DST (preferred_family AF_UNSPEC). `-4 … dst default` sends 4 zero bytes. `-6 … dst 192.0.2.1` is `Error: inet6 address is expected rather than "192.0.2.1".`, rc 1. A bridge port takes `dst`, `vni`, `port`, `src_vni` and `via`, and ignores them | ec-048, ec-076, ng-024, ng-029, ng-030, ng-064, ng-066, ng-067 | confirmed: `dst any`/`all` → `Error: Unsupported address family.` (ng-029, ng-030); `-4 … dst default` is accepted (ec-076); the bridge ignores `dst` (ec-048) | copied (29W); refused by name untagged |
| B122 | fdb.c:519-523, 566-569, 587-591, 616-618, 885-901 | C8, C16 | three exit paths in one command: `via nosuch` is `exit(nodev)` (ends a `-force` batch), `dev nosuch` is `return nodev` (the batch carries on), and a bad MAC returns −1 after the required check. F's device texts are `Cannot find bridge device` (for any device type) and `Cannot find bridge port device` | ng-037, ng-038, ng-050, ng-051, ng-091, ng-092 | confirmed: `-force` carries on after `dev nosuch` (ng-091, rc 1) and stops at `via nosuch` (ng-092, rc 255) | copied (29W); refused by name untagged |
| B123 | fdb.c:556-565, 581-591 | C9 | the MAC is `sscanf("%hhx:…")` six times: trailing text, a sign (`-1` → ff), `0x` and leading space are accepted, and an over-wide byte is truncated (`100` → 00). The all-zero MAC is sent (K66). An unknown word becomes the address, so a typo reads as a duplicate: `slef 02:…` → `Error: either "to" is duplicate, or "02:…" is garbage.` | ec-042–ec-045, ec-051, ng-014, ng-056–ng-058 | confirmed; `-1:0:0:0:0:1` is the multicast ff:00:00:00:00:01, which the bridge accepts (ec-051, K68) | copied (29W); refused by name untagged |
| B124 | fdb.c:524-549; usage :38-43; bridge.8 | C9, C10 | the state and flag keywords are prefix matches that OR into the state, so order decides: `local dynamic` is PERMANENT\|REACHABLE, and nothing flags the conflict. `static` sends NOARP\|REACHABLE. `temp` and `permanent` are missing from usage. The prefixes collide: `s`/`st` are `static`, `sti` is `sticky` | ec-036–ec-041, ng-009, ng-060 | confirmed: `local dynamic` reads back `permanent` (ec-041) | copied (29W); refused by name untagged |
| B125 | fdb.c:507-518, 481-483 | C9, C10 | `vni`, `src_vni` and `dev` repeat with no duparg, the last one winning. `vni ""` sends VNI 0, `vni 08` is refused (octal) and `vni 0x10` is 16. Each error has the stray `\n` | ec-066, ec-086, ng-074–ng-076 | confirmed | copied (29W); refused by name untagged |
| B126 | fdb.c:423-449, 550-555 | C9 | `inactive` without `activity_notify` sends notify=2, a bare EINVAL (K57). `norefresh` alone sends a nest holding only DONT_REFRESH. The nest goes to a vxlan and on `del`, where it is ignored, as are `use`, `sticky`, `extern_learn` and the state on `del` | ec-007, ec-008, ec-030, ec-065, ng-010 | confirmed: `inactive` alone is a bare EINVAL (ng-010) | copied (29W); refused by name untagged |
| B127 | fdb.c:875-880, 799-804 | C9, C10 | F: an unknown word prints `bridge fdb: unknown command "X"?` then usage, and the `return -1` after it is unreachable. `added_by_user` maps to NTF_USE. The man page warns only about `vlan` and `vni` on the wrong device, yet `router` on a bridge and `sticky` on a vxlan are refused too. `dev` is required even when `brport` names the target | ng-041, ng-049, ng-077–ng-079 | confirmed: `router` on br0 and `sticky` on vx0 → `Error: Unsupported fdb flush ndm flag bits set.` | copied (29W); refused by name untagged |

**Extended, not new:**

- **B47:** fdb_modify (:512, 518) and fdb_flush have the same `"invalid VNI\n"` strings; the short vlan is B114
  and B116.
- **B21 and B88:** `fdb a` is add (not append), `fdb ap` is append, `fdb d` is delete, and `flush` is exact.
- **B89:** two more device texts, `Cannot find bridge device` and `Cannot find bridge port device` (B122).
- **B100:** flush's `help` swallows a word (B117).
- **B103, B112:** another `exit` in the middle of a command, and get_addr's rc 1 (B121, B122).
- **B111:** `any`/`all` follow preferred_family again, here as a 0-byte DST (B121).

### K54–K69. Kernel notes (increment 29)

- **K54 (rtnetlink.c:4811-4893, 4922-5027):** master+self is a partial apply. The bridge entry is committed first;
  if the self step fails, the error is returned and the bridge entry stays. Bulk flush has the same shape (K61).
  **Confirmed:** `add … dev d1 master self static` leaves the vid 10 bridge entry after the default handler's
  EINVAL (ng-095); on a vxlan port, `master self … nhid 99` leaves the bridge entry and its vid 0/1/10 copies after
  the vxlan's `Nexthop id does not exist` (ng-097).
- **K55 (br_fdb.c:1432-1446; br_vlan.c:1302-1312, 1785-1789):** a vid-0 add is copied to every usable VLAN, and
  stops at the first error with no rollback. With `vlan_filtering 0` a port still has pvid 1, so one `fdb add`
  makes two entries, vid 0 and vid 1. **Confirmed:** ec-057 reads back vid 0 and vid 1, and ec-053 vid 0, 1 and 10;
  in ng-096 the vid 0 entry and its vid 1 copy stay after the vid 10 copy gets EEXIST.
- **K56 (br_fdb.c:1214-1310):** the bridge never reads NLM_F_REPLACE or NLM_F_APPEND, so append = replace = add
  without EXCL. The man page says append is "valid only for multicast". A replace can move an entry to another
  port, a port's own local MAC included. **Confirmed:** `append` moves 0a:01 to d2 just as `replace` does (ec-017,
  ec-018).
- **K57 (br_fdb.c:1174-1195, 1273-1289):** a replace without `activity_notify` clears an existing NOTIFY. The
  "modified" check compares one NUD value with the raw request state, so `static` (0x42) always counts as changed.
  notify=2 alone is a bare EINVAL. **Confirmed:** after ec-019 0a:06 reads back `static` with no `activity_notify`;
  ng-010.
- **K58 (br_fdb.c:1312-1354):** `use` ignores the state and EXCL. `extern_learn` ignores EXCL, CREATE and the
  state, and can move another port's static entry. `router` is ignored by the bridge. **Confirmed:** `use` makes a
  dynamic entry (ec-011); `router` reads back as a plain `permanent` (ec-015); br0 self `use` is a bare EINVAL
  (ng-012).
- **K59 (br_fdb.c:1483-1525):** a vid-0 delete runs over vid 0 and every VLAN with `err &= …`, so it succeeds if
  any one delete did. Delete ignores the state, the flags and every other attribute. **Confirmed:** ec-025 removes
  0a:03 from every vid; ec-031 removes 0a:01, which exists only on vid 10; ec-028 deletes d1's own MAC on vid 1.
- **K60 (br_fdb.c:695-757, 798-869; vxlan_core.c:3080-3192), corrected in 29C:** a bulk flush with no flag filter
  deletes every bridge entry, **br0's own MAC and each port's local entry included** (ec-096), where sysfs `flush`
  and `IFLA_BR_FDB_FLUSH` pass `flags_mask = STATIC` and spare them. The match `(f->flags & mask) != desc.flags`
  leaves `desc.flags` unmasked, but iproute2 can't reach that (each flush word masks its own bit), so it is source
  only. A mask that maps to nothing (`norouter` on a bridge) is no filter (ec-113). 0 means "any" for vlan and the
  port. The prediction blamed B118's no-op on the unmasked match. In fact the bridge sets STATIC on every PERMANENT
  entry (br_fdb.c:1274-1277), so `permanent dynamic` (LOCAL under LOCAL|STATIC) can match no bridge entry
  (ec-118, ec-119). Stand-alone doc:
  [kernel-fdb-bulk-flush-deletes-local.md](kernel-fdb-bulk-flush-deletes-local.md).
- **K61 (br_fdb.c:791-869; vxlan_core.c:3194-3272):** the two bulk policies refuse each other's attributes, so
  `flush dev vx0 master self vlan 10` flushes the bridge, then gets `Unsupported attribute` from the vxlan: a
  partial flush plus an error. Through a port, NDA_IFINDEX overrides `ndm_ifindex`. **Confirmed:** ng-098 loses
  0f:10 (vid 10) to the bridge, then gets `Error: Unsupported attribute.` from the vxlan.
- **K62 (vxlan_core.c:1288-1348):** a vxlan delete whose DST matches no remote returns 0, with nothing deleted.
  Stand-alone doc: [kernel-vxlan-fdb-delete-nomatch-success.md](kernel-vxlan-fdb-delete-nomatch-success.md).
  **Confirmed:** ec-072 (`dst 192.0.2.2`
  without the remote's port 4790) and ec-074 (`dst 192.0.2.99`) ack and delete nothing.
- **K63 (vxlan_core.c:980-1077):** updating an existing vxlan entry: APPEND on a unicast MAC is ignored silently;
  REPLACE on a multicast or zero MAC fails **after** the state and flags were written; REPLACE on a nexthop entry
  is a silent no-op; a plain add's nhid on a nexthop entry is ignored. Stand-alone doc:
  [kernel-vxlan-fdb-update-existing.md](kernel-vxlan-fdb-update-existing.md). **Corrected rows:** the first rows targeted the fixture's 0b:01, which
  was added with `src_vni 300` and can't be reached (K69); K63 is pinned by batches that first add a reachable
  entry: ec-142's append is acked and the readback keeps only the first remote; ec-143's replace moves it. REPLACE on the nexthop entry is a no-op that acks (ec-071); REPLACE on the
  zero MAC → `Error: Cannot replace non-unicast fdb entries.` (ng-031).
- **K64 (vxlan_core.c:1155-1286, 202):** vxlan stores the user's ndm_flags verbatim, so SELF, STICKY, OFFLOADED and
  ROUTER echo back in `fdb show`. A DST of 4–15 bytes reads as IPv4, and under 4 is refused (B121's `dst any`).
  **Confirmed:** ec-063 reads back `self router sticky`. **Extended:** a DST of the other family than the
  device's remote is a bare EAFNOSUPPORT, with no extack (vxlan_core.c:1272-1273): `dst 2001:db8::5` on the IPv4
  vx0 (ng-023, ng-024).
- **K65 (rtnetlink.c:4750-4786, 4898-4919):** the default handler (a dummy, `self`) refuses a non-PERMANENT state
  with a bare EINVAL and a netdev_info line, so bridge's default add works and `static` fails. State 0 is
  accepted by add but refused by del. `vlan` gets `vlans aren't supported yet`. **Confirmed:** ng-033, ng-034;
  a multicast MAC is accepted (ec-090).
- **K66 (br_fdb.c:1356-1451, 1214-1240):** the refusals with no extack: br0 self without PERMANENT, `sticky` with
  PERMANENT, notify=2, a zero MAC, an invalid state, not a bridge port, an unconfigured vlan. **Confirmed:** ng-005,
  ng-008, ng-010, ng-011, ng-013, ng-014 each print only `RTNETLINK answers: Invalid argument`. The guest's dmesg
  (identical in both batches) has `bridge: RTM_NEWNEIGH br0 without NUD_PERMANENT`, `… br0 with NTF_USE is not
  supported`, `… with unconfigured vlan 4094 on d1`, `… with unconfigured vlan 10 on br0`, `… with invalid ether
  address`, and K65's `d1: default FDB implementation only supports local addresses` and `d1: vlans aren't
  supported yet for dev_uc|mc_add()`. `sticky` with PERMANENT (ng-008) and notify=2 (ng-010) log nothing at all.
- **K67 (rtnetlink.c:4822; br_fdb.c:1393; vxlan_core.c:1236), source only:** add and delete parse with a NULL
  policy, so NDA_FLAGS_EXT (bridge) and NDA_NH_ID (vxlan) are read without a length check. iproute2 never sends
  either short.
- **K68 (br_fdb.c:1382-1385), new in 29C:** the bridge add refuses only the all-zero MAC. A broadcast or multicast
  address is stored as a static unicast entry (ec-050 `ff:ff:ff:ff:ff:ff`, ec-051 `ff:00:00:00:00:01`), though the
  forwarding path sends those frames by flooding or the mdb and never looks the entry up. The add was predicted as
  refused; it is accepted. Note only: the entry is dead weight, not a hazard.
- **K69 (vxlan_core.c:383-397, 793, 1125, 1297, 234-236), new in 29C:** on a vxlan without `external`
  (no `VXLAN_F_COLLECT_METADATA`), the lookup always keys on the device's own VNI, but a new entry is inserted
  under the request's `src_vni`. An add with any other `src_vni` succeeds and stores an entry that nothing can
  find: `del` without or with the `src_vni` → ENOENT (ng-018, ng-019); `append`/`replace` with it miss the lookup,
  try a fresh insert and collide → EEXIST (ng-020, ng-021); an EXCL `add` without it succeeds and makes a second
  entry for the same MAC (ec-069); TX never uses it; and the dump omits `src_vni` on such a device, so the two
  entries read back identical apart from `dst`. Only a bulk flush that names the `src_vni` removes it (ec-132), or
  deleting the device. Stand-alone doc: [kernel-vxlan-fdb-src-vni-unreachable.md](kernel-vxlan-fdb-src-vni-unreachable.md).

### Bug-class candidates (increment 29)

bug-classes.md is left untouched; these are for the user.

- An ifindex or vid narrowed into `short`, where a negative value also means "unset", so a destructive command's
  scope widens silently (B115, B116, B114).
- A `help` keyword that consumes an argument in a destructive command (B117).
- A kernel delete or append that reports success while doing nothing (K62, K63).
- A match filter whose wanted value is not masked (K60, source only).
- Two kernel paths with one user-facing name ("flush") and different scopes, the newer one wider (K60).
- An object stored under one key and looked up under another, so it can be neither found nor replaced (K69).
