# Series 18: tc: flower — four parse fixes

**Recheck (2026-12-27) on iproute2 7.4.0, main `dd6815bf`. Not sent.** The four patches apply with `git am`.
The 20-row demo, clang plain build: stock 7 of 20 as expected, patched 20 of 20
([stock](verify/2026-12-27/demo-stock.txt), [patched](verify/2026-12-27/demo-patched.txt)). Against the kept
logs only the stray bytes of the short MAC addresses differ on stock (they are uninitialised, so they change
from run to run) and one kernel error text. The same demo on clang ASan and UBSan builds
([build-san.sh](verify/2026-12-27/build-san.sh)): stock 10 of 20, patched 20 of 20 with no report
([stock](verify/2026-12-27/demo-stock-asan.txt), [patched](verify/2026-12-27/demo-patched-asan.txt)). On stock
the reports are: `erspan_opts 1`, ASan negative-size-param; `erspan_opts` with a 5000-byte field, ASan
stack-buffer-overflow; `geneve_opts` of 4096 bytes, an ASan report whose kind the demo log cuts off;
`gtp_opts 1` and `gtp_opts 1:2/ff`, UBSan null pointer argument at `f_flower.c:1148` and then SEGV; MAC prefix
`/0` and `/65`, UBSan shift by 64 and by 4294967295 at `f_flower.c:160`. Stock passes more rows under ASan because a row that ASan
stops counts as "refused". Not done: a lore search, a fresh read of the messages.

**Not sent. Current draft (2026-12-17): `[RFC PATCH iproute2 0/4]` in this folder, on main `fee3e27e`.** The 2026-12-16
draft is in [old-v1/](old-v1/). [send.sh](send.sh) is a dry run only.

**Claims lowered (Dave, 2026-12-17, later the same day).** The draft is now an RFC: the subject prefix is
`[RFC PATCH iproute2]`, there is no `Fixes:` tag (the commit that added the code is named below the `---`
line of each patch), and the text ends with a "What I may have wrong" list and one question. The code is the
same; the patches were applied again on `fee3e27e` with `git am` and the dry run was repeated. The demo
logs in `verify/v2/` are from the same code and were not rerun.

## Critical review (2026-12-17)

**Stephen's rules check (2026-12-27).** Three things do not fit:

- **S6, patch 1.** The same pattern, `ll_addr_a2n()` into a six-byte buffer with only `< 0` checked, is
  also in `tc/m_vlan.c` (`dst_mac`, `src_mac` of `push_eth`, lines 143 and 151 on `f12e5bf3`) and
  `ip/ipmacsec.c` (`address`, line 307). Found by reading; I have not run either. The `m_vlan` buffers are
  zeroed, so a short address would be padded with zeros there, not with stack bytes. Stephen widened our
  cast patch himself for this reason; check both sites and either cover them or say why not.
- **S2, patch 3.** Only the `erspan_opts 1` abort shows on a plain build. The other bounds (the NUL byte
  at exactly 4096, the geneve mask count) show only with ASan, which is iproute2-next material by S2, and
  the series is `[RFC PATCH iproute2]`. Choices: split patch 3 so the erspan part stays with 1, 2 and 4;
  or send the whole series to next.
- **Disclosure.** As in series 17: "a tool that sends unusual requests", no sentence that an AI tool was
  used.

S3, S5 (the flower helper is the one fixed), S7, S8 fit.

The case against the old draft (Dave's review), and what was done:

| Objection | Checked here | Result |
|---|---|---|
| Every patch refuses input that exits 0 today; the messages must show the wrong filter, not read as input policing | plain build: `dst_mac aa` installs `aa:6d:d2:7c:00:00`, then `aa:bf:3c:76:00:00` on the next run; `/0` installs the mask `00:00:ff:ff:ff:ff`; `/65` installs `/1`; `gtp_opts 1:2:3` installs `01:02` | each message now shows the installed filter before, and the refusal text and what is still accepted after |
| The messages do not state the new error text | - | each has it (`Illegal "dst_mac"` and so on) |
| `gtp_opts ::` still sends an empty option | confirmed: the kernel answers EINVAL before and after | one line in patch 4 |
| Same file as bundle B 3/9 | not checked for conflicts here | rebase when B lands |
| No cover letter | - | written |

The code of the four patches is unchanged from old-v1. Two things the rerun on a plain build changed in the text:

- A 4096-byte `geneve_opts` does **not** abort this plain build; the kernel refuses it with ERANGE before and
  after. The one-byte writes of patch 3 are visible only with ASan. Patch 3 now leads with `erspan_opts 1`, which
  aborts a fortified build with `*** buffer overflow detected ***`.
- After patch 4 `gtp_opts 1` is sent with one field and the kernel answers EINVAL; `gtp_opts 1:2/ff`, which
  crashes today, is installed. The message says both.

Evidence ([verify/v2/](verify/v2/)), plain build with `-D_FORTIFY_SOURCE=2`, 20 rows: main `fee3e27e` 7 of 20 as
expected, this draft 20 of 20. The ASan logs in [verify/](verify/) are from the same code on main `ee771593` and
were not rerun.

Not done: a re-derivation of the buffer arithmetic of patch 3 by me (Dave's review did one and found no error),
a lore search.

The sections below are the earlier record and describe the draft in old-v1.

Drafted 2026-12-16. **NOT SENT.** Found by the goip capture port of tc; the
corpus rows are tcflowerwrite ec-066–ec-069 (W370), ec-057–ec-060 (W372),
ng-072–ng-074 (W383), ec-161/ec-162 (W384), ng-070/ng-071 (W385/W386) and
ng-075/ng-076 plus ec-165 (W387) in the recorded workbench. Write-up:
[iproute2-tc-flower-write.md](../../iproute2-tc-flower-write.md), P0 rows.

## The bugs

1. **W370 — `0001-tc-flower-refuse-a-MAC-address-that-is-not-six-bytes.patch`.**
   `flower_parse_eth_addr()` checked `ll_addr_a2n()`'s return only for an
   error, so a short address was accepted and `addattr_l()` copied the full
   six bytes of the stack buffer: `dst_mac aa` sent one parsed byte and five
   uninitialized ones (`aa:3d:ff:7f:00:00` in the corpus, the tail differs
   per run), and `dst_mac 1.2.3.4`, which `ll_addr_a2n()` reads as a dotted
   quad, sent four parsed bytes and two uninitialized ones. The same parser
   serves `src_mac`, `arp_sha`, `arp_tha` and the `dst`/`src` aliases.
   Fixed: require exactly `ETH_ALEN`.
2. **W372 — `0002-tc-flower-bound-the-MAC-address-mask-prefix-length.patch`.**
   A prefix can only be 0–48 bits, but any unsigned value was accepted:
   `/49`–`/64` built a mask that was not the one asked for, and `/0` and
   `/65` shifted by an amount outside the width of the operand (undefined;
   x86 sent `00:00:ff:ff:ff:ff` and `80:00:00:00:00:00`, i.e. `/0` became a
   32-bit mask and `/65` a 1-bit one). Fixed: reject > 48 and build `/0`'s
   empty mask without shifting by 64.
3. **W383–W386 — `0003-tc-flower-bound-the-enc-option-parsers-by-their-buffers.patch`.**
   Every enc option parser copies into a `key[4096]`/`mask[4096]` stack
   buffer after a check that lets exactly 4096 bytes through, so the
   `strcpy()`'s NUL wrote one byte past the buffer (the 4096-char geneve
   option aborts a fortified build, rc 134 in the corpus; the same-shape
   vxlan copy was a silent one-byte overflow). The geneve padded-mask branch
   writes an 8-byte `ffff:ff:` prefix plus the option tail counted from the
   last `:`, more than the `strlen(token)` it checked. The erspan parser,
   when no mask was given, ran its `memcpy()` with a length taken from a
   `:` that may not be there (`erspan_opts 1`: `NULL − str` as a length,
   rc 134 in the corpus) and without bounding it by 4096 at all (the
   5000-char option, also rc 134). Fixed: count the bytes each copy writes.
4. **W387 — `0004-tc-flower-guard-the-gtp-option-token-against-a-missing-field.patch`.**
   `flower_parse_gtp_opt()` read the next `:`-separated token at the end of
   each iteration but never guarded it: a one-field option left the token
   NULL and the second iteration called `strlen(NULL)` (`gtp_opts 1` and
   `gtp_opts 1:2/ff`, SIGSEGV rc 139 in the corpus), while `gtp_opts 1:2:3`
   exited with the third token unread and silently dropped it. Fixed: treat
   a missing or empty token as an absent field and refuse leftover fields,
   like the pfcp parser.

## Status (2026-12-16, iproute2 `origin/main` `ee771593`)

- [x] Based on `main` `ee771593` (the tip when drafted; `tc/f_flower.c`
      unchanged since `ac547ad0`, which is in it).
- [x] Target `[PATCH iproute2]`: user-visible bug fixes, and Stephen takes
      fixes through iproute2, not -next (2026-12-14, the series 17 choice).
- [x] Recipients: `netdev@vger.kernel.org`, Cc David Ahern, Stephen
      Hemminger, Jamal Hadi Salim (tc).
- [x] `Fixes:` tags: `30eb304ecd1d` (W370, 2015), `c2078f8dc48c` (W372,
      2016), `93c8d5f72f8c`/`4e578c78fedf`/`28add1373825`/`976dca372e4c`
      (the enc option parsers, 2020–2024) and `28add1373825` (gtp token).
- [x] Stock vs fixed: [verify/asan-stock.txt](verify/asan-stock.txt),
      [verify/asan-fixed.txt](verify/asan-fixed.txt) — seventeen cases
      ([verify/repro.sh](verify/repro.sh)), both trees built with ASan:
      stock shows the two stack-buffer-overflow sites (`:1275`, `:1341`,
      `:1378`), the `strlen(NULL)` SEGV (`:1148`) and the wrong masks and
      MAC tails; fixed refuses or corrects all of them, and the two
      regression cases behave exactly as stock (geneve 4091 → kernel
      ERANGE rc 2, vxlan 4095 → rc 0). Small valid options still parse
      (`geneve_opts 0102:80:00010202`, `erspan_opts 1:2:3:4`, `gtp_opts
      1:2`, `pfcp_opts 1:1234567890abcdef`).
- [x] checkpatch `--strict`: clean on all four
      ([verify/checkpatch.txt](verify/checkpatch.txt)).
- [x] `git send-email --dry-run` ([verify/dry-run.txt](verify/dry-run.txt)).
- [x] The geneve 4091-byte option is refused by the kernel exactly as
      before (ERANGE, its DATA is 2041 bytes past the 127-byte limit), so
      the new bound does not change that answer, only who says no first
      for 4096.
- **NOT SENT.** `send.sh` is a dry run by construction; sending is a
  by-hand step for Dave.
