# q1: ipmr/ip6mr rules accept selectors they ignore (MU2) — a question

**Status (2026-12-15): question drafted, held — no mail sent.** MU2 is
[recorded](../../kernel-ipmr-rule-selectors-ignored.md) as a behaviour
change, and the queue's decision (2026-12-10) is that MU2 and IL4 start
as questions on the list, not patches: "a question, not a patch."

## The question

`RTM_NEWRULE` for the multicast routing families
(`RTNL_FAMILY_IPMR`/`RTNL_FAMILY_IP6MR`) accepts `tos` — and, raw, a
source or destination prefix — and silently drops it. The stored rule
matches everything; two rules that differ only in those fields compare
equal (the second add is `EEXIST`), and a delete naming one deletes the
other. The unicast rule ops store and match these fields and refuse
what they cannot honour.

The question asks whether "a multicast rule matches everything" is
intended, and if so whether the multicast ops should refuse the
ignored selectors with an extack; if not, the wanted fix is the larger
"store and match them" change.

## Verification

- `verify/code-recheck.txt` — the finding re-checked on net
  `4f5fcf28ef40` and net-next `078098e3d3c7` (2026-12-15): the rule ops
  are unchanged on both tips; the net↔net-next ipmr.c diff is
  unrelated.
- `verify/trigger.txt` — the trigger re-run live on host kernel 7.3.5
  (2026-12-15), matching the recorded run (7.3.1): `tos 0x10` rc 0, the
  readback shows `from all`, a differing-tos rule is `EEXIST`.
- `verify/lore-search.txt` — no duplicate discussion in the netdev
  window back to the start of November 2026.

## Before any send

The `Cc:` line in `email-draft.txt` is a **placeholder** — Dave to fill
in the MAINTAINERS of `net/ipv4/ipmr.c` and `net/ipv6/ip6mr.c` (the
`ip mrule` client-side gap is also `ip`'s `MU1`, but no iproute2 patch
is proposed: ip already refuses `from`/`to` before sending). Then a
`git send-email --dry-run`, and the send decision.
