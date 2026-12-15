# Series 8: `ip ila` and `ip fou` send the request after a parse error (IL3, FO6)

Write-ups: [iproute2-ila-seg6-ioam6.md](../../iproute2-ila-seg6-ioam6.md) IL3,
[iproute2-ipfou-print-path.md](../../iproute2-ipfou-print-path.md) FO6. Rank 3 of the 2026-12-09 findings in
[summary.md](../../summary.md). The kernel half (IL4, an add with no attributes is accepted) is not in this series.

**Status (2026-12-10): drafted and tested. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/3] ip ila, ip fou: stop after a parse error` (two fixes, then an optional test patch), base iproute2-next `06b62d17`. To netdev,
Cc David Ahern, Stephen Hemminger. No `Fixes:` tag.

| Patch | Change |
|---|---|
| 1/2 `ip ila: do not send the request after a parse error` | `do_add()`, `do_del()` return -1 when `ila_parse_opt()` fails; +4/-2 |
| 2/2 `ip fou: do not send the request after a parse error` | the same for `fou_parse_opt()`; +4/-2 |

Behaviour change to expect a question on: the fou exit status for these errors goes from 2 to 1 (said in the
message). For ila it goes from 0 to 1.

The `ip ila list` line quoted in patch 1 has its column padding shortened to stay under 75 characters.

## Checks (2026-12-10)

| Check | Result |
|---|---|
| Build, each patch | 35 warnings stock, 35 after 1/2, 35 after 2/2 |
| [verify/probe.sh](verify/probe.sh), 20 rows, root in QEMU on kernel 7.4-rc5 | stock 14 fail, 1/2 only 6 fail, both 0 ([stock](verify/stock.txt), [patch 1](verify/patch1-only.txt), [patched](verify/patched.txt)) |
| The commands in the messages, as written | stock: `ila: missing locator`, rc 0, zero mapping listed; `fou: missing port` + `Invalid argument`, rc 2. Patched: rc 1 each, nothing added |
| Static analysers on `ip/ipila.c`, `ip/ipfou.c` | 0 new |
| `checkpatch.pl --no-tree --strict` | clean |
| `git am` on a fresh `06b62d17` | applies |
| lore search (`ila_parse_opt`, `fou_parse_opt`, `ipila`, since 2026-06) | no duplicate |

The ila and fou modules do not autoload from a user namespace here, so the probe was run as root in QEMU.

## Not covered

- IL2 (`locator0match` typo) and IL1 (columns run together): separate, cosmetic.
- Sibling check for other ignored `*_parse_opt()` results in `ip/`: not done yet. Do it before sending.

## Test patch (added 2026-12-10)

Patch 3/3, `testsuite: add ip ila and ip fou parse error tests`, adds `testsuite/tests/ip/ila/parse_error.t` (11
rows) and `testsuite/tests/ip/fou/parse_error.t` (12 rows). It is the last patch so the maintainer can apply 1 and 2
without it.

Each row has a description (`positive:`, `negative:`, `boundary:`, `corner:`) and the expected exit status and
number of mappings or ports afterwards.

| File | positive | negative | boundary | corner |
|---|---|---|---|---|
| ila | add; add with csum-mode; del | add with no loc, no loc_match, bad csum-mode, bad ident-type, bad locator, unknown dev; del with bad csum-mode | none (ila has no numeric argument) | add with no arguments |
| fou | add; add gue; del | add with no port, no ipproto or gue, both, peer without peer_port; del with no port | port 65535 (accepted), 65536 (refused) | add and del with no arguments |

| Check | Result |
|---|---|
| Run as `testsuite/Makefile` does (`unshare -n`, root, QEMU), patched `ip`, with dash, busybox sh and bash | PASS, 0 of 23 fail ([log](verify/testsuite-patched.txt)) |
| Same, stock `ip` | FAILED: ila 8 of 11, fou 7 of 12 ([log](verify/testsuite-stock.txt)) |
| `git am` of 1-3 on a fresh `06b62d17` | same tree as tested; tree after 1-2 unchanged from the earlier draft |
| shellcheck (`-s sh`) | clean |
| checkpatch `--strict` on 3/3 | "do not set execute permissions": expected for `.t` files |

Two rows were changed while writing the test:

- `ip ila del` with no arguments is **not** in the table. It parses, the kernel answers 0 and nothing is deleted
  (rc 0, with or without the patch). That is the kernel side (IL4), not this series.
- `fou add port 65536` exits 255, not 1: `invarg()` exits with -1. The row expects 255.

Each test is skipped (exit 127) when the kernel does not have the family.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 4 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
