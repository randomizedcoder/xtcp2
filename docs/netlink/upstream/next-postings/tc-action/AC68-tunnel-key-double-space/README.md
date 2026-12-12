# AC68: `tunnel_key  set` and `tunnel_key  unset` have two spaces

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC68.

## The bug

The kind is printed `"%s "` and the mode `" %s"`. Every later field has its own leading space.

Fix: kind as `"%s"`. +1/-1. `Fixes: a99ebeeef2c9` (2020).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-tunnel_key-print-one-space-between-the-kind-and-t.patch`.

- [x] Stock: `action order 0: tunnel_key  unset pipe`. Patched: `tunnel_key unset pipe`; `tunnel_key set`. rc 0.
- [x] The message's example was run as written.
- [x] `-br`: `tunnel_key \t index 1` -> `tunnel_key\t index 1`. A crafted unknown mode: `tunnel_key pipe`.
- [x] Regression: `-j` identical; other kinds identical.
- [x] tdc: 24 patterns use `tunnel_key.*set`; the 7 with `tunnel_key set` all expect 0 matches after a failed
      add (patterns read, tdc not run).
- [x] checkpatch: clean. Builds with no new warnings.
- [ ] ASan build not run (format only).

## Assessment

- Size: S
- Repro: command
- Output change: text
- Related: AC35, AC23 (siblings, other half), AC44 (pedit, not patched because tdc matches its double space), AC50.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: two spaces between the kind and the next word (`"%s "` then a format with a leading space)

Search: `git grep -n '"kind"' origin/main -- 'tc/m_*.c'`; live `filter show` of 17 kinds on stock, `cat -A` (`/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/8f828a6f-94b0-49d6-928e-74962bbb00a2/scratchpad/tc-actB-work/sib-live-all.sh`; mpls did not load here)

| Site | Verdict | How checked |
|---|---|---|
| tc/m_tunnel_key.c:696 | this patch | ran |
| tc/m_pedit.c:755 (`:  pedit`) | same; AC44, no patch (tdc matches it) | ran |
| tc/m_vlan.c, m_mpls.c, m_police.c, m_skbedit.c (`vlan  pop`, `:  police`, `skbedit  priority`) | same; AC35, no patch (tdc: 31 + 4 patterns) | ran, except mpls: by reading |
| tc/m_nat.c:147 (`:  nat`) | same; AC23 | ran |
| gact, mirred, csum, connmark, ctinfo, sample, simple, skbmod, bpf, ife, ct | one space | ran |

Result: none new. Note the inconsistency: AC35 and AC44 hold their fixes back because tdc matches the double space, while this patch goes ahead (its README counts the tdc patterns); the three should be decided together

Unsent.
