# iproute2: `ip mroute` and `ip mrule` (MR, MU)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-09, in workbench breadth wave W2 (`docs/netlink/coverage-status.md`, "Workbench breadth"),
the first captures of these objects (there were none before).

**Code checked:** iproute2 v7.3.0-63-gd7e038f9 (ip/ipmroute.c, ip/iprule.c, lib/utils.c), linux v7.4-rc4.
**Seen live:** workbench kernel 7.3.1, ip 7.2.0.

**Setup:** a python holder in the row's namespace takes MRT_INIT (MRT6_INIT for IPv6), optionally after
MRT_TABLE, adds a VIF per dummy device and static MFC entries (MRT_ADD_MFC), then sleeps past the row
(tools/nlcapgen/matrix_mroute.go, `mrtHolder`). Rows are under `pkg/xtcpnl/testdata/7_3_1/ws/{mroute,mrule}/`.
The kernel defect is in `kernel-ipmr-rule-selectors-ignored.md` (MU2).

## mroute (ip/ipmroute.c)

### MR1: IPv4 shows table 253 only, and IPv6 shows every table

- **Site:** `mroute_list` (ipmroute.c:242-250) sets `filter.tb = RT_TABLE_DEFAULT` for IPv4 "for backward
  compatibility", but leaves IPv6's filter at 0.
- **Trigger:** a holder with MRT_TABLE 100 and two MFC entries, then `ip mroute show`; the same for IPv6, then
  `ip -6 mroute show`.
- **Outcome:** IPv4 prints nothing, rc 0. IPv6 prints the entry with `Table: 100`. The same command shows
  different table sets per family.
- **Pinning rows:** `mroute/table-n-default`, `mroute/table-n-6`; `mroute/table-n` shows the IPv4 entry with
  `table 100`.
- **goip:** to match ip (parity).
- **Status:** confirmed.

### MR4: JSON calls the entry's age `expires`

- **Site:** ipmroute.c:199. RTA_EXPIRES holds the time since the entry was last used (an age), and text prints
  it as `Age 0.18`.
- **Outcome:** `ip -j -s mroute show` prints `"expires":0.19` for the same value.
- **Pinning row:** `mroute/json-stats` (and `mroute/show-stats` for the text). Both values change every run,
  so the two-boot comparison masks them.
- **goip:** prints the same key (parity).
- **Status:** confirmed. Cross-referenced from `iproute2-print-json-bugs.md`.

### MR5: `-f link mroute show` exits 0 and sends nothing

- **Site:** ipmroute.c:248 (`/* family does not have multicast routing */ return 0;`).
- **Outcome:** rc 0, no output, no request. Any other unsupported family behaves the same, and nothing tells
  the user the family was ignored.
- **Pinning row:** `mroute/err-family`.
- **Status:** confirmed.

### MR6: the `from` and `to` invarg messages can never print

- **Site:** ipmroute.c `mroute_list`: `if (get_prefix(&filter.msrc, *argv, preferred_family))
  invarg("from value is invalid\n", *argv);` and the same for `to`. `get_prefix` (lib/utils.c:779-795) never
  returns non-zero: on failure it prints its own message and calls `exit(1)`.
- **Outcome:** `ip mroute show from foo` prints `Error: any valid prefix is expected rather than "foo".` and
  exits 1, not ip's intended message or invarg's 255.
- **Pinning rows:** `mroute/err-from`, `mroute/err-to`.
- **goip:** to match ip.
- **Status:** confirmed. New in W2 (the same pattern as fou's FO5).

### MR2, MR3: unchecked lengths in the reply walk (leads)

- **MR2:** ipmroute.c:145-167 walks RTA_MULTIPATH with `RTNH_NEXT` and no check that `rtnh_len` is non-zero, so
  a reply with `rtnh_len` 0 would loop forever.
- **MR3:** ipmroute.c:179 reads RTA_MFC_STATS as `struct rta_mfc_stats` with no length check.
- **Status:** leads, confirmed by reading v7.3.0-63: MR2's loop has `len < sizeof(*nh)` and `rtnh_len > len`
  breaks but no zero check, so `len -= 0; nh = RTNH_NEXT(nh)` never advances. A kernel never sends either, so
  there is no workbench row.
- **goip:** decodes the reply before printing (WalkRouteNextHops refuses `rtnh_len` < 8, DeserializeRtaMfcStats
  refuses fewer than 24 bytes) and ends the dump, "Dump terminated", rc 1. Pinned by
  `internal/goip/obj_mroute_test.go` TestMrouteReplyWalk (rtnh_len 0 alone and after a good hop, a 8- and
  23-byte RTA_MFC_STATS). One divergence on malformed input: a `rtnh_len` past the attribute ends ip's walk
  with the line printed, and ends goip's dump.

## mrule (ip/iprule.c with RTNL_FAMILY_IPMR)

### MU1: `from` and `to` are always refused, as `???`

- **Site:** iprule.c:954,1002 call `get_prefix(&dst, *argv, preferred_family)` with family RTNL_FAMILY_IPMR (128).
  `get_prefix` fails for a family it does not know and prints `family_name_verbose(family)`, which is `???`
  for 128 (lib/utils.c:645).
- **Trigger:** `ip mrule add from 10.0.0.0/8 table 10`; `ip mrule add to 239.0.0.0/8 table 10`.
- **Outcome:** `Error: ??? prefix is expected rather than "10.0.0.0/8".`, rc 1, nothing sent.
- **Pinning rows:** `mrule/err-from`, `mrule/err-to`.
- **goip:** to match ip.
- **Status:** confirmed. The kernel would ignore the prefix anyway (MU2).

### MU3: mrule's help and errors say `ip rule`

- **Site:** iprule.c:40-61 (usage) and :1255 (`Command "%s" is unknown, try "ip rule help".`), shared with
  `ip rule`.
- **Outcome:** `ip mrule help` prints `Usage: ip rule { add | del } SELECTOR ACTION ...`, rc 255. It offers
  selectors (`from`, `to`, `tos`) that mrule can't use or that the kernel ignores.
- **Pinning row:** `mrule/help`.
- **Status:** confirmed.

### Note: pref 4294967295 sorts after the default rule

`ip mrule add table 10 pref 4294967295` is accepted, and the dump lists it after `32767`. That is consistent with
`ip rule`, and not a bug. Pinned by `mrule/pref-max`.
