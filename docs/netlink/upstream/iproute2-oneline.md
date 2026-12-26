# iproute2: `ip -o`, `ip -br` and `ip -s -s` output (OL), and `ip -6 address show group` hanging (AG1)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-25, while adding `-br` and `-o` to every goip object (wave W18, `docs/netlink/ws-breadth-status.md`).
OL8 and OL9 come from `-s -s` (wave W19).

**Code checked:** iproute2 v7.3.0-88-gee771593. None of the files named here changed between it and v7.4.0
(dd6815bf).
**Seen live:** ip 7.3.0 in `unshare -Urn` on a 7.3.5 host. The capture rows are ip 7.2.0 on 7.3.1, in
`pkg/xtcpnl/testdata/7_3_1/ws/outm`, and in `ws/statsx` for OL8.

`-o` makes `_SL_` a backslash (ip.c:301). `print_nl()` prints `_SL_`, so a record that ends in `print_nl()` has no
newline under `-o`.

### AG1: `ip -6 address show group G` never returns

- **Site:** `group_filter` (ip/ipaddress.c:2155). The loop moves on only inside `if (tb[IFLA_GROUP])`, so a link
  without the attribute is read again for ever.
- **Cause:** `-6` makes the link dump AF_INET6. The kernel answers from `inet6_fill_ifinfo` (net/ipv6/addrconf.c), which
  never puts `IFLA_GROUP`.
- **Trigger:** `ip -6 address show group default`, or any other group, on a host with an IPv6 address, `::1` included.
  `-br`, `-o` and `-j` do the same.
- **Expected:** the addresses of the links in the group.
- **Outcome:** no output and a full CPU; `strace` shows no system call after the address dump. `timeout 3` ends it with
  124. Without `-6`, or with `-4`, it works.
- **Since:** 94b01517 ("ip: filter by group before printing", 2025-05-20), first in v6.17.0.
- **Fix idea:** move the pointer in every branch. Whether a link with no group should be kept or dropped is the
  question: with `-6` the group is unknown, so an AF_UNSPEC link dump would be needed to answer properly.
- **goip:** uses an AF_UNSPEC link dump for `-6 address show group G` to get each link's group.
  The address dump stays AF_INET6. A link without a group attribute cannot match.
- **Status:** confirmed on 7.3.0; the code is unchanged at v7.4.0. This is the one here that a user would call a bug.

### OL1: `ip -o -0 -s address show` runs the links together

- **Site:** `ipaddr_list_flush_or_save` calls `print_link_stats` (ip/ipaddress.c), which ends in `print_nl()`.
- **Trigger:** `ip -o -0 -s address show`.
- **Expected:** one line for each link.
- **Outcome:** a newline after the `link/` part, then the counters, a backslash and the next link on the same line. The
  output has as many lines as links, but each holds the counters of the link before.
- **goip:** copies it.
- **Status:** confirmed on 7.3.0; unchanged at v7.4.0. Row `o-addr-0-stats`.

### OL2: some objects print everything on one line with no newline

- **Site:** the last call of each printer is `print_nl()`: `print_mptcp_addrinfo` and `print_mptcp_limit` (ipmptcp.c),
  `print_ila_mapping` (ipila.c), `print_namespace` and `print_schema` (ipioam6.c), the stats printers (ipstats.c), and
  `print_tunnel` for an IP tunnel (ipl2tp.c).
- **Trigger:** `ip -o mptcp endpoint show` with two endpoints.
- **Expected:** a line for each endpoint.
- **Outcome:** `10.0.0.2 id 1 signal \10.2.0.2 id 2 signal \`, with no newline at the end. `wc -l` says 0.
- **goip:** copies it.
- **Status:** confirmed on 7.3.0 for mptcp and stats, and on 7.2.0 for ila, ioam and l2tp; unchanged at v7.4.0. Rows
  `o-mptcp-endpoint`, `o-mptcp-limits`, `o-ila`, `o-ioam-ns`, `o-ioam-schema`, `o-stats`, `o-l2tp-tunnel`.

### OL3: `ip -br monitor` ends no line for a link or an address

- **Site:** `print_linkinfo_brief` prints the newline only when `filter.family` is AF_PACKET, and `print_addrinfo` leaves
  it to `print_selected_addrinfo`. The monitor calls neither way.
- **Trigger:** `ip -br monitor`, or `ip -br monitor file F`.
- **Expected:** a line for each event.
- **Outcome:** `m0               DOWN           192.0.2.9/24 local 192.0.2.9 dev m0 ...`: the events run together, and
  an address does not name its device.
- **goip:** copies it.
- **Status:** confirmed on 7.3.0; unchanged at v7.4.0.

### OL4: `ip -br address show label P` leaves the device name out

- **Site:** `print_linkinfo` returns before `print_linkinfo_brief` when `filter.label` is set, and the loop prints the
  addresses anyway.
- **Trigger:** `ip -br address show label 'd0:*'`.
- **Expected:** `d0 UNKNOWN 10.0.0.2/24`.
- **Outcome:** `10.0.0.2/24 ` with no name, and an empty line for every other link.
- **goip:** copies it.
- **Status:** confirmed on 7.3.0; unchanged at v7.4.0. Row `br-addr-label`.

### OL5: `ip -o address show type X_slave` shows every address

- **Site:** `type X_slave` is tested only in `print_linkinfo`, which `-o` skips (`no_link`). Other types, `master` and
  `group` are filtered before that and still work.
- **Trigger:** `ip -o address show type vrf_slave`.
- **Expected:** the addresses of the devices in a VRF, as without `-o`.
- **Outcome:** the addresses of every device, rc 0.
- **goip:** copies it.
- **Status:** confirmed on 7.3.0; unchanged at v7.4.0. Row `o-addr-slave`.

### OL6: `ip -br address showdump` ends no line after an address

- **Site:** `show_handler` prints `if%d:` and `print_nl()`, then `print_addrinfo`, which ends no line under `-br` (as OL3).
- **Trigger:** `ip address save | ip -br address showdump`.
- **Outcome:** `if1:`, then `127.0.0.1/8 if6:`, then `10.0.0.2/24 if10:`: each address shares a line with the next
  record's index.
- **goip:** copies it.
- **Status:** confirmed on 7.3.0; unchanged at v7.4.0.

### OL7: literal newlines that `-o` keeps

- **Site:** `print_session` after the offsets (ipl2tp.c); `process` and its helpers (ipmacsec.c), where only two breaks
  use `print_nl()`; the async event and mapping printers (xfrm_monitor.c).
- **Trigger:** `ip -o l2tp show session`; `ip -o macsec show`; `ip -o xfrm monitor`.
- **Outcome:** one record takes several lines.
- **goip:** copies it.
- **Status:** l2tp confirmed on 7.3.0, macsec on 7.2.0 (rows `o-l2tp-session`, `o-macsec`). The xfrm monitor part is a
  lead, from the source alone.

### OL8: `ip -br -s -s address flush` ends no line after an address

- **Site:** `print_addrinfo` (ip/ipaddress.c) leaves the newline to its caller under `-br` (as OL3 and OL6). A flush with
  `-s -s` calls it for each address it deletes, and nothing ends the line.
- **Trigger:** `ip -br -s -s address flush dev d1`, with two addresses on d1.
- **Expected:** a line for each address, then the round.
- **Outcome:** `10.0.1.2/24 10.0.1.3/24 `, with the round's text on the same line.
- **goip:** copies it.
- **Status:** confirmed on 7.3.0 and 7.2.0; unchanged at v7.4.0. Row `addr-flush-br`.

### OL9: `ip -s -s link` sizes the TX error columns one to the right

- **Site:** `print_stats64` (ip/ipaddress.c:739). `size_columns` gets two leading zeros before `tx_aborted_errors`, so it
  sizes `cols[2]` to `cols[6]`; the counters print in `cols[1]` to `cols[5]`. The RX call has one zero, which is right.
- **Trigger:** a TX error counter wider than its column, such as `tx_aborted_errors` of eight digits or more on a device
  with few packets.
- **Expected:** the counter's own column widens, header and value together.
- **Outcome:** the column to its right widens, and the counter overflows its own, so the values no longer line up with
  their headers.
- **Since:** 49437375 ("ip: dynamically size columns when printing stats", 2021-04-30), first in v5.14.0. At that commit the call
  already had both zeros; ce4807f4 (v6.0.0) only added the last argument.
- **Fix idea:** drop one zero and add one at the end.
- **goip:** copies it (`linkStatsBlock`, pinned by `TestLinkStatsWide`).
- **Status:** a lead, from the source; not seen live, as it needs a device with a large TX error count. The code is
  unchanged at v7.4.0. Cosmetic, text output only: `-j` is right.

## Reproducer

Run with `unshare -Urn sh`:

```
ip link set lo up
timeout 3 ip -6 address show group default; echo $?      # AG1: 124
ip link add d0 type dummy; ip addr add 10.0.0.2/24 dev d0 label d0:x
ip link add red type vrf table 10; ip link add d2 type dummy; ip link set d2 master red
ip addr add 10.2.0.2/24 dev d2
ip -o -0 -s address show                                 # OL1
ip mptcp endpoint add 10.0.0.2 id 1 signal
ip mptcp endpoint add 10.2.0.2 id 2 signal
ip -o mptcp endpoint show                                # OL2
ip -br address show label 'd0:*'                         # OL4
ip -o address show type vrf_slave                        # OL5
ip address save | ip -br address showdump                # OL6
ip addr add 10.2.0.3/24 dev d2
ip -br -s -s address flush dev d2                        # OL8; OL9 needs a device with TX errors
```
