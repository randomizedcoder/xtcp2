# FL1: a gtp_opts match is missing from `tc -j filter show`

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL1.

## The bug

`flower_print_gtp_opts()` builds only the text string. geneve, vxlan, erspan
and pfcp also write a `<kind>_opt_key`/`_mask` JSON array, and the shared text
print is `PRINT_FP`. Under `-j` a gtp filter shows
`"keys":{"eth_type":"ipv4","enc_dst_port":2152}`: it looks wider than it is.

Fix: write `gtp_opt_key`/`gtp_opt_mask` arrays of `{"pdu_type","qfi"}`, as
the siblings do. +7/-0. `Fixes: 28add1373825` (2022).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-flower-print-gtp_opts-in-JSON.patch`.

- [x] Stock (`unshare -rn`, `dev lo`, clsact): the message's three commands,
      run as written; JSON has no gtp key, rc 0.
- [x] Patched (plain and ASan): `"gtp_opt_key":[{"pdu_type":1,"qfi":8}],
      "gtp_opt_mask":[{"pdu_type":255,"qfi":255}]`, rc 0.
- [x] Regression: a live dump (text, `-j`, `-j -p`) of 12 flower filters (gtp, pfcp, geneve, vxlan, erspan, ip_flags, ct, mpls, icmp, port range, hw_tc) in `unshare -rn`: text identical to stock; JSON differs only by the new keys.
- [x] checkpatch: clean. No compiler warnings.

## Assessment

- Size: S (new JSON keys; the names `pdu_type`/`qfi` follow the man page and
  the uapi names, numbers as in the sibling arrays, but they are a choice).
- Repro: command.
- Output change: JSON (adds keys; nothing existing changes).
- Related: FL2 (pfcp, next function), FL11 (`flower_print_enc_opts`).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a match that the text output shows is built as a string only, with no JSON key.
Search: `git grep -n 'PRINT_FP' origin/main -- 'tc/f_*.c'`; `git grep -n -i gtp origin/main -- ':!include/uapi' ':!man'`;
`git grep -n -E '\bfprintf\((f|fp|fd|stdout)\b' origin/main -- 'tc/f_*.c' tc/m_ematch.c 'tc/em_*.c'`; and a read of every
`*_print_opt()` in `tc/f_*.c` and of the three copies of the tunnel option printers.

| Site | Verdict | How checked |
|---|---|---|
| tc/f_flower.c geneve, vxlan, erspan, pfcp option printers | already guarded (each writes its JSON array) | by reading; live `-j` dump |
| tc/f_flower.c:2472-2484, 2975, 3006, 3039 (`PRINT_FP` labels for flags, lse, mpls, cfm) | different semantics (labels; the values have JSON keys) | by reading |
| tc/m_tunnel_key.c:554-653, ip/iproute_lwtunnel.c:602-690 (option printers) | already guarded (JSON arrays); neither has gtp or pfcp | by reading |
| tc/f_basic.c, f_bpf.c, f_cgroup.c, f_flow.c, f_fw.c, f_matchall.c, f_route.c, f_u32.c print_opt | already guarded (`PRINT_ANY`) | by reading |
| tc/m_ematch.c, tc/em_*.c (63 `fprintf(fd, ...)` sites) | different bug (no JSON at all, and the text lands inside the JSON); already F1 in iproute2-tc-filter.md | by reading |

Result: none (gtp was the only option kind without JSON). Note: FL10 (widened today) adds a check at the top of this
function; this patch still applies on top of FL11 + FL10 (`git am`, tried).

Unsent.
