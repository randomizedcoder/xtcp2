# iproute2 bugs: JSON keys, print formats and two small `ip` faults

**Status (2026-11-11):**

- **Found, not fixed.** These are candidates from the goip parity work: porting `ip`'s print paths to goip, plus scans of every print_* call in the tree. No patch, PR or email exists yet. **Nothing goes to netdev** until the user decides.
- **Source:** the local iproute2 checkout at `v7.3.0-27-ga3c19931`. Line numbers are from it.
- **Evidence:**
  - P2, P3 and P7 were reproduced on 7.2.0 in an unprivileged `unshare -rn`. P4 was reproduced in the parity VM (V047), and P11 by a failed unprivileged dump.
  - For P6, the procfs line that triggers it was seen in `unshare -rn`, but the overflow itself has not been run under ASan.
  - The rest are from reading the source. IOAM needs CAP_NET_ADMIN in the initial user namespace, and CAN XL, vdpa and LWT BPF need a device or a program.
- **Update, same day:** a re-run of the P10 scan while reviewing this doc found 32 more sites in the `print_0xhex` family, plus ipioam6.c:73, and a new bug, P13, in rdma's driver-stat printers. **2026-11-12:** P14, print_proto_down, found from the workbench's linkpd readbacks. P4's origin is now pinned to 837552b4 and P6's `sscanf` to the initial 2004 revision.
- **The decision-log entries:** [goip-parity-next-status.md](../goip-parity-next-status.md), the 2026-11-11 bullets.
- **Related, separate work:**
  - [rta_addattr_l padding](iproute2-rta-addattr-uninit-padding.md): sent 2026-11-03.
  - [lwtunnel encap parsing](iproute2-lwtunnel-encap-parsing.md): PR #2, drafts.
  - [bond partner-state width](iproute2-bond-partner-state-width.md): in 7.3.0 as 0067cbc8.

## Contents

- [Summary](#summary)
- [The bugs](#the-bugs)
- [Proposed series](#proposed-series)
- [Testing](#testing)
- [Not bugs](#not-bugs)
- [Open questions](#open-questions)

## Summary

Ordered by how much each one hurts a user.

| ID | Bug | Command | Where | Since | Evidence | Fix size |
|---|---|---|---|---|---|---|
| P1 | each schema data byte gets its own `""` key | `ip -j ioam schema show` | ip/ipioam6.c:94-97 | 29098125 (2021-08) | read | ~5 lines |
| P2 | `to` and `from` share the key `"name"` | `tc -j filter show … route` | tc/f_route.c:158-162 | 4b6e97b5 (2024-02) | reproduced | 2 lines |
| P3 | `"throttled"` printed twice in one object | `tc -s -j qdisc show … fq` | tc/q_fq.c:531, :558 | d15e2bfc (2019-12) | reproduced | 1 line |
| P4 | exits 0 after any error | `ip link afstats dev nosuch` | ip/iplink.c:1842-1845 | 837552b4 (2017-03) | reproduced (V047) | 2 lines |
| P5 | `headroom` printed with no keyword | `ip route show` (encap bpf) | ip/iproute_lwtunnel.c:837-838 | b15f440e (2016-12) | read | 1 line |
| P6 | a 15-character name overflows `m.name` by one byte | `ip maddr show` (procfs path) | ip/ipmaddr.c:152 | old | read; procfs line seen | 1 line |
| P7 | the keys `"priomap "`, `"weights "` end in a space | `tc -j qdisc show … fq` | tc/q_fq.c:409, :419 | 73a31c94, 567eb4e4 (2023-12) | reproduced | 4 lines |
| P8 | the keys `" pwms"`, `" pwml"`, `" pwmo"` start with a space | `ip -j -d link show` (CAN XL) | ip/iplink_can.c:562, :567, :572 | 24a5a424 (2025-12) | read | 3 lines |
| P9 | the keys `"link "`, `"link_announce "` end in a space | `vdpa -j dev config show` | vdpa/vdpa.c:797, :799 | a311f0c4 (2021-12) | read | 2 lines |
| P10 | forty-three print_* formats don't match their value's width | various | see P10 | various | read | 1 line each |
| P11 | a failed dump leaves `[` open | `ip -j ioam … show` | ip/ipioam6.c:258-261 | 29098125 | reproduced | optional |
| P12 | the geneve options loop trusts a fixed 20-byte stride and dereferences missing members | `ip route show` (encap ip opts) | ip/iproute_lwtunnel.c:617-625 | (blame before posting) | read | hardening |
| P14 | the protodown reason is read as a u8, from a check on the wrong table, with no space before it | `ip link show` | ip/ipaddress.c:904-941 | 6fd53b2a (2020-08) | captured (linkpd ec-004, pw-001) | ~4 lines |
| P13 | driver stats narrowed to `int` in JSON | `rdma -d -j res show …` | rdma/utils.c:833, :850, :867 | 33115275 (2018-05) | read | 3 lines |

## The bugs

### P1 `ip -j ioam schema show` loses the schema data

- **Now:** print_schema prints `print_null(PRINT_ANY, "data", ", data:", NULL)` and then, once per byte, `print_hhu(PRINT_ANY, "", " %02x", data[i])`.
  - A non-NULL key goes to `jsonw_hhu_field`, so each byte becomes a member named `""`.
  - The object is `{"schema":7,"namespace":1,"data":null,"":1,"":2,"":171}`. Every byte has the same key, the values are decimal, and a JSON reader keeps only the last one.
  - The text output is right: `, data: 01 02 ab`.
- **Fix:** make the data a JSON array, as other byte lists in the tree are:

  ```c
  print_string(PRINT_FP, NULL, "%s", ", data:");
  open_json_array(PRINT_JSON, "data");
  for (i = 0; i < len; i++)
          print_hhu(PRINT_ANY, NULL, " %02x", data[i]);
  close_json_array(PRINT_JSON, NULL);
  ```

  The JSON becomes `"data":[1,2,171]`. A hex string (`"data":"0102ab"`) would match the text more closely; see [Open questions](#open-questions).
- **Compatibility:** no reader can use the current output, so changing it breaks nothing.
- **Also in this function:** `memcpy(data, RTA_DATA(attrs[IOAM6_ATTR_SC_DATA]), len)` neither checks that the attribute is present nor bounds `len` against `data[IOAM6_MAX_SCHEMA_DATA_LEN]`. The kernel always sends it and caps it at that size, so this is hardening rather than a bug. It could go in the same patch.

### P2 `tc -j filter show` for `route` loses one realm

- **Now:** route_print_opt prints TCA_ROUTE4_TO and TCA_ROUTE4_FROM both under `"name"`. So `route from 1 to 2` gives `"name":"2","name":"1"`, and a reader keeps `from`.
  - The workbench's tdc corpus shows it too: `tdc/filters/route/c05a`, `a7d2` and `9d0e`.
- **Fix:** use the keywords as keys, `"to"` and `"from"`. The text stays `to %s ` and `from %s `.
- **Compatibility:** a reader of `"name"` today gets `from` when both are set, and `to` when only `to` is. Renaming both is the clean fix. The alternative, keeping `"name"` for one of them, keeps the confusion. The kernel's tdc route tests match the text, not the JSON, so they are unaffected.

### P3 `tc -s -j qdisc show` for `fq` prints `"throttled"` twice

- **Now:** the u32 `throttled_flows` (`" throttled %u)"`, :531) and the u64 `throttled` event count (:558) share the key `"throttled"`.
- **Fix:** rename the first key to `"throttled_flows"`, the kernel's own field name. The text is unchanged.
- **Compatibility:** a reader keeps the last value, the event count, so renaming the first keeps what readers see today.

### P4 `ip link afstats` exits 0 after any error

- **Now:** do_iplink calls `iplink_afstats(argc-1, argv+1)` and returns 0 without looking at its result. So `dev nosuch` prints `Device "nosuch" does not exist.` and exits 0, and so does a failed dump. A script can't tell either case from a device with no AF stats.
- **Fix:** `return iplink_afstats(argc-1, argv+1);`. Check every return path of iplink_afstats for the value it gives, which should be 0 on success and nonzero on each error.
- **Since:** 837552b4 (2017-03) added afstats with `iplink_afstats(argc-1, argv+1); return 0;` from day one.
- **goip:** matches ip's rc 0 today. A fix upstream needs a matching knob in goip.

### P5 `encap bpf … headroom N` prints as a bare number

- **Now:** print_encap_bpf prints headroom with the format `" %u "`, so `ip route show` gives `encap bpf xmit PROG  256`. `ip route add` can't take that back, and a reader can't tell what the number is. The JSON key `"headroom"` is right.
- **Fix:** use the format `"headroom %u "`, which is the keyword parse_encap_bpf takes.
- **Compatibility:** the text changes. Anyone parsing the bare number is parsing something undocumented.

### P6 read_igmp writes one byte past `m.name`

- **Now:** /proc/net/igmp prints each device as `%d\t%-10s:`, so a name of 10 or more characters runs straight into its colon. `sscanf(buf, "%d%s", &m.index, m.name)` then reads the name with the colon. For a 15-character name that is 16 characters plus a NUL, 17 bytes, into `char name[IFNAMSIZ]`.
  - The extra byte is a NUL on the first byte after `name`, which is already 0, so nothing visible changes. But it is a write past the array.
  - 7.2.0 takes this path on every `maddr show`. 7.3.0 takes it only when the RTM_GETMULTICAST dump fails.
  - 5734dc8a fixed the empty name, not this. The `sscanf` itself dates from the initial 2004 revision (aba5acdf).
- **Fix:** bound the conversion and stop at the colon:

  ```c
  sscanf(buf, "%d %15[^: \t]", &m.index, m.name);
  ```

  The strip of a trailing `:` that follows then becomes dead code and can go.
- **Proof before posting:** an ASan build of 7.2.0, run in `unshare -rn` with a dummy named `abcdefghijklmno`.

### P7 fq's `"priomap "` and `"weights "` keys

- **Now:** `open_json_array(PRINT_ANY, "priomap ")` makes the name both the text label and the JSON key, so the key ends in a space. The same holds for `"weights "`.
- **Fix:** split the text label from the JSON key, so the label keeps its space and the key doesn't. q_prio instead passes `"priomap"` and prints each element as `" %d"`, but that would change fq's text spacing.

  ```c
  print_string(PRINT_FP, NULL, "%s", "priomap ");
  open_json_array(PRINT_JSON, "priomap");
  …
  close_json_array(PRINT_JSON, NULL);
  ```

  The same applies to `weights`.
- **Compatibility:** the keys lose their trailing space. A reader would have had to spell the space to find them.

### P8 CAN XL's configured PWM keys

- **Now:** can_print_pwm_opt passes `" pwms"`, `" pwml"` and `" pwmo"` as the key as well as in the text. Its sibling can_print_pwm_const_opt uses `"pwms"` for the key and `" pwms"` for the text. So one `ip -j -d link show` output has `"pwms"` in one `"pwm"` object and `" pwms"` in the other.
- **Fix:** drop the leading space from the three keys.
- **Compatibility:** the code is from 2025-12, with few or no JSON readers yet. This is the cheapest of these to fix now.

### P9 vdpa's `"link "` and `"link_announce "` keys

- **Now:** both keys end in a space.
- **Fix:** use `"link"` and `"link_announce"`.
- **Upstream:** vdpa is a separate tool in the same tree, and its patch can be posted on its own.

### P10 Print formats that don't match their value's width

- **Why nothing warns:** the `format(printf, 4, 0)` attribute is on the `_PRINT_FUNC` expansion in lib/json_print.c only. The declarations callers actually see — include/json_print.h's `_PRINT_FUNC`, whose `static inline print_*` wrappers call `print_color_*` — carry no attribute at all, so call sites get no checking, not even of format syntax. A compile-time check is possible: `format(printf, 4, 5)` on the header's `print_color_*` declarations would make GCC check every call site's format against its value.

- **The first scan found ten sites** in `ip` and `dcb`:

  | Site | Call | Format | Value | Fix |
  |---|---|---|---|---|
  | ip/iproute_lwtunnel.c:802 (encap ip6 `hoplimit`) | print_u64 | `%u` | u8 widened to u64 | print_uint, or `%llu` |
  | ip/iproute_lwtunnel.c:848 (encap xfrm `if_id`) | print_uint | `%lu` | u32 | `%u` |
  | ip/iptuntap.c:413, :416 (`user`, `group`) | print_u64 | `%ld` | long, as u64 | `%llu`, or print_luint with `%lu` |
  | ip/tcp_metrics.c:146, :152 (`rtt`, `rttvar`) | print_u64 | `%lu` | unsigned long, as u64 | `%llu` |
  | dcb/dcb.c:338, :349, :360, :377 (array index) | print_uint | `%zd` | size_t, as unsigned int | `%u` |

- **The same scan, re-run over `print_0xhex`, found 33 more.** `print_color_0xhex` (lib/json_print.c:260) hands its `unsigned long long` value to `color_fprintf`, and every site below passes a u8/u16/u32 value with a 4-byte conversion — structurally identical to the `hoplimit` row above. The JSON path is unaffected (it formats with `%#llx` internally), so these are text output only:

  | Site | Format |
  |---|---|
  | ip/iprule.c:427, :429 (`sport`), :458, :460 (`dport`), :574, :575 (`dscp`) | `%#x` |
  | ip/ipmptcp.c:529 (`token`) | `%08x` |
  | ip/ipmptcp.c:568, :585 | `%#x` |
  | ip/ipmacsec.c:940, :1017 (`ssci`) | `%08x` |
  | tc/f_flow.c:322, :324, :326, :333 | `%.8x`, `%x` |
  | tc/f_fw.c:132, :133, :135 | `%x` |
  | tc/f_route.c:148 (`fh`) | `%08x` |
  | tc/f_u32.c:840, :915 | `%#x` |
  | tc/f_u32.c:1327, :1328 | `%04x` |
  | tc/m_skbmod.c:186 | `%X` |
  | tc/m_gate.c:488, tc/q_taprio.c:604 | `%#x` |
  | tc/tc_class.c:359 (`leaf`) | `%x` |
  | genl/ctrl.c:48, :72, :115, :311, :315 | `%x` |
  | ip/ipioam6.c:73 (`wide`) | `%#018lx` — a u64 value with an `l` modifier, the same ILP32 class as tcp_metrics' `%lu` |

  Fix: add `ll` to each conversion (`%#x` → `%#llx`, `%#018lx` → `%#018llx`, and so on). The values are all 32 bits or less, except `wide`, which is a real u64; the text is unchanged on x86_64 either way.

- **Effect:** on x86_64 each value sits in its own register, so all 43 print the right number. On 32-bit little-endian they still print right, because the low word is read first. On 32-bit big-endian, `hoplimit %u` reads the u64's high word and prints 0, and so does every `%x` in the 0xhex table. Where the conversion is the wider one (`%lu` on `if_id`, `%zd` in dcb), the read extends past the argument and the result is undefined.
- **Fix:** match each format to its value, as in the tables. A later patch could add the compile-time check above, but that is out of scope.

### P11 A failed `ip -j ioam … show` leaves `[` open

- **Now:** `new_json_obj(json)`, and when rtnl_dump_filter fails, `exit(1)` with no delete_json_obj. Stdout holds `[` and nothing else.
- **Assessment:** many show commands in the tree do the same thing on this error, and the exit code says the output is incomplete. List it only. It's not worth a patch unless the tree-wide pattern gets one.

### P12 lwtunnel_print_geneve_opts trusts the kernel's layout

- **Now:** the loop is `while (rem)`, stepping `rem -= data_len + 20`.
  - The 20 is the class (8 aligned bytes), the type (8) and the data's header (4), the layout ip_tun_fill_encap_opts_geneve writes.
  - If a payload doesn't end exactly on a stride, `rem` goes negative and the loop doesn't stop. The next parse_rtattr then finds nothing, and `rta_getattr_be16(tb[LWTUNNEL_IP_OPT_GENEVE_CLASS])` dereferences NULL.
  - A geneve option without its class, type or data crashes the same way, and so do the vxlan and erspan printers when a member is missing.
- **Assessment:** the kernel always sends all three members in that order, so this is robustness against a changed or hostile kernel, not a bug users hit. goip refuses such a payload with `ErrIPEncapOpts` (NX6c).
- **Fix:**
  - loop `while (rem > 0)`;
  - skip or stop on an option missing a member;
  - check the vxlan and erspan members before reading them.
- **Priority:** lowest. Post it only alongside P1 or P5, if at all.

### P13 `rdma -j` narrows driver stats to `int`

- **Now:** print_driver_s64 and print_driver_u64 (rdma/utils.c:850, :867) print int64_t and uint64_t values through `print_int`, whose parameter is `int`. A counter at or above 2^31 prints truncated, possibly negative; 2^32 prints 0. print_driver_u32 (:833) has the same fault: values at or above 2^31 print negative. Only the JSON path is affected; the text path prints with PRIu64/PRId64.
- **Fix:** `print_s64`, `print_u64` and `print_uint`. The keys (`drv_<name>`) and the text are unchanged.
- **Compatibility:** a reader gets wrong numbers today, so the fix breaks nothing.
- **Reach:** `rdma -d -j res show …` on a device whose driver exports RDMA_NLDEV_ATTR_DRIVER_S64/U64 counters (res-qp, res-mr, res-cq and the rest).

### P14 `ip link show` loses protodown reasons 8 to 31

print_proto_down (ip/ipaddress.c:904-941) has three faults, all from 6fd53b2a:

- **The reason is read as a u8.** IFLA_PROTO_DOWN_REASON_VALUE is a u32 bitmask, and the reasons run from 0 to 31. `rta_getattr_u8` reads only the first byte. On little-endian that's reasons 0 to 7, so any of 8 to 31 is dropped, and a mask with only those set prints nothing. On big-endian it's reasons 24 to 31, printed under the names of 0 to 7.
  - **Captured:** in the workbench's linkpd rows ec-004, pw-006 and rn1-004, `ip link set dev m0 protodown_reason 31 on` returns 0. The dump's nest is `0c00 3780 0800 0200 00000080` (VALUE = 0x80000000). ip's readback prints no `protodown_reason`.
- **The check reads the wrong table.** `if (!tb[IFLA_PROTO_DOWN_REASON_VALUE])` tests the link's `tb`, whose index 2 is IFLA_BROADCAST, not `preason`. On a device with a broadcast (or peer) address it passes, and the read goes on. If the nest lacks VALUE, `rta_getattr_u8(NULL)` crashes. The kernel always sends VALUE (rtnl_fill_proto_down), so the crash needs a changed or hostile kernel. A device with no IFLA_BROADCAST (a `none` link such as wireguard, or nlmon) never prints its reasons. (Corrected 2026-11-12: an earlier draft named IFLA_ADDRESS, which is index 1.)
- **No space before the text.** The array opens with `"protodown_reason <"`, so after `brd ff:ff:ff:ff:ff:ff` the text reads `ff:ff:ff:ff:ff:ffprotodown_reason <0>` (linkpd pw-001) when protodown is off. With protodown on, ` protodown on ` comes first, and the line reads `protodown on protodown_reason <0>`. Separately, ` protodown on ` ends in a space and the next field begins with one, so `protodown on  promiscuity` has two (pw-003). That's cosmetic.
- **Fix:**
  - test `preason[IFLA_PROTO_DOWN_REASON_VALUE]`;
  - read it with `rta_getattr_u32`;
  - print `" protodown_reason <"`;
  - drop the trailing space from `" protodown on "`.
- **Compatibility:** the JSON key and array are unchanged. Only reasons that print nothing today will appear. The text gains a space where two words were run together.
- **goip:** it prints ip's text and JSON, faults included, behind a knob to flip if a fix lands.

## Proposed series

Group the patches by subsystem, so each goes to the right reviewer and can land on its own. All are fixes, so they target iproute2 `main`, not `-next`.

| Series | Patches | Subject prefix | Notes |
|---|---|---|---|
| A: tc JSON | P2, P3, P7 (one each) | `tc: route:`, `tc: fq:` | each is a few lines; reproduced; the tdc text matches are unaffected |
| B: ip JSON and text | P1, P5, P8, P12 (one each) | `ip: ioam6:`, `ip: lwtunnel:`, `ip: iplink_can:` | P8 first: recent code, few readers; P12 rides with P5 |
| C: ip faults | P4, P6, P14 (one each) | `ip: iplink:`, `ip: ipmaddr:`, `ip: ipaddress:` | P6 needs the ASan proof |
| D: separate tools | P9, P13 | `vdpa:`, `rdma:` | each tool gets its own patch |
| E: formats | P10 | one per tool, or one patch for the 0xhex family | lowest priority; the fixes are mechanical |

Each patch gets a `Fixes:` tag for the commit in the summary table.

**Suggested order:** C (memory safety and rc), then A and B (JSON readers lose data), then D and E.

## Testing

Each fix gets the following, in a fork branch like [randomizedcoder/iproute2](https://github.com/randomizedcoder/iproute2):

| Patch | Test | Expected after the fix |
|---|---|---|
| P1 | `ip ioam schema add 7 "\x01\x02\xab"`, then `ip -j ioam schema show` (root, in a VM) | `"data":[1,2,171]`, no `""` key; the text is unchanged |
| P2 | `tc filter add … route from 1 to 2 flowid 1:10`, then `tc -j filter show` | `"to":"2","from":"1"`; a strict duplicate-key parser accepts it |
| P3 | fq qdisc, `tc -s -j qdisc show` | `"throttled_flows"` and `"throttled"`, each once |
| P4 | `ip link afstats dev nosuch; echo $?` | nonzero |
| P4 (negative) | `ip link afstats dev lo; echo $?` | 0 |
| P5 | a route with `encap bpf xmit obj … headroom 256`, then `ip route show` | `headroom 256`, and the printed line round-trips through `ip route add` |
| P6 | ASan build, dummy `abcdefghijklmno`, igmp join, `ip maddr show` on the procfs path | ASan reports the write past `name` before the fix and nothing after it; the name prints without its colon |
| P6 (boundary) | names of 9, 10 and 15 characters | each prints whole, with no colon |
| P7 | fq with `priomap` and `weights`, `tc -j qdisc show` | keys `"priomap"` and `"weights"`; the text is unchanged |
| P8 | a vcan or CAN XL device, if any is available; else a unit test of the print function | keys `"pwms"`, `"pwml"`, `"pwmo"` |
| P9 | a vdpa sim device (`vdpa_sim_net`) | keys `"link"`, `"link_announce"` |
| P10 | before and after the fix, on a 32-bit big-endian target (e.g. qemu-ppc): `ip route show` with an encap ip6 route, `tc filter show` with an `fw` filter | the hoplimit and the fw mark print 0 before and their values after; on x86-64 and `-m32` (little-endian) the text is the same before and after |
| P12 | a crafted or truncated geneve options payload (unit test, or a patched kernel that omits a member) | no crash; the loop stops, and what printed so far is complete |
| P14 | `ip link set dev d0 protodown_reason 9 on`, then `ip link show` and `ip -j link show`; the same with reason 0 and protodown off | `protodown_reason <9>` and `["9"]`; ` protodown_reason <0>` with its leading space |
| P13 | `rdma -d res show` and `rdma -d -j res show` on a device with 64-bit driver counters | the JSON values match the text after the fix |

- **A strict check for every patch:** run the `-j` output through a parser that rejects duplicate keys and keys with whitespace at either end, such as this workbench's `jsonscan.py`.
- **goip:** each change in output needs a matching knob in goip, as with the 7.3.0 changes (NX4), once the fix is in a release that goip targets.

## Not bugs

- ipnetns prints `"name"` twice, but only one of the two paths runs for a given entry.
- genl/ctrl has signed and unsigned `min_value` and `max_value`; only one of each pair prints.
- ioam6 returns early after `freq`, but that can't trigger, since the kernel sends DST whenever the mode needs it.
- RPL's `segs` count is checked against the length by rpl_validate_srh.
- Multi-word keys are deliberate and old, and renaming them would break readers:
  - tipc link's `"rx packets"` and the like;
  - rdma's `"supported optional-counters"`;
  - the VF `"node guid"` and `"port guid"`;
  - tc's `"total acts"`.
- The ioam monitor's print_trace uses bare printf, but the monitor has no JSON output.
- A scan for functions that return between open_json_* and close_json_* found only fatal error paths and false positives.

## Open questions

- **P1's JSON shape:** an array of numbers (`[1,2,171]`, like other byte lists) or a hex string (`"0102ab"`, like the text)?
- **P2's keys:** rename both to `"to"` and `"from"`, or keep `"name"` for one?
- **P10's split:** all 43 sites in one series, or the 0xhex family (text output only, JSON unaffected) as its own patch?
- **Posting:** one cover letter for series A–E, or each series on its own? The padding patch is still waiting on review.
