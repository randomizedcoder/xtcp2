# FL4: `tcp_flags 0x2/12`: the mask is hex without 0x

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL4.

## The bug

`flower_print_tcp_flags()` prints the value as `0x%x` and the mask as `/%x`.
Mask 0x12 prints as `0x2/12`, which reads as decimal. `print_masked_*` fields
in the same filter print `/0x%x`.

Fix: `/0x%x`. +1/-1. No `Fixes:` tag on purpose: `e8bd395508ce` (2018)
chose this format (`tcp_flags 0x909/f00` is in its message), so this is a
consistency change, not a regression, and should not be backported.

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-flower-print-the-tcp_flags-mask-with-0x.patch`.

- [x] Stock (`unshare -rn`, `dev lo`): the message's commands as written;
      `tcp_flags 0x2/12`. Patched (plain and ASan): `tcp_flags 0x2/0x12`.
- [x] Round trip: `tcp_flags 0x2/0x12` is accepted as input by stock and
      patched (rc 0); no mask given prints `0x10/0xfff` (was `0x10/fff`).
- [x] Regression: a live dump (text, `-j`, `-j -p`) of 12 flower filters (gtp, pfcp, geneve, vxlan, erspan, ip_flags, ct, mpls, icmp, port range, hw_tc) in `unshare -rn`: only the tcp_flags text and the JSON string
      (`"tcp_flags":"0x2/0x12"`) differ.
- [x] checkpatch: clean. No compiler warnings.

## Assessment

- Size: needs discussion (taste; changes text and a JSON string that scripts
  may match, and the old form is valid input too).
- Repro: command.
- Output change: text and JSON (scripts could notice).
- Related: FL5, FL23 (other mask notations, no patch).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a hexadecimal mask printed without `0x` after a value that has it.
Search: `git grep -n -E '/%[0-9.#l]*[xX]' origin/main -- ':!include/uapi' ':!man' ':!testsuite'`;
`git grep -n -E '0x%[0-9.l]*x[^"]*[/:, -]%[0-9.l]*x' origin/main -- ...` (no hit).

| Site | Verdict | How checked |
|---|---|---|
| tc/f_flower.c:2578 | SAME BUG: this patch | ran |
| tc/f_u32.c:981 (`/%08x`), tc/em_u32.c:156 (`%08x/%08x`) | different semantics: value and mask are both bare, zero-padded hex | by reading |
| misc/ss.c:2945 (`token:%04x(id)/%04x(id)`) | different semantics (two tokens, not a mask) | by reading |
| ip/iprule.c:360,429,460,575,596, ip/ipxfrm.c:685, tc/m_skbedit.c:215, tc/q_fq_codel.c:220, tc/tc_util.c:896 | already guarded (`%#x` / `0x%x`) | by reading |

Result: none.

Unsent.
