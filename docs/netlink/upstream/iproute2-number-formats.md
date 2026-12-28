# iproute2: numbers that `ip` prints under `-N` and `-h`

**Status:** Found while adding `-N`, `-p`, `-h` and `-iec` to goip (W20 in
[ws-breadth-status.md](../ws-breadth-status.md#w20--n--p--h-and--iec)). NF1 and NF2 are confirmed on ip 7.3.0, and the
code is the same at upstream HEAD (after v7.4.0). NF3 is a **lead**, read in the source only. Recorded only: nothing
has been sent.

| id | what happens | where | state |
|---|---|---|---|
| NF1 | `ip rule` prints `ipproto ipproto-6`, which `ip rule add` refuses | `lib/inet_proto.c` `inet_proto_n2a` | confirmed |
| NF2 | `-h` prints `1000k` and `1024ki`, not `1.00M` and `1.00Mi` | `lib/utils.c` `print_num` | confirmed |
| NF3 | a link group of 2147483648 or more would print as negative | `lib/rt_names.c` `rtnl_group_n2a` | lead |

## NF1: `ipproto ipproto-6`

`inet_proto_n2a` answers `ipproto-N` when the protocol has no name, and for every protocol under `-N`. `iprule.c` puts
its own `ipproto` before that. `inet_proto_a2n` reads a number or a name, not `ipproto-N`, so the output can't be used
as input. A protocol with no line in `/etc/protocols` prints this way without `-N` too.

```
$ unshare -Urn
# ip rule add pref 100 ipproto tcp lookup main
# ip -N rule show pref 100
100:	from all ipproto ipproto-6 lookup 254
# ip rule add pref 101 ipproto ipproto-6 lookup main
Error: argument "ipproto-6" is wrong: Invalid "ipproto" value
# ip rule add pref 103 ipproto 253 lookup main
# ip rule show pref 103
103:	from all ipproto ipproto-253 lookup main
```

- **Expected:** `ipproto 6` and `ipproto 253`, which `ip rule add` reads.
- **Rows:** `numx/num-rule`, `num-rule-detail`, `num-rule-json`.
- **goip** prints what `ip` prints.
- `ip rule save` and `restore` are not affected: they carry the netlink messages, not this text.

## NF2: `-h` rounds up to the next unit without changing unit

`print_num` picks the unit from the whole number, then rounds with `%.*f`. A count just below the next unit rounds up
to 1000 (or 1024) of the smaller one. The number of digits is also picked before rounding, so 9999 prints `10.00k`,
with a digit more than 10000's `10.0k`.

| count | `-h` prints | expected |
|---|---|---|
| 999999 | `1000k` | `1.00M` |
| 1048575, `-iec` | `1024ki` | `1.00Mi` |
| 9999 | `10.00k` | `10.0k` |

- **Rows:** `numx/human-link` (`1000k` bytes on h1, `10.00M` and `10.00k` on h2) and `human-link-iec` (`1024ki` on h0).
- **Who sees it:** a reader of `ip -h -s link`. The value is right; only its form is odd. This is cosmetic.
- **goip** prints what `ip` prints (`internal/goip/render/units.go`; `units_test.go` has these counts).

## NF3 (lead): the link group is printed as a signed int

`IFLA_GROUP` is a u32, but `rtnl_group_n2a` takes an int and prints it with `%d` when it has no name. `ip link set
group` refuses 2147483648 and above, so only another program can set such a group. Not run against a device with one;
goip prints the same negative number.

## Already fixed: the `-p` layout

7.3.0 prints `[ {`, `},{`, `[ "UP","LOWER_UP" ]` and `[ ]` under `-p -j`. iproute2 commit 3047edd3 ("json_writer: fix
pretty printing of arrays"), in v7.4.0, changes that. goip follows 7.3.0; its layout
(`internal/jsonw/layout.go`) and the `jsonlayout` rows change when the target moves to 7.4.0.
