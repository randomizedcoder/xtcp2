# Q40: hfsc prints two spaces before `default` and before `level`

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q40.

## The bug

`print_0xhex(PRINT_ANY, "default", " default %#llx ", ...)` (q_hfsc.c:111)
starts with a space after the header's own trailing one:
`qdisc hfsc 1: root refcnt 2  default 0x10`. The space came in with the JSON
conversion (3ebe6ec196b6, 2026-03).

Fix: drop the leading space of both formats: `default`, and (widened 2026-11-28)
` level %u ` in the class stats (q_hfsc.c:135). +2/-2. `Fixes: 3ebe6ec196b6`; its author
(Victor Nogueira) is on Cc.

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-hfsc-drop-the-extra-spaces-before-default-and-lev.patch`.

- [x] Real kernel (the commands in the message, run as written). Stock:
      `refcnt 2  default 0x10 `. Patched: `refcnt 2 default 0x10 `. JSON
      unchanged (`"default":"0x10"`). rc 0 both. ASan clean.
- [x] checkpatch: clean.
- [x] Widened 2026-11-28: the new sites were run stock against patched, plain and
      ASan; see "Sibling check" below. checkpatch clean on the new patch.
- [ ] Not changed: the JSON value is a string and the key is left out at 0
      (the other two parts of Q40). htb's `default` is the same string form, so
      a change is a design decision.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (one space in the qdisc line, one in each class stats line)
- Related: Q41, Q42 (same file; see the sibling check for the conflict). Seen while here, not in the write-up:
  3ebe6ec196b6 also changed the text from `default 10` (`%x`) to `default 0x10`,
  (the second space in ` period 0  level 0` is now part of this patch).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a format that starts with a space, printed right after a field that already ends in one (two spaces in the text).
Search: live, 36 qdisc setups (32 kinds) on dummy devices, `tc [-s|-d] {qdisc,class} show | grep -E '[^ ]  +[^ ]'`; and a script over a one-statement-per-line copy of every .c on origin/main for a `print_*()` whose format ends in a space followed by one whose format starts with one (13 hits: genl/ctrl.c 4, ip/iproute_lwtunnel.c 3, ip/ipaddress.c 2, tc/q_hfsc.c 1, tc/tc_util.c 1, ip/iproute.c 1, ip/ipmroute.c 1; only the tc ones were run).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_hfsc.c:108 `" default %#llx "` | this patch | ran |
| tc/q_hfsc.c:135 `" level %u "` after `"period %u "` / `"... bytes "` | SAME BUG, same commit (3ebe6ec196b6 turned `"level %u "` into `" level %u "`): WIDENED | ran: stock ` period 0  level 0`, patched ` period 0 level 0` |
| tc/q_netem.c:776 jitter `"  %s"`; q_netem.c:862-868 `ecn ` then ` gap` | same symptom (`delay 10ms  2ms`, `ecn  gap 1`), other qdisc, formats older than the JSON conversion | ran on stock |
| tc actions (`vlan  pop`, `mpls  pop`, `:  police`, `skbedit  priority`, nat, pedit, tunnel_key) | same symptom, other area; drafted as tc-action AC35, AC23, AC44, AC68 | by reading |
| ip/, genl/ hits of the script | cannot tell (not run; several are conditional prints) | - |

Result: widened (+1 site: q_hfsc.c:135). New subject `tc: hfsc: drop the extra spaces before "default" and "level"`, +2/-2. Follow-up: netem. Double spaces as a class are tree-wide (hfsc 2, netem 2, at least 7 action kinds): separate cleanup.

Re-run for the widened patch (plain and ASan): the commands in the message as written; stock `refcnt 2  default 0x10` and ` period 0  level 0`, patched one space each, also with traffic (`rtwork 70 bytes level 0`); `-j` unchanged; the nine-kind show output differs only in those lines; checkpatch clean; `git am` alone on origin/main.
After the widening this patch changes line 135, which is context for Q41 and Q42: each still applies alone, but Q41 and Q42 no longer apply on top of Q40 (checked with `git am`). Send the three as a series and rebase.
