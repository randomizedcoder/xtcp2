# iproute2 bugs: `print_rpl_srh` and `parse_nh_group_stats_rta` trust the attribute's length

**Status (2026-11-13):**

- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in this directory. No patch, no PR, no sign-off.
- **Source:** the local `~/Downloads/iproute2` checkout, `a3c19931` (`v7.3.0-27-ga3c19931`). The binary reproduced against is nixpkgs' `iproute2-7.2.0`; both carry the code unchanged.
- **How they were found:** porting the rpl encap and the nexthop group-stats decode to goip (NP8, V071). goip bounds both loops by what the attribute holds; ip does not.
- **Reachability:** the kernel never sends either malformed shape, so neither is reachable from a trusted kernel. Both are reachable from attacker-controlled bytes fed to `ip monitor file FILENAME` (`lib/libnetlink.c:rtnl_from_file`), which replays a file of raw `nlmsghdr`-framed messages with no validation. That is local and needs the user to open the file, so the severity is low; they are memory-safety faults on untrusted input all the same.

## Contents

- [Summary](#summary)
- [1. `print_rpl_srh` reads `segments_left` addresses the attribute may not hold](#1-print_rpl_srh-reads-segments_left-addresses-the-attribute-may-not-hold)
- [2. `parse_nh_group_stats_rta` writes one entry per nest into an array sized by `NHA_GROUP`](#2-parse_nh_group_stats_rta-writes-one-entry-per-nest-into-an-array-sized-by-nha_group)
- [Reproducing them](#reproducing-them)
- [How xtcp2 handles them](#how-xtcp2-handles-them)

## Summary

| # | Function | File | Fault | Introduced |
|---|---|---|---|---|
| 1 | `print_rpl_srh` | `ip/iproute_lwtunnel.c:286` | reads `srh->segments_left` × 16 bytes from `RPL_IPTUNNEL_SRH` without checking its payload length: an over-read past the attribute | `9f91f1b7` (2020-05-20) |
| 2 | `parse_nh_group_stats_rta` | `ip/ipnexthop.c:328` | writes one `nh_grp_stats` per `NHA_GROUP_STATS` entry into an array sized by `NHA_GROUP`'s member count: a heap overflow when there are more entries than members | `529ada74` (2024-03-14) |

Both share one shape: a count comes from one place and the loop bound from another, and the two are assumed equal.

## 1. `print_rpl_srh` reads `segments_left` addresses the attribute may not hold

`print_encap_rpl` takes `RPL_IPTUNNEL_SRH` as a `struct ipv6_rpl_sr_hdr` and
prints it (`ip/iproute_lwtunnel.c:307`). `print_rpl_srh` loops over
`segments_left`, a `__u8` in the 8-byte header, and prints that many 16-byte
addresses from the flexible array that follows it:

```c
/* ip/iproute_lwtunnel.c:286 */
static void print_rpl_srh(FILE *fp, struct ipv6_rpl_sr_hdr *srh)
{
	int i;
	...
	fprintf(fp, "segs %d [ ", srh->segments_left);

	for (i = srh->segments_left - 1; i >= 0; i--) {
		print_color_string(PRINT_ANY, COLOR_INET6,
				   NULL, "%s ",
				   rt_addr_n2a(AF_INET6, 16, &srh->rpl_segaddr[i]));
	}
	...
}
```

Nothing checks that `RTA_PAYLOAD(RPL_IPTUNNEL_SRH)` holds `8 + segments_left *
16` bytes. A sender can set `segments_left` to 255 in an 8-byte attribute that
carries no addresses at all; ip then reads and prints 255 addresses (4080
bytes) from whatever follows the header. The highest `segments_left` is 255,
so the over-read is bounded at 4080 bytes past the attribute.

The real `encap rpl` writer, `parse_encap_rpl`, sets `segments_left` to the
count of addresses it packed (`ip/iproute_lwtunnel.c:1097`), and the kernel
echoes the header it validated, so a trusted reply is always consistent. The
bug is only reachable from crafted bytes.

**The over-read is of the attribute, not always of the process.** Over
`rtnl_from_file` the SRH sits inside the function's 16384-byte stack buffer
`buf[]`, so the 4080-byte read stays in-bounds of that buffer and reads the
uninitialised tail (an information leak into the printed output; valgrind
reports `Conditional jump or move depends on uninitialised value(s)` in
`inet_ntop` ← `lwt_print_encap` ← `print_route`). Push the SRH to the end of
the buffer and the read runs off it. Over a real rtnetlink socket the receive
buffer is laid out differently, so a crafted reply from a privileged peer
(or any path that routes bytes into `print_encap_rpl`) can read past the
allocation.

## 2. `parse_nh_group_stats_rta` writes one entry per nest into an array sized by `NHA_GROUP`

A nexthop reply's group stats are decoded into an array that
`ipnh_parse_nhmsg` sizes from `NHA_GROUP`, the group's member list:

```c
/* ip/ipnexthop.c:519 */
nhe->nh_grp_stats = calloc(nhe->nh_groups_cnt,
			   sizeof(*nhe->nh_grp_stats));
...
parse_nh_group_stats_rta(tb[NHA_GROUP_STATS], nhe);
```

`nh_groups_cnt` is `RTA_PAYLOAD(NHA_GROUP) / sizeof(struct nexthop_grp)`
(`ip/ipnexthop.c:510`). `parse_nh_group_stats_rta` then walks the
`NHA_GROUP_STATS` nest and writes one array element per entry it finds, with
no bound:

```c
/* ip/ipnexthop.c:328 */
static void parse_nh_group_stats_rta(const struct rtattr *grp_stats_attr,
				     struct nh_entry *nhe)
{
	const struct rtattr *pos;
	int i = 0;

	rtattr_for_each_nested(pos, grp_stats_attr) {
		struct nh_grp_stats *nh_grp_stats = &nhe->nh_grp_stats[i++];
		...
	}
}
```

`i` is bounded by the number of `NHA_GROUP_STATS` entries, `nh_groups_cnt` by
`NHA_GROUP`. A sender can put more stats entries than group members, or omit
`NHA_GROUP` entirely (then `nh_groups_cnt` is 0, `calloc(0, …)` returns a
minimal or NULL-ish block, and the first entry already overflows). Each entry
writes up to a `__u32` id and two `__u64` counters past the array.

From a trusted kernel the two counts match, one `NHA_GROUP_STATS_ENTRY` per
group member, so this never fires. It is a heap buffer overflow on crafted
input.

## Reproducing them

The generator [`iproute2-nexthop-rpl-readback-overreads/mkinput.py`](iproute2-nexthop-rpl-readback-overreads/mkinput.py)
writes four raw-message files for `ip monitor file`:

- `rpl.bin` — a `RTM_NEWROUTE` whose `RPL_IPTUNNEL_SRH` is the 8-byte header
  alone, `segments_left` 255.
- `rpl-end.bin` — the same, padded so the SRH lands at the end of
  `rtnl_from_file`'s 16384-byte buffer.
- `nhstats.bin` — a `RTM_NEWNEXTHOP` with a one-member `NHA_GROUP` and an
  eight-entry `NHA_GROUP_STATS`.
- `nhstats0.bin` — a `RTM_NEWNEXTHOP` with `NHA_GROUP_STATS` and no
  `NHA_GROUP`.

```
$ python3 -I mkinput.py in

# 1: 255 addresses printed from a header that holds none
$ ip monitor file in/rpl.bin | tr ' ' '\n' | grep -c ':'
256                 # the dst prefix + 255 segment addresses

# 1: the over-read reaches uninitialised bytes
$ valgrind -q ip monitor file in/rpl-end.bin
... Conditional jump or move depends on uninitialised value(s)
      at ... inet_ntop
      by ... lwt_print_encap
      by ... print_route

# 2: heap overflow, glibc aborts
$ ip -s monitor file in/nhstats.bin
Fatal glibc error: malloc.c:... sysmalloc: assertion failed ...
Aborted (core dumped)

# 2: valgrind pins the write past the allocation (0 groups, calloc(0))
$ valgrind -q ip -s monitor file in/nhstats0.bin
... Invalid write of size 4
      at ... ipnh_parse_nhmsg
    Address 0x... is 0 bytes after a block of size 0 alloc'd
      by ... ipnh_parse_nhmsg
```

Reproduced on nixpkgs `iproute2-7.2.0` (`ip utility, iproute2-7.2.0, libbpf
1.8.0`); the code is identical at `a3c19931`.

## How xtcp2 handles them

goip decodes both from the attribute's own length, not a separate count.

- `ParseRplEncap` reads addresses from `RPL_IPTUNNEL_SRH` by what the
  attribute holds, and goip's render bounds `print_rpl_srh`'s loop by that,
  so `segments_left` past the addresses present prints only the addresses
  present (NX8a, V072).
- The nexthop group-stats decode keeps one entry per `NHA_GROUP_STATS` entry,
  independent of `NHA_GROUP`; `print_nh_grp_stats` walks `NHA_GROUP`'s members
  and prints the stats it has, zero where a member has none, dropping an
  entry past them rather than writing past an array (NX8d, V073).

`FuzzParseRplIoam6BpfEncap` and `FuzzParseNhGroupStats` (V071) exercise both
with arbitrary bytes and find no over-read.
