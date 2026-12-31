# Kernel: UPDSA on a valid SA acks fields it doesn't apply (KX1)

**Status:** recorded only. Not submitted to netdev. This may be intended: see "Expected vs actual".

**Found:** 2026-12-20, in workbench breadth wave W16, reading the `xfrmx/state-update-mark` readback. The row
was written as a positive write shape (an update of an SA with a mark), with `reqid 2` as the value that differs
from the SA's own, so the readback could tell applied from dropped. It showed the old reqid.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on
two fresh boots. The row is under `pkg/xtcpnl/testdata/7_3_1/ws/xfrmx/`, and its request and readback are pinned
by `TestWsXfrmxCorpus`.

## Summary

`xfrm_state_update` replaces a larval (ACQ) SA with the new one whole. On a VALID SA it copies only the encap
template (when the type is the same), the care-of address (when the SA has one), the selector (for protocols
without an SPI), the lifetimes, the output mark and the if_id. Every other field the XFRM_MSG_UPDSA carries is
built into a new `xfrm_state`, checked, then discarded, and the reply is an ack: reqid, mode, the algorithms and
keys, the replay state, the flags and extra flags, and tfcpad.

## Code (v7.4-rc4)

- net/xfrm/xfrm_state.c:2249 `xfrm_state_update`. The ACQ case is :2271-2299, where `x` is inserted in `x1`'s
  place.
- :2302-2340 is the VALID case: `encap` (:2305-2310, -EINVAL if the encap type differs), `coaddr` (:2311-2313),
  `sel` (`!use_spi`, :2314-2315), `lft` (:2316), then `smark` and `if_id` when non-zero (:2324-2335). The new
  state is marked DEAD and dropped (:2337-2340).
- The callers are xfrm_user.c:1080 (`xfrm_add_sa` for XFRM_MSG_UPDSA) and af_key.c:1529 (SADB_UPDATE).
- The VALID arm dates from the 2.6.12 import (`1da177e4c3f4`). `6d8e85ffe178` (2018-06-29, "xfrm: Allow Set
  Mark to be Updated Using UPDSA") and `5baf4f9c0035` (2018-07-19, "xfrm: Allow xfrmi if_id to be updated by
  UPDSA") added the two late fields one at a time, which says the arm is a list of what may change.

## Seen live

- **`xfrmx/state-update-mark`:** pre `ip xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x100 reqid 1
  mode tunnel mark 7 mask 0xff enc "cbc(aes)" …`. Then `ip xfrm state update … spi 0x100 reqid 2 mode tunnel
  mark 7 mask 0xff enc …`.
  - Sent: XFRM_MSG_UPDSA with reqid 2. Acked (errno 0), rc 0.
  - Readback (the dump's NEWSA and `ip xfrm state list`): `reqid 1`.

## Expected vs actual

- **Expected:** either the update applies what it carries, or the fields it won't change are refused with an
  extack ("only lifetimes, encap, coaddr, output mark and if_id can be updated"). The kernel already refuses one
  of them, an encap type change, with -EINVAL.
- **Actual:** acked and silently ignored. `ip xfrm state update` (ip-xfrm(8): "update existing state in xfrm")
  takes the full `add` syntax, so a user who changes the reqid, key or mode gets rc 0 and an SA without the
  change.
- **Why it may be intended:** UPDSA follows PF_KEY's SADB_UPDATE (RFC 2367 §3.1.2). Its main job is to complete a
  larval SA, and for a mature SA it may change only what a key manager refreshes. The 2018 commits extended that
  list on purpose. Even so, the silence is the defect: nothing tells the caller which fields were dropped.

## Possible fix (not proposed upstream)

In the VALID arm, compare the fields that aren't copied (`props.reqid`, `props.mode`, the algorithms, `replay`,
`props.flags`, `tfcpad`) with `x1`'s. If any differs, return -EINVAL with an extack naming the field. That would
break a key manager that resends a whole SA with an unchanged reqid only if it changed something, which it
can't change today anyway. Check strongSwan's and libreswan's UPDSA use first.

## goip

goip sends the same UPDSA (byte-same in `internal/goip/testdata/ws-w5.txt`). It has nothing to copy or fix: the
behavior is the kernel's.
