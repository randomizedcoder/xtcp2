# AC31: a zero ctinfo mask prints as `0000000000`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC31.

## The bug

The masks print with `%#010llx`; C's `#` adds no `0x` to zero, so a zero statemask is ten zeros beside
`0xfc000000`.

Fix: write the prefix in the format: `0x%08llx` (three formats). 1 file(s), +3/-3. `Fixes:` d7f2bccd0f39 (2019).

Patch: `0001-tc-ctinfo-print-a-zero-mask-with-its-0x-prefix.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `action ctinfo dscp 0xfc000000` -> `dscp 0xfc000000 0000000000`.
- Patched: `dscp 0xfc000000 0x00000000`; non-zero values unchanged (`0x01000000`, `cpmark 0x000000ff`).
- Regression: only ctinfo text lines with a zero mask differ; JSON identical. tdc ctinfo.json has no pattern with a zero mask.
- The message's example was run as written. checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (zero masks only)
- Related: AC28, AC27. Not changed: JSON prints `"0"` and `"0x1000000"` (unpadded), which is `print_0xhex`'s own `%#llx` and is tree-wide.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `%#0Nx`: the `#` flag adds no `0x` to a zero, so a zero prints as N zeros.

Search: `git grep -nE '%#0[0-9]+(ll|l|h|hh)?[xX]' origin/main -- '*.c' ':!include/uapi'` (7 lines); `git grep -nE '%#(ll|l|h|hh)?[xX]'` (66 unpadded lines).

| Site | Verdict | How checked |
|---|---|---|
| tc/m_ctinfo.c:247, 248, 253 | this patch | ran |
| ip/ipioam6.c:69 `data %#010x`, 73 `wide %#018lx` | SAME BUG, another tool | ran (VM, root): `ip ioam namespace add 1 data 0 wide 0; ip ioam namespace show` -> `namespace 1, data 0000000000, wide 000000000000000000` |
| ip/ipioam6.c:118 `Type=%#08x`, ip/iproute_lwtunnel.c:393 `type %#08x` | cannot tell: same format, but a trace type of zero may never be shown | by reading |
| 66 unpadded `%#x` | different semantics: a zero prints as `0`, which is not ambiguous | by reading |

Result: none in tc. Follow-up: ip/ipioam6.c:69, 73 (and 118, iproute_lwtunnel.c:393 if a zero can reach them).

Unsent.
