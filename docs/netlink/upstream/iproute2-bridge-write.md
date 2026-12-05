# iproute2 `bridge` writes: `link set` and `mst set` narrow their numbers, send an empty container, and disagree on errors

**Status (2026-12-04, increment 26, 26X):**

- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in
  this directory. No patch, no PR, no sign-off.
- **Every lead and kernel note below is predicted.** They come from the plan's bug-class sweep, read against the
  source. 26C (V116) confirms, corrects or drops each one against a `ws/brlinkwrite` row, and 26B (DOC036) adds the
  HEAD check and completes this doc. Later write increments (27 vlan, 28 vni, 29 fdb, 30 mdb) add their sections here.
- **Source:**
  - Line numbers are iproute2 **v7.2.0** (`880505966c17`, 2026-08-17): `bridge/link.c` (`brlink_modify`, 332-639;
    `parse_stp_state`, 82-95; `do_link`, 688-708), `bridge/mst.c` (`mst_set`, 164-242; `do_mst`, 244-263) and
    `lib/utils.c` (`__parse_one_of`, 1795-1815; `parse_on_off`, 1830-1836; `nodev`, 844-848), read with
    `git show v7.2.0:<path>`. That is the version the corpus is captured with.
- **How they were found:** in increment 26 ([gobridge.md](../gobridge.md), [gobridge-status.md](../gobridge-status.md)).
  - The numbers continue [iproute2-bridge-monitor.md](iproute2-bridge-monitor.md) (B58–B76, K10–K17) and
    [iproute2-bridge-print-paths.md](iproute2-bridge-print-paths.md) (B1–B57, K1–K9), so B and K stay unique across
    the bridge docs.
  - 26X (V115) read the source for the write groundwork. Four predictions were refined against the code before any
    capture; each refinement is marked "26X" in its entry.
- **Kernel cross-check:** `net/bridge/br_netlink.c`, `br_mst.c`, `br_stp_if.c` and `net/core/rtnetlink.c` at
  v7.4-rc4.
- **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/brlinkwrite/` (26C), cited as `brlinkwrite/<id>` once captured.
- **Exit codes**, as the leads use them: `usage()`, `NEXT_ARG()` and `invarg()` call `exit(-1)`, rc 255, which ends a
  batch even under `-force`. A `return -1` from the command is rc 255 alone, and "Command failed" in a batch, which
  `-force` carries past. `parse_on_off`'s failure is a `return -EINVAL`, rc 234 alone, and also carried past by
  `-force`. A kernel NAK is `rtnl_talk` failing, then `return -1`.

## Contents

- [Summary](#summary)
- [B77–B80, B83, B87. Narrowed numbers](#b77b80-b83-b87-narrowed-numbers)
- [B81, B82. The containers](#b81-b82-the-containers)
- [B84, B85, B90. Argument errors](#b84-b85-b90-argument-errors)
- [B86, B88. `mst set`'s checks and dispatch](#b86-b88-mst-sets-checks-and-dispatch)
- [B89. Device texts](#b89-device-texts)
- [K18–K24. Kernel notes](#k18k24-kernel-notes)
- [Bug-class candidates](#bug-class-candidates)

## Summary

**L** is `bridge link set`, **M** is `bridge mst set`. "Pinned by" and "At HEAD" are filled in by 26C and 26B.

| Lead | Where (v7.2.0) | Class | What | Pinned by | Status | At HEAD | gobridge |
|---|---|---|---|---|---|---|---|
| B77 | link.c:355, 414-416, 557 | C9, C11 | `mcast_router` is `atoi` into `__s8`: `abc` sends 0, `200` is dropped, `300` sends 44 | — | predicted | — | refused (26W copies) |
| B78 | link.c:367, 436-438, 578 | C9 | `cost` is `atoi` into `__u32` and sent only when `> 0`: `0` and `x` send nothing, `-1` sends 0xffffffff | — | predicted | — | refused (26W copies) |
| B79 | link.c:368, 439-441, 581 | C9, C11 | `priority` is `atoi` into `__s16`: `70000` sends 4464; a negative and `40000` are dropped | — | predicted | — | refused (26W copies) |
| B80 | link.c:369, 442-454, 584 | C9, C11 | `state` is `strtol` into `__s8` with no range: `200`, `128` and `-1` are dropped, `300` sends 44; only a non-number is checked | — | predicted | — | refused (26W copies) |
| B81 | link.c:455-466 | C9 | `hwmode` assigns `flags = BRIDGE_FLAGS_SELF`, wiping an earlier `master` | — | predicted | — | refused (26W copies) |
| B82 | link.c:543-544, 616 | C9, C11 | `IFLA_PROTINFO` is always sent: `L dev d1` sends an empty nest and exits 0 | — | predicted | — | refused (26W copies) |
| B83 | link.c:359, 432-435, 569 | C9 | `mcast_max_groups` is `get_s32`: a negative is dropped silently; `4294967295` is `invarg` | — | predicted | — | refused (26W copies) |
| B84 | utils.c:1795-1815; link.c `return ret` arms | C8, C16 | a bad on/off value returns `-EINVAL`, rc 234, so `-force` carries on | — | predicted | — | refused (26W copies) |
| B85 | link.c:523-525 | C9, C16 | an unknown word is `usage()`, rc 255, ending a `-force` batch; `mst set` ignores unknown words | — | predicted | — | refused (26W copies) |
| B86 | mst.c:207-211 | C9 | the MSTI check tests `*s` (state), not `*m`: `msti ""` sends MSTI 0, and `state ""` prints "invalid MSTI" | — | predicted | — | refused (26W copies) |
| B87 | mst.c:178, 207 | C9, C11 | `msti` is `strtol` into `__u16`: `-1` sends 65535, `70000` sends 4464 | — | predicted | — | refused (26W copies) |
| B88 | mst.c:244-249 | C9, C16 | `set` is prefix-matched before `show`, so `bridge mst s` is a set; `do_mst` never zeroes `timestamp` | — | predicted | — | refused by name (`mst s`, TestGobridgeWriteRefusedUntagged) |
| B89 | link.c:510-514, 534-537; mst.c:204-205 | C10 | three texts for a missing device: `Cannot find bridge device "X"`, `Error: device X does not exist`, `Cannot find device "X"` | — | predicted | — | refused (26W copies) |
| B90 | link.c:528-531 | C9 | `dev` is checked after the loop: `L cost 5` parses every word, then prints "Device is a required argument." | — | predicted | — | refused (26W copies) |

## B77–B80, B83, B87. Narrowed numbers

`brlink_modify` keeps each value in the narrowest signed type that holds its "unset" sentinel (`-1`), and reads it
with `atoi` or `strtol`, neither of which says whether the number fits. The send tests the sentinel with `>= 0`, so a
value that wraps negative is dropped and one that wraps positive is sent as the wrapped value. Nothing is printed
either way.

- **B77, `mcast_router`** (link.c:355 `__s8 mcast_router = -1`, 414-416 `mcast_router = atoi(*argv)`, 557
  `if (mcast_router >= 0)`):
  - **Trigger:** `bridge link set dev d1 mcast_router abc`; `… mcast_router 200`; `… mcast_router 300`.
  - **Predicted:** `abc` is `atoi` 0, sent as `IFLA_BRPORT_MULTICAST_ROUTER` 0 (router port disabled), rc 0. `200` is
    -56, dropped: an empty PROTINFO (B82), rc 0. `300` is 44, sent; the kernel's `br_multicast_set_port_router`
    refuses a type above `MDB_RTR_TYPE_TEMP` (3), so a NAK (K22's family, pinned in 26C).
- **B78, `cost`** (link.c:367 `__u32 cost = 0`, 436-438 `cost = atoi(*argv)`, 578 `if (cost > 0)`):
  - **Trigger:** `… cost 0`; `… cost x`; `… cost -1`.
  - **Predicted:** `0` and `x` send no `IFLA_BRPORT_COST`, rc 0, nothing changed. `-1` is 0xffffffff, sent; the
    kernel's `br_stp_set_path_cost` refuses above `BR_MAX_PATH_COST` (K22).
- **B79, `priority`** (link.c:368 `__s16 priority = -1`, 439-441, 581 `if (priority >= 0)`):
  - **Trigger:** `… priority 70000`; `… priority -1`; `… priority 40000`.
  - **Predicted:** `70000` is 4464, sent, and the kernel refuses it above `BR_MAX_PORT_PRIORITY` (63, K22). `-1` and
    `40000` (-25536 as `__s16`) are dropped, rc 0. (26X: `40000` added from the source.)
- **B80, `state`** (link.c:369 `__s8 state = -1`, 442-454, 584 `if (state >= 0)`):
  - **Trigger:** `… state 200`; `… state 128`; `… state -1`; `… state 300`; `… state bogus`.
  - **Predicted:** `strtol` succeeds on every number, so `parse_stp_state` is never consulted and no range is checked.
    `200` (-56), `128` (-128) and `-1` are dropped, rc 0. `300` is 44, sent, and the kernel refuses a state above
    `BR_STATE_BLOCKING` (4). Only `bogus` reaches `parse_stp_state`, -1, "Error: invalid STP port state", rc 255.
    `mst set` checks `state < 0 || state > UINT8_MAX` (mst.c:218), so the two commands disagree on the same word.
    (26X: `128` added.)
- **B83, `mcast_max_groups`** (link.c:359 `__s32 max_groups = -1`, 432-435 `get_s32`, 569 `if (max_groups >= 0)`):
  - **Trigger:** `… mcast_max_groups -1`; `… mcast_max_groups 4294967295`; `… mcast_max_groups 0`.
  - **Predicted:** `-1` parses and is dropped, rc 0. `4294967295` overflows `get_s32`: `invarg`, "Error: argument
    "4294967295" is wrong: invalid mcast_max_groups", rc 255. The attribute is a u32 (`IFLA_BRPORT_MCAST_MAX_GROUPS`),
    so its upper half is unreachable. `0` is sent (no limit).
- **B87, `msti`** (mst.c:178 `__u16 msti`, 207 `msti = strtol(m, &endptr, 10)`):
  - **Trigger:** `bridge mst set dev d1 msti -1 state 3`; `… msti 70000 state 3`.
  - **Predicted:** 65535 and 4464 are sent as `IFLA_BRIDGE_MST_ENTRY_MSTI`; the kernel answers for an MSTI no VLAN
    maps to (K24).

**gobridge:** refused by name in the default build. 26W copies each narrowing, pinned by `TestGobridgeLinkWrite`'s
and `TestGobridgeMstWrite`'s boundary rows.

## B81, B82. The containers

- **B81, `hwmode` wipes `master`** (link.c:455-466):
  - `hwmode` sets `flags = BRIDGE_FLAGS_SELF` where `self` and `master` OR into it (467-470).
  - **Trigger:** `bridge link set dev d1 master hwmode vepa`.
  - **Predicted:** `IFLA_BRIDGE_FLAGS` is `SELF` (2) alone, so the request goes to the port driver's
    `ndo_bridge_setlink`, which a veth or dummy port lacks: EOPNOTSUPP (K18), rc 255. The reverse order,
    `hwmode vepa master`, sends `SELF|MASTER`. A bad mode prints `Mode argument must be "vepa" or "veb".`, rc 255
    (a return, so `-force` carries on).
- **B82, an empty PROTINFO** (link.c:543-544, 616):
  - `addattr_nest(IFLA_PROTINFO | NLA_F_NESTED)` runs whatever was given.
  - **Trigger:** `bridge link set dev d1`; `bridge link set dev d1 self`.
  - **Predicted:** a 4-byte `IFLA_PROTINFO` with no attributes; `br_setlink` parses it, sets nothing, and acks, rc 0.
    With `self`, the empty PROTINFO goes to the port driver beside `IFLA_AF_SPEC`.
  - `IFLA_AF_SPEC` (623-633) is sent only with a mode or flags, and without `NLA_F_NESTED`, where `mst set`'s
    `MST_ENTRY` sets it by hand (mst.c:234): two conventions in one tool.

## B84, B85, B90. Argument errors

- **B84, on/off failures return** (lib/utils.c:1795-1815; every `if (ret) return ret;` arm of link.c:379-507):
  - **Trigger:** `bridge link set dev d1 hairpin maybe`; in a batch, `-force -batch` with that line, then
    `link set dev d1 hairpin on`.
  - **Predicted:** `Error: argument of "hairpin" must be one of "off", "on", not "maybe"`, rc 234 (`-EINVAL` returned
    from main). In the batch, "Command failed -:1", the second line runs, and the batch's rc is 1.
- **B85, unknown words** (link.c:523-525 `else usage();`):
  - **Trigger:** `bridge link set dev d1 bogus on`; in a `-force` batch, that line then a good one.
  - **Predicted:** the full usage text, rc 255, and the batch ends (an `exit`). `mst set` ignores an unknown word
    unless it is a prefix of `help` (mst.c:191-193), so `bridge mst set dev d1 bogus msti 5 state 3` sets.
- **B90, `dev` last** (link.c:528-531):
  - **Trigger:** `bridge link set cost 5`; `bridge link set cost 5 hairpin maybe`.
  - **Predicted:** "Device is a required argument.", rc 255, after every word has parsed: in the second, the hairpin
    error wins, rc 234.

## B86, B88. `mst set`'s checks and dispatch

- **B86, the MSTI check reads the state** (mst.c:207-211):
  - `if (!(*s != '\0' && *endptr == '\0'))` follows `strtol(m, &endptr, 10)`; `*s` should be `*m`.
  - **Trigger:** `bridge mst set dev d1 msti "" state 3`; `… msti 5 state ""`.
  - **Predicted:** the first sends MSTI 0, which the kernel refuses or ignores (pinned in 26C). The second prints
    "Error: invalid MSTI" for a valid MSTI, rc 255. (26X: the second trigger added from the source.)
- **B88, `mst s`** (mst.c:244-249):
  - `do_mst` tests `matches(*argv, "set")` before `show`, so `s` is set; `vlan s` (vlan.c) is show.
  - `do_mst` never zeroes `timestamp`, unlike the five shows B64 lists, so `-t -batch` with `mst show` then a
    monitor line keeps the stamps (26B adds an extension line on B64).
  - **Trigger:** `bridge mst s dev d1 msti 5 state 3`.
  - **Predicted:** a set. gobridge already matches this in the default build: it is refused as `bridge mst set`
    (`TestGobridgeWriteRefusedUntagged`, "corner: mst s is set").

## B89. Device texts

- link.c:534-537: the port is looked up with `ll_name_to_index` and a miss prints `Cannot find bridge device "X"`.
- link.c:510-514: a `backup_port` miss prints `Error: device X does not exist`.
- mst.c:204-205: a miss is `nodev(d)`, `Cannot find device "X"` (lib/utils.c:844-848), as every show prints.
- **Trigger:** `bridge link set dev nosuch cost 5`; `bridge link set dev d1 backup_port nosuch`;
  `bridge mst set dev nosuch msti 5 state 3`.
- **Predicted:** the three texts, each rc 255, after `ll_init_map`'s dump and the `ll_link_get` request.

## K18–K24. Kernel notes

linux v7.4-rc4. Each is predicted and is pinned against a 26C row.

- **K18:** `self` on a veth or dummy port reaches `rtnl_bridge_setlink` (net/core/rtnetlink.c) for a device with no
  `ndo_bridge_setlink`: EOPNOTSUPP.
- **K19:** `mab on` without `locked on` and learning on: `br_setport` (net/bridge/br_netlink.c) refuses with the extack
  "Bridge port must be locked and have learning enabled when MAB is enabled".
- **K20:** `mst set` while the bridge's `mst_enabled` is 0: `br_mst_set_state` (net/bridge/br_mst.c) refuses with
  EBUSY, "Can't modify MST state when MST is disabled".
- **K21:** `state` while kernel STP is on: EBUSY; a non-disabled state on a port that is down: ENETDOWN
  (`br_set_port_state` in br_netlink.c).
- **K22:** the range checks the narrowing reaches: `br_stp_set_path_cost` (net/bridge/br_stp_if.c, ERANGE above
  `BR_MAX_PATH_COST`) and `br_stp_set_port_priority` (ERANGE above `BR_MAX_PORT_PRIORITY`), and
  `br_multicast_set_port_router` for a type above 3.
- **K23:** `bridge link set dev br0` (the bridge, not a port): `br_setlink` with no port, EINVAL or EOPNOTSUPP, to be
  pinned.
- **K24:** an MSTI no VLAN maps to: `br_mst_set_state`'s answer (ENOENT predicted), to be pinned.

## Bug-class candidates

For the user's review; [bug-classes.md](bug-classes.md) is untouched.

- **An always-sent empty container** (B82): a nest opened before knowing whether anything goes in it.
- **C narrowing that wraps or drops silently** (B77, B79, B80, B87): `atoi` or `strtol` stored in a type narrower than
  the input, with a sign test standing in for "set".
