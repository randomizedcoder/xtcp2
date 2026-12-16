# Kernel: NTF_USE drops the lladdr and state of the same request (NB8)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-15, in workbench breadth wave W12, by the bug-class sweep in
[iproute2-neigh-nexthop-write.md](iproute2-neigh-nexthop-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/nbnhx/`, and their requests are pinned by
`TestWsNbnhxCorpus`.

## Summary

`RTM_NEWNEIGH` with `NTF_USE` (ip's `use`), or `NTF_MANAGED`, makes `__neigh_update` take an early return. That
return clears NUD_PERMANENT and skips the lladdr and state update. The request is still acked, so
`replace … lladdr X nud permanent use` returns 0 and leaves an INCOMPLETE entry with no lladdr.

## Code (v7.4-rc4)

- **The early return.** `__neigh_update` (net/core/neighbour.c:1406-1411):
  `if (flags & (NEIGH_UPDATE_F_USE | NEIGH_UPDATE_F_MANAGED)) { new = old & ~NUD_PERMANENT; …; err = 0; goto out; }`.
  This comes before the lladdr handling.
- **The probe.** `neigh_add` then calls `neigh_event_send` for NTF_USE/NTF_MANAGED (:2262-2263), which starts
  resolution.

## Seen live

- **`nbnhx/nb8-replace-use`:** `ip neigh replace 192.0.2.12 lladdr 02:00:00:00:00:0c nud permanent dev d0 use`.
  - Sent: `s=0x80 f=0x1 … 2=02000000000c`.
  - rc 0. Readback: `192.0.2.12 dev d0 INCOMPLETE`.
- **`nbnhx/nb8-replace`:** the same without `use` gives `lladdr 02:00:00:00:00:0c PERMANENT`.

## Expected vs actual

- **Expected:** either the lladdr and state are applied and the entry is then "used", or the combination is
  refused with an extack (as `managed` with `permanent` already is: "Invalid NTF_* flag for permanent entry").
- **Actual:** acked, and both are dropped.

## Possible fix (not proposed upstream)

Refuse NDA_LLADDR or an explicit state together with NTF_USE, with an extack, as the NTF_MANAGED + permanent
check does.
