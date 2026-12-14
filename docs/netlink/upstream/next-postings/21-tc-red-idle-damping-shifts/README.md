# 21: tc red: idle damping table shifts overflow int (1 patch)

**Status (2026-12-03): drafted and verified, NOT sent.** Tracker row 79. Low priority.

`tc_red_eval_idle_damping()` (`tc/tc_red.c`) shifts `1` by Wlog and clog (both up to 31) and computes `i << clog` as int, which overflows from clog 24. The table entry stored in the `__u8` is then wrong or negative. Used by red, gred and choke.

`tc qdisc add dev lo root red limit 100k min 10k max 30k avpkt 1000 burst 20 bandwidth 1kbit` installs the qdisc with `Scell_log 27`. The table is not dumped by the kernel, so the effect is only visible with a sanitizer build (2 reports on stock, 0 patched).

Verification (`verify/`): sanitizer run (`probe.sh`, `probe-results.txt`); old and new function compared over 1620 parameter sets (`table-compare.c`): identical wherever the old code was defined (clog below 24); static compare 0 new, and cppcheck's two `shiftTooManyBitsSigned` errors are gone; checkpatch clean; applies on `origin/main` and on top of series 3 (both touch `tc/tc_red.c`, different hunks).

To netdev; Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim. No `Fixes:` (first import).
