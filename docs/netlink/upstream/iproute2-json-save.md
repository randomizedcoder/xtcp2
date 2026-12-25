# iproute2: `ip -j` on the save and flush paths, and empty objects (JS)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-24, while listing the forms goip refuses (`tools/goipcov/surface_forms.go`).

**Code checked:** iproute2 v7.3.0-88-gee771593 (ip/iproute.c, ip/iprule.c, ip/ipaddress.c).
**Seen live:** ip 7.3.0 in `unshare -rn` on a 7.3.5 host, with the script at the end.

### JS1: `ip -j route save` and `ip -j rule save` append `[]` to the binary dump

- **Site:** `iproute_list_flush_or_save` (ip/iproute.c:2038-2048) and `iprule_list_flush_or_save`
  (ip/iprule.c:906-912) open and close a JSON array around the dump, whatever the action. For a save the filter
  writes raw netlink messages to the same stdout. `ip address save` leaves before `new_json_obj`
  (ip/ipaddress.c:2298-2314), so it is right.
- **Trigger:** `ip -j route save > f`; `ip -j rule save > f`.
- **Expected:** the bytes of `ip route save`, as `ip -j addr save` does, or a refusal.
- **Outcome:** the dump followed by `[]\n`, rc 0. The route file is 67 bytes and not 64, the rule file 179 and
  not 176; the address file is 316 both ways.
- **Effect:** `ip route restore < f` prints `rtnl-from_file: truncated message` and exits 2, where the plain file
  restores with rc 0. `ip route showdump < f` prints the route, then the same error, rc 2.
- **Introduced by:** `663c3cb2` (2018-02-08, route) and `0dd4ccc5` (2018-03-06, rule).
- **goip:** refuses `-j route save` and `-j rule save`.
- **Status:** confirmed on 7.3.0; the code is unchanged at ee771593.

### JS2: `ip -j rule flush` prints `[]`

- **Site:** the same array in `iprule_list_flush_or_save`. A flush deletes rules from the dump filter and prints
  nothing itself. `ip route flush` returns before the array.
- **Trigger:** `ip rule add pref 100 table 100; ip -j rule flush`.
- **Expected:** no output, as without `-j`.
- **Outcome:** `[]` on stdout; the rules are flushed. Harmless: valid JSON, no wrong data.
- **goip:** refuses `-j rule flush`.
- **Status:** confirmed on 7.3.0; the code is unchanged at ee771593.

### JS3: a filtered link leaves an empty object in the array

- **Site:** `ipaddr_list_flush_or_save` and `iplink_get` (ip/ipaddress.c, ip/iplink.c) open a JSON object, call
  `print_linkinfo`, and close it, though `print_linkinfo` returns before printing for a link that `up`, `down`,
  `master`, `type` or `label` leaves out.
- **Trigger:** `ip -j link show up`; `ip -j link show type dummy`; `ip -j link show dev lo down`.
- **Expected:** only the links that match, `[]` for none.
- **Outcome:** a `{}` for each link left out: `[{}]` for the last form. A reader that takes `ifname` from every
  element fails. `group` is not affected: `group_filter` runs before the loop.
- **Related:** `87cb3f41` (2026-11-16, after 7.3.0) fixes the same thing for the addresses in `addr_info`, not for
  the links.
- **goip:** prints the `{}` of both, as 7.3.0 does.
- **Status:** confirmed on 7.3.0; the link half is unchanged at ee771593.

## Reproducer

Run with `unshare -rn sh`:

```sh
ip link set lo up; ip link add d0 type dummy; ip link set d0 up; ip addr add 10.9.0.1/24 dev d0
for obj in route rule addr; do
	ip $obj save > /tmp/js.$obj; ip -j $obj save > /tmp/js.$obj.j
	wc -c /tmp/js.$obj /tmp/js.$obj.j
done
ip route flush dev d0; ip route restore < /tmp/js.route.j; echo "rc=$?"
ip route showdump < /tmp/js.route.j; echo "rc=$?"
ip rule add pref 100 table 100; ip -j rule flush
ip -j link show dev lo down
```
