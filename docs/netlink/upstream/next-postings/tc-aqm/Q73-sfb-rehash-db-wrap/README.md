# Q73: `sfb rehash 5000000` shows `rehash 705s`

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q73.

## The bug

`sfb_print_opt()` (tc/q_sfb.c:150-156) converts the kernel's milliseconds
to microseconds as `qopt->rehash_interval * 1000` (and `warmup_time * 1000`)
in u32, then prints with `print_uint`/`sprint_time(__u32)`. Above
4294967 ms the product wraps: 5000000 ms shows as 705 s, in text and JSON.

Fix: multiply in 64 bits; JSON through `print_lluint`, text through
`sprint_time64()` (ns). +6/-4. `Fixes: d7f3299d591e` (2011).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-sfb-do-not-wrap-rehash-and-db-above-4294967-ms.patch`.

- [x] `unshare -rn`, `tc qdisc add dev lo root sfb rehash 5000000`, show.
      Stock: `rehash 705s db 60s`, JSON `"rehash":705032704`. Patched (plain
      and ASAN): `rehash 5e+03s db 60s`, JSON `"rehash":5000000000`. rc 0.
- [x] `rehash 4294967295 db 0`: stock `rehash 4.29e+03s db 0us`,
      `"rehash":4294965296`; patched `rehash 4.29e+06s db 0ns`,
      `"rehash":4294967294000,"db":0`.
- [x] `rehash 1500 db 20` and the default (600s/60s): same text as stock.
- [x] The commit message's two commands were run as written.
- [x] Regression: the other 13 live setups are identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: S
- Repro: command
- Output change: text and JSON. Wrong values become right; a zero interval
  changes from `0us` to `0ns` in text (a side effect of `sprint_time64`;
  JSON `0` is unchanged). `5e+03s` is `%.3g`, as `sprint_time` prints too.
- Related: none in this area.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a time converted to another unit in 32 bits before it is printed

Search: `git grep -nE 'sprint_time(64)?\(.*\*'`; `git grep -nE 'print_u?int\(PRINT_(JSON|ANY).*\* *(1000|USEC|NSEC|MSEC)'`; `git grep -nE '\* *(1000|1000000|USEC_PER_[A-Z]+|NSEC_PER_[A-Z]+|MSEC_PER_SEC|TIME_UNITS_PER_SEC|HZ)\b'` over tc, ip, bridge, lib, misc, devlink, dcb, rdma, tipc, vdpa, genl

| Site | Verdict | How checked |
|---|---|---|
| tc/q_sfb.c:151,153,155,157 | SAME BUG | in the patch (all four) |
| ip/iplink_can.c:163,194,240, tc/q_hfsc.c:382-396, tc/q_dualpi2.c:311-312, tc/tc_util.c:216 | different: parse side, in floating point or 64 bits | by reading |
| misc/ifstat.c, nstat.c, rtacct.c, arpd.c | different: time differences in the tool itself | by reading |

Result: none. The 34 other `sprint_time()` callers pass the value unscaled; they were not each checked for other kinds of overflow.

Unsent.
