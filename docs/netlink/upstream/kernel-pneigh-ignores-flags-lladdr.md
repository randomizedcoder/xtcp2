# Kernel: proxy neighbour entries ignore EXCL and CREATE, and drop lladdr and state (NB7)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-15, in workbench breadth wave W12, by the bug-class sweep in
[iproute2-neigh-nexthop-write.md](iproute2-neigh-nexthop-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/nbnhx/`, and their requests are pinned by
`TestWsNbnhxCorpus`.

## Summary

`RTM_NEWNEIGH` with `NTF_PROXY` goes to `pneigh_create`, which:

- always updates an existing entry, so NLM_F_EXCL is ignored and a duplicate add returns 0;
- always creates a missing entry, so a `change` (NLM_F_REPLACE without NLM_F_CREATE) creates one;
- keeps only "permanent or not" from the state and never stores an lladdr, both acked without a word.

## Code (v7.4-rc4)

- **`neigh_add` doesn't read the nlmsg flags for proxies.** For proxies it calls
  `pneigh_create(tbl, dst, dev, ndm_flags, protocol, !!(ndm->ndm_state & NUD_PERMANENT), true)`
  (net/core/neighbour.c:2154-2162). NLM_F_EXCL, CREATE and REPLACE are checked only on the non-proxy path, after
  this.
- **`pneigh_create` always takes the existing or creates.** `pneigh_create` (:784-830) looks the key up. With
  `update` true (always, from `neigh_add`) it updates an existing entry; otherwise it allocates one. The
  `pneigh_entry` holds flags, `permanent` and `protocol`, and has no hardware address.

## Seen live

- **`nb7-proxy-dup`:** `ip neigh add proxy 192.0.2.7 dev d0` after the same add. Sent: `f=0x8`, rc 0, with no
  EEXIST. The same add without `proxy` (`nb7-dup`) is `File exists`, rc 2.
- **`nb7-proxy-change`:** `ip neigh change proxy 192.0.2.8 dev d0` with no entry. rc 0, and the readback has
  `192.0.2.8 dev d0 proxy`.
- **`nb7-proxy-lladdr`:** `ip neigh add proxy 192.0.2.9 dev d0 lladdr 02:00:00:00:00:09 nud reachable`. Sent:
  `s=0x2 f=0x8 … 2=020000000009`, rc 0. The entry has neither.

## Expected vs actual

- **Expected:** the same NLM_F_* rules as a neighbour entry: EEXIST on an exclusive add, ENOENT on a change of a
  missing entry. An attribute the entry can't hold (NDA_LLADDR) should be refused, or at least get an extack.
- **Actual:** every proxy add, replace or change succeeds, and the lladdr and state are dropped.

## Possible fix (not proposed upstream)

Pass the nlmsg flags into `pneigh_create` and return EEXIST or ENOENT the way `neigh_add` does for neighbours.
Refuse NDA_LLADDR with NTF_PROXY, with an extack.
