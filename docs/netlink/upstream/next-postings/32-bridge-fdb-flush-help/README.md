# Posting 32: bridge vlan — "help" in the middle of a command drops the next word

**Not sent. Draft of 2026-12-29, one `[RFC PATCH iproute2]` on iproute2 main `dd6815bf` (v7.4.0); it also applies to
next `f12e5bf3`.** Sending is Dave's decision; [send.sh](send.sh) is a dry run only. The folder keeps its old name;
the patch no longer touches `bridge fdb flush`.

**Cut to one patch the same day.** The [duplicate search](../../summary.md#duplicate-search-2026-12-29) found that
Stephen Hemminger already posted the `bridge fdb flush` half, in
[5/7](https://ratatoskr.run/netdev/2026/08/17383989) of
[`[PATCH iproute2-next 0/7] cleanup help and exit codes`](https://ratatoskr.run/netdev/2026/08/17383984/t)
(2026-08-07). The two-patch draft and its test logs are in [old-v0/](old-v0/).

| | Stephen's 5/7 | This draft |
|---|---|---|
| `help` in `fdb_flush()` | `NEXT_ARG()` → `usage(true)` | left out |
| `help` in `vlan_modify()`, `vlan_option_set()`, `vlan_global_option_set()` | not changed | `NEXT_ARG()` → `usage()` |
| `usage()` in `bridge/vlan.c` | takes a `bool help`; help goes to stdout and exits 0 | not changed |

- The series is not in main or next. David Ahern reported a build failure in its patch 3/7 on 2026-08-11
  ([reply](https://ratatoskr.run/netdev/2026/08/17397055)); no newer version was found.
- **If a new version lands first, this patch does not build:** the three calls must become `usage(true)`, and the
  exit status in the tests becomes 0 instead of 255. Check for it again before any send.

This replaces B117 of the held [fdb flush series](../../kernel-postings/next-3/2-fdb-flush-safety/) (I9 in
[summary.md](../../summary.md)). B115 landed as [posting 22](../22-bridge-fdb-flush-ifindex/); B116 is covered by
Stephen's `eef522c8` ("bridge: fdb: validate VLAN ID arguments", next).

## The bug

In three `bridge vlan` commands the word `help` calls `NEXT_ARG()` and parsing goes on, so the word after it is
skipped. When that word is an option, it is lost and the command exits 0.

| Command (stock 7.4.0) | What happens |
|---|---|
| `bridge vlan add dev d0 vid 30 help pvid untagged` | vid 30 added untagged, not as PVID |
| `bridge vlan set dev d0 vid 20 help state 1` | state stays `forwarding` |
| `bridge vlan global set dev br0 vid 20 help mcast_snooping 0` | snooping stays 1 |

Where it came from: `vlan_modify()` from Vlad Yasevich's `9eff0e5c` (2013), copied into `vlan_option_set()`
(`04e2783d`, 2021) and `vlan_global_option_set()` (`dee5eb05`, 2021).

[0001](0001-bridge-vlan-print-usage-on-help.patch) changes the three sites, +3/-3. The AI disclosure sentence, the
test summary, Stephen's series, "What I may have wrong" and one question are below the `---`.

Not changed: `ip neigh add help ADDR ...` (`ip/ipneigh.c`) skips `help` the same way, but the next word is the
address, used as typed (rows `ne_add_*`). Other unknown words in `bridge/vlan.c` are also ignored; the notes say so.

## Tests

Run again on 2026-12-29 with this one patch:

- **VM** ([nix/microvms/fdb-help-patch-check.nix](../../../../../nix/microvms/fdb-help-patch-check.nix),
  `nix run .#microvm-x86_64-fdb-help-patch-check -- --out DIR`): 16 rows, each from the same starting state, stock
  and patched (nixpkgs builds of 7.4.0), readback after every command ([summary](verify/vm/summary.txt), one file
  per row and build in [verify/vm/](verify/vm/)). All 16 give the expected status. Stock exits 0 and drops the
  word in the three `bridge vlan` rows with `help`; patched prints the usage and exits 255 there, with the state
  unchanged. The other 13 rows, the fdb flush ones included, give the same status and readback on both.
- **ASan+UBSan** (clang 21, flags in `EXTRA_CFLAGS`, 48 `__asan_report` symbols in each binary), the same rows in
  `unshare -rn` with [asan-rows.sh](verify/asan-rows.sh): [16 of 16](verify/asan-rows.txt), no sanitizer report.
- [checkpatch](verify/checkpatch.txt) `--strict`: 0/0/0. [git am](verify/git-am.txt) clean on `dd6815bf` and
  `f12e5bf3`. [Dry run](verify/dry-run.txt): one mail, To netdev, Cc Stephen Hemminger, Ido Schimmel, Nikolay
  Aleksandrov and the bridge list (iproute2 `MAINTAINERS`), no server contacted.

## Critical review (2026-12-29)

1. **Accepted as a bug?** Perhaps, as a small one: an option is dropped and the command exits 0. The wider flush,
   which was the stronger example, is in Stephen's patch. No user has reported it and it is old; hence RFC.
2. **Tree and tag.** A user can see it with plain commands (S1), so main; RFC, no `Fixes:`, no stable (tool-found).
   Stephen's series was for next, so next is just as likely.
3. **What else changes?** `help` (and in `vlan_modify`/`vlan_option_set` any prefix of it, via `matches()`) now
   prints the usage and exits 255 instead of skipping a word. Nothing else.
4. **One thing?** Yes, one file and one pattern.
5. **Code does what the message says?** `usage()` ends in `exit(-1)` (`bridge/vlan.c:60`); the readbacks above.
6. **Test fails for the right reason?** Stock rows exit 0 with the word dropped and the readback shows it; state
   reset before every row and build.
7. **Could the run show a problem?** ASan build checked with `nm`; readbacks kept; no kernel side involved.
8. **Not covered:** ip neigh (above); unknown words in `bridge/vlan.c` (in the notes); tested on main only,
   `git am` on next.
9. **Still current?** On today's main and next. Duplicate: the fdb half was one and is dropped; lore itself was not
   searched (it refuses automated requests), so look for a v2 of Stephen's series in a browser first.

**Stephen's rules.** S1 main (user-visible); S2 not analyzer-only; S3 no tag; S4 the message names no commit (three
sites, from 2013 and 2021; listed here); S5 no shared helper; S6 every `help` → `NEXT_ARG()` site in the tree checked
(five: three changed, one in Stephen's series, ip neigh left with a reason); S7 no LLM trailer; S8 no test patch, no
comment.
