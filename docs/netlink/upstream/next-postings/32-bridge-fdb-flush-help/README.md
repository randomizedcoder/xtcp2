# Posting 32: bridge — "help" in the middle of a command drops the next word

**Not sent. Draft of 2026-12-29, `[RFC PATCH iproute2 0/2]` on iproute2 main `dd6815bf` (v7.4.0); both patches
also apply to next `f12e5bf3`.** Sending is Dave's decision; [send.sh](send.sh) is a dry run only.

This replaces B117 of the held [fdb flush series](../../kernel-postings/next-3/2-fdb-flush-safety/) (I9 in
[summary.md](../../summary.md)). B115 landed as [posting 22](../22-bridge-fdb-flush-ifindex/); B116 is covered by
Stephen Hemminger's `eef522c8` ("bridge: fdb: validate VLAN ID arguments", next), so it is dropped.

## The bug

In `bridge fdb flush` and three `bridge vlan` commands, the word `help` calls `NEXT_ARG()` and parsing goes on, so
the word after it is skipped. When that word is a selector or an option, it is lost and the command exits 0.

| Command (stock 7.4.0) | What happens |
|---|---|
| `bridge fdb flush dev br0 help permanent` | all 10 test entries flushed (`flush dev br0 permanent` removes 3) |
| `bridge fdb flush dev br0 help dynamic` | all 10 flushed |
| `bridge vlan add dev d0 vid 30 help pvid untagged` | vid 30 added untagged, not as PVID |
| `bridge vlan set dev d0 vid 20 help state 1` | state stays `forwarding` |
| `bridge vlan global set dev br0 vid 20 help mcast_snooping 0` | snooping stays 1 |

Where it came from: `bridge/fdb.c` with the flush command, Nikolay Aleksandrov's `6e1ca489c5a2` (2022; reshaped by
`f1160a0f`, 2023); `bridge/vlan.c` `vlan_modify()` from Vlad Yasevich's `9eff0e5c` (2013), copied into
`vlan_option_set()` (`04e2783d`, 2021) and `vlan_global_option_set()` (`dee5eb05`, 2021).

| Patch | Change |
|---|---|
| [0001](0001-bridge-fdb-print-usage-on-help-in-flush.patch) bridge: fdb: print usage on help in flush | `NEXT_ARG()` → `usage()`, +1/-1 |
| [0002](0002-bridge-vlan-print-usage-on-help.patch) bridge: vlan: print usage on help | the same at three sites, +3/-3 |
| [0000](0000-cover-letter.patch) cover | AI disclosure sentence, test summary, "What I may have wrong", one question |

Not changed: `ip neigh add help ADDR ...` (`ip/ipneigh.c`) skips `help` the same way, but the next word is the
address, used as typed (rows `ne_add_*`). Other unknown words in `bridge/vlan.c` are also ignored; left alone and
said in the cover.

## Tests

- **VM** ([nix/microvms/fdb-help-patch-check.nix](../../../../../nix/microvms/fdb-help-patch-check.nix),
  `nix run .#microvm-x86_64-fdb-help-patch-check -- --out DIR`): 16 rows, each from the same bridge with ten fdb
  entries, stock and patched (nixpkgs builds of 7.4.0), readback after every command
  ([summary](verify/vm/summary.txt), one file per row and build in [verify/vm/](verify/vm/)). All 16 rows give
  the expected status. Stock exits 0 and drops the word in the five `help` rows; patched prints the usage and
  exits 255 there, with the state unchanged. The other 11 rows give the same status and readback on both.
- **ASan+UBSan** (clang 21, flags in `EXTRA_CFLAGS`, 48 `__asan_report` symbols in each binary), the same rows in
  `unshare -rn` with [asan-rows.sh](verify/asan-rows.sh): [16 of 16](verify/asan-rows.txt), no sanitizer report.
  The host already had `bridge` and `dummy` loaded; nothing was loaded for this.
- [checkpatch](verify/checkpatch.txt) `--strict`: 0/0/0 on both patches. [git am](verify/git-am.txt) clean on
  `dd6815bf` and `f12e5bf3`. [Dry run](verify/dry-run.txt): three mails, To netdev, Cc Stephen Hemminger, Ido
  Schimmel, Nikolay Aleksandrov and the bridge list (iproute2 `MAINTAINERS`), no server contacted.
- A first VM run with patch 1 only gave the same fdb rows; patch 1's message was reworded afterwards for
  checkpatch (commit style), with the code tree unchanged.

## Critical review (2026-12-29)

1. **Accepted as a bug?** Probably as a small one: the command does something other than what was typed and exits
   0, and in fdb flush it removes more. But no user has reported it, and it is old; hence RFC and a question.
2. **Tree and tag.** A user can see it with plain commands (S1), so main; RFC, no `Fixes:`, no stable (tool-found).
3. **What else changes?** `help` (and in `vlan_modify`/`vlan_option_set`, any prefix of it, via `matches()`) now
   prints the usage and exits 255 instead of skipping a word. Nothing else.
4. **One thing?** Two patches, one per file; the vlan one could be dropped on request without touching the first.
5. **Code does what the message says?** `usage()` in both files ends in `exit(-1)` (fdb.c:54, vlan.c:60); the
   readbacks above.
6. **Test fails for the right reason?** Stock rows exit 0 with the word dropped and the readback shows it; state
   reset before every row and build.
7. **Could the run show a problem?** ASan build checked with `nm`; readbacks kept; no kernel side involved.
8. **Not covered:** ip neigh (said in the cover); unknown words in bridge/vlan.c (said in the cover); main and
   next differ in `fdb_flush()` (next has `eef522c8`), tested on main only, `git am` on next.
9. **Still current?** Rebased on today's main and next (unchanged since 2026-12-22); lore not searched (refuses
   automated requests); recipients from `MAINTAINERS`.

**Stephen's rules.** S1 main (user-visible); S2 not analyzer-only; S3 no tag; S4 patch 1 names `6e1ca489c5a2`; patch 2 names none (three sites, from 2013 and 2021), said here and not in the
message; S5 no shared helper involved; S6 every `help` → `NEXT_ARG()` site in the tree checked (five; four
changed, ip neigh left with a reason); S7 no LLM trailer; S8 no test patch, no comment.
