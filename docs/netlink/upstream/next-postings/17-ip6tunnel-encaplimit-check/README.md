# Posting 17: an invalid `encaplimit` is accepted

Tier 1 row 45 in [summary.md](../../summary.md). Write-up:
[iproute2-tunnel-tuntap.md](../../iproute2-tunnel-tuntap.md), T20.

## The bug

`ip/ip6tunnel.c` and `ip/link_ip6tnl.c` both test `get_u8(...) < -1`.
`get_u8()` returns 0 or -1, so the error is never caught and the
uninitialized `uval` becomes the encapsulation limit.

Fix: test for any non-zero return in both files. +2/-2.
`Fixes: 288384f22ffa` and `9d0efc10487b`,
`Assisted-by: Claude:claude-fable-5-2`.

## Status (2026-11-24, `origin/main` `6bee11c2`)

Patch: `0001-ip6tunnel-reject-an-invalid-encaplimit.patch`.

- [x] Repro (`unshare -rn`). Stock: `ip link add t2 type ip6tnl ... encaplimit
      300` is rc 0 and the tunnel shows `encaplimit 254` (stack contents).
      Patched: `argument "300" is wrong: invalid ELIM`, rc 255, for both
      `ip link` and `ip -6 tunnel`. `encaplimit 7` still works.
- [ ] Stock `ip -6 tunnel add ... encaplimit x` was not shown accepting the
      value: it fails earlier here because `ip6tnl0` does not exist in the
      namespace. The code is the same test.
- [x] checkpatch: only the usual `Assisted-by` and out-of-tree `Fixes:`-id
      diagnostics.
- [x] Message carries a paste-able example (`ip link add`).
- [ ] Unsent. To netdev; Cc Stephen, David.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: the result of `get_u8()` compared with a value it never returns (`< -1`).
Search: `git grep -n -E '< *-1\b' origin/main -- '*.c'`,
`git grep -n -E '\) *(< *-1|<= *-2|> *0|== *1|> *1|== *-2|!= *-1\b)' origin/main -- '*.c'` filtered for `get_*(`, `*_a2n(`, `parse_*(`, `hex2mem(`.

| Site | Verdict | How checked |
|---|---|---|
| ip/ip6tunnel.c:184, ip/link_ip6tnl.c:198 | SAME BUG, fixed by this posting | ran (link_ip6tnl); by reading (ip6tunnel) |
| ip/iplink_hsr.c:64-65 `version`, 70-71 `proto`: `!(get_u8(&v, ...) == 0 \|\| get_u8(&v, ...) == 1)` | same class, different fix: the return code is tested where the value was meant, so any 0-255 passes ip's check. The kernel then refuses it (`version 77`: "Only HSR version 0/1 supported", rc 2), so nothing wrong is installed | ran (stock) |

Result: follow-up: ip/iplink_hsr.c:64-65, 70-71 (ip's range check is dead code; error comes from the kernel). Not widened:
different fix and no wrong install. Not in a drafted patch.
