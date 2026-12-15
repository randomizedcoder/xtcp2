# Series 10: `ip xfrm` GRE key filter and `output-mark 0` (X27, X24)

Write-up: [iproute2-xfrm-objects.md](../../iproute2-xfrm-objects.md) X27 and X24. Rank 6 of the 2026-12-09 findings
in [summary.md](../../summary.md). X23 (`seq` byte order) is not in this series: fixing it changes what old scripts
send.

**Status (2026-12-11): drafted and tested. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/3] ip xfrm: GRE key filter and output-mark 0` (two changes, then an optional test patch),
base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger. No `Fixes:` tag.

| Patch | Finding | Change |
|---|---|---|
| 1/3 `ip xfrm: match the whole GRE key in policy list and deleteall` | X27 | the `key` filter also sets `filter.upspec_sport_mask` (`ip/ipxfrm.c`); +1 |
| 2/3 `ip xfrm: send an output-mark of 0 when it has a mask` | X24 | `XFRMA_OUTPUT_MARK` is sent when the mark or the mask is set (`ip/xfrm_state.c`); +1/-1 |
| 3/3 `testsuite: add ip xfrm GRE key filter and output-mark tests` | - | `tests/ip/xfrm/policy_gre_key.t` (15 rows), `tests/ip/xfrm/output_mark.t` (14 rows) |

## The bugs

**X27.** A GRE key is stored in the selector's sport (high 16 bits) and dport (low 16 bits). The `key` filter
compares dport only. With policies for keys 0x10005 and 0x20005, `ip xfrm policy deleteall proto gre key 0x10005`
deletes both, and `list` prints both. This is new since the write-up, which had only `list`: **`deleteall` removes
policies the user did not name.** That makes patch 1 the stronger of the two.

**X24.** `output-mark 0 mask 0xff` (clear the low 8 bits of the mark) is added with no output mark, exit status 0.
`ip` sends the mark only when it is not 0, and the kernel reads the mask only together with the mark
(`xfrm_smark_init()`).

## Notes for Dave

- Patch 2 does not change what existing commands send unless they give a mark of 0 with a mask that is not 0.
  `output-mark 0` alone and `output-mark 0 mask 0` still send nothing.
- `output-mark 5 mask 0` is shown as `0x5/0xffffffff`: a mask of 0 is not sent and the kernel uses its default.
  Old behaviour, in the test as a corner row, not changed.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, each patch | no new warnings |
| Tests in a user namespace, dash, stock | policy_gre_key 9 of 15 fail, output_mark 2 of 14 fail ([log](verify/testsuite-userns-each-patch.txt)) |
| Same, after patch 1, then 2 | policy_gre_key 0 from patch 1 on; output_mark 2, then 0 |
| Same as root in QEMU, kernel 7.4-rc | same counts: stock 9 and 2, after patch 1 0 and 2, after patch 2 0 and 0; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| Same, patched, busybox sh and bash `--posix` | PASS |
| The commands in the messages, as written ([script](verify/message-commands.sh)) | stock: no `output-mark` line; both policies deleted. Patched: `output-mark 0x0/0xff`; key 131077 kept ([log](verify/message-commands.txt)) |
| Static analysers on `ip/ipxfrm.c`, `ip/xfrm_state.c`, `ip/xfrm_policy.c` | 1 new line: the `~0` to `__u16` conversion of `XFRM_FILTER_MASK_FULL`, the same as the five lines beside it ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | 0/3 to 2/3 clean; 3/3 reports only the execute bit and the MAINTAINERS reminder |
| shellcheck `-s sh -S warning` | clean |
| `git am` of 1-3 on a fresh `4ee530ba` | same tree as tested |
| Same pattern elsewhere | no other `upspec_*_mask` site sets one half; `mark.m` guards (`xfrm_state.c:641`, `xfrm_policy.c:378`) are correct, a mark with mask 0 matches everything |
| lore search (`xfrm output-mark mask`, `xfrm gre key upspec`, since 2026-06) | no duplicate |

## Test rows

| File | positive | negative | boundary | corner |
|---|---|---|---|---|
| policy_gre_key (15) | list and deleteall a key, low half shared and not shared | list and deleteall a key that is not there but shares a low half; list a key that is not there | key 5 (high half 0), 0xffff, 0xffffffff, 0; deleteall 0xffff | dotted form; `proto gre` with no key, list and deleteall |
| output_mark (14) | no output-mark; mark; mark and mask | mark or mask not a number | mark 0 with mask 0xff and 0xffffffff; mark 0xffffffff with and without mask; mark and mask 4294967296 | mark 0 alone; mark 0 mask 0; mark 5 mask 0 |

## Not covered

- X23 `seq` sent in network order, X25 (encap pad bytes, lead), X26 (`count` ignores extra words).
- `ip xfrm state` has no GRE key filter; nothing to change there.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 4 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
