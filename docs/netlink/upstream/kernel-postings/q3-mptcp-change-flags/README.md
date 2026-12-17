# q3: endpoint set-flags clears both toggles (MP8), empty SET_LIMITS acks (MP9) — a question

**Status (2026-12-16): question drafted, held — no mail sent.** The
queue's decision (2026-12-10, via the P2 row) is that MP8 starts as a
question on the list, not a patch: the fix is either an iproute2
read-modify-write or a kernel mask attribute, and which one is right is
the maintainers' call. MP9's two acceptances ride along in the same
mail.

## The question

`ip mptcp endpoint change id 1 nofullmesh` clears **backup as well**:
iproute2 maps `nobackup`/`nofullmesh` to no flag and sends
`MPTCP_PM_ADDR_ATTR_FLAGS 0`, and the kernel's set-flags path applies
the whole `BACKUP|FULLMESH` mask from the request — "neither", not
"clear one". The uapi has no way to say which flag to clear, and
iproute2 has no way to read-modify-write (an `endpoint show` parse, or
a dump-and-merge). So:

- if the intended contract is "the caller sends the complete
  backup+fullmesh state", iproute2 should merge the request with the
  stored entry (or refuse the ambiguous bare `no*` word);
- if one flag should be clearable alone, the uapi needs a mask
  attribute or separate clear bits.

## The smaller acceptances (MP9, iproute2 side)

- `ip mptcp endpoint flush junk` flushes: `mptcp_addr_flush()`
  ignores its arguments (ipmptcp.c:351).
- `ip mptcp limits set` with no keyword is acked as a no-op:
  `mptcp_parse_limit()` returns whether anything was parsed, but the
  caller only checks for an error, so the empty SET_LIMITS is sent —
  and the kernel rewrites the current values when neither attribute is
  present (net/mptcp/pm_kernel.c:1419-1443), so it succeeds doing
  nothing. Should the empty set be refused?

## Verification

- `verify/code-recheck.txt` — both sides re-read on the current tips
  (2026-12-16): kernel net `b6a9fa34ce41` = v7.4-rc4 and net-next
  `a53bed0517b2` (the set-flags and set-limits code identical there),
  iproute2 main `ee771593` (ipmptcp.c unchanged since `2dbc6c90`
  2022-02-23, "mptcp: add fullmesh support for setting flags").
- `verify/lore-search.txt` — the mptcp subject walk (370 hits back
  into October, the keyword pass over the endpoint/flags/limits ones)
  finds no discussion of the set-flags semantics; the only limits
  thread is the JSON fix we already record as fixed by someone else.
- The trigger: the recorded live runs (2026-12-09, kernel 7.3.1, ip
  7.2.0) stand — `mptcpwrite/change-nofullmesh`, `change-nobackup`,
  `flush-junk`, `limits-empty`. The kernel selftests map the `no*`
  words the same way (`pm_nl_ctl.c`'s set_flags accepts the token but
  sets no flag) and only ever clear a lone flag, so the both-flags
  case the workbench row shows is untested there.

## Before any send

The `Cc:` line in [email-draft.txt](email-draft.txt) carries the
MAINTAINERS entry for NETWORKING [MPTCP] as read from the tree
(Matthieu Baerts, Mat Martineau, reviewer Geliang Tang, the mptcp
list) — Dave to confirm before sending. Then `git send-email
--dry-run`, and the send is a by-hand step.
