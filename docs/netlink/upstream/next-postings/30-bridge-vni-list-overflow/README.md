# Posting 30: bridge vni — the vni list writes past the request buffer

**Correction (2026-12-27, evening). Not sent. The abort does reproduce; my "did not reproduce" was wrong.**
The gcc builds I called "with the stack protector" earlier today had no stack protector: the flags were in
`CFLAGS_EXTRA`, which iproute2 ignores (the same mistake as the sanitizer builds), and the binaries had no
`__stack_chk_fail` symbol. Rebuilt on next `f12e5bf3` with the flags in `EXTRA_CFLAGS`
([build-gcc-stackprot.sh](verify/2026-12-27/build-gcc-stackprot.sh), gcc 16.2, symbol present): stock 2 of 7,
`*** stack smashing detected ***` and rc 134 for 91 and 200 vnis and for 91 on a missing device
([log](verify/2026-12-27/next-demo-stock-stackprot.txt)); patched 7 of 7
([log](verify/2026-12-27/next-demo-patched-stackprot.txt)). The patch note now says so; the code is unchanged,
checkpatch and the dry run were redone. In the paragraphs below, "no abort", "did not reproduce" and "plain gcc
16.2 build with the stack protector" describe a build without the stack protector. The main-based logs
`demo-stock.txt` and `demo-patched.txt` are from such a build too; I did not rebuild main.

**Stephen's rules check (2026-12-27).** S2, S3, S7, S8 fit (RFC, no "fix", no tag, no test, no comment).
S1 is the open point already listed: a user can see the partly installed list, so it is main material, but
it only applies on next. S6: `bridge/vlan.c` has seven unchecked `addattr` calls with the same 1024 bound
(lines 448-488 on `f12e5bf3`), one per option and not in a loop, so they cannot run past the bound; I left
them alone and the note does not mention them.

**Rebased on iproute2-next (2026-12-27). Not sent.** The patch in this folder is now
`[RFC PATCH iproute2-next]` on `f12e5bf3`, on top of Stephen's `80a1553e`; the main-based draft is in
[old-main-1/](old-main-1/). His patch already checks `parse_vni_filter()` at the call site, so this one only
checks the three `addattr` calls and prints the error inside the function (+12/-5). The message no longer
promises an abort. Seven-row demo on next: plain gcc 16.2 build with the stack protector, stock 3 of 7 (84 to
200 vnis install 83 and report an error), patched 7 of 7 ([stock](verify/2026-12-27/next-demo-stock.txt),
[patched](verify/2026-12-27/next-demo-patched.txt)); ASan and UBSan build, stock reports the stack write for
91 and 200 vnis, patched no report ([stock](verify/2026-12-27/next-demo-stock-asan.txt),
[patched](verify/2026-12-27/next-demo-patched-asan.txt)). [checkpatch](verify/2026-12-27/next-checkpatch.txt)
0 errors, 0 warnings, 0 checks; [dry run](verify/2026-12-27/next-dry-run.txt) one mail, no server contacted.
For Dave: a user can see this (a partly installed list), so by Stephen's rule it belongs in main, but the code
it sits on is only in next. Either send to next now, or wait until next is merged into main and send it as
`[RFC PATCH iproute2]`. Not done: a lore search.

**Recheck (2026-12-27) on iproute2 7.4.0, main `dd6815bf`. Not sent. One claim in the message did not
reproduce.** The patch applies to main with `git am`. Seven-row demo:

| Build | Stock | Patched |
|---|---|---|
| gcc 16.2, `-O2 -D_FORTIFY_SOURCE=2 -fstack-protector-strong` ([stock](verify/2026-12-27/demo-stock.txt), [patched](verify/2026-12-27/demo-patched.txt)) | 3 of 7: lists of 84, 90, 91 and 200 vnis are refused with 83 installed. No abort, but this build had no stack protector (see the correction at the top). | 7 of 7 |
| clang ASan and UBSan ([build-san.sh](verify/2026-12-27/build-san.sh), [stock](verify/2026-12-27/demo-stock-asan.txt), [patched](verify/2026-12-27/demo-patched-asan.txt)) | 5 of 7; ASan reports the 2-byte stack write for 91 and 200 vnis and for 91 on a missing device | 7 of 7, no report |

The write past `req` is still there (ASan shows it). The `*** stack smashing detected ***` abort that the
message quotes, and that the 2026-12-17 logs show, did not happen with today's compiler and the same two
flags: the two bytes written are zero and land past the request, and what is there depends on the stack
layout. So the message must not promise an abort. When this is rebased on next, say "ASan reports a 2-byte
write past the request buffer; one of my builds aborted with the stack protector, another did not".
Still open: the rebase on iproute2-next (`80a1553e` changed this function).

**2026-12-27:** the series this was held for is in iproute2-next (`80a1553e`, "bridge: vni: validate VNI arguments"). It checks the return of `parse_vni_filter()` but not the three `addattr` calls, so the finding is still there. This draft applies to main `dd6815bf` and not to next `f12e5bf3`; it needs a rebase on next, or to wait until next is merged into main. Still not sent.

**Not sent. Held. Current draft (2026-12-17): one `[RFC PATCH iproute2]` in this folder, on main `fee3e27e`.** The
2026-12-15 draft is in [old-v1/](old-v1/). [send.sh](send.sh) is a dry run only.

**Claims lowered (Dave, 2026-12-17, later the same day).** The draft is now an RFC: the subject prefix is
`[RFC PATCH iproute2]`, there is no `Fixes:` tag (the commit that added the code is named below the `---`
line), and the text ends with a "What I may have wrong" list and one question. The code is the
same; the patches were applied again on `fee3e27e` with `git am` and the dry run was repeated. The demo
logs in `verify/v2/` are from the same code and were not rerun.

## Critical review (2026-12-17)

The case against the old draft (Dave's review), and what was done:

| Objection | Checked here | Result |
|---|---|---|
| Stephen's `[PATCH iproute2-next 07/17] bridge: vni: validate VNI arguments` (2026-12-16, in review) rewrites the same function and adds the same call-site check | **not verified by me**: lore and patchwork refuse automated requests and the mail is not in the mailbox | **held** until his series lands; then rebase and send as a follow-up that names his patch |
| Three changes in one patch (return checks, bound 1024 to reqsize, new error path); the bound change accepts 84-88 vnis that are refused today | confirmed: the old draft installs 84 vnis ([rework log](verify/v2/demo-patched-old-v1.txt)) | new draft keeps the 1024 bound and only checks the returns (+13/-7); no list is accepted that is refused today. The notes offer the larger bound as a second patch |
| The message does not say what changes for 84-90 vnis | the demo showed more: on stock such a list is refused **and the first 83 vnis are installed** | the message now says both |
| The error text does not say why | - | now `Error: the vni list does not fit in one message.` |

Evidence ([verify/v2/](verify/v2/)), plain build with `-D_FORTIFY_SOURCE=2 -fstack-protector-strong`, seven rows:

| Tree | Rows as expected | What fails |
|---|---|---|
| main `fee3e27e` | 2 of 7 | 84 and 90 vnis: error, 83 installed; 91 and 200: abort; 91 on a missing device: abort |
| old-v1 draft | 6 of 7 | 84 vnis are installed (accepted input changed) |
| this draft | 7 of 7 | - |

The same seven rows pass on an ASan build of this draft with no report; ASan on main reports the 2-byte stack
write in `addattr_nest_end()`. The one-line proof needs no root and no device:
`bridge vni add dev nosuch vni $(seq -s, 100 2 280)` ends in `*** stack smashing detected ***`, exit 134.

Not done: the rebase onto Stephen's patch (cannot be done until it is readable here or has landed), a lore search.

The sections below are the earlier record and describe the draft in old-v1.

Drafted 2026-12-15. **NOT SENT.** B110, P0, from the [bridge write-up](../../iproute2-bridge-write.md)
(increment 28; corrected there: the overflow starts at item 91, not 90, and it
crashes). Found by the goip capture port of `bridge`; the corpus rows are
brvniwrite ec-044, ng-023, ng-024, ng-025 and ng-053 in the recorded workbench.

## The bug

`parse_vni_filter()` in `bridge/vni.c` appends one `VXLAN_VNIFILTER_ENTRY` nest
per vni with the children bounded by a literal `1024` against the 1048-byte
`req`, and ignores the `addattr` returns:

- With 84-90 single vnis the entries past the 1024 bound go out as **empty
  nests**; the kernel applies the first 83 and refuses the request with EINVAL
  (K47). `bridge` reports `RTNETLINK answers: Invalid argument`, rc 255.
- Once the message is full, the last nest's `addattr_l` fails too and
  `addattr_nest` returns a pointer one past `req`; `addattr_nest_end()` then
  writes its 2-byte `rta_len` at `req` + 1048, **past the stack buffer**. A
  plain build of `bridge vni add dev vx0 vni 100,...,190` (91 vnis) aborts with
  `*** stack smashing detected ***` (rc 134); an ASan build reports the
  2-byte stack write in `addattr_nest_end`. The parse runs before the device
  lookup, so `bridge vni add dev nosuch vni <91 vnis>` crashes too.

## The fix

`0001-bridge-vni-stop-at-the-message-bound-when-building-t.patch` (+15/-7):
check every `addattr` return and stop, bound the children by `reqsize` like the
nest itself (lists of 84-88 single vnis now install instead of being sent with
empty nests), and let `vni_modify()` print
`Failed to build the vni list message.` instead of sending garbage or crashing.

Same hazard elsewhere, recorded not fixed here: `addattr_nest` returns the
tail even when its `addattr_l` failed, so any caller that keeps appending
nests at a full message can write past it. `tc`'s `parse_tree`
(`tc/m_ematch.c`, W151) ignores those returns the same way; its recorded form
(ng-095, a 400-rule canid list) truncates and gets EINVAL — replays exactly on
the ASan build — but the nest-fails case was not demonstrated there. See the
[ematch write-up](../../iproute2-tc-ematch-write.md), W151.

## Status (2026-12-15, iproute2 `origin/main` `ee771593`)

- [x] Based on `main` `ee771593` (the tip when drafted; the file is unchanged
      in it).
- [x] Target `[PATCH iproute2]` (bug fixes go through iproute2, not -next).
- [x] Recipients: `netdev@vger.kernel.org`, Cc Stephen Hemminger, David
      Ahern, Roopa Prabhu (the vnifilter author), Nikolay Aleksandrov.
- [x] `Fixes: 45cd32f9f7d5 ("bridge: vxlan device vnifilter support")`
      (2022, in main).
- [x] Stock vs fixed: [verify/asan-stock.txt](verify/asan-stock.txt),
      [verify/asan-fixed.txt](verify/asan-fixed.txt) — four cases
      ([verify/repro.sh](verify/repro.sh)): the 91-vni write, the 84-vni
      empty-nest request, the no-device crash, a short list. The write is in
      `addattr_nest_end`, so the ASan build must instrument `lib/` too.
- [x] checkpatch `--strict`: clean
      ([verify/checkpatch.txt](verify/checkpatch.txt)).
- [x] `git send-email --dry-run` ([verify/dry-run.txt](verify/dry-run.txt)).
- **NOT SENT.** `send.sh` is a dry run by construction; sending is a by-hand
  step for Dave.
