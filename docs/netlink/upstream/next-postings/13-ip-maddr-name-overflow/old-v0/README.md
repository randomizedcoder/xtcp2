# Posting 13: `ip maddr` writes one byte past `m.name`

Tier 1 row 13 in [summary.md](../../../summary.md). Write-up:
[iproute2-print-json-bugs.md](../../../iproute2-print-json-bugs.md), bug P6.
Drafted and tested; effort XS.

## The bug

`read_igmp` (`ip/ipmaddr.c:152`) parses each /proc/net/igmp device line with
`sscanf(buf, "%d%s", &m.index, m.name)`. The procfs line prints the device as
`%d\t%-10s:`, so a name of 10 or more characters runs into its colon, and a
15-character name gives 16 characters plus a NUL — 17 bytes — into
`char name[IFNAMSIZ]`. One byte past the array. Nothing visible changes
(the byte after `name` is already 0), but it is a write past the array.

7.2.0 takes this path on every `ip maddr show`; 7.3.0 takes it only when the
`RTM_GETMULTICAST` dump fails. `5734dc8a` fixed the empty name, not this.
The `sscanf` itself dates from the initial 2004 revision (`aba5acdf`), so per
the rules the `Fixes:` tag is left out.

## The fix

Bound `%s` to `%15s`. Keep the existing trailing-colon removal for shorter
names. The diff changes only the conversion width.

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch: `0001-ipmaddr-bound-the-device-name-read-from-proc-net-igm.patch`. +1/-1: `%s` becomes `%15s`. The existing colon strip still handles names of 14 or fewer characters. No `Fixes:` (2004).

- [x] Checked: forcing the `/proc/net/igmp` path (strace
      `-e inject=sendto,sendmsg:error=EOPNOTSUPP`) with a 15-character dummy
      device gives identical output on stock and patched, and even ASan is
      silent: the extra NUL lands inside the same struct (`addr`). So there is
      no visible symptom, and the message claims only the 17-byte write.
      Lowest value of the 13.
- [x] checkpatch clean apart from the known noise (`Assisted-by`, `--no-tree`
      Fixes ids, unchecked-`sscanf` warning already in the existing code).
- [ ] On the day: `git fetch`; if `origin/main` moved, re-apply, re-run
      `format-patch`, re-read the diff. Then `git send-email` the file here.

## Send order

Thirteenth of the 13 planned postings. Last of Tier 1 that is planned; rows 14-16
(tipc #3 and two latent bridge rows) and Tier 2/3 stay in
[summary.md](../../../summary.md) unplanned.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `sscanf()` `%s` (or `%[`) with no field width into a fixed-size buffer.
Search: `git grep -n -E 'scanf\(' origin/main -- '*.c' ':!testsuite' | grep -E '%s|%\['` (21 hits read), and the multi-line form with `-A2`.

| Site | Verdict | How checked |
|---|---|---|
| ip/ipmaddr.c:152 `read_igmp()` | SAME BUG, fixed by this posting | by reading (17 bytes into 16) |
| ip/ipmaddr.c:107 `read_dev_mcast()`, 190 `read_igmp6()` (`%s` into the same `m.name[IFNAMSIZ]`) | already guarded by the kernel's format: `%-4d %-15s ...` in net/core/net-procfs.c:377 and net/ipv6/mcast.c:3035, no colon, so at most 15 characters | by reading (linux v7.4-rc4) |
| lib/names.c:31-38, lib/rt_names.c:49-52, tc/m_ematch.c:68, 106, misc/nstat.c:126, lib/bpf_legacy.c:2681 | already guarded: the destination is as large as the line buffer | by reading |
| misc/arpd.c:710 | already guarded: `buf[128]` into `ipbuf[128]`, `macbuf[128]` | by reading |
| misc/ss.c:5195 | already guarded: 256-byte line into `id[256]`, `rem[256]` | by reading |
| tc/m_ct.c:168 `ct_parse_helper()` | already guarded: `strlen(str) >= 32` rejected first | by reading |

Result: none. Not widened: lines 107 and 190 cannot overflow with the kernel's format. Giving them the same `%15s`
(+2/-2) would be consistency only; say so if a reviewer asks.
