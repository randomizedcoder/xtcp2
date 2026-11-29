# The first IPv6 neighbor solicitation after veth link-up

Right after a veth pair comes up, the first IPv6 neighbor solicitation (NS) sent from the end that came up first is lost about one time in eight. Neighbor discovery retransmits after 1 s, so the first IPv6 packet to the peer waits about 1 s. This document records how the golden-record capture found it, the evidence from the guest, and the kernel path. Every reference is to Linux 7.4-rc4 (b6a9fa34ce41).

## Symptom

In the golden-record capture, `sk_mem_info_drops` on golden-opts-b's dual-stack listener read 1 in some captures and 0 in others. The tcp6 client's first SYN waited on neighbor discovery for longer than its 1 s dial timeout. Go abandoned that attempt and dialled again, and the server's SYN-ACK for the abandoned attempt drew the client's RST, which the listener counted. The earlier `total_rto` sighting was the same race, won by the kernel's 1 s SYN retransmit instead.

The workaround, now in `pair` (nix/microvms/scripts/golden-workload.sh), installs permanent neighbor entries on both ends, so no handshake waits on ND. With it, 30 of 30 first pings were answered in under 0.05 ms.

## What happens

`pair` brings up end a, then end b, in separate namespaces.

1. **When a comes up, b is down.** `veth_open` turns the carrier on only when the peer is already up (drivers/net/veth.c:1425-1427), so a has no carrier. addrconf sees `NETDEV_UP` for a but `addrconf_link_ready` is false, so it waits for a later `NETDEV_CHANGE` (net/ipv6/addrconf.c:3750-3755).
2. **When b comes up, `veth_open` turns on the carrier of both ends** (drivers/net/veth.c:1425-1427). That only queues a linkwatch event for each (`linkwatch_fire_event`, net/core/link_watch.c:319-329). The operstate change, the qdisc activation of a, and the `NETDEV_CHANGE` notifications all happen later, in linkwatch (`linkwatch_do_dev`, net/core/link_watch.c:166-187).
3. **b's `NETDEV_UP` comes too early for addrconf.** `__dev_open` activates b's qdisc (net/core/dev.c:1771) and `dev_open` then sends `NETDEV_UP` (net/core/dev.c:1790). But `addrconf_link_ready` also needs `netif_oper_up` (net/ipv6/addrconf.c:312-315), and b's operstate is still not up because linkwatch has not run `rfc2863_policy` for it yet. So addrconf leaves b "not ready" and waits for b's `NETDEV_CHANGE` from linkwatch (net/ipv6/addrconf.c:3750-3755, 3764-3790).
4. **Until then b has no multicast route.** addrconf adds the `ff00::/8` route in table local when it configures the device (`addrconf_add_mroute`, net/ipv6/addrconf.c:2571-2587, called from `addrconf_add_dev` at :2602-2604, reached through `addrconf_init_auto_addrs` at :3596-3617 once the link is ready).
5. **a's NS goes to b's solicited-node multicast address.** b's input route lookup for that address finds nothing and the packet goes to `ip6_pkt_discard`, counted as `Ip6InNoRoutes` (net/ipv6/route.c:4667-4669, 4627-4643).
6. **a retransmits after `ND_RETRANS_TIMER`** (HZ, include/net/ndisc.h:49). By then b's linkwatch event has run and b answers.

So the race is between linkwatch processing b and the first NS reaching b. In these runs it was always b that lost: pinging from b never stalled (0 of 90 pairs). linkwatch handles devices in list order (net/core/link_watch.c:124-134, 223-249), and a device that is already pending keeps its place (net/core/link_watch.c:323). That order would explain why a is usually processed before b, but it was not traced.

## Evidence

A temporary probe in the golden VM (not committed) built 30 fresh pairs per mode, each in two new namespaces, mtu 1450, `nodad` addresses, no static neighbors, a up then b up, and sent one `ping -6 -c1 -W3` immediately. "Slow" means about 1 s (1001 to 1064 ms); every fast pair answered in under 0.2 ms.

| Run | Mode | What it changes | Slow pairs |
|---|---|---|---|
| 1 | a6 | ping a → b | 5 / 30 |
| 1 | b6 | ping b → a | 0 / 30 |
| 1 | a4 | IPv4 ping a → b (ARP is broadcast) | 0 / 30 |
| 1 | wait6 | wait for a's operstate up first | 4 / 30 |
| 2 | a6 / b6 / wait6 | as above | 5 / 0 / 3 |
| 2 | join6 | wait for b to join ff02::1:ff00:2 first | 3 / 30 |
| 3 | a6 / b6 / wait6 | per-namespace `/proc/net/snmp6` counters | 5 / 0 / 2 |
| 4 | a6 (twice) | record whether b had `ff00::/8` at ping time | 8 / 60 |
| 4 | mroute6 (twice) | wait for b's `ff00::/8` route first | 0 / 60 |

- **Run 3, slow pairs:** a sent 3 NS, b received 1, b's `Ip6InNoRoutes` was 3 or 4. In the 25 fast a6 pairs, b's `Ip6InNoRoutes` was 0.
- **Run 3, stacks:** with a `stacktrace` trigger on `skb:kfree_skb`, the NS dropped at `ip6_pkt_discard` arrived from `ping` → `neigh_resolve_output` → `__neigh_event_send` → veth → b's receive path.
- **Run 4:** all 8 slow a6 pairs had no `ff00::/8` route on b when the ping started; all 52 fast pairs had it. Waiting for that route removed every stall.

### Hypotheses ruled out

- **a's tx queue still on `noop_qdisc`.** Before linkwatch activates a, anything a sends goes to `noop_enqueue`, which counts `tx_dropped` (net/sched/sch_generic.c:724-730, 1341-1343). a's and b's `tx_dropped` were 0 in every pair of run 1, slow ones included.
- **b had not joined the solicited-node group.** b joins it in `addrconf_dad_begin` (net/ipv6/addrconf.c:4162), and without it `ip6_mc_input` frees the NS (net/ipv6/ip6_input.c:579, 641-643). In run 2 both ends had joined before every ping, and join6 still had 3 slow pairs.
- **b's address was tentative.** `ndisc_recv_ns` ignores an NS for a tentative target (net/ipv6/ndisc.c:857-880), but a `nodad` address is never marked tentative (net/ipv6/addrconf.c:1156-1158).
- **a's link state.** wait6 waited for a's operstate and still stalled; the missing piece is on b.

## Workarounds

- **Permanent neighbor entries on both ends** (what `pair` does now). ND never runs, so the first packet goes out at once. This needs both MACs, which the script already knows.
- **Wait for the peer's multicast route** before the first IPv6 packet: poll `ip -n <b> -6 route show table local type multicast dev <dev>` until `ff00::/8` appears. This needs no static state and gave 60 of 60 in run 4. Waiting for the first end's operstate is not enough (wait6).

## An upstream idea (not sent)

`ip link set <b> up` could return with both ends fully up if `veth_open` processed the pending linkwatch events itself, right after turning the carriers on (drivers/net/veth.c:1425-1427):

- **For b (`dev`):** `__linkwatch_sync_dev(dev)` runs `rfc2863_policy`, so b's operstate is up when `dev_open` sends `NETDEV_UP`. `IFF_UP` is not set yet during `ndo_open` (`netif_set_up` comes after it, net/core/dev.c:1762, 1769), so `linkwatch_do_dev` does nothing else (net/core/link_watch.c:179-186). addrconf then finds the link ready at `NETDEV_UP` and adds the multicast route before the command returns.
- **For a (`peer`):** `linkwatch_sync_dev(peer)` activates a's qdisc and sends its `NETDEV_CHANGE` synchronously as well (net/core/link_watch.c:291-302).

Locking to settle before proposing it:

- `__linkwatch_sync_dev` asserts the device's ops lock (net/core/link_watch.c:278-280); `linkwatch_sync_dev` takes it itself. For a device without ops locking, `netdev_lock_ops` is a no-op. veth does not request it, but `__dev_open` might hold it for `dev` on configurations that do, so `dev` should use the `__` variant.
- Existing callers run under rtnl: net/core/dev.c:12034, net/core/net-sysfs.c:365, net/core/rtnetlink.c:4380. net/ethtool/ioctl.c:65 uses `__linkwatch_sync_dev`. `veth_open` also runs under rtnl, but a and b can be in different namespaces, so check what per-namespace rtnl locking expects of the peer.
- Nothing in veth's history addresses this. The nearest carrier commits are 2d0219177934 ("keep carrier off when resizing channels with a down peer") and 2cf48a10aa1f ("Fix carrier detect").

A patched guest kernel would confirm it with the same probe: a6 should go to 0 of 30 with no wait. That is an optional follow-up.
