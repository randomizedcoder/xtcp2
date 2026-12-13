# Posting 6: a too-long segs list installs truncated

Tier 1 row 6 in [summary.md](../../summary.md). Write-up:
[iproute2-lwtunnel-encap-parsing.md](../../iproute2-lwtunnel-encap-parsing.md),
bug #4. Drafted and tested; effort XS.

## The bug

The seg6, seg6local and rpl parsers copy `segs` into a 1024-byte buffer
without checking `strlcpy()`'s return value. Truncation can leave a valid but
different final address: a 1024-byte list ending in `2001:db8::1234:5678:9abc`
installs `2001:db8::1234:5678:9ab`.

Fix in hand: `0001-seg6-seg6local-rpl-refuse-a-segs-list-longer-than-th.patch`
(copied from [iproute2-lwtunnel/](../../iproute2-lwtunnel/)), +6/-3.
`Fixes:` tags `e8493916a8ed`, `8db158b9caac`, `9f91f1b7b81d` in the draft.

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch: `0001-iproute_lwtunnel-reject-a-segs-list-longer-than-the-.patch`. +6/-3, unchanged code. Subject retitled `iproute_lwtunnel: ...`, since it covers seg6, seg6local and rpl.

- [x] Repro with a 1024-char list (25 full-form addresses +
      `2001:db8::1234:5678:9abc`). Stock seg6 installs `... 2001:db8::1234:5678:9ab`;
      patched rejects it. Stock seg6local already fails on that list with a
      misleading "garbage" error, so the message makes no claim about it. rpl is
      not in this kernel.
- [x] checkpatch clean apart from the known noise (`Assisted-by`, `--no-tree`
      Fixes ids, kernel-only `strscpy` advice).
- [ ] On the day: `git fetch`; if `origin/main` moved, re-apply, re-run
      `format-patch`, re-read the diff. Then `git send-email` the file here.

## Send order

Sixth of the 13 planned postings. Last of the drafted lwt parser fixes. It has
no code dependency on posting 5; it waits for that one only to stay within the
two-open-postings limit.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a command word copied into a fixed buffer with `strlcpy()`/`strncpy()` and the truncation not checked, so a cut value is used.
Search: `git grep -n -E '^\s*(strlcpy|strncpy|strlcat|snprintf)\(' origin/main -- ':!include' ':!testsuite'` filtered for `argv|optarg|str` (142 hits read),
`git grep -c -E 'strncpy\((d|k|ind|kind), \*argv' origin/main`.

| Site | Verdict | How checked |
|---|---|---|
| ip/iproute_lwtunnel.c:1011, 1120, 1561 | SAME BUG, fixed by this posting | ran (seg6); by reading (rpl, seg6local) |
| ip/iproute_lwtunnel.c:1193 (ioam6 `freq`) | already guarded: `strlen()` test before the copy | by reading |
| tc/m_ct.c:41 `ct_parse_nat_addr_range()` | SAME BUG, other tool: 64-byte buffer, an IPv6 range can be 79 characters. `ct commit nat src addr 2001:0db8:0000:0000:0000:0000:0000:0001-2001:db8::0000:0000:0000:1234 pipe` installs the range end as `2001:db8::` | ran (stock, flower filter on a dummy device) |
| tc/m_ct.c:76 `ct_parse_nat_port_range()` | same code; a port range cannot reach 63 characters and stay valid | by reading |
| tc `dev` names: tc/tc_qdisc.c:71, 367; tc/tc_class.c:74, 408; tc/tc_filter.c:93, 422, 613; tc/m_mirred.c:197; tc/f_fw.c:99; tc/f_u32.c:1168 (`strncpy(d, *argv, sizeof(d)-1)`) | SAME BUG, tree-wide idiom: `tc qdisc add dev dummy0123456789xyz root pfifo limit 7` is rc 0 and configures `dummy0123456789` | ran (tc_qdisc.c:71); the others by reading |
| tc kind names: tc/tc_qdisc.c:136, tc/tc_class.c:108, tc/tc_filter.c:172, 500, tc/m_action.c:251, 638, 785, 800, tc/m_pedit.c:538, tc/tc_exec.c:96 | same idiom; a cut kind name is looked up and normally not found | by reading |
| genl/ctrl.c:385 `strlcpy(d, *argv, sizeof(d))` | same idiom, other tool: a family name cut to GENL_NAMSIZ | by reading |
| `snprintf()` path builders (lib/, ip/ipnetns.c, tc loaders) | different semantics | by reading |

Result: not widened (the three `segs` copies are the only unchecked copies of a command word in ip/). Follow-up: tc/m_ct.c:41.
Tree-wide (20 `strncpy(x, *argv, sizeof(x)-1)` sites in tc/, 10 of them device names): separate cleanup. None is in a drafted patch.
