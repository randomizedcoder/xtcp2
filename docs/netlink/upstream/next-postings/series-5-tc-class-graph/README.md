# Series 5: memory errors in `tc -g class show`

Postings [14](../14-tc-class-graph-use-after-free/) and [15](../15-tc-class-graph-batch-double-free/) (summary.md rows 42, 43) as one series. The code is unchanged; the messages are shorter. **Sent 2026-12-06; APPLIED 2026-12-08** by Stephen Hemminger to iproute2 main (`7a8b650408e8` and `a6af1156c9ae`), pw-bot mail 2026-12-08 17:50 UTC. Found on lore 2026-12-10.

To netdev; Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim, Willem de Bruijn (the user: he applied the kernel series). Vadim Kochan (`Fixes:` author, 2014) is left off: last iproute2 commit 2015.

## Verification (2026-12-06, `origin/main` `d7e038f9`, kernel 7.3.5)

| Check | Stock | 1/2 only | Both |
|---|---|---|---|
| `verify/probe.sh`, 11 rows, plain build | 3 fail (double free, rc 134) | 3 fail | 0 fail |
| same, ASan + UBSan | 6 fail (use-after-free) | 3 fail | 0 fail |
| flake `static` on `tc/tc_class.c` | baseline | - | 0 new findings |

- `-g` output differs only in the blank closing lines: stock draws a stray `|` or extra spaces from freed memory.
- Sibling checks: see the READMEs of 14 and 15 (none).
- Leak detection was off in the sanitizer runs.

Not covered, by reading only: the 1024-byte `buf` in `tc_class.c:399` is filled with `strcat()`, 5 bytes per class level, with no bound.

2026-12-06 (review): 1/2 names the stray `|` seen without ASan (3 of 3 stock runs); 2/2 subject shortened; Vadim Kochan dropped from Cc. No code change. Stock 2/2 also prints `!!!Deficit 200, rta_len=<random>` before the glibc line; left out of the message.

## Sent

**SENT 2026-12-06 21:15 PST** to netdev (Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim, Willem de Bruijn) with the user's approval: `[PATCH iproute2 0/2] tc: fix two memory errors in class show -g`, cover Message-ID `20261207051503.1679950-1-…`, on `origin/main` `d7e038f9`. All three accepted (250).
