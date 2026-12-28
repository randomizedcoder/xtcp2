# iproute2: `ip -batch`, `ip -n`, and the `ip netns` and `ip vrf` reads (BT)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-27, in goip wave W21 (`-batch`, `-n`, `netns list/identify/pids/monitor`, `vrf identify/pids`).

**Code checked:** iproute2 v7.3.0, and origin/main at `dd6815bf` (2026-12-22) for each entry marked "still present".

**Seen live:** ip 7.3.0 on Linux 7.3.5, in `unshare -Urnm` with a tmpfs on `/run`.

**How the leaks were found:** 53 read forms were run alone and as a batch of one, then in all 2,809 ordered pairs, each
pair compared with its two lines run alone. After `ntable` (live timers) and `xfrm list` (X21 below) were
set aside, BT1, BT2 and BT3 were left. `stats` was first set aside too, for its live counters. goip next to ip on the
same pairs then showed BT15. BT12 to BT14 came from reading each static and each `exit` in the source.

Already recorded elsewhere, and only linked here:

- `ip xfrm state|policy list` ends a batch with status 0: X21 in [iproute2-xfrm-print-paths.md](iproute2-xfrm-print-paths.md).
- `ip neigh add` and siblings end a `-force` batch: NB4 in [iproute2-neigh-nexthop-write.md](iproute2-neigh-nexthop-write.md).
- `ip link set … link-netns nosuch` names the wrong word, `"(null)"`: LW4 in
  [iproute2-link-addr-write.md](iproute2-link-addr-write.md).

### BT1: `addr show dev X` prints no addresses after a `link` line

- **Site:** ip/ipaddress.c `ipaddr_list_link` sets the file-scope `do_link = 1` (:2417), and nothing sets it back.
  `ipaddr_list_flush_or_save` (:2292) then takes the one-link shortcut meant for `ip link show dev X`.
- **Trigger:** `printf 'link show dev lo\naddr show dev lo\n' | ip -batch -`
- **Expected:** the second line prints what `ip addr show dev lo` prints.
- **Actual:** it prints the `ip link show` form, with no `inet` or `inet6` line. Status 0, nothing on stderr. Without
  `dev`, `addr show` keeps its addresses but gains the link-only words (`mode DEFAULT`, the alias).
- **Impact:** a script reading addresses from a batch sees a device with none.
- **Class:** C16.
- **goip:** matches ip.
- **Status:** confirmed. Still present.

### BT2: `nexthop show` keeps the previous line's selectors

- **Site:** ip/ipnexthop.c: the file-scope `filter` (:19-29) is set by `ipnh_list_flush` and `ipnh_bucket_list`, and
  has no `memset`. `ip neigh`, `ip route`, `ip rule` and `ip addr` all clear theirs.
- **Trigger:** `printf 'nexthop show dev d0\nnexthop show\n' | ip -batch -`
- **Expected:** the second line lists every nexthop.
- **Actual:** it lists only d0's. `dev`, `vrf`/`master`, `groups`, `proto`, `fdb` and the bucket form's `id` and
  `nhid` all carry over, and they add up: `groups` then `dev d0` lists nothing. `groups` then `nexthop bucket show` ends in
  `RTNETLINK answers: Invalid argument`, as the kernel refuses `NHA_GROUPS` in a bucket dump.
- **The count too:** `filter.flushed` is never put back to 0. Two lines that flush 2 nexthops and then 1 print
  `Flushed 2 nexthops` and `Flushed 3 nexthops`.
- **Class:** C16.
- **goip:** matches ip.
- **Status:** confirmed for `dev`, `vrf`, `groups`, `proto`, `fdb` and the count, captured in the `batx/nh-*` rows; the bucket
  form's `id` and `nhid` are read from the source. Still present.

### BT3: a second `maddr show dev X` is refused, and a plain one stays filtered

- **Site:** ip/ipmaddr.c `multiaddr_list`: the file-scope `filter` keeps `dev` and `family`.
- **Trigger:** `printf 'maddr show dev d0\nmaddr show dev d0\n' | ip -batch -`
- **Expected:** the same list twice.
- **Actual:** the second line is `Error: either "dev" is duplicate, or "d0" is garbage.`, exit 255, and the batch
  ends even under `-force`. With `maddr show` as line 2, only d0 is listed. `filter.dev` also points into line 1's
  buffer, which `getline` reuses.
- **Class:** C16.
- **goip:** matches ip, except the reused buffer, which it doesn't imitate.
- **Status:** confirmed; the buffer reuse is a lead. Still present.

### BT4: a batch's socket has no strict checking

- **Site:** ip/ip.c `batch` opens `rth` and never calls `rtnl_set_strict_dump`, which `main` does for a single
  command. `bridge` calls it on both paths (bridge/bridge.c:95 and :189).
- **Trigger:** `strace -e trace=setsockopt` on a batch and on the same command alone: only the second sets
  `NETLINK_GET_STRICT_CHK`.
- **Effect:** the kernel may ignore a dump's filters in a batch. None of the 53 forms printed anything different,
  because `ip` filters again itself; the cost is larger dumps.
- **goip:** matches ip.
- **Status:** the missing option is confirmed; a visible difference is a lead. Still present.

### BT5: a missing continuation line ends the batch with status 0

- **Site:** lib/utils.c `getcmdline` and `do_batch`. The same code as B31 in
  [iproute2-bridge-print-paths.md](iproute2-bridge-print-paths.md), seen through `ip`.
- **Trigger:** `printf 'link show dev lo \\\n' | ip -batch -`
- **Actual:** `Missing continuation line`, the command isn't run, status 0.
- **goip:** matches ip.
- **Status:** confirmed. Still present.

### BT6: an `exit()` in a command ends a `-force` batch

- **Site:** usage, `invarg`, `duparg`, `duparg2`, `missarg` and `incomplete_command` all call `exit(-1)`, and many
  dumps call `exit(1)` on failure. The same class as B30.
- **Trigger:** `printf 'link set foo bar\nlink show dev lo\n' | ip -force -batch -`
- **Expected:** line 1 is reported and line 2 runs, as `-force` says.
- **Actual:** the process ends at line 1 with 255, and no `Command failed` line. An error the command *returns*
  (`link show dev nosuch`, an unknown object) is passed over as documented.
- **goip:** matches ip.
- **Status:** confirmed. Still present.

### BT7: `ip netns monitor` prints nothing into a pipe

- **Site:** ip/ipnetns.c `netns_monitor` uses `printf` with no `fflush`; `ip monitor` flushes after each message.
- **Trigger:** `timeout 2 ip netns monitor | wc -c` while a namespace is added and deleted.
- **Expected:** the `add` and `delete` lines, as on a terminal.
- **Actual:** 0 bytes. The lines wait for a full stdio buffer and are lost when the process is killed.
- **goip:** writes each line as it comes.
- **Status:** confirmed. Still present by reading.

### BT8: `ip -n` with no name opens `(null)`

- **Site:** ip/ip.c's `-netns` arm uses `NEXT_ARG()`, whose test is `argc <= 0`. In `main`, `argc` still counts the
  program name, so it never fires. The other options test `argc <= 1` themselves.
- **Trigger:** `ip -n`
- **Expected:** `Command line is not complete`.
- **Actual:** `Cannot open network namespace "(null)": No such file or directory`, 255. `argv[1]` is NULL and is
  passed to `%s`.
- **Known:** B33 in [iproute2-bridge-print-paths.md](iproute2-bridge-print-paths.md) has the same bug in `bridge`, and
  names this line. This entry adds only that it was seen live in `ip`.
- **goip:** prints ip's bytes.
- **Status:** confirmed. Still present by reading.

### BT9: `ipnetns_have_nsid` never asks the kernel

- **Site:** ip/ipnetns.c:47-104. `have_rtnl_getnsid` starts at -1, and the check runs only when it is `>= 0`, so the
  function returns -1, which its callers read as "yes".
- **Effect:** none on a kernel that has RTM_GETNSID (4.0 and later). The check is dead code.
- **Trigger:** `strace -e trace=openat ip netns list` never opens `/proc/self/ns/net`.
- **goip:** doesn't ask either.
- **Status:** confirmed. Still present by reading.

### BT10: `ip netns list` ignores extra words

- **Site:** ip/ipnetns.c `netns_list` takes `argc` and never reads it; `identify` and `pids` refuse extra words.
- **Trigger:** `ip netns list junk words`
- **Actual:** the full list, status 0.
- **goip:** matches ip.
- **Status:** confirmed. Still present by reading.

### BT11: `vrf identify` prints a blank line inside its errors

- **Site:** ip/ipvrf.c `ipvrf_identify` passes `"Invalid pid\n"` and `"Extra arguments specified\n"` to `invarg`, which
  adds its own newline.
- **Trigger:** `ip vrf identify abc`
- **Actual:** the message, then an empty line, 255.
- **goip:** matches ip.
- **Status:** confirmed (cosmetic). Still present by reading.

### BT12: `ip addr save` ends a batch with status 0

- **Site:** ip/ipaddress.c `ipaddr_list_flush_or_save` calls `exit(0)` after the save (:2278; :2313 at `dd6815bf`).
  `addr showdump`, `addr restore` and `rule restore` end in `exit(rtnl_from_file(...))` in the same way.
- **Trigger:** `printf 'addr save dev lo\nlink show dev lo\n' | ip -batch - | tail -c 4 | xxd`
- **Expected:** the dump, then the link.
- **Actual:** only the dump. Line 2 never runs, status 0, nothing on stderr.
- **Impact:** a script that saves addresses and then changes them in one batch is told that all of it worked.
- **Class:** C16; X21 is the same bug in `ip xfrm`.
- **Pinning row:** `batx/save-exit`.
- **goip:** matches ip.
- **Status:** confirmed for `addr save`; the others are read from the source. Still present.

### BT13: the second netkit line of a batch fails

- **Site:** ip/iplink_netkit.c `netkit_parse_opt`: `seen_mode`, `seen_peer` and `data` are function statics.
- **Trigger:** `printf 'link add n0 type netkit mode l2\nlink add n1 type netkit mode l2\n' | ip -batch -`
- **Actual:** `Error: duplicate "mode": "l2" is the second value.`, 255.
- **Known:** this is [posting 28](next-postings/28-ip-netkit-batch/README.md), a drafted fix. It has a number here
  only because goip's code cites it.
- **goip:** matches ip, except the write through the stale `data` pointer, which it doesn't imitate.
- **Status:** confirmed. Still present.

### BT14: `link xstats` keeps the previous line's `dev` and body

- **Site:** `static int filter_index` and `static unsigned int xstats_print_attr` in ip/iplink_bridge.c (:36-37) and
  ip/iplink_bond.c (:23-24), set by each kind's `parse_ifla_xstats` and never cleared.
- **Trigger:** `printf 'link xstats type bridge dev br0\nlink xstats type bridge\n' | ip -batch -`, with br0 and br1.
- **Expected:** the second line prints both bridges.
- **Actual:** it prints br0 alone. After a `stp` line, a plain one prints the STP body alone.
- **Class:** C16.
- **Pinning rows:** `batx/xstats-bridge`, `batx/xstats-bond`.
- **goip:** matches ip.
- **Status:** confirmed for `dev`, on both kinds; the body is read from the source. Still present.

### BT15: `stats show` turns on `-s` for the rest of the batch

- **Site:** ip/ipstats.c `do_ipstats` does `show_stats += show_details + 1` (:1328) on the global that `-s` sets, and
  `batch` doesn't put it back as it does `preferred_family`.
- **Trigger:** `printf 'stats show dev lo group link\nlink show dev lo\n' | ip -batch -`
- **Expected:** line 2 prints what `ip link show dev lo` prints.
- **Actual:** it prints the `RX:` and `TX:` counters too, as `ip -s link show dev lo` does. Each `stats show` line adds
  one level, or two under `-d`, so after two of them `link show` prints the error counters as well.
- **Impact:** more than text: with `-s` on, a later `nexthop show` asks the kernel for other data, and every `flush`
  prints its rounds.
- **Class:** C16.
- **Pinning rows:** `batx/stats-after`, `batx/stats-details`; `batx/stats-bare` shows that `stats` alone adds nothing.
- **goip:** matches ip.
- **Status:** confirmed. Still present.

### BT16: `ip vrf pids` mounts a cgroup2 filesystem

- **Site:** ip/ipvrf.c `ipvrf_pids` calls `find_cgroup2_mount(true)` (:224 at `dd6815bf`), which creates
  `/var/run/cgroup2` and mounts cgroup2 there when `/proc/mounts` has none (lib/fs.c:82). `ip vrf exec` needs that;
  `ip vrf pids` only reads.
- **Trigger:** `ip vrf pids red` where cgroup2 isn't mounted, such as under `ip netns exec`, which mounts a new `/sys`.
- **Expected:** no process is listed and nothing is mounted, since without the mount no process is in a VRF cgroup.
- **Actual:** it succeeds and leaves the mount behind. Under `ip netns exec` the mount goes away with the command.
- **Impact:** small: most hosts have cgroup2 mounted already.
- **goip:** refuses with `ErrNotImplemented`, since it changes nothing on the host.
- **Status:** that ip succeeds there is confirmed in the parity VM; the mount itself is read from the source. It may be
  intended. Still present.
