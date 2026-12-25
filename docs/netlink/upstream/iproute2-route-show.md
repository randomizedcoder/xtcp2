# iproute2: `ip route show`, `flush` and `restore` (RS)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-24, while writing goip's route selectors (wave W17, `docs/netlink/ws-breadth-status.md`).

**Code checked:** iproute2 v7.3.0-88-gee771593 and origin/main fetched 2026-12-24 (ip/iproute.c); Linux 7.4-rc4.
**Seen live:** ip 7.3.0 in `unshare -rn` on a 7.3.5 host.

### RSH1: `ip route flush` and `restore` fail on a route that uses a nexthop object

- **Site:** `print_route`'s flush arm copies the dump reply into the RTM_DELROUTE whole, and `restore_handler` sends the
  saved reply. With `net.ipv4.nexthop_compat_mode` at its default of 1, the kernel's reply has RTA_NH_ID and also the
  nexthop's RTA_GATEWAY and RTA_OIF, or RTA_MULTIPATH (`fib_dump_info`, `rt6_fill_node`). The kernel refuses that pair in a
  request (`rtm_to_fib_config`, net/ipv4/fib_frontend.c; `rtm_to_fib6_config`, net/ipv6/route.c).
- **Reproducer:**

  ```
  ip link add d0 type dummy; ip link set d0 up; ip addr add 10.0.0.2/24 dev d0
  ip nexthop add id 1 via 10.0.0.1 dev d0
  ip route add 10.16.0.0/16 nhid 1; ip route add 10.17.0.0/16 dev d0
  ip route flush root 10.16.0.0/14
  ```

- **Expected:** both routes deleted, rc 0.
- **Outcome:** `Failed to send flush request: Invalid argument`, rc 2, and the nhid route stays. The rest of the batch
  is deleted. The same for a group and for IPv6. A blackhole nexthop works, and so does every form with
  `nexthop_compat_mode=0`. `ip route save` then `restore` of such a route gives `Error: Nexthop specification and nexthop
  id are mutually exclusive.`, rc 2.
- **Possible fix:** leave the nexthop's attributes out of the copy when RTA_NH_ID is there.
- **goip:** its dry-run flush writes the same copy as `ip`, so the kernel would refuse it too.
- **Status:** confirmed. The worst of the four: a common setup, and flush stops part way.

### RSH2: `ip route show type N` with N of 32 or more picks another type

- **Site:** `iproute_list_flush_or_save`: `filter.typemask = (1<<type)`. `rtnl_rtntype_a2n` accepts 0 to 255, `1` is an int,
  and a shift of 32 or more is undefined; on x86 it is taken modulo 32.
- **Trigger:** `ip route show type 33`; `ip route flush type 33`.
- **Expected:** nothing, or an error.
- **Outcome:** every unicast route, rc 0, and the flush deletes them. `type 38` is blackhole.
- **goip:** shifts modulo 32.
- **Status:** confirmed. Only an odd argument reaches it.

### RSH3: `ip route show via X` leaves out multipath routes

- **Site:** `filter_nlmsg` compares `filter.rvia` with the main RTA_GATEWAY or RTA_VIA. It does not walk RTA_MULTIPATH, as
  `filter_multipath` does for `dev`.
- **Trigger:** `10.14.0.0/16 nexthop via 10.0.0.1 nexthop via 10.0.1.1`, then `ip route show via 10.0.0.1`. A route over a
  nexthop group does the same.
- **Expected:** the route is listed, as `ip route show dev d0` lists it.
- **Outcome:** it is not. `ip route flush via 10.0.0.1` leaves it too.
- **goip:** leaves it out too.
- **Status:** confirmed for show and flush. It may be meant: ask before calling it a bug.

### RSH4: `ip route show mark X` can't match

- **Site:** `filter_nlmsg` tests RTA_MARK. The kernel puts it in the reply to a lookup only (`rt_fill_info`,
  net/ipv4/route.c), never in a FIB dump, and IPv6 does not send it at all.
- **Trigger:** `ip route show mark 1`.
- **Expected:** an error, or no such selector.
- **Outcome:** always empty for a nonzero mark, rc 0. `mark 0` lists everything.
- **goip:** copies it.
- **Status:** confirmed; minor.
