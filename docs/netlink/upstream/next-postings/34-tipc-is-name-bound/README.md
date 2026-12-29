# Posting 34: tipc `is_name()` reads below the array

**Not sent. Draft of 2026-12-29, `[PATCH iproute2-next]` on `f12e5bf3`; it also applies to main `dd6815bf`.** Sending
is Dave's decision; [send.sh](send.sh) is a dry run only.

`is_name()` (`tipc/misc.c:58`) skips zero bytes from the end with no lower bound. A node without an identity has 16 zero
bytes, so `tipc node get identity` on a freshly loaded module reads below the array. The
[patch](0001-tipc-stop-is_name-at-the-start-of-the-string.patch) adds the bound (+1/-1). From `725ebfbf6254` (2018).

**No user can see this.** The output is the same with and without the patch, and a normal build does not crash. It
shows only with ASan, so it is not called a fix.

## Tests

`nix run .#microvm-x86_64-tipc-patch-check` (kernel 7.3.1, iproute2 v7.4.0). Logs:
[verify/2026-12-29/](verify/2026-12-29/).

| Row | Stock | Patched |
|---|---|---|
| `tipc node get identity`, no identity | exit 0, empty identity; ASan: stack-buffer-underflow in `is_name` | exit 0, same output; no report |
| the same, after a bearer gave it one | exit 0, `b2672258e7cf`-style identity; no report | the same |

The ASan build found it: the row was added as a control for posting 10. `git am` clean alone and on top of 9, 10 and
33; checkpatch 0/0/0.

## Critical review (2026-12-29)

1. **Accepted?** Possibly; it is one bound. Stephen may see it as analyser noise (S2), and then it can be dropped.
2. **Tree and tag.** iproute2-next, no "fix", no `Fixes:`.
3. **What else changes?** Nothing. For an all-zero or empty string `is_name()` still returns 1.
4. **One thing?** Yes, one line.
5. **Code matches message?** Yes. The only trace lines left out of the message are libmnl's and the callers'.
6. **Test fails for the right reason?** The report names `is_name`, from `nodeid2str` and `nodeid_get_cb`.
7. **Could the run show a problem?** Yes, ASan+UBSan; the binary reports the crashes of 9 and 10 as well.
8. **Not covered:** `tipc node set identity ""` takes the same loop (read, not run). `is_hex()` has the same loop;
   read: its callers never pass it an empty string.
9. **Still current?** Tip of next since 2026-12-22. Lore not searched (it refuses automated requests).

**Stephen's rules.** S2 decides it: next, not "fix". S6: a search for this backward loop finds only `is_hex()`.
