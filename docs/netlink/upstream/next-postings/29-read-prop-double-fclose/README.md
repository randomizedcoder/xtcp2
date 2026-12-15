# Posting 29: `read_prop` closes its stream twice

T23 of [iproute2-tunnel-tuntap.md](../../iproute2-tunnel-tuntap.md),
found by the borrIR scan
([borrir-scope.md](../../../borrir-scope.md)): `read_prop` closes the
`FILE *` before parsing the value, and both parse-failure paths jump to
`out:`, which closes it again — the second `fclose` runs on a `FILE *`
the first already freed. **Drafted and verified, held: posting 22 (v3)
and the 2026-12-13 small-fixes series are in review** (series 6 was
applied 2026-12-11).

Callers: `ip tuntap show` (`tun_flags`, `owner`, `group`) and `tc`'s
percent rates (`dev speed`); a sysfs property that reads back as
something `strtol` refuses — a driver writing `-1` as `not-a-number` —
triggers it.

Patch: `0001-lib-fix-a-double-fclose-in-read_prop.patch` — the one
`fclose` moves below the two parse checks, so every path closes exactly
once. `Fixes: 927e3cfb52b58` (2017). Applies on iproute2 main `a6af1156`
and next `69369c5c` (the function is identical in both).

## Verification (2026-12-14, `a6af1156`, host build, gcc 16.2.0 ASan)

- **Stock** (`verify/asan-stock.txt`): `unshare -Urmn` + a fresh sysfs
  + a dummy device + a bind-mounted `notanumber` over
  `/sys/class/net/d0/speed`, then
  `tc qdisc add dev d0 root tbf rate 10% …` —
  `AddressSanitizer: attempting double-free` with the stack
  `fclose → read_prop → parse_percent_rate → get_percent_rate64 →
  tbf_parse_opt`. glibc 2.44's `fclose` reaches `free` on the already
  freed `FILE` — no `MALLOC_CHECK_` needed.
- **Patched, malformed** (`verify/asan-fixed.txt`): the two error lines
  (`value "notanumber" … is not a number`, `Failed to parse …`) and
  exit 1 — no sanitizer report.
- **Patched, valid** (`verify/asan-fixed-success.txt`): `speed` 10000,
  `rate 10%` → `1Gbit`, exit 0 — the reorder parses unchanged.
- checkpatch (`verify/checkpatch.txt`): 0 errors; the single warning is
  the unknown commit id `927e3cfb52b58` — an iproute2 sha, checked
  against the kernel tree's objects, a false positive for this patch.

The reproduction commands, including the two ASan builds (a `CC`
wrapper carries the sanitizer through iproute2's recursive make), are
[`verify/repro.sh`](verify/repro.sh); the send-email dry run is
[`verify/dry-run.txt`](verify/dry-run.txt) and [`send.sh`](send.sh).

## Sibling check (re-run 2026-12-15, `origin/main` `a6af1156` — the patch base)

Pattern: a resource is released inline and again at a shared error
label (`fclose()` then `goto out` where `out:` also closes). Search:
[`sibling-tools/dblclose.py`](../sibling-tools/dblclose.py) over every
function on `origin/main`. First run 2026-11-28 on `35033e47`
([posting 16](../16-lib-read-prop-double-fclose/), the older draft of
this same fix); re-run on this patch's own base — the same four hits.

| Site | Verdict | How checked |
|---|---|---|
| lib/utils.c:83 `read_prop()` | SAME BUG, fixed by this posting | ran |
| devlink/devlink.c:4846 | false hit: `close(pipe_r)` is in the forked child, which exits | by reading |
| lib/libnetlink.c:959, 970 | false hit: `free(buf)` is followed by `return` | by reading |

Result: none. The script does not see a release hidden in a helper
function.

## Follow-up it leaves

T24 ([iproute2-tunnel-tuntap.md](../../iproute2-tunnel-tuntap.md)):
the out-of-range message has no `\n`, so it and `Failed to parse` share
one line; and `errno` is never set to 0 before `strtol()`, so a stale
`ERANGE` from an earlier call, together with a file that legitimately
holds `LONG_MAX`, would be reported as out of range. (Carried from the
posting-16 record; deliberate non-goal of this patch.)
