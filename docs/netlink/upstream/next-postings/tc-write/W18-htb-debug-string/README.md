# W18: htb `debug zz` is accepted: the string stops at the first bad character

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W18.

## The bug

tc/q_htb.c:79-84 reads up to 16 characters and breaks at the first outside 0-3.
Whatever follows is ignored, so `debug zz`, `debug 12x3`, `debug 5` and a
17-digit string all pass.

Fix: after the loop, `if (*p) { explain1("debug"); return -1; }`. +3/-0.
No `Fixes:` (2004 initial revision of q_htb.c).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-htb-reject-a-malformed-debug-string.patch`.

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root htb debug zz` rc 0,
      htb installed; same for `12x3`, `5` and 17 threes.
- [x] Patched: `Illegal "debug"` and the usage, rc 1, for all four. Same
      under ASan/UBSan.
- [x] Regression: `debug 0123` and 16 threes install; `debug` alone is
      `Command line is not complete`.
- [x] checkpatch: clean.

## Assessment

- Size: S (rejects lines that were accepted; the kernel ignores `debug`)
- Repro: command
- Output change: none (a new error)
- Related: none. Not addressed: with 16 threes, `(*p-'0')<<(2*i)` overflows an
  int at i = 15 (UBSan reports it on stock and patched).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a hand-rolled value parser stops at the first bad character and accepts the rest.
Search: `git grep -n -E "(<|>|>=|<=) *'[0-9a-fA-F]'.*break|isx?digit\(.*\) *\)? *break" origin/main -- '*.c'`
(the same loop shape: 1 hit, this one); then the same mistake written with libc:
`git grep -n -E '\bato(i|l|ll)\(' origin/main -- '*.c'`,
`git grep -n -E 'strto(u?l|u?ll|d)\([^,]+, *NULL' origin/main -- '*.c'`,
`git grep -n -E 'sscanf\(' origin/main -- 'tc/*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_htb.c:79-84 | this patch; no other loop of this shape | grep |
| tc/q_red.c:94, q_gred.c:190, q_choke.c:90, q_sfq.c:129 (`sscanf("%lg")`, no end check) | same kind, different fix | ran stock: `red ... probability 0.02xyz` rc 0; `sfq redflowlimit 100000 min 8000 max 60000 probability 0.2zz` rc 0, shows `probability 0.2`. gred and choke by reading |
| tc/f_basic.c:43, f_cgroup.c:28, f_matchall.c:43 (`strtol(handle, NULL, 0)`) | same kind, already drafted as posting 20 (20-tc-filter-handle-check) | ran stock: `handle 5zz matchall` installs handle 0x5 |
| tc/f_u32.c:459, m_ife.c:122/132, m_skbmod.c:85/99 (`sscanf` of a MAC, no end check) | same kind, different fix | ran stock for f_u32: `u32 match ether dst 00:11:22:33:44:55zz` rc 0; the rest by reading |
| tc/em_u32.c:84 (`strtoul(buf, NULL, 0)`), tc/em_canid.c:58-59 | same kind, different fix | by reading |
| `atoi()`/`atol()`: bridge 25, tipc 10, misc 9, ip 4, lib 2, rdma 2 | same kind, other tools | counted, not read |

Result: none for the htb loop shape. Trailing text after a number is tree-wide (about
12 sites in tc beyond posting 20, 52 `atoi` calls elsewhere): separate cleanup; not widened.
