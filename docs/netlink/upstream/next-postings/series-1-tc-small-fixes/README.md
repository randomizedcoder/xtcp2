# Series 1: tc, four small fixes

`[PATCH iproute2 0/4] tc: four small fixes`, built 2026-11-28 on `origin/main`
`35033e47`. To netdev; Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim.
Messages lead with the code change, then the command that shows the problem.

| # | From | Change | +/- |
|---|---|---|---|
| 1/4 | [W22](../tc-write/W22-netem-duplicate-correlation/) | netem: count `TCA_NETEM_CORR` for `duplicate P C` | +1 |
| 2/4 | [W21](../tc-write/W21-sfq-avpkt-zero-sigfpe/) | sfq: reject `avpkt 0` (SIGFPE) | +1/-1 |
| 3/4 | [AC6](../tc-action/AC06-bad-action-exits-0/) | actions: `ls`/`flush` of an unknown kind exit 0 | +2 |
| 4/4 | [W1](../tc-write/W01-help-still-installs/) | `help` in qdisc/class/filter paths returns immediately | +5 |

The code is the same as in the per-finding folders; only the messages differ.

## Status (2026-11-27)

- [x] All four on one branch, built, each reproducer run stock vs patched in
      `unshare -rn` (plus: netem with and without correlation, sfq `avpkt 1000`,
      `actions ls action gact`, tbf `1mbit`/`100gbit`, `filter add help`).
- [x] The series applies to `origin/main` with `git am`.
- [x] checkpatch: only the expected unknown-`Fixes:`-id note on 1 and 2.
- [x] `git send-email --dry-run` with the real recipients: OK.
- [x] Review copies mailed to Dave only (list recipients moved to
      `X-Intended-To`/`X-Intended-Cc` headers). **Not sent to netdev.**
- [ ] On the day: `git fetch`, re-check it applies, then
      `git send-email 000*.patch` from this folder.

**2026-11-27 (evening):** messages shortened to one sentence of fix plus the
command; the cover letter notes that 3 and 4 have no `Fixes:` tag because the
code predates git. Checks re-run; second review copy mailed to Dave only.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47): now four patches

After Stephen widened our cast patch, each fix was checked for the same
pattern elsewhere. The series is now `[PATCH iproute2 0/4] tc: four small fixes`.

| Patch | Pattern and search | Result |
|---|---|---|
| 1/4 netem duplicate | an option with a correlation that does not set `present[TCA_NETEM_CORR]`; all arms of `netem_parse_opt()` read | none: delay, loss, reorder and corrupt set it |
| 2/4 sfq `avpkt 0` | integer division by a parsed value; `get_size(&avpkt` and every `/` and `%` by a variable in `tc/*.c` | none: red and gred reject 0, choke divides by it only in floating point (0/0 gives NaN and a clean rc 1), u32 `divisor 0` is rejected (ran) |
| 3/4 unknown action kind | error path that leaves `ret` at 0 in `tc_act_list_or_flush()` | none: the two `bad action` paths are the only ones; not searched tree-wide |
| 4/4 `help` | `usage()` with no return; script over every `usage`/`explain` helper that does not exit | **widened +3**: `tc qdisc|class|filter show dev X help` printed usage and then the dump (`tc_qdisc_list`, `tc_class_list`, `tc_filter_list`). Now +5/-0, subject `tc: return after usage() for help` |
| old 4/5 `get_rate64` | parsed double stored in an integer with no range check | **moved out**: `get_time()`, `get_time64()` and `get_time_rtt()` have the same gap, so the four go together as [series-2-lib-overflow](../series-2-lib-overflow/) |

Left alone in 4/4: four more `usage()` calls without a return sit in
"Garbage instead of arguments" branches (`tc_qdisc.c:168`, `tc_class.c:132`,
`tc_filter.c:215`, `:566`) that cannot be reached, since the kind lookup never
returns NULL. `m_skbedit`/`m_vlan` `usage()` exit.

- [x] Stock vs patched, `unshare -rn`: the three `show ... help` commands print
      the dump on stock and only the usage when patched (rc 0 both); plain
      `show` and `tc qdisc help` unchanged; reproducers for 1-3 unchanged.
- [x] `git am` on clean `origin/main`; checkpatch has only the expected
      unknown-`Fixes:`-id warnings; dry run OK (4 mails).
- [x] Review copies mailed to Dave only (2026-11-28).

Unsent.

**2026-11-28 (second review):** cover letter reworded: 3 and 4 have no
`Fixes:` tag because the code dates from the initial 2004 import (the
commits are in the history, so "predates git" was wrong). Patches unchanged.
`choke ... avpkt 0` re-run on stock: clean rc 1, no trap.

**2026-11-28 (third review):** 1/4 message made exact: the duplicate
correlation is lost only when given on its own (`delay 10ms 2ms 30%
duplicate 10% 25%` works on stock, ran). Code unchanged.

## Sent (2026-11-29)

**SENT 2026-11-29 15:21 PST** to netdev (Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim): `[PATCH iproute2 0/4] tc: four small fixes`, cover Message-ID `20261129232116.3399352-1-…`, on `origin/main` `35033e47`. Awaiting review.
If a v2 is needed: new thread, `v2` in the subject.

## Applied (2026-11-30)

All four are on `origin/main`: `59ea0e03`, `8685b44b`, `c4d6334c`, `3f4b36e5`. Done.

**2026-12-02:** Stephen rewrote `main`; the four are now `ed23de5b`, `afc6b131`, `55c024f3`, `d7ea8edf` (same diffs, his Signed-off-by added).
