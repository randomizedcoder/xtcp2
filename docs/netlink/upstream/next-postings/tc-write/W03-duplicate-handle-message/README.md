# W3: a duplicate `handle` or `parent` error names the keyword, not the value

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W3.

## The bug

tc/tc_qdisc.c:75: `duparg("handle", *argv)` runs before `NEXT_ARG()`, so the
message is `"handle" is the second value`. The `parent` arm and the class
`classid` arm check after NEXT_ARG.

Widened 2026-11-28: tc/tc_class.c:431 (`tc class show ... parent X parent Y`)
has the same order.

Fix: move `NEXT_ARG()` above the check, in both. +2/-2 (tc/tc_qdisc.c,
tc/tc_class.c). No `Fixes:` (both lines are from the 2004 import).

Not fixed here: the check tests a non-zero handle, so `handle 0: handle 1:`
is still accepted (sends 1:). Harmless; fixing it needs a flag.

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-name-the-value-in-the-duplicate-handle-and-parent.patch`
(subject: `tc: name the value in the duplicate handle and parent errors`).

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root handle 1: handle 2: pfifo`
      prints `Error: duplicate "handle": "handle" is the second value.`, rc 255.
- [x] Patched: `Error: duplicate "handle": "2:" is the second value.`, rc 255.
      Same under ASan/UBSan.
- [x] Regression: one handle; `handle` with no value (`Command line is not
      complete`, rc 255); `handle 0: handle 1:` (rc 0, as before).
- [x] 2026-11-28, widened patch: stock `tc class show dev lo parent 1: parent 2:`
      prints `Error: duplicate "parent": "parent" is the second value.`, rc 255;
      patched `... "2:" is the second value.`, rc 255. The qdisc case and the
      regressions above re-run, plus `class show dev lo parent 1:` (rc 0),
      `class show dev lo parent` (`Command line is not complete`). Same under
      ASan/UBSan. `git am` alone on origin/main: ok.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (error message)
- Related: W1 (same loop; W1 and series-1 0005 still apply on top of this)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `duparg("key", *argv)` called before `NEXT_ARG()`, so the message names the keyword.
Search: `git grep -n -E '\bduparg\(' origin/main -- ':!include/uapi'` (117 calls), each
checked by script for a `NEXT_ARG()` between the arm's `strcmp/matches(*argv, ...)` and the
call; the 36 hits without one were read.

| Site | Verdict | How checked |
|---|---|---|
| tc/tc_class.c:431 (`class show ... parent`) | SAME BUG, widened | ran stock and patched |
| all other tc/ calls (tc_qdisc, tc_class, tc_filter, tc_stab, m_police, m_mirred, m_estimator, f_bpf, m_bpf) | already right (NEXT_ARG first) | by reading |
| tc/q_cake.c:142 | different semantics (names both presets on purpose) | by reading |
| ip/ipaddress.c:2574, 2581 (`valid_lft`, `preferred_lft`) | SAME BUG, other tool | ran stock: `ip addr add 10.0.0.1/24 dev lo valid_lft 10 valid_lft 20` |
| ip/ipnetns.c:407, 418 (`target-nsid`, `nsid`) | SAME BUG, other tool | ran stock: `ip netns list-id nsid 1 nsid 2` |
| ip/xfrm_policy.c:266, 275, 288, 605, 615, 624, 633, 1068, 1083, 1183, 1190, 1197, 1284 | SAME BUG, other tool | ran stock for 266 (`ip xfrm policy get dir in dir out`); the rest by reading |
| ip/xfrm_state.c:381, 400, 824, 833, 1456 | SAME BUG, other tool | by reading |
| ip/iplink_netkit.c:98,127, iplink_vxcan.c:60, link_veth.c:57, ipmaddr.c:431, ipneigh.c:141,691, xfrm_policy.c:352, xfrm_state.c:495-511 | different semantics (no keyword/value pair; argv is already the value) | by reading |

Result: widened (+1 site: tc/tc_class.c:431). Follow-up: 22 sites in ip/ (ipaddress 2,
ipnetns 2, xfrm_policy 13, xfrm_state 5), another tool: a separate `ip:` cleanup.

Extended in W16 (2026-12-20): two of the xfrm sites are now pinned by workbench captures, the
same on two boots (kernel 7.3.1, ip 7.2.0). `xfrmx/xw1-policy-dir-twice` (`ip xfrm policy add
... dir out dir in`) prints `Error: duplicate "dir": "dir" is the second value.`, rc 255, and
`xfrmx/xw3-coa-dup` (`ip xfrm state add ... coa 10.0.0.1 coa 10.0.0.2 ...`) prints
`Error: duplicate "coa": "coa" is the second value.`, rc 255. Both are unchanged at upstream
HEAD (2026-12-16; ee771593 line numbers are one lower, e.g. xfrm_policy.c:265). The
"different semantics" xfrm_policy.c:352 row is a separate find: there `duparg("unknown")`
reports a word given once (X30 in ../../../iproute2-xfrm-objects.md).
