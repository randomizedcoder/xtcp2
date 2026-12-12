# W13: `stab tsize 1` with an mtu of 2^31 or more never returns

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W13.

## The bug

tc/tc_core.c:200: `while ((s->mtu >> s->cell_log) > s->tsize - 1) s->cell_log++;`.
With tsize 1 the loop needs `mtu >> cell_log == 0`, which for mtu >= 2^31 needs
a shift by 32: undefined, and on x86 a shift by 0. cell_log is a `__u8` and
wraps, so the loop spins.

Fix: return -1 when cell_log passes 31; the caller prints
`failed to calculate size table.`. +4/-2. `Fixes: 839c8456fbe0` (2008).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-stab-fail-when-the-table-cannot-cover-the-mtu.patch`.

- [x] Stock (`unshare -rn`, lo, under `timeout 5`):
      `tc qdisc add dev lo root stab tsize 1 mtu 2147483648 mpu 64 pfifo` is
      killed by the timeout (rc 124). Stock UBSan build: `tc_core.c:200:17:
      runtime error: shift exponent 32 is too large`.
- [x] Patched: `failed to calculate size table.`, rc 255, at once; no report
      for line 200 under UBSan.
- [x] Regression: `tsize 1 mpu 64`, `mtu 2048 tsize 512 overhead 8 linklayer atm`
      install as before; `tsize 1 mtu 2147483647` and `tsize 2 mtu 4294967295`
      are still refused by the kernel (`Invalid logarithmic size of size table`).
- [x] checkpatch: clean.

## Assessment

- Size: S
- Repro: command
- Output change: none
- Related: W14 (stab parsing). Not addressed: with cell_log 31,
  `(i + 1) << s->cell_log` at line 209 overflows an int (UBSan reports it on
  stock and patched for the two kernel-refused cases above).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a loop raises a shift count until a value fits, with no upper bound on the count.
Search: `git grep -n -E '(log|shift|wlog|Plog|cell)\w*\+\+|\+\+\w*(log|shift)' origin/main -- ':!include/uapi'`,
`git grep -n -E 'while \(.*(>>|<<)' origin/main -- ':!include/uapi'`,
`git grep -n -E 'for \(.*(>>|<<).*;.*\+\+' origin/main -- tc lib`.

| Site | Verdict | How checked |
|---|---|---|
| tc/tc_core.c:130, :159 (`while ((mtu >> cell_log) > 255)` in tc_calc_rtable, _64) | already guarded by the bound: a u32 mtu fits by cell_log 24 | by reading; ran stock `tbf ... mtu 4294967295` (returns, rc 0) |
| tc/tc_core.c:211 (`size_log++; goto again`) | already guarded: a u32 `sz` fits in 16 bits by size_log 16 | by reading |
| tc/tc_estimator.c:30, tc/tc_red.c:62, :81 | already guarded (`< 32` in the loop) | by reading |
| tc/tc_core.c:135, :164 (`(i + 1) << cell_log`, int) | different bug: signed shift overflow, UBSan only | ran stock ASan: `tbf rate 1mbit burst 10k latency 50ms mtu 4294967295` reports `tc_core.c:135:31: left shift of 128 by 24 places` |
| tc/tc_util.c:279 (`(1<<i) == cell`, i up to 31) | different bug: signed shift overflow, UBSan only | ran stock ASan: `tbf rate 1mbit burst 10k/40 latency 50ms` reports `tc_util.c:279:10` |

Result: none. Follow-up (different fix, no visible effect): the three signed-shift sites
above, plus tc_core.c:209 already noted under Related.
