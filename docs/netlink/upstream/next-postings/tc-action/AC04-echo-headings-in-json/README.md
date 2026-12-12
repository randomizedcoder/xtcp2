# AC4: `Added action`, `Deleted action` and `Flushed table` are written into `-j -echo` output

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC4.

## The bug

`print_action()` writes the four headings with `fprintf(fp, ...)`. With `-echo`, `rtnl_echo_talk()` calls it
inside a JSON object, so under `-j` the text lands inside the JSON.

Fix: use `print_string(PRINT_FP, ...)` for the four strings, and print the rest of the flush line (` gact (N entries)`, in `tc_print_action_flush()`) only when not in JSON, so all of it is text only. 1 file(s), +6/-5. `Fixes:` 071144c0bbb9 (2024, Victor Nogueira, added to Cc).

Patch: `0001-tc-actions-keep-the-echo-headings-out-of-JSON-output.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- JSON, run as root in a VM (2026-11-28; qemu, kernel v7.4-rc4, the stock and patched builds): stock `tc -j -echo actions add action gact drop index 2` -> `[{{"total acts":0}Added action ,{"actions":[...]}}]`; replace and del the same with `Replaced action ` / `Deleted action `; `tc -j -echo actions flush action gact` -> `[{{"total acts":0}Flushed table ,{ gact (2 entries)\n}}]`. Patched: `[{{"total acts":0},{"actions":[...]}}]` and, for the flush, `[{{"total acts":0},{}}]`. Text `-echo` add, del and flush identical to stock.
- **Still not valid JSON after this patch**: under `-echo` the two nameless objects of `print_action()` sit inside the object `rtnl_echo_talk()` opens (`{{...},{...}}`). That is a separate problem (see the sibling check).
- Text: crafted record read with `tc monitor file` (RTM_NEWACTION with NLM_F_CREATE; RTM_DELACTION with NLM_F_ROOT) prints `Added action ` and `Flushed table  gact (4 entries)` byte-identical, stock and patched.
- checkpatch: clean (no-tree mode did not flag the `Fixes:` id).

## Assessment

- Size: S
- Repro: command (needs root: `tc -j -echo actions add ...`); crafted message (text)
- Output change: JSON (the stray text goes away; no key replaces it)
- Related: A fuller fix would add an event key and the flushed kind and count to the JSON; that is a design choice. Conflicts textually with AC3, AC5, AC11 and tc-monitor MO09 (MO09 changes the same flush line); each applies alone.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: event text written with `fprintf()` in a printer that `-j -echo` (`rtnl_echo_talk()`) reaches.

Search: `git grep -nE 'f?printf\((fp|f|stdout)?,? ?"(Deleted|Added|Replaced|Flushed|deleted|added|Removed|New|Del)[a-z]* ' origin/main -- ':!include/uapi'`; `git grep -n rtnl_echo_talk origin/main`; `git grep -nE '"(Deleted|deleted|Added|added|Replaced|Flushed)[ "]' origin/main`; raw `fprintf(f|fp, ...)` lines in the six echo printers.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_action.c:486 ` %s (%d entries)\n` (the rest of the flush line) | SAME BUG | ran (VM, root): `tc -j -echo actions flush action gact` -> `Flushed table ,{ gact (2 entries)` |
| tc/tc_filter.c:284, 296; tc_qdisc.c:250, 260; tc_class.c:334 | already guarded (`print_bool(PRINT_ANY, "deleted", ...)`) | by reading |
| ip/ipaddress.c, iplink.c, ipnexthop.c, iproute.c, iprule.c (the other echo printers) and 13 more `"Deleted "` sites in ip/ and bridge/ | already guarded (`print_bool(PRINT_ANY, "deleted", "Deleted ", true)`) | by reading |
| ip/xfrm_state.c:1015, xfrm_policy.c:541, xfrm_monitor.c:105, 132 | different semantics: xfrm has no JSON output | by reading |
| tc/m_action.c:555, 584 nameless `open_json_object(NULL)` inside the echo object | different fix: `-j -echo actions ...` is `[{{"total acts":0},{"actions":[...]}}]`, not valid JSON, with or without this patch | ran (VM, root) |

Result: widened (+1 site: m_action.c:486, the flush line). Follow-up: the nested nameless objects under `-j -echo` (needs a decision on the JSON shape; AC1 is the related no-patch folder). The widening makes this patch touch the line that AC5 has as context and that tc-monitor MO09 changes.

Unsent.
