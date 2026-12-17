# q2: ILA_CMD_ADD requires no attribute (IL4) — a question

**Status (2026-12-16): reviewed, dropped. Not sent.**

## Critical review (2026-12-16)

Verdict: **drop.** Do not send this question.

- The only way a user reached it was the `ip ila` parse-error bug, and that fix is applied (iproute2 main
  `282a6080`, "ip: ila: do not send the request after a parse error"). What is left needs a hand-built netlink
  request.
- `net/ipv6/ila/` has no `MAINTAINERS` entry of its own (only the general networking maintainers); the list has
  had no ILA patch or discussion since at least 2026-08. A question there is unlikely to get an answer, and an
  all-zero mapping harms nobody.
- If it is ever wanted, it is a one-line net-next patch (`GENL_REQ_ATTR_CHECK`), not a question.

The old draft is in [old-v0/email-draft.txt](old-v0/email-draft.txt). The sections below are the 2026-12-15
record.

## The question

`ILA_CMD_ADD` with no attributes at all succeeds and stores the
all-zero mapping (locator 0, locator match 0, no device, csum-mode
no-action, ident-type use-format). ip reaches it whenever its argument
parsing fails (IL3: ip prints the error and sends the empty request
anyway — the iproute2 side is posted as 6/15 of the 2026-12-13
small-fixes series), and a raw netlink user reaches it directly. The
question asks whether an all-defaults mapping is meaningful; if not,
the add should require `ILA_ATTR_LOCATOR` (and `LOCATOR_MATCH`?) with
an extack naming the missing attribute — `GENL_REQ_ATTR_CHECK` exists
for exactly this.

## Verification

- `verify/code-recheck.txt` — the finding re-checked on net
  `4f5fcf28ef40` and net-next `078098e3d3c7` (2026-12-15):
  `parse_nl_config` is identical on both tips, the policy marks nothing
  required, and `GENL_REQ_ATTR_CHECK` is confirmed at
  include/net/genetlink.h:167 with users in net/core/netdev-genl.c.
- `verify/lore-search.txt` — no duplicate discussion; the only hit in
  the window is our own 6/15 (the iproute2 IL3 half, posted 2026-12-13).
- The trigger: the recorded live run (2026-12-09, kernel 7.3.1, ip
  7.2.0: rc 0, the list readback shows `0:0:0:0  0:0:0:0  *  no-action
  use-format`) stands — the `ila` module cannot be inserted from this
  host's user namespace, and the code is unchanged on both tips.

## Before any send

The `Cc:` line in `email-draft.txt` is a **placeholder** — Dave to fill
in the MAINTAINERS of `net/ipv6/ila/`. The question also names
`ILA_CMD_DEL` (it shares `parse_nl_config`), so the same decision
applies there. Then a `git send-email --dry-run`, and the send
decision.
