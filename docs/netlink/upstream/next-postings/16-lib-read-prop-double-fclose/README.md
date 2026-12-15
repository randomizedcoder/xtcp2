# Posting 16: `read_prop()` closes its file twice

Tier 1 row 44 in [summary.md](../../summary.md). Write-up:
[iproute2-tunnel-tuntap.md](../../iproute2-tunnel-tuntap.md), T23.

## The bug

`read_prop()` (`lib/utils.c`) calls `fclose(fp)` before `strtol()`, and again
at `out:` on the not-a-number and out-of-range paths. `ip tuntap show` uses it
for three sysfs reads; tc's percentage-rate parser also uses it for a device's
`speed` property.

Fix: move the first `fclose()` to the success path. +1/-1.
`Fixes: 927e3cfb52b5`, `Assisted-by: Claude:claude-fable-5-2`.

## Status (2026-11-24, `origin/main` `6bee11c2`)

Patch: `0001-lib-fix-double-fclose-in-read_prop.patch`.

- [x] Repro (`unshare -rnm`, fresh sysfs mount, a file holding `junk`
      bind-mounted over `/sys/class/net/tap9/owner`, `ip tuntap show`). Stock
      ASan: attempting double-free in `fclose`. Stock plain: glibc abort, rc
      134. Patched ASan: the two error lines, no report. The normal path still
      prints `tap9: tap persist user 0`.
- [x] checkpatch: only the usual `Assisted-by` and out-of-tree `Fixes:`-id
      diagnostics.
- [ ] No paste-able example: real sysfs never holds a non-number here, so the
      message describes the paths instead.
- [ ] Unsent. To netdev; Cc Stephen, David.

Left for a follow-up (T24): the out-of-range message has no newline, and
`errno` is not cleared before `strtol()`.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a resource is released inline and again at a shared error label (`fclose()` then `goto out` where `out:` also closes).
Search: a script over every function on `origin/main` (now tracked as
[`sibling-tools/dblclose.py`](../sibling-tools/dblclose.py), then the `num-t` scratchpad): a `fclose|close|free|closedir|pclose(x)` followed,
with no reassignment of `x`, by a `goto L` whose label block releases `x` again. 4 hits, all read.

| Site | Verdict | How checked |
|---|---|---|
| lib/utils.c:83 `read_prop()` | SAME BUG, fixed by this posting | ran |
| devlink/devlink.c:4846 | false hit: `close(pipe_r)` is in the forked child, which exits | by reading |
| lib/libnetlink.c:959, 970 | false hit: `free(buf)` is followed by `return` | by reading |

Result: none. The script does not see a release hidden in a helper function.

## Superseded (2026-12-14)

This draft is the same T23 fix as [posting 29](../29-read-prop-double-fclose/), which the
borrIR scan's triage re-drafted on iproute2 main `a6af1156` with the full verify pass: the
ASan stock/patched/valid-rate repro, `checkpatch` 0 errors, a lore duplicate search, a
`send.sh` dry run, and the fuller commit message (it explains the `fgets`-failed path too).
**Do not send this draft** — send 29. The sibling check above stands (it is the T23 evidence,
not the posting's); 29's README points back here.
