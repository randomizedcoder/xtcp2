# Kernel 3: NDTPA_QUEUE_LEN is stored truncated (RT5)

**Status (2026-12-16): reviewed and reworked. Not sent, no review copy mailed.** The 2026-12-14 draft is in
[old-v0/](old-v0/).

**Parked (2026-12-16):** last in the kernel queue and low value. The kernel's own comment calls the attribute
deprecated and no user of it is known. Left unchanged; if it is ever sent, as one small patch with no new test file.

`[PATCH net-next 0/2] neighbour: refuse an NDTPA_QUEUE_LEN that does not fit`, base net-next `52ea7895c537`
(rebased 2026-12-28; the files on `23a60e911818` are in [old-base-23a60e911818/](old-base-23a60e911818/)).
Patch 1 gives `NDTPA_QUEUE_LEN` the maximum the `unres_qlen` sysctl already has (+7/-1 in `net/core/neighbour.c`).
Patch 2 is a six-case selftest.

Source finding: [kernel-neigh-queue-len-unbounded.md](../../kernel-neigh-queue-len-unbounded.md) (RT5).

## Critical review (2026-12-16)

Verdict: **rework, ready**. Tree (net-next) and no `Fixes:` tag stay. Priority stays P2: nobody sets a queue of a
million packets by accident.

What was wrong with the old draft, most serious first:

1. **Half of it refused a setting that works.** It also capped `NDTPA_QUEUE_LENBYTES` at `INT_MAX`. That value
   is stored in an int but compared and reported as unsigned, so a 3 GB byte limit set over netlink works and
   reads back correctly today (read from the code, not run). Capping it was a behaviour change justified by a claim that only holds for
   `NDTPA_QUEUE_LEN`. Dropped: the patch now touches `NDTPA_QUEUE_LEN` only.
2. **The message led with the weak consequence.** "The queue becomes effectively unbounded" invites "so what, it
   needs CAP_NET_ADMIN and 2 GB is allowed anyway". The stronger case is the silent wrong value going small:
   `queue 2055009` is acked and leaves room for less than one packet, and reads back as `queue 0`. The message
   now shows both, with the sysctl readback.
3. **The mechanism was described wrongly.** The multiply is done in 64 bits (`SKB_TRUESIZE()` is `size_t`); the
   truncation is at the `int` parameter of `neigh_var_set()`. The message no longer says "multiplied in an int",
   and says the example numbers are for a truesize of 2090.
4. **No boundary cases in the test.** Now: 0, 101, the largest value, the largest plus 1, the first value whose
   byte count needs 33 bits, and 4294967295. The packet size is read from the sysctl at run time.
5. **Test nits:** wrong place in the Makefile (now after `nsh_gso.sh`), no `require_command jq`, state carried
   from one case to the next (each row now sets 100 first).
6. **Cc:** Kuniyuki Iwashima (last author of this policy table), Ido Schimmel, Simon Horman and Willem de Bruijn
   were missing.
7. **Not said:** user space now gets `-ERANGE` and the extack "integer out of range" (the sysctl gives `-EINVAL`).
   Now in the message.

| # | Question | Answer |
|---|---|---|
| 1 | A bug a maintainer accepts? | Probably, as a small one: an acked request stores a value that was not asked for. Precedent: `6d79b223ec44` bounded `NDTPA_INTERVAL_PROBE_TIME_MS` the same way |
| 2 | Tree and tag | net-next, no `Fixes:` (no real user reaches these values) |
| 3 | What else changes | Values above 1027504 (truesize 2090) fail with `-ERANGE`; said in the message. Nothing else |
| 4 | One thing? | Yes, one attribute. Fix and test are separate patches |
| 5 | Code does what the message says | Yes. The nested policy is parsed with the liberal validator, but range checks run in that mode too |
| 6 | Test fails for the right reason | Stock 3/6 fail ([log](verify/qemu-stock.txt)), patched 6/6 ([log](verify/qemu-patched.txt)) |
| 7 | Could the run show a problem | KASAN and lockdep on, `W=1 net/core/`: 0 warnings; dmesg clean |
| 8 | Not covered | `NDTPA_QUEUE_LENBYTES` (left as it is, on purpose). The probe counts and `NDTPA_PROXY_QLEN` have the same u32-into-int store and no bound; said in the cover letter as a possible follow-up |
| 9 | Still current | Rebased from `933099928a74` to `23a60e911818`; lore (NDTPA, neightbl_set, unres_qlen since 2026-09): no duplicate |

The numbers in the message were run, not computed: stock `queue 2055009` gives `queue 0` and
`unres_qlen_bytes = 1514`; `queue 4294967295` gives `queue 1183684765` and `unres_qlen_bytes = -2090`.

## Rebase check (2026-12-28)

Still parked. The two patches apply with `git am` on net-next `52ea7895c537`. One commit touched
`net/core/neighbour.c` since the old base (`69a014e502b4`, four lines, not in `neightbl_set()`), so patch 1 has
new line numbers and index line; the changed lines are the same. Kernels rebuilt with KASAN and lockdep
([verify/2026-12-28/](verify/2026-12-28/)):

| Check | Stock `52ea7895c537` | Patched |
|---|---|---|
| selftest, 6 cases | 3 fail | 6 pass |
| the commands of the message | same values as on 2026-12-16 (`queue 0` and `1514`; `queue 1183684765` and `-2090`) | refused, `Error: integer out of range.` |
| kernel log | no warning | no warning |
| `checkpatch --strict` ([log](verify/2026-12-28/checkpatch.txt)) | - | patch 1 clean; the new-file MAINTAINERS note on patch 2, as before |
| `git send-email --dry-run` ([log](verify/2026-12-28/dry-run.txt)) | - | 3 mails, no server contacted |

Not rerun: the `W=1` build and the lore search.

## Checks

| Check | Result |
|---|---|
| Build, stock and patched, KASAN + PROVE_LOCKING | 0 warnings; `W=1 net/core/` 0 warnings |
| `checkpatch.pl --strict` ([log](verify/checkpatch.txt)) | clean; new-file MAINTAINERS note on the selftest |
| `get_maintainer.pl` ([log](verify/get_maintainer.txt)) | recipients are in the patch headers |
| `git am` of [patches/](patches/) on `23a60e911818` | same tree as tested |
| `git send-email --dry-run` ([log](verify/dry-run.txt)) | 3 mails, no server contacted |
| shellcheck on the selftest | clean |

Tools: [tools/](tools/) (`kbuild-gen.sh`, `krun3.sh`, `init3`, `run-rt5.sh`); paths are session scratch paths.
Kernel worktree: branch `k4-rt5` in `~/Downloads/linux`. net-next closes for the merge window soon (v7.4-rc6 now).
