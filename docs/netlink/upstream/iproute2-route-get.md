# iproute2: `ip route get` (L1-L11)

**Status:** recorded only. **Not submitted to netdev**: nothing here has been sent anywhere.

**Found:** 2026-12-13, in workbench breadth wave W10 (`docs/netlink/ws-breadth-status.md`, "Workbench breadth"),
by running [bug-classes.md](bug-classes.md) over `iproute_get` before the `routegetx` rows were captured.

**Code checked:** iproute2 v7.2.0 (ip/iproute.c `iproute_get`, :2042-2293; ip/iplink_vrf.c; lib/rt_names.c;
lib/utils.c; lib/inet_proto.c), and linux v7.4-rc4 for the kernel's side. **Seen live:** workbench kernel 7.3.1,
ip 7.2.0. Rows are under `pkg/xtcpnl/testdata/7_3_1/ws/routegetx/`; the older `routeget4` and `routeget6` rows
are under `pkg/xtcpnl/testdata/7_3_0/ws/` (kernel 7.3.0, ip 7.2.0). Each `routegetx` row's pre step adds `d0`
(192.0.2.10/24, 2001:db8:1::10/64, default routes via .1 and ::1) and a vrf `red` (table 10) enslaving `d1`
(203.0.113.10/24).

**Pcap evidence:** the requests each `routegetx` row sent, in order, are pinned as text by
`pkg/xtcpnl/xtcpnl_ws_routegetx_test.go` (TestWsRoutegetxCorpus): `link NAME` is a GETLINK by name, `link #NAME`
one by index (print_route naming the reply's device), `route FAMILY tos=T ...` a GETROUTE with its attributes in
the order sent (`31=` is RTA_FLOWLABEL). Those pins are quoted below rather than decoding the pcaps again.

The ids L1-L11 are this doc's own; they are the ids the plan, the row descriptions and goip's comments use.

## Still present in the latest code

`iproute_get` is unchanged from v7.2.0 at the local checkout's HEAD (`69369c5c`, v7.3.0-128, the
iproute2-next branch): `git diff v7.2.0 HEAD -- ip/iproute.c` touches usage text, a variable rename, rtt/rttvar
range checks and the encap `addraw_l` limit, none of them in `iproute_get`, which moved down 5 lines (:2047 at
HEAD). The GitHub mirror's log for ip/iproute.c (`gh api repos/iproute2/iproute2/commits?path=ip/iproute.c`,
main at `a6af1156`, 2026-12-08) ends at `503857946e13` "ip route: use the request size as the limit when adding
encap" (2026-11-10), which HEAD contains. For the helpers: ip/iplink_vrf.c's last commit is `c37d21944bca` (2023,
SPDX); lib/inet_proto.c's is `9e7e786ae49a` (2023, SPDX); lib/rt_names.c's is `22f67c8b7332` (2026-11-27, the
table bound, R1), which does not touch `rtnl_dsfield_a2n`; lib/utils.c's is `552d9842b1f4` (2026-11-09), and the
commits since v7.2.0 leave `get_u32`, `get_u64` and `get_unsigned` as they were (shifted up 7 lines). Every lead
below is present at HEAD and on the mirror's main.

## Corrections to the plan

Checked against `git show v7.2.0:...`, the plan was wrong in these places; the sections below use the corrected
text.

- **L1:** the reply is not edited after it is freed. The edits (:2257-2273) land in the reply while it is live;
  the reply is then freed (:2278) with the edits in it, and the request, which nothing edited, is sent again
  (:2279). No use-after-free; the defect is that the edits go to the wrong buffer.
- **L4:** ip-route(8) documents it: `connected` relooks up "if no source address (option from) was given"
  (man/man8/ip-route.8.in:1374-1379). Dropped as a bug.
- **L7:** the vrf check's failure is ip/iplink_vrf.c:195-196 (`rtnl_talk_suppress_rtnl_errmsg(...) < 0` returns
  0); :194 is a blank line. `name_is_vrf` starts at :170.
- **L8:** flowlabel is not the only `strcmp` keyword: `tos` (:2067), `dev` (:2097) and `as` (:2118) are exact too.
  It is the only long keyword with no prefix form.
- **L9:** the `strtoul` in `rtnl_dsfield_a2n` is lib/rt_names.c:671 (:668 is the name-table loop's return).
  lib/utils.c:359 is `get_u32`'s range check (its `strtoul` is :348) and :334 is `get_u64`'s overflow check.
- **L10:** the IPv4 refusal is the generic strict-parse `Unsupported attribute` (lib/nlattr.c:552; there is no
  RTA_FLOWLABEL in `rtm_ipv4_policy`, net/ipv4/fib_frontend.c:687), not ipv4's own "Unsupported attribute in route
  get request" (net/ipv4/route.c:3332), which is never reached.
- **L11:** `p_proto` is returned at lib/inet_proto.c:59-61 (and from the cache at :49-50); :56 is `if (pe)`.

### L1: `connected` resends the unchanged request

- **Site:** iproute.c:2229-2281. With `connected` and no `from`, ip prints the first reply (:2234), parses its
  attributes into `tb` (:2255), and rewrites them in the reply: RTA_PREFSRC becomes RTA_SRC with
  `rtm_src_len` set (:2257-2259), RTA_OIF, RTA_GATEWAY, RTA_VIA and RTA_IIF become type 0 (:2266-2273). It then
  resets the request's flags and type (:2274-2275), frees the reply (:2278) and sends `req` again (:2279). Nothing
  wrote to `req`, so the second lookup is the first.
- **Class:** C9 (an option that does nothing) and C11 (the request bytes are not the ones the code builds).
- **Regressed in:** `86bf43c7c2fd` "lib/libnetlink: update rtnl_talk to support malloc buff at run time" (Hangbin
  Liu, 2017-10-26; first in v4.16.0, `git describe --contains` = `v4.16.0~165`; the same id and subject on the
  GitHub mirror). Before it, `rtnl_talk(&rth, &req.n, &req.n, sizeof(req))` wrote the reply into `req`, so the
  in-place edits turned the reply into the second request: that is what :2274-2275 reset the header for. The
  commit gave the reply its own buffer and moved the edits to it (`NLMSG_DATA(answer)`), leaving `req` untouched.
- **Still present:** yes, unchanged at HEAD (:2234-2286) and on the mirror's main.
- **Reproducer:** `ip route get 192.0.2.5 connected` with a route whose reply carries a preferred source.
- **Pinning row:** `routegetx/connected`. ip.out:

  ```
  192.0.2.5 dev d0 src 192.0.2.10 uid 0
      cache
  192.0.2.5 dev d0 src 192.0.2.10 uid 0
      cache
  ```

  rc 0. The pcap pin: `route 2 tos=0x0 dst | link #d0 | route 2 tos=0x0 dst`: two identical RTM_GETROUTE, the
  second with no RTA_SRC.
- **Expected:** the second lookup sends RTA_SRC 192.0.2.10 (`rtm_src_len` 32) and prints that route, as
  `routegetx/connected-from` shows it would: `192.0.2.5 from 192.0.2.10 dev d0 uid 0`.
- **Actual:** the same route printed twice; no connected lookup happens. Under policy routing (the case the man
  page names) the answer can be wrong, not just repeated.
- **Fix sketch:** build the second request from the reply rather than editing the reply:

  ```c
  if (tb[RTA_PREFSRC]) {
          addattr_l(&req.n, sizeof(req), RTA_SRC,
                    RTA_DATA(tb[RTA_PREFSRC]), RTA_PAYLOAD(tb[RTA_PREFSRC]));
          req.r.rtm_src_len = 8 * RTA_PAYLOAD(tb[RTA_PREFSRC]);
  } else if (!tb[RTA_SRC]) { ... }
  ```

  and drop the type-0 edits, which only made sense while the reply was the request (`req` never carries the
  reply's gateway or via; its RTA_OIF/RTA_IIF are the user's).
- **goip:** refuses `connected` by name (internal/goip/route_get.go:81-95): there is no second lookup to copy.
- **Status:** confirmed.

### L2: the route is printed before `connected` can fail

- **Site:** iproute.c:2234 prints the first reply; the checks that can still fail come after it: "Not a route?"
  (:2241-2246) and "Failed to connect the route" (:2260-2265), both `return -1`, exit 1.
- **Class:** C13 (output before the operation succeeds), C8 (a printed route and a failing status).
- **Still present:** yes, unchanged at HEAD (:2239-2270).
- **Reachability:** "Not a route?" cannot print: `rtnl_talk` returns < 0 for an NLMSG_ERROR, so a reply that gets
  here is the RTM_NEWROUTE the kernel answers a GETROUTE with (C10, an unreachable message). "Failed to connect"
  needs a reply with neither RTA_PREFSRC nor RTA_SRC. IPv4 puts RTA_PREFSRC only for an output route whose
  source differs from RTA_SRC (net/ipv4/route.c:3045-3048); IPv6 only when `ip6_route_get_saddr` finds a source or
  the route has a prefsrc (net/ipv6/route.c:5883-5893). An input lookup (`iif`, which with no `from` is not
  skipped by `!from_ok`) or an IPv6 lookup with no usable source address would reach it.
- **Reproducer:** none run. A candidate: `ip -6 route get 2001:db8:9::1 connected` over a device route in a
  namespace with no global IPv6 address.
- **Pinning row:** none (source only).
- **Expected:** a failed `connected` prints nothing on stdout, or prints and exits 0.
- **Actual (read):** the first route on stdout, `Failed to connect the route` on stderr, rc 1. Under `-j` the
  first route is a complete JSON array, then rc 1.
- **Fix sketch:** move the `print_route` at :2234 below the checks, or drop it (the connected route is the answer).
- **Status:** lead (source only; no row reaches the failure).

### L3: `-j ... connected` closes the JSON array, then prints text

- **Site:** iproute.c:2227 opens the JSON array (`new_json_obj(json)`); the first `print_route` (:2234) writes an
  element; :2277 `delete_json_obj()` closes the array before the second lookup; the second `print_route` (:2283)
  runs with no JSON writer, so it prints text. Added with `-j` support in `a0a639d9` "ip route: get: print JSON
  output when -j is given" (2019-03-18, v5.0.0).
- **Class:** C5 (text mixed into JSON), C6 (the JSON is closed on a path that keeps printing).
- **Still present:** yes, unchanged at HEAD (:2232, :2282, :2288).
- **Reproducer:** `ip -j route get 192.0.2.5 connected`.
- **Pinning row:** `routegetx/connected-json`. ip.out:

  ```
  [{"dst":"192.0.2.5","dev":"d0","prefsrc":"192.0.2.10","flags":[],"uid":0,"cache":[]}]
  192.0.2.5 dev d0 src 192.0.2.10 uid 0
      cache
  ```

  rc 0. The pcap pin is L1's: `route 2 tos=0x0 dst | link #d0 | route 2 tos=0x0 dst`.
- **Expected:** one JSON document (both routes in the array, or only the connected one).
- **Actual:** a JSON array followed by a text route; a JSON parser fails on the second line.
- **Fix sketch:** remove the `delete_json_obj()` at :2277; the one at :2290 closes the array after both prints.
  If L2's fix drops the first print, the array holds the connected route alone.
- **Status:** confirmed.

### L4: `connected` with `from` does one lookup

- **Site:** iproute.c:2229, `if (connected && !from_ok)`.
- **Class:** C9 (a keyword ignored).
- **Still present:** yes (:2234 at HEAD).
- **Reproducer:** `ip route get 192.0.2.5 from 192.0.2.10 connected`.
- **Pinning row:** `routegetx/connected-from`. ip.out: `192.0.2.5 from 192.0.2.10 dev d0 uid 0` / `cache`, rc 0;
  the pcap pin: `route 2 tos=0x0 dst src | link #d0`, one lookup.
- **Expected and actual:** ip-route(8) (man/man8/ip-route.8.in:1374-1379) says `connected` relooks up "if no
  source address (option from) was given", so one lookup is the documented behaviour.
- **Status:** dropped (documented). The row stays as a parity pin, and as L1's evidence of what a real connected
  lookup prints.

### L5: invarg messages end in `\n`, so stderr gets a blank line

- **Site:** `invarg` prints `Error: argument "%s" is wrong: %s\n` (lib/utils.c:822-826), so a message ending in
  `\n` adds an empty line. In `iproute_get`: `"TOS value is invalid\n"` (:2073), `"Invalid VRF\n"` (:2107),
  `"invalid UID\n"` (:2114), `"invalid sport\n"` (:2134), `"invalid dport\n"` (:2141),
  `"Invalid \"ipproto\" value\n"` (:2149). `"invalid mark value"` (:2095) and `"invalid flowlabel"` (:2157) have
  none.
- **Class:** C10 (a stray `\n`; the siblings disagree).
- **Still present:** yes, the same strings at HEAD (:2078-2162).
- **Reproducer:** `ip -4 route get 192.0.2.1 dport 65536`; `ip -6 route get 2001:db8:1::1 flowlabel 0x100000000`.
- **Pinning rows:** `routeget4/ng-002` (`dport 65536`) and `routeget4/ng-005` (`ipproto nosuch`) print the blank
  line; `routeget6/ng-004` (`flowlabel 0x100000000`) does not. ip.err, with `$` at each line end:

  ```
  routeget4/ng-002:  Error: argument "65536" is wrong: invalid dport$
                     $
  routeget4/ng-005:  Error: argument "nosuch" is wrong: Invalid "ipproto" value$
                     $
  routeget6/ng-004:  Error: argument "0x100000000" is wrong: invalid flowlabel$
  ```

  `routeget4/ng-001` (`mark 4294967296`) has no blank line either; `routegetx/vrf-nosuch` shows the vrf one. All
  exit 255.
- **Expected:** one line per error, as `mark` and `flowlabel` print.
- **Actual:** six of the eight messages print a second, empty line.
- **Fix sketch:** drop the trailing `\n` from the six strings (the same fix as mptcp #6).
- **goip:** prints the same bytes (route_get.go:208 keeps `"Invalid VRF\n"`).
- **Extended in W11:** the same stray `\n` in `ip address` (`"metric" value is invalid\n`) and about twenty
  `ip link` sites, AW8 in [iproute2-link-addr-write.md](iproute2-link-addr-write.md#aw8-invarg-messages-end-in-n-and-master-nosuch-says-device-does-not-exist).
- **Status:** confirmed.

### L6: whichever of vrf, oif or dev comes last wins

- **Site:** iproute.c:2096-2099 (`oif`, `dev`) and :2104-2108 (`vrf`) all assign `odev`; nothing refuses a
  second one.
- **Class:** C9 (no duparg; a later word silently overrides).
- **Still present:** yes (:2101-2113 at HEAD).
- **Reproducer:** `ip route get 192.0.2.5 vrf red oif d0`.
- **Pinning row:** `routegetx/vrf-then-oif`. ip.out: `192.0.2.5 dev d0 src 192.0.2.10 uid 0` / `cache`, rc 0. The
  pcap pin: `link red | link d0 | route 2 tos=0x0 dst oif=d0`: the vrf is checked (GETLINK red), then dropped;
  the lookup goes out on d0, in the main table.
- **Expected:** `duparg2` for the second device word (as `ip route add` does for a second destination,
  iproute.c:1570), or the vrf kept.
- **Actual:** the vrf is validated, then discarded with no message.
- **Fix sketch:** `if (odev) duparg2("oif", *argv);` in both arms.
- **Status:** confirmed.

### L7: a missing VRF reads "Invalid VRF", and its GETLINK precedes the destination check

- **Site:** iproute.c:2106 calls `name_is_vrf` inside the argument loop; ip/iplink_vrf.c:195-196 returns 0 for
  any failed GETLINK, so ENODEV and "not a vrf" give the same `Invalid VRF` (:2107). The loop runs before the
  `need at least a destination address` check (:2191-2194), so the GETLINK goes out even when the command is
  missing its destination.
- **Class:** C10 (the message names the wrong problem) and C9 (validation order).
- **Still present:** yes (iproute.c:2111-2112, :2196-2199 at HEAD; iplink_vrf.c unchanged since 2023).
- **Reproducer:** `ip route get 203.0.113.5 vrf nosuch`; `ip route get vrf red`.
- **Pinning rows:** `routegetx/vrf-nosuch`: ip.err `Error: argument "nosuch" is wrong: Invalid VRF` and a blank
  line (L5), rc 255; pcap pin `link nosuch`. `routegetx/vrf-nodst`: ip.err `need at least a destination address`,
  rc 1; pcap pin `link red`. For contrast, `oif nosuch` (`routeget4/ng-006`) prints `Cannot find device "nosuch"`,
  rc 1.
- **Expected:** a missing device reads `Cannot find device "nosuch"` like `oif`; a command without a destination
  is refused before anything is sent.
- **Actual:** `Invalid VRF` (rc 255) for a device that does not exist, and a GETLINK sent for a command ip then
  refuses.
- **Fix sketch:** keep the name in the loop and check it after the destination test, next to the `odev` lookup
  (:2205); have `name_is_vrf` tell ENODEV from "not a vrf" (or call `ll_name_to_index` first and `nodev()` on 0).
- **Status:** confirmed.

### L8: `flowlabel` takes no abbreviation, so `fl` is a destination

- **Site:** iproute.c:2152, `strcmp(*argv, "flowlabel")`, added in `35ae138e` "ip: route: Add IPv6 flow label
  support" (2024-12-30, v6.14.0). The other long keywords use `matches()` (from :2075, iif :2089, mark :2092,
  ipproto :2143, ...), so an abbreviated `fl` falls to the final `else` (:2160) and `get_prefix` reads it as the
  destination.
- **Class:** C9 (`matches()` against `strcmp` dispatch).
- **Still present:** yes (:2157 at HEAD).
- **Reproducer:** `ip -6 route get fl 5`.
- **Pinning row:** `routegetx/fl-abbrev`. ip.err `Error: inet6 prefix is expected rather than "fl".`, rc 1; the pcap
  pin is empty (nothing sent).
- **Expected:** `fl 5` is `flowlabel 5`, as `ip route get 2001:db8::1 ipp 6` is `ipproto 6`; or at least a message
  naming the keyword.
- **Actual:** a prefix error about `fl`. Prefixes must also not shadow: `f` is `from`, `fl` is free.
- **Fix sketch:** `matches(*argv, "flowlabel") == 0`.
- **goip:** keeps the exact match (`{keyword: "flowlabel", arm: routeGetArmFlowlabel}`, no `prefix`).
- **Status:** confirmed.

### L9: numbers accept a sign: `tos -FFFFFFFFFFFFFFFF` sends tos 1

- **Site:** `rtnl_dsfield_a2n` (lib/rt_names.c:646) falls back to `strtoul(arg, &end, 16)` (:671) and checks only
  `res > 255` (:672). `strtoul` accepts a leading `-` and negates modulo 2^64, so `-FFFFFFFFFFFFFFFF` is 1. The
  generic parsers share it: `get_u32` (lib/utils.c:341, `strtoul` at :348, range check :359), `get_u64` (:319,
  overflow check :334) and `get_unsigned` (:197) all take `-N` that wraps into range (`mark -18446744073709551615`
  is mark 1, read from the code).
- **Class:** C9 (no validation of the sign).
- **Still present:** yes (rt_names.c:671 at HEAD; utils.c `get_u32` :334-357 at HEAD, unchanged).
- **Reproducer:** `ip route get 192.0.2.1 tos -FFFFFFFFFFFFFFFF`.
- **Pinning row:** `routegetx/tos-negative`. ip.out `192.0.2.1 dev d0 src 192.0.2.10 uid 0` / `cache`, rc 0; the
  pcap pin `route 2 tos=0x1 dst | link #d0`: the request carries tos 1.
- **Expected:** refused, `Error: argument "-FFFFFFFFFFFFFFFF" is wrong: TOS value is invalid`.
- **Actual:** accepted as tos 1.
- **Fix sketch:** refuse a leading `-` (after whitespace) in `rtnl_dsfield_a2n` and in `get_u*`/`get_unsigned`
  before calling `strtoul`; the same class as the bridge write path's signed unsigned numbers
  ([iproute2-bridge-write.md](iproute2-bridge-write.md)).
- **Status:** confirmed.

### L10: `flowlabel` has no family or 20-bit check

- **Site:** iproute.c:2152-2159 parses any u32 with `get_be32` and adds RTA_FLOWLABEL whatever the family. ip-route(8)
  calls it "ipv6 flow label" (:1382-1383), and the field is 20 bits.
- **Class:** C9 (no validation; the kernel refuses what ip could).
- **Still present:** yes (:2157-2164 at HEAD).
- **Reproducer:** `ip -4 route get 192.0.2.1 flowlabel 0x12345`; `ip -6 route get 2001:db8:1::1 flowlabel 0x100000`.
- **Pinning rows:** `routegetx/fl-v4`: ip.err `Error: Unsupported attribute.`, rc 2; pcap pin
  `route 2 tos=0x0 dst 31=00012345`. `routegetx/fl-21bit`: ip.err `Error: Invalid flow label.`, rc 2; pcap pin
  `route 10 tos=0x0 dst 31=00100000`. The kernel refuses both: IPv4 in the strict parse (lib/nlattr.c:548-553, no
  RTA_FLOWLABEL in `rtm_ipv4_policy`), IPv6 against `IPV6_FLOWLABEL_MASK` (net/ipv6/route.c:6217-6221).
- **Expected:** ip refuses both before sending, exit 255 like its other invargs, with a message naming the
  keyword; the IPv4 one says flowlabel is IPv6 only.
- **Actual:** both are sent; the kernel's extack is all the user sees, and `Unsupported attribute` does not say
  which.
- **Fix sketch:** after the loop, `if (flowlabel_set && req.r.rtm_family != AF_INET6) invarg(...)`; in the arm,
  `get_u32` then `if (v & ~0xfffff) invarg("invalid flowlabel", *argv);` and `htonl`.
- **goip:** sends the same bytes (route_get.go:244-249), so the kernel's refusal is the parity.
- **Status:** confirmed.

### L11: `ipproto` truncates an int protocol into a u8

- **Site:** `inet_proto_a2n` returns `int`: a number through `get_u8` (lib/inet_proto.c:52-53), else
  `getprotobyname`'s `p_proto` (:59-61), or the cached `icache` (:49-50). iproute.c:2151 sends it with
  `addattr8`, so a `p_proto` above 255 is cut to its low byte. The kernel's policy for RTA_IP_PROTO is `NLA_U8`
  (net/ipv4/fib_frontend.c:704, net/ipv6/route.c:5149), so it cannot notice.
- **Class:** C1 (a value narrowed to the attribute's width).
- **Still present:** yes (inet_proto.c unchanged since 2023; :2156 at HEAD).
- **Reproducer:** needs a protocols database entry above 255, e.g. `foo 300 FOO` in /etc/protocols, then
  `ip route get 192.0.2.1 ipproto foo`, which would send RTA_IP_PROTO 44 (ipv6-frag).
- **Pinning row:** none (source only). The stock /etc/protocols on the workbench has no number above 255;
  `routeget4/ng-003` (`ipproto 255`) and `ng-004` (`ipproto ipv6-icmp`) pin the in-range paths.
- **Expected:** a protocol number above 255 is refused.
- **Actual (read):** sent truncated, rc 0.
- **Fix sketch:** in `iproute_get`, `if (ipproto < 0 || ipproto > 255) invarg(...)`; or make `inet_proto_a2n`
  refuse `p_proto > 255`.
- **Status:** lead (source only; IANA numbers stop at 255, so only a local protocols file reaches it).
