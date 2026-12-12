# AC65: bpf action ends with `"\n "`: the next line starts with a space

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC65.

## The bug

`bpf_print_opt()` ends with `print_string(PRINT_FP, NULL, "%s", "\n ")`. The space starts the
next line (` \tnot_in_hw`), and `-o` keeps the newline.

Fix: `print_nl()`. +1/-1. `Fixes: 46031294e3e2` (2024, which only wrapped the older `fprintf(f, "\n ")`;
its author is already in Cc).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-bpf-end-the-action-with-print_nl.patch`.

- [x] Stock: ` \tnot_in_hw`; `-o` breaks after `bind 1`. Patched: `\tnot_in_hw`; `-o` on one line. rc 0.
- [x] The message's example was run as written.
- [x] Regression: `-j` identical; other kinds identical. tdc bpf patterns end `.*index N ref` (read, not run).
- [x] checkpatch: clean. Builds with no new warnings.
- [ ] ASan build not run (format only).

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text
- Related: AC63.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an action that ends with a literal `"\n "` (the space starts the next line, and `-o` does not replace the newline)

Search: `git grep -n -E 'print_[a-z0-9_]+\((PRINT_ANY|PRINT_FP),[^;]*\\n' origin/main -- ':!include/uapi'` (130 lines, 38 files; tc 23); `git grep -n -E '"[^"]*\\n' origin/main -- 'tc/m_*.c'` read by hand; `git grep -n -E '\\n +"' origin/main -- tc`

| Site | Verdict | How checked |
|---|---|---|
| tc/m_bpf.c:204 | this patch | - |
| tc/m_skbmod.c:230 (`"\n"`) | the newline half, fixed by AC26 | AC26 patch read |
| tc/m_gate.c:534 | the newline half, fixed by AC61 | - |
| tc/m_ematch.c:483 (`"\n  "`) | different semantics: an indent for the next ematch line, no JSON, no `-o` handling there at all | by reading |
| the other action printers' last line | already use print_nl() | live `filter show` of 17 kinds on stock, `/tmp/claude-1000/-home-das-Downloads-xtcp2-docs-netlink-upstream/8f828a6f-94b0-49d6-928e-74962bbb00a2/scratchpad/tc-actB-work/sib-live-all.sh` |

Result: none (the literal-newline idiom in general is tree-wide; see AC42)

Unsent.
