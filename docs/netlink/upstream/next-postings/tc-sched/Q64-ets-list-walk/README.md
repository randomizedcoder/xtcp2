# Q64: the ets quanta and priomap walks step by the wrong attribute

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q64.

## The bug

Each iteration runs `parse_rtattr()` over everything from the offset on and
prints the first band it finds, but advances by the length of the attribute
*at* the offset, plus a fixed 3 for the priomap (q_ets.c:229-234, 258-263).
A foreign attribute between two bands prints the next band twice; a priomap
band that is not 1 byte long lands the next offset inside an attribute.

Fix: walk both lists with `RTA_OK()`/`RTA_NEXT()`, print each band attribute
once, skip other types. +12/-38. `Fixes: d2773f126154` (2020).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-ets-walk-the-quanta-and-priomap-lists-by-attribut.patch`.

- [x] Crafted dump replies (`tools/craft.py`, fed through `tools/shim.c`).
      `q64-foreign`: stock `quanta 1500 3000 3000 priomap 0 2 2`, patched
      `quanta 1500 3000 priomap 0 2`. `q64-len4` (4-byte priomap band): stock
      "!!!Deficit 5", "No ETS priomap band", UBSan misaligned rtattr access at
      q_ets.c:263; patched `priomap 1 2`, no report.
- [x] Real qdisc (`ets bands 3 strict 1 quanta 1500 3000 priomap 2 1 0`): text
      and JSON identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: S (rewrites two small functions)
- Repro: crafted message
- Output change: none for kernel-sent messages. The "No ETS band quantum" /
  "No ETS priomap band" errors go away: a list with no band prints an empty list.
- Related: supersedes Q47 (the error paths it fixes are removed). Conflicts
  with Q47's patch.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a list walked by offset: `parse_rtattr()` over the remainder from each offset, then the offset advanced by a length computed some other way.
Search: `git grep -n -E 'RTA_LENGTH\(RTA_PAYLOAD\(|offset \+= |off \+= RTA|\+= RTA_ALIGN\(|RTA_DATA\([a-z_]+\) \+ ' origin/main -- ':!include/uapi'` (21 lines, each read).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_ets.c:232-234, 261-263 | this patch | ran (crafted) |
| tc/q_gred.c:308-313 `gred_parse_vqs()` (same construction, copied) | SAME BUG; drafted as tc-aqm Q71 (stops at a malformed entry; does not rewrite the walk) | by reading |
| tc/f_flower.c:2686-2696 geneve options (`offset += data_len + 20`) | SAME BUG, other area; drafted as tc-flower FL10 | by reading |
| tc/m_tunnel_key.c:571-581 geneve options | SAME BUG, other area; drafted as tc-action AC46 | by reading |
| ip/iproute_lwtunnel.c:618-626 `lwtunnel_print_geneve_opts()` (third copy of the geneve walk; CLASS, TYPE, DATA read untested, fixed `+ 20` step) | SAME BUG, other tool (ip); no draft found | by reading |
| ip/ipnexthop.c:475-481, ip/xfrm_policy.c:798, ip/xfrm_state.c:1213, lib/libnetlink.c:1580, tc/q_mqprio.c:354,409, tc/q_netem.c:694 | different semantics (copy sizes, message buffers, attributes after a fixed struct) | by reading |

Result: follow-up: ip/iproute_lwtunnel.c:618-626. Cross-reference: tc-aqm Q71, tc-flower FL10, tc-action AC46. Not widened.
