# Kernel: without NLM_F_CREATE, IPv6 warns and creates the route; IPv4 refuses (K3)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-16, in workbench breadth wave W13, by the bug-class sweep in
[iproute2-route-write.md](iproute2-route-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots, and the host's kernel 7.3.5. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rtx/`, and their
requests are pinned by `TestWsRtxCorpus`.

## Summary

`ip route test` sends `RTM_NEWROUTE` with NLM_F_EXCL and no NLM_F_CREATE. IPv4 answers ENOENT for a route that
doesn't exist. IPv6 logs `NLM_F_CREATE should be set when creating new route` and creates it. The iproute2 half
(`test` is undocumented) is RT18 in [iproute2-route-write.md](iproute2-route-write.md).

## Code (v7.4-rc4)

- **IPv4.** `fib_table_insert`: `err = -ENOENT; if (!(cfg->fc_nlflags & NLM_F_CREATE)) goto out;`
  (net/ipv4/fib_trie.c:1333-1335).
- **IPv6.** `fib6_add_1` warns and goes on to create the node (net/ipv6/ip6_fib.c:878-887), and
  `fib6_add_rt2node` warns and inserts (:1271-1273). The text says the flag is required; the code doesn't
  require it.

## Seen live

- **`rtx/k3-test-v4`:** `ip route test 198.51.100.0/24 dev d0`, `nf=0x200`. `RTNETLINK answers: No such file or
  directory`, rc 2, no route.
- **`rtx/k3-test-v6`:** `ip -6 route test 2001:db8:2::/64 dev d0`, `nf=0x200`. rc 0, readback `unicast
  2001:db8:2::/64 dev d0 table main …`.

## Expected vs actual

- **Expected:** ENOENT on both, as the warning says.
- **Actual:** IPv6 creates the route.

## Possible fix (not proposed upstream)

Return -ENOENT where the warnings are. That would change behaviour for any caller that omits NLM_F_CREATE today,
so a strict-mode check (the socket's NETLINK_GET_STRICT_CHK, which ip sets) is the gentler route.
