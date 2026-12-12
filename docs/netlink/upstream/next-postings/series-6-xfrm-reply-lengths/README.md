# Series 6: the xfrm reply-length checks

The X1–X3 findings of [iproute2-xfrm-print-paths.md](../../iproute2-xfrm-print-paths.md) — the crafted-reply sweep's crash cluster — as one series: the AEAD and auth-trunc key copy, the ESN bitmap, the security context. Base `origin/main` `06b62d17` (2026-12-08); the four xfrm files there are unchanged from the `d7e038f9` pin apart from a `sa_dir` rename and the `rth` shadowing fixes, none near the patched lines.

To netdev; Cc Stephen Hemminger, David Ahern, as posting 3. **Sent 2026-12-08, in review.** Written as "three open" from the then-stale readmes — series 5 had been applied that morning (pw-bot 17:50 UTC), so the send left posting 22 and this one open: at the two-open cap, not past it.

## Verification (2026-12-08, `06b62d17`, host build)

| Check | Stock | Series |
|---|---|---|
| `aead-keylen-huge` (`alg_key_len` 0x7ffffff8) | SIGSEGV, rc 139 | `aead (ERROR truncated)`, rc 0 |
| `aead-keylen16-nokey` | key `0x0000`, read past the attribute | `aead (ERROR truncated)` |
| `esn-bmplen1000` | 125 lines of bitmap read past the attribute | `anti-replay esn context:(ERROR truncated)` |
| `secctx-ctxlen100` | `security context abc`, read past the attribute | `security context (ERROR truncated)` |
| the other 30 rows of the crafted corpus | — | identical to stock |

- ASan, stock: `stack-overflow` in the alloca row; `stack-buffer-overflow` in `xfrm_aead_print()`'s memcpy and in `xfrm_xfrma_print` at the ESN loop (`ipxfrm.c:866`), both with the attribute placed at the end of `rtnl_from_file`'s 16 KiB buffer. ASan, series: clean on every row. The sec_ctx `%.*s` read ASan does not intercept; the `abc` row shows it.
- checkpatch: 0 errors, 0 warnings, all three patches.
- Siblings: `alloca` in the tree only in these two printers; `bmp_len` only in the ESN printer and the request builder; `ctx_len` only in the sec_ctx printer.
- The X4 truncated-`return` cluster, X5's unchecked width reads and the rest stay recorded in the write-up: different shapes, one fix each, not this series.

## Sent

**SENT 2026-12-08 19:37 PST** with the user's approval ("let's send it"): `[PATCH iproute2 0/3] ip xfrm: check reply lengths before reading past them`, cover Message-ID `20261209033739.2472028-1-…`, on `origin/main` `06b62d17`. To netdev; Cc Stephen Hemminger, David Ahern. All four accepted (250); log in `sent.txt`. In review.
