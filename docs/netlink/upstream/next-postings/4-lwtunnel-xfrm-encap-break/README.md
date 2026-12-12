# Posting 4: `encap xfrm` drops every word that follows it

Tier 1 row 4 in [summary.md](../../summary.md). Write-up:
[iproute2-lwtunnel-encap-parsing.md](../../iproute2-lwtunnel-encap-parsing.md),
bug #2. Drafted and tested; effort XS.

## The bug

`parse_encap_xfrm()`'s loop has no `else break`, so it skips every word
after `encap xfrm` to the end of the command. Options after it are dropped
without an error:

    ip route add 198.51.100.0/24 dev lo encap xfrm if_id 7 table 100 metric 7

exits 0 and installs the route into table main with no metric. The patch
carries the nlmon comparison (`rtm_table` 254 vs 100, `RTA_PRIORITY` absent
vs 7); when the dropped option is one the route needs
(`encap xfrm if_id 7 dev d0`), ip sends no `RTA_OIF` and the kernel returns
ENODEV.

Fix in hand: `0001-xfrm-stop-at-the-first-word-that-is-not-an-xfrm-option.patch`
(copied from
[iproute2-lwtunnel/standalone-xfrm/](../../iproute2-lwtunnel/standalone-xfrm/)),
+2, already in standalone form: `[PATCH iproute2]` subject, To/Cc block,
`Fixes: 75776cf2472d`, Assisted-by trailer. Validation there: 14 rows, 28
stock/patched cases, 0 failed checks (`xfrm-pcap-results.txt`, `pcaps/`,
`README.txt`, `dry-run.txt`).

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch: `0001-iproute_lwtunnel-stop-encap-xfrm-parsing-at-an-unkno.patch`. +2: `else break`. Message trimmed to the first example. The ENODEV case and the nlmon paragraph are gone.

- [x] Repro from the request bytes (strace), because `xfrm_interface` can't be
      loaded unprivileged. For `... dev lo encap xfrm if_id 7 table 100 metric 7`, stock
      sends `rtm_table=RT_TABLE_MAIN` with no `RTA_PRIORITY`. Patched sends table
      100 and `RTA_PRIORITY`.
- [x] checkpatch clean apart from the known noise (`Assisted-by`, `--no-tree`
      Fixes ids).
- [x] Message example now uses `dev lo` and is paste-able. Run on plain builds
      with `xfrm_interface` loaded: stock installs the route in main with no
      metric (`ip route show table all`); patched shows `table 100 ... metric 7`.
- [x] **Sent 2026-11-23** with `git send-email` (SMTP 250), `origin/main` still
      `87cb3f41`. Awaiting review.

## Send order

Fourth of the 13 planned postings, third of the drafted ones. Goes out when a
Stephen slot frees up (postings 2 or 3 applied). lwt #3 and #4 (postings 5
and 6) queue behind it in the same file.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an option loop whose `if`/`else if` chain has no final `else`, so unknown words are skipped without an error.
Search: a script over every `.c` file on `origin/main` (scratchpad `num-t/noelse.py`): each `while (argc > 0)`, `while (argc)`,
`while (NEXT_ARG_OK())` loop whose first top-level `if` tests `*argv`, reporting chains of two or more branches with no final `else`.
8 loops reported, all read; the sites marked "ran" were run on the stock build.

| Site | Verdict | How checked |
|---|---|---|
| ip/iproute_lwtunnel.c:2257 `parse_encap_xfrm()` | SAME BUG, fixed by this posting | ran |
| other `parse_encap_*()` loops in ip/iproute_lwtunnel.c | already guarded: each ends in `else break` | script, by reading |
| ip/iplink_gtp.c:44 `gtp_parse_opt()` | SAME BUG, different fix: `ip link add g0 type gtp role sgsn bogus` is rc 0. This parser owns the rest of the line, so the fix is an error, not `break` | ran |
| ip/ipaddrlabel.c:150 `ipaddrlabel_modify()` | SAME BUG, different fix: `ip addrlabel add prefix 2001:db8::/64 label 5 bogus words` is rc 0 | ran |
| bridge/mdb.c:448 `mdb_show()` | SAME BUG, other tool: `bridge mdb show bogus` is rc 0 | ran (origin/main build) |
| bridge/vlan.c:1116 `vlan_show()`/`tunnelshow`, 1233 | SAME BUG, other tool: `bridge vlan show bogus` is rc 0 | ran (origin/main build) |
| ip/iplink.c:361 | different semantics: a pre-scan for two keywords; the real parse follows | by reading |
| tc/m_action.c:629 | different semantics: the code after the chain handles every other word | by reading |

Result: follow-up: ip/iplink_gtp.c:44, ip/ipaddrlabel.c:150 (ip, need "unknown word is an error"), bridge/mdb.c:448,
bridge/vlan.c:1116 and 1233. None is in a drafted patch. The script only sees `while` loops; `for` loops and parsers that
dispatch through tables were not checked. Sent posting: patch file not changed.

## Applied (2026-12-01)

On `origin/main` as `0cb93905` (patchwork-bot mail 2026-12-01; checked against `d7e038f9` on 2026-12-02). Done.
