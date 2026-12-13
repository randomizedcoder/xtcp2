# Posting 2: seg6local next-csid SIGSEGV

Tier 1 row 2 in [summary.md](../../summary.md). Write-up:
[iproute2-lwtunnel-encap-parsing.md](../../iproute2-lwtunnel-encap-parsing.md),
bug #1. **Sent 2026-11-23**, Cc also Paolo Lungaroni (author of the fixed commit).

## The bug

When `flavors next-csid` (or `flavors next-csid lblen N`) ends the command,
`seg6local_parse_flavors()` advances past argv's terminating NULL and passes it
to `strcmp()`. SIGSEGV, e.g.:

    ip -6 route add 2001:db8:2::/64 dev lo encap seg6local action End \
      flavors next-csid

Fix: `0001-seg6local-fix-crash-when-next-csid-ends-the-command.patch`, +2/-2.
Guard the two `strcmp(*argv, ...)` calls with `argc > 0`. It replaces the
earlier +4/-6 draft in [iproute2-lwtunnel/](../../iproute2-lwtunnel/), which
reworked the argv stepping.

## Remaining work before sending

- [x] Regenerated standalone on `87cb3f41` (2026-11-22): subject
      `[PATCH iproute2] seg6local: fix crash when next-csid ends the
      command`, To netdev, Cc Stephen Hemminger and David Ahern. The patch file
      here is the standalone patch.
- [x] Repro captured (2026-11-22, `unshare -rn`, `dev lo`):

      | args after `action End` | stock | patched |
      |---|---|---|
      | `flavors next-csid` | SIGSEGV (139) | 0 |
      | `flavors next-csid lblen 32` | SIGSEGV (139) | 0 |
      | `flavors next-csid lblen 32 nflen 16` | 0 | 0 |
      | `flavors next-csid nflen 16` | 0 | 0 |
      | `flavors next-csid [lblen 24\|nflen 8] count` | 0 | 0, same readback |
      | `lblen` or `nflen` missing a value, bad value, duplicate, junk | 255 | 255, same message |

- [x] checkpatch: only the `Assisted-by` and `--no-tree` Fixes-id noise.
      `git send-email --dry-run` OK.
- [x] **Sent 2026-11-23** with `git send-email` (SMTP 250), `origin/main` still
      `87cb3f41`. Awaiting review.

## Send order

Sent alongside posting 1. Postings 4-6 and the lwtunnel follow-ups wait
until this lands, within the two-open-postings limit.

## Review (2026-11-24)

Frank Dressler (not a listed maintainer) replied: the fix works; he suggests the
usual `while (NEXT_ARG_OK())` loop, which also fixes `lblen`/`nflen` ordering.
Our reply, sent the same day, is in `reply-2026-11-24-frank-dressler.txt`: keep
this patch, follow up with the loop ([2b](../2b-lwtunnel-flavors-any-order/)),
or send a v2 if people prefer a single patch. Waiting on Stephen or David.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `*argv` passed to `strcmp()` after `NEXT_ARG_FWD()` (or a bare `argv++`) with no `argc` check.
Search: `git grep -n -A4 'NEXT_ARG_FWD()' origin/main -- ip tc lib bridge misc genl tipc rdma devlink` (53 sites),
`git grep -n -A3 -E 'argc--(;|,) *argv\+\+|^\s*argv\+\+;|^\s*argc--;' origin/main -- ip tc lib bridge misc genl tipc`,
plus a run of every prefix of 34 `ip` and 26 `tc` command lines on the stock ASan build (all encap types, ioam, macvlan, mptcp, stats; 20 action kinds, u32, bpf, qevent).

| Site | Verdict | How checked |
|---|---|---|
| ip/iproute_lwtunnel.c:1437, 1447 | SAME BUG, fixed by this posting | ran (stock ASan: SEGV in strcmp) |
| ip/ipioam6.c:291, 316; ip/iplink_macvlan.c:151; ip/iproute_lwtunnel.c:1266 | already guarded (`NEXT_ARG_OK()` first) | by reading, and ran |
| lib/bpf_legacy.c:864-916; tc/m_action.c:312-327; ip/ipmptcp.c:640-676 | already guarded (`argc > 0 &&` / `*argv &&` / `argc == 0`) | by reading; m_action and ipmptcp also ran |
| tc/m_ctinfo.c:76, 92 | already guarded (`get_u32()` rejects NULL) | by reading, and ran |
| ip/iproute_lwtunnel.c:1630 (mpls), 2003-2031 (ila) | already guarded (`while (argc > 0)`) | by reading, and ran |
| tc/f_u32.c:242, 274, 305, 423 | already guarded (`get_u32()` rejects NULL) | by reading |
| every other prefix in the sweep | no crash | ran |

Result: none. The two sites in the posting are the only ones found. Sent posting: patch file not changed.

## Applied (2026-12-01)

On `origin/main` as `20955538` (patchwork-bot mail 2026-12-01; checked against `d7e038f9` on 2026-12-02). Done.
