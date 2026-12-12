# AC51: ife prints `type 0XED3E`, and `type 0` for decode

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC51.

## The bug

`print_0xhex(PRINT_ANY, "type", "type %#llX ", ...)`: the `#` flag takes the conversion's case and adds
no prefix to 0. The format was `"type 0x%X "` until 90c5c969f0b9 ("fix print_0xhex on 32 bit", 2018)
turned it into `%#llX`. JSON (`"0xed3e"`, `"0"`) comes from print_0xhex itself and is not touched.

Fix: `"type 0x%llX "`, i.e. the pre-2018 text. +1/-1. `Fixes: 90c5c969f0b9`.

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-ife-print-the-type-with-a-lower-case-0x-again.patch`.

- [x] Stock: `type 0XED3E`, decode `type 0`. Patched: `type 0xED3E`, `type 0x0`. rc 0 both.
- [x] The message's example was run as written.
- [x] Regression: `-j` identical to stock; text differs only on those two ife lines.
- [x] tdc: the ife patterns are `type 0[xX]ED3E` and `type 0(x0)?`, so both old and new text match
      (patterns read, tdc itself not run).
- [x] checkpatch: clean. Builds with no new warnings.
- [ ] ASan build not run (format only).

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text
- Related: AC69, AC31 (JSON `"0"` from print_0xhex, a lib matter). AC52, AC53 (same function).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a hex format changed by 90c5c969f0b9 ("fix print_0xhex on 32 bit") that no longer prints what it did: `0x%X` became `%#llX`

Search: `git grep -n -E '%#[0-9l]*X|0X%' origin/main -- ':!include/uapi'` (this site only); `git show 90c5c969f0b9` read line by line; `git grep -c -E '%#[0-9lh]*x' origin/main` (72 lines, tc 17)

| Site | Verdict | How checked |
|---|---|---|
| tc/m_ife.c:244 | this patch (the only upper-case `%#..X` in the tree) | - |
| ip/iproute_lwtunnel.c:129 (`"hmac 0x%X "` became `"hmac %llX "`) | SAME COMMIT, the prefix is lost altogether | ran on stock: `ip -6 route add fc00::1/128 encap seg6 mode encap segs fc00::2 hmac 0xabcd dev d0` reads back `hmac ABCD` (JSON `"hmac":"0xabcd"`) |
| the same commit's `0x%x` to `%#llx` changes: tos, fwmark, port_id, port_no, group_fwd_mask, features (ip/iprule.c, ip/link_gre*.c, ip/link_iptnl.c, ip/link_vti*.c, ip/iplink_bridge*.c, ip/iptuntap.c, ...) | same zero half: a 0 now prints `0`, not `0x0` | by reading |
| tc/q_htb.c:341 (`" default %x"` became `" default %#llx"`) | different: gained a prefix; no upper case | by reading |
| tc/m_ctinfo.c:247-253, tc/m_gate.c:488 | the zero half; AC31 (patch) and AC69 (no patch: the JSON half is in the library) | READMEs read |

Result: follow-up: ip/iproute_lwtunnel.c:129 (another tool). The `%#x`-prints-0-as-`0` half is tree-wide (72 lines): separate cleanup

Unsent.
