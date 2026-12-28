# iproute2: `ip -batch`, `ip -n`, and the `ip netns` and `ip vrf` reads (BT)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-27, in goip wave W21 (`-batch`, `-n`, `netns list/identify/pids/monitor`, `vrf identify/pids`).

**Code checked:** iproute2 v7.3.0, and origin/main at `dd6815bf` (2026-12-22) for each entry marked "still present".

**Seen live:** ip 7.3.0 on Linux 7.3.5, in `unshare -Urnm` with a tmpfs on `/run`.

**How the leaks were found:** 53 read forms were run alone and as a batch of one, then in all 2,809 ordered pairs, each
pair compared with its two lines run alone. After `ntable` and `stats` (live timers and counters) and `xfrm list`
(X21 below) were set aside, only BT1, BT2 and BT3 were left.

Already recorded elsewhere, and only linked here:

- `ip xfrm state|policy list` ends a batch with status 0: X21 in [iproute2-xfrm-print-paths.md](iproute2-xfrm-print-paths.md).
- The second netkit line of a batch fails: [posting 28](next-postings/28-ip-netkit-batch/README.md).
- `ip neigh add` and siblings end a `-force` batch: NB4 in [iproute2-neigh-nexthop-write.md](iproute2-neigh-nexthop-write.md).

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
  `nhid` all carry over, and they add up: `groups` then `dev d0` lists nothing.
- **Class:** C16.
- **goip:** matches ip.
- **Status:** confirmed for `dev`, `vrf` and `groups`; the others are read from the source. Still present.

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
- **Class:** the NULL argument of RS1.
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
