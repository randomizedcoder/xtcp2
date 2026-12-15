# Kernel: NDA_PROTOCOL 0 is ignored, and neigh_delete ignores everything but the key (NB9, NB10)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-15, in workbench breadth wave W12, by the bug-class sweep in
[iproute2-neigh-nexthop-write.md](iproute2-neigh-nexthop-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/nbnhx/`, and their requests are pinned by
`TestWsNbnhxCorpus`.

## Summary

- **NB9:** `neigh_add` applies `NDA_PROTOCOL` only when it is non-zero. A replace can't set an entry's protocol
  back to 0 (unspec): the request is acked and the old protocol stays. The proxy path (`pneigh_create`) has the
  same `if (protocol)`.
- **NB10:** `neigh_delete` reads NDA_DST, the ifindex and NTF_PROXY, and nothing else. A delete that names a
  different lladdr, state or flags still deletes. The kernel half of NB10.

## Code (v7.4-rc4)

- **The protocol is applied only when non-zero.** `neigh_add` (net/core/neighbour.c:2247-2248):
  `if (protocol) neigh->protocol = protocol;`. `pneigh_create` (:825-826) has the same check.
- **`neigh_delete` reads only the key.** `neigh_delete` (:2024-2086) does no policy parse at all. It finds
  NDA_DST with `nlmsg_find_attr` (:2039), then uses `ndm_ifindex` and NTF_PROXY. It never looks at NDA_LLADDR,
  the state or the other flags, and an unknown attribute is not refused.

## Seen live

- **`nbnhx/nb9-proto-clear`:** after `ip neigh add 192.0.2.11 … protocol static`, run
  `ip neigh replace 192.0.2.11 lladdr 02:00:00:00:00:0b dev d0 protocol 0`.
  - Sent: `12=00`, rc 0.
  - Readback: `… PERMANENT proto static`.
  - Protocol 99 (`nb9-proto-change`) is applied: `proto openr`.
- **`nbnhx/nb10-del-mismatch`:** `ip neigh del 192.0.2.1 lladdr 02:00:00:00:00:99 nud stale router dev d0`, on
  an entry with lladdr `…:01`.
  - Sent: `neigh del 2 #4 s=0x4 f=0x80 1=c0000201 2=020000000099`.
  - rc 0, and the entry is gone.

## Expected vs actual

- **NB9:** a present NDA_PROTOCOL is applied, 0 included. "Absent" and "0" are different requests.
- **NB10:** a delete that carries attributes it doesn't use is refused, or at least they are checked against
  the entry. A strict parse would refuse them.

## Possible fix (not proposed upstream)

- **NB9:** test `tb[NDA_PROTOCOL]`, not the value.
- **NB10:** parse the delete with a policy that allows only NDA_DST, under strict checking, so the other
  attributes are refused.
