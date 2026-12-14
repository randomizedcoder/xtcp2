# W50: a second cake preset exits 255; `rtt` and a preset override each other

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W50.

## The bug

tc/q_cake.c:140-145: a second preset calls duparg(), which exits 255; every
other cake error returns 1. duparg's message also names the words the wrong
way round: `cake lan metro` prints `Error: duplicate "metro": "lan" is the
second value.` Meanwhile `rtt` and a preset write the same interval/target
with no duplicate check: `rtt 50ms lan` installs rtt 1ms, `lan rtt 50ms`
installs 50ms.

## No patch

Two separate questions, both conventions: the exit status (W4/W33) and
whether `rtt` + preset is last-wins or an error. Neither affects a
well-formed single-preset command, and changing either alters accepted
behaviour.

Direction, if wanted: replace duparg with `fprintf(stderr, "duplicate
preset ...\n"); return -1;` (fixes rc and wording), and treat `rtt` as a
member of the preset group (one duplicate check for both).

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0): `cake lan metro` message above, rc 255;
      `cake rtt 50ms lan` rc 0 reads back `rtt 1ms`; `cake lan rtt 50ms` rc 0
      reads back `rtt 50ms`; `cake bogus` `What is "bogus"?`, rc 1.
- [ ] No patch.

## Assessment

- Size: XS, needs discussion
- Repro: command
- Output change: exit status/message only (for the duparg half)
- Related: W33, W4, W47, W48

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a qdisc parser exits through duparg()/invarg().
Search: `git grep -c -E 'invarg\(|duparg' -- 'tc/q_*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_cake.c:141 duparg | the lead | ran stock |
| tc/q_mqprio.c:204 invarg | SAME KIND, drafted as W33 | ran stock |

Result: no new sites. (The reversed duparg wording is the caller passing
`(*argv, preset_set->name)`; duparg's other callers in ip/ were not checked.)
