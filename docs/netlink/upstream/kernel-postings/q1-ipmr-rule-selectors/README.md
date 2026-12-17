# q1: ipmr/ip6mr rules accept selectors they ignore (MU2) — a question

**Status (2026-12-16): reviewed, question rewritten, ready as a question. Not sent.** Low priority: P3.

## Critical review (2026-12-16)

Verdict: **ready as a question, low priority.** A patch would refuse requests that succeed today for a rule type
that has ignored these fields since it was added, so asking first is right.

- Re-run on the host kernel 7.3.5 on 2026-12-16: same result. The code is unchanged in net-next `23a60e911818`.
- Cc filled in from `get_maintainer.pl -f net/ipv4/ipmr.c -f net/ipv6/ip6mr.c`: David Ahern and Ido Schimmel.
  (Dave to confirm.)
- The mail is cut from 55 lines to 30: one run, one paragraph of code, one question. The old draft
  ([old-v0/email-draft.txt](old-v0/email-draft.txt)) had a stray sentence ("GENL extack aside") and file:line
  lists that go stale.
- It now says what was run (tos) and what was only read (FRA_SRC, FRA_DST).
- lore (`ipmr_rule`, `ip6mr_rule`, `mrule` since 2026-08): nothing.
- Likely answer: "intended; a net-next patch with an extack is fine". Expect little interest.

The sections below are the 2026-12-15 record.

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
