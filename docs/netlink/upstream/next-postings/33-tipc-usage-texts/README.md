# Posting 33: tipc usage texts

**Not sent. Draft of 2026-12-29, `[PATCH iproute2-next]` on `f12e5bf3`; it also applies to main `dd6815bf`.** Sending
is Dave's decision; [send.sh](send.sh) is a dry run only. Finding 14 in
[iproute2-tipc-print-paths.md](../../iproute2-tipc-print-paths.md).

`tipc link monitor` prints its usage as `tipc montior`, and its subcommands as `tipc monitor`; neither is a command.
`link stat` describes `show` as "Get link priority". Seven usage lines say `PPROPERTY`. The
[patch](0001-tipc-correct-usage-texts.patch) changes 13 lines of text and no code (+13/-13).

Left alone: `address` and `netid` missing from the `node` usage. That was on purpose (`725ebfbf6254`: "we just remove
them from the help texts").

## Tests

`nix run .#microvm-x86_64-tipc-patch-check` (kernel 7.3.1, iproute2 v7.4.0 stock and patched; the module is loaded in
the guest only). Logs: [verify/2026-12-29/](verify/2026-12-29/).

- All 13 changed lines were printed by both builds with `-h` (rows `h_mon*`, `h_stat`, `h_link_*`, `h_media_*`). Only
  those lines differ.
- `tipc monitor summary`, as the stock usage says: refused, 255. `tipc link monitor summary`: 0.
- The patched build also has postings 9, 10 and 34. `git am` clean alone and on top of 9 and 10; checkpatch 0/0/0.

## Critical review (2026-12-29)

1. **Accepted?** Probably, as a cleanup: a user who types what the usage says gets an error.
2. **Tree and tag.** iproute2-next, no "fix", no `Fixes:`.
3. **What else changes?** Text on stderr under `-h` only.
4. **One thing?** One tool, usage texts only.
5. **Code matches message?** Yes; 7 `PPROPERTY`, counted on `f12e5bf3`, none left after.
6. **Test fails for the right reason?** The stock text is in the `*.stock.txt` files.
7. **Could the run show a problem?** Yes, the texts are compared line by line; the ASan build reports nothing here.
8. **Not covered:** the man pages were not compared with the usage texts.
9. **Still current?** Tip of next since 2026-12-22. Lore not searched (it refuses automated requests).

**Stephen's rules.** Fits S1-S8: next, no tag, no test, no comment; S6: both misspellings searched in the whole tree.
