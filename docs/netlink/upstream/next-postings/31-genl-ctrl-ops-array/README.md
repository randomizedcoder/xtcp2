# 31: genl ctrl, the operations table is one element short

**Not sent. Nothing here has been mailed or pushed anywhere.** One `[PATCH iproute2-next]` (+1/-1 in
`genl/ctrl.c`) on iproute2-next `f12e5bf3`: [0001-genl-ctrl-make-the-operations-table-one-element-larg.patch](0001-genl-ctrl-make-the-operations-table-one-element-larg.patch).
[send.sh](send.sh) is a dry run only ([output](verify/dry-run.txt)). Sending needs Dave's explicit word.

Found on 2026-12-28 by the [bundle D](../bundle-D-ip-json-show/README.md) tree search, on the ASan build. It is
not about JSON, so it is not part of the JSON hold.

## What it is

`print_ctrl_ops()` declares `tb2[GENL_MAX_FAM_OPS]` (256 pointers) and passes 256 as the highest type to
`parse_rtattr_nested()`, which clears 257. `print_ctrl_mcast()`, the next function, already has `+ 1`. The
patch adds the `+ 1`.

The array line was last written by `0f678c6c` ("genl: add json support", 2025-11); the same size and call were
in the code before that commit. No `Fixes:` tag (found with a tool, no user report).

## Measured (table of six rows, [genl-check.sh](verify/genl-check.sh))

| Build | Stock `f12e5bf3` | Patched |
|---|---|---|
| gcc, no hardening | [6 pass](verify/run-stock-plain.txt) | [6 pass](verify/run-patched-plain.txt), same output |
| gcc, `_FORTIFY_SOURCE=2` and stack protector | [6 pass](verify/run-stock-hardened.txt) | not built |
| clang ASan and UBSan | [2 pass, 4 fail](verify/run-stock-asan.txt): `stack-buffer-overflow`, `WRITE of size 2056` | [6 pass](verify/run-patched-asan.txt) |

So only an ASan build shows it. By Stephen's rules that makes it iproute2-next material and not a fix, and the
message says so. Both ASan binaries were checked with `nm` for `__asan_report` symbols, and the hardened one
for `__stack_chk_fail`.

## Same pattern elsewhere

[tbsize.awk](verify/tbsize.awk) reads every `parse_rtattr*()` call in the `.c` files and compares the maximum
passed with the declared size of the table: 298 calls, 295 with a table declared in the same file, one match,
this one ([output](verify/tree-search.txt)). The three it could not size, and the six calls it does not parse
(multi-line or the `_one` variants), were read by hand: `tc/m_ematch.c`, `ip/ipstats.c` and `tc/q_cake.c`
allocate or declare `max + 1`; the others take no table.

## Checks

| Check | Result |
|---|---|
| `git am` on next `f12e5bf3` and on main `dd6815bf` ([log](verify/git-am.txt)) | both apply |
| `checkpatch.pl --strict` ([log](verify/checkpatch.txt)) | 0 errors, 0 warnings |
| `git send-email --dry-run` ([log](verify/dry-run.txt)) | 1 mail, To netdev, Cc Stephen and David; no server contacted |
| shellcheck on `genl-check.sh` and `send.sh` | clean |

## What I may have wrong

- The loop after the parse stops before index 256, so an operation with that index would be parsed and not
  printed. Left as it is; the patch only stops the write.
- I did not find what the extra write lands on in a plain build. "No effect that I can find" is as far as the
  message goes.
- No lore search (lore is not reachable from here), so someone may have sent this already.
- Not run on arm64.
