# Series 3: tc tbf burst above 4 GiB, red probability 1 (rows 80, 74/W43)

Tracker rows 73, 74, 75, 78, 80 in [summary.md](../../summary.md). Investigation:
[../float-to-int-followups/README.md](../float-to-int-followups/README.md).

**Status (2026-12-11): rebased onto iproute2-next `4ee530ba`, cut from 8 patches to 2, tested. Not sent, no review
copy mailed.** The 2026-12-03 version (8 patches on `main`) is in [old-v0/](old-v0/).

`[PATCH iproute2-next 0/2] tc: tbf burst above 4 GiB, red probability 1`. To netdev, Cc David Ahern, Stephen
Hemminger, Jamal Hadi Salim. No `Fixes:` tag.

| Patch | Row | On stock next | With the patch |
|---|---|---|---|
| 1/2 `tc: tbf: compute the burst time from the 64-bit rate` | 80 | `tbf rate 40gbit burst 4gb limit 10k` shows `burst 5000000320b` | `burst 4Gb` |
| 2/2 `tc: red: send max_P 0xffffffff for a probability of 1` | 74 (W43) | `probability 1` installs 0.624995 (red, gred), also wrong in sfq and choke | `probability 1` |

## What happened to the other six

| Old patch | Now | Why |
|---|---|---|
| 1 tbf latency limit above 32 bits | dropped | covered by Andrii Tereshchenko's merged tbf change |
| 6 hfsc zero rate | dropped | covered by his merged hfsc change |
| 7 hfsc convex `d` in 32 bits | dropped | same |
| 3 tbf prints a latency above 4294 s | **held** | needs a limit and rate nobody sets; not a real-user case |
| 5 red negative or NaN probability with min == max | **held** | needs a wrong input to start with |
| 8 hfsc concave `m1` range | **held** | needs `dmax` of microseconds |

The three held patches still apply on top of 2/2 (checked in a scratch tree). They are in `old-v0/` if wanted
later.

## Notes for Dave

- Patch 1 needs a rate of 2^32 bytes/s (34.4 Gbit/s) or more **and** a burst of 4 GiB or more. Rare, but real on
  100G links, and the kernel then shapes with the wrong burst (it is not only the display).
- Patch 2 is the one an ordinary user meets: `probability 1` is a natural thing to type and installs 0.62. Above 1
  it saturates at 1 (W43's choice, unchanged); stock wraps (`1.25` installs 0.25).
- If Dave wants the smallest thing to send, 2/2 alone stands by itself.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, each patch | no new warnings |
| Table-driven probe, 28 rows, stock and patched, in a user namespace ([probe.py](verify/probe.py)) | 28 of 28 as expected; 12 rows differ between stock and patched ([log](verify/probe-results.txt)) |
| Same rows with `-fsanitize=undefined,float-cast-overflow` builds | stock reports on 7 rows, patched on 0 |
| The commands in the messages, as written ([script](verify/message-commands.sh)) | stock `burst 5000000320b`, `probability 0.624995`; patched `burst 4Gb`, `probability 1` ([log](verify/message-commands.txt)) |
| Static analysers on the touched files | clang-tidy and clang: 1 new line each, the double to `__u32` conversion, now once in `tc_red_max_P()` in place of four qdisc files (4 gone, 1 new); cppcheck, gcc-analyzer 0 new ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | clean |
| `git am` of 1-2 on a fresh `4ee530ba` | same tree as tested |
| lore search (`tbf burst rate64`, `red max_P probability`, since 2026-06) | no duplicate |

No testsuite patch: the tc testsuite has no tbf or red files to extend, and the probe needs the sanitizer builds.
Not run in QEMU: the probe ran in a user namespace only (sch_tbf, sch_red, sch_gred, sch_choke, sch_sfq on the
host kernel 7.3.5).

## Probe rows

| Qdisc | positive | negative | boundary | corner |
|---|---|---|---|---|
| tbf (12) | burst 4 GiB at 40 Gbit; 5 GiB at 100 Gbit; ordinary; 5 GiB below 2^32 B/s; under 4 GiB at 100 Gbit | burst too long for the rate | burst 4 GiB - 1 and 4 GiB at 100 Gbit; 4 GiB at 2^32 - 1, 2^32 and 2^33 B/s | with a peakrate |
| red, gred, sfq, choke (16) | probability 1 and an ordinary one, each qdisc | not a number; negative | just below 1; 1 - 2^-32; 0 | 1.25 and 2 saturate |

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | 32 warnings (stock 35) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 3 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org jhs@mojatatu.com |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
