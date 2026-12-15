# Series 7: `ip sr hmac` secret length (SR1, SR2)

Write-up: [iproute2-ila-seg6-ioam6.md](../../iproute2-ila-seg6-ioam6.md) SR1, SR2. Rank 1 of the 2026-12-09 findings
in [summary.md](../../summary.md).

**Status (2026-12-10): drafted and tested. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/3] ip sr: hmac secret length` (two fixes, then an optional test patch), base iproute2-next `06b62d17`. To netdev, Cc David Ahern,
Stephen Hemminger. No `Fixes:` tag (Stephen's rule, 2026-12-08). If asked: `ip/ipseg6.c` has had the u8 length
since it was added.

| Patch | Change |
|---|---|
| 1/2 `ip sr: refuse an hmac secret longer than 64 bytes` | after `getpass()`, refuse `strlen > SEG6_HMAC_SECRET_LEN`; +6 |
| 2/2 `ip sr: show all of a 64 byte hmac secret` | show buffer 64 -> 65, clamp at 64 instead of 63; +5/-6 |

## The bug

`SEG6_ATTR_SECRETLEN` is a u8 and ip passes `strlen()` to `addattr8()`. The kernel refuses 65-255 with EINVAL and
reads 0 as "delete the key". So 256 or 512 characters delete the key, and 257-320 store the first `len - 256`
characters; all exit 0.

The error message does not use `invarg()`, which would print the secret.

## Checks (2026-12-10)

| Check | Result |
|---|---|
| Build, each patch (`nix run path:.#build`) | 35 warnings stock, 35 after 1/2, 35 after 2/2 |
| [verify/probe.sh](verify/probe.sh), 12 rows, root in QEMU on kernel 7.4-rc5 (net `08d0d57c8b4e`) | stock 6 fail, 1/2 only 1 fail, both 0 ([stock](verify/stock.txt), [patch 1](verify/patch1-only.txt), [patched](verify/patched.txt)) |
| Static analysers on `ip/ipseg6.c` (clang, clang-tidy, cppcheck, gcc -fanalyzer) | 0 new |
| `checkpatch.pl --no-tree --strict` | clean |
| `git am` on a fresh `06b62d17` | applies, same tree |
| lore search (`ipseg6 secret`, `"ip sr" hmac secret`, since 2026-06) | no duplicate |

The probe needs real root: seg6 genl commands are `GENL_ADMIN_PERM`, so `unshare -rn` gets EPERM. The QEMU scripts
are in [kernel-postings/2-l2tp-duplicate-session/tools](../../kernel-postings/2-l2tp-duplicate-session/tools/).

## Not covered

- `getpass()` returning NULL (no tty and closed stdin) is passed to `strlen()`. Not looked at.
- SR3 (trailing words ignored) is left for the tree-wide class.

## Test patch (added 2026-12-10)

Patch 3/3, `testsuite: add an ip sr hmac secret length test`, adds `testsuite/tests/ip/sr/hmac_secret.t`. It is
the last patch so the maintainer can apply 1 and 2 without it; to send the fixes alone, renumber 1 and 2 to `n/2`
and restore the `0/2` cover (git history of this folder is not kept, so regenerate with `git format-patch`).

The test is the probe table in testsuite form: 12 rows, each with a description (`positive:`, `negative:`,
`boundary:`, `corner:`) and the expected exit status and stored secret length.

| Rows | Lengths |
|---|---|
| positive | 1; 20 with sha256 |
| boundary | 63, 64 (accepted); 65, 256, 257, 320 (refused, key unchanged) |
| negative | 255, 300, 512 (refused, key unchanged) |
| corner | empty secret deletes the key |

| Check | Result |
|---|---|
| Run as `testsuite/Makefile` does (`unshare -n`, root, QEMU), patched `ip`, with dash, busybox sh and bash | PASS, 0 of 12 fail ([log](verify/testsuite-patched.txt)) |
| Same, stock `ip` | FAILED, 6 of 12 ([log](verify/testsuite-stock.txt)) |
| Under a pty without `setsid` | `ip` waits on the terminal; with `setsid -w` it reads stdin. This is why the test uses `setsid` |
| `git am` of 1-3 on a fresh `06b62d17` | same tree as tested; tree after 1-2 unchanged from the earlier draft |
| shellcheck (`-s sh`) | clean |
| checkpatch `--strict` on 3/3 | "do not set execute permissions": expected, every `.t` file is mode 755 and the Makefile executes it |

Not run through `make -C testsuite` itself (it needs sudo and a kernel config file); the guest script sets the same
variables. The test is skipped (exit 127) when the key cannot be set, for example without `CONFIG_IPV6_SEG6_HMAC`
or without `setsid`.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 4 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
