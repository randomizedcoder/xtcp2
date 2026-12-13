# Posting 1: rt_names R1, one past the name table

Tier 1 row 1 in [summary.md](../../summary.md). Write-up: [iproute2-rt-names-table-load.md](../../iproute2-rt-names-table-load.md), bug R1. **Sent 2026-11-23.**

## The fix

`lib/rt_names.c`, `rtnl_tab_initialize()`:

```c
if (id < 0 || id > size)   /* accepts id == size */
```

becomes `id >= size` (1 char). Without the fix, a line `256 name` or `0x100 name` in rt_protos,
rt_scopes, rt_realms, rt_dsfield or rt_addrprotos then writes `tab[256]`, one
slot past every 256-entry global table, onto whatever static the linker put
after it.

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch: `0001-rt_names-do-not-write-past-the-end-of-the-name-table.patch`. +1/-1: `id > size` becomes `id >= size`. No `Fixes:` because the bound dates from the 2004 import (`aba5acdf`).

- [x] Repro, ASan build with `CONF_ETC_DIR`/`CONF_USR_DIR` set to a temp dir
      holding `rt_protos` = `256 boom` / `255 last`. `ip route show proto boom`
      on stock: global-buffer-overflow WRITE in `rtnl_tab_initialize`. Patched:
      `boom` is unknown (rc 255) and `proto last` works.
- [x] checkpatch clean apart from the known noise (`Assisted-by`, `--no-tree`
      Fixes ids).
- [x] **Sent 2026-11-23** with `git send-email` (SMTP 250), `origin/main` still
      `87cb3f41`. Awaiting review.

## Send order

Send first, alongside posting 2, subject to the two-open-postings limit.

R2 (file loaded only on a lookup miss) stays in the write-up, untouched by
this patch.

**2026-11-27: applied upstream** as `22f67c8b` by Stephen Hemminger (patchwork-bot
notice on the thread), with the `Assisted-by` line removed. Done. The tag-only
`v2-0001-*.patch` in this folder is obsolete and must not be sent.
