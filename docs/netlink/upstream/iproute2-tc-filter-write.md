# iproute2 tc filter writes: narrowed selectors, a renamed check, sticky cookies and a realm cache that answers with the wrong number

**Status (2026-11-29, increment 20; extended 2026-11-30, increments 22 and 23, and 2026-12-02, increment 24):**

- **Increment 22** extends W65, W68, W74, W75, W85, W113, W114, W117 and W121 below, each marked "Extended in
  increment 22", from the action write-up [iproute2-tc-action-write.md](iproute2-tc-action-write.md).
- **Increment 23** extends W70, W95, W97, W114 and W117, each marked "Extended in increment 23", from the same file's
  "Increment 23" part (W216–W320).
- **Increment 24** extends W95, W100, W114, W117 and W121, each marked "Extended in increment 24", from the flower write-up
  [iproute2-tc-flower-write.md](iproute2-tc-flower-write.md).
- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in
  this directory. No patch, no PR, no sign-off.
- **Scope:** the write path of `tc filter` and `tc chain` (`tc/tc_filter.c` tc_filter_modify, which `chain add` and
  `chain del` go through too), the parse_fopt of u32, fw, route, flow and matchall (`tc/f_*.c`), the filter side of
  the actions (`tc/m_action.c` parse_action, `tc/m_gact.c` parse_gact, `tc/tc_util.c` action_a2n and
  parse_action_control), and the shared helpers they reach (`lib/utils.c`, `lib/rt_names.c`, `lib/ll_map.c`,
  `tc/m_estimator.c`). basic, cgroup and the ematch grammar are increment 21's: W123–W155 and K56–K62 are in
  [iproute2-tc-ematch-write.md](iproute2-tc-ematch-write.md). Leads continue
  [iproute2-tc-write.md](iproute2-tc-write.md)'s numbering at **W64**, so every tc write lead has one number; kernel
  notes continue at **K49**.
- **Source:**
  - Line numbers are iproute2 **v7.2.0**, the version the corpus was captured with. Kernel behaviour is from the
    corpus (kernel 7.3.1) and linux **v7.4-rc4**.
  - **"At HEAD"** means the GitHub mirror's `main` on 2026-11-29 (`35033e4713fe`), checked with
    `gh api repos/iproute2/iproute2/commits?path=...`. Since v7.2.0 (2026-08-17), f_u32.c has two commits, one
    print-only (`873daf67da6d`) and one const (`21a61425cb9a`); lib/utils.c has three that touch none of the code
    below; lib/rt_names.c has `22f67c8b7332` (2026-11-27), which fixes F26's `tab[256]` write and leaves W122's
    cache as it is. The other files have none. **Every finding is present at HEAD.**
- **How they were found:** the plan's bug-class sweep ([bug-classes.md](bug-classes.md)) over the files above listed
  W64–W121; porting rt_names.c's realm lookup for route (20W) added W122 and its sibling sites. gotc (built with
  `gotc_write`) replays every tcfwrite row byte for byte, apart from the nine it refuses by name, and matches 134 tdc
  filter writes exactly
  ([gotc-status.md](../gotc-status.md), V053), so every captured finding is reproduced by an independent
  implementation.
- **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/tcfwrite/` (183 rows), kernel 7.3.1, tc 7.2.0. "ec-N" and "ng-N" below are
  its rows. Every expected outcome was first checked on the host's tc 7.2.0, except flow's, which the host's user
  namespace refuses (K55).
- **What gotc refuses:** W110 (tc prints an uninitialised `tc_gact_p`) and W97 (tc sends a request without the
  attribute it could not fit). W81's four uninitialised bytes are sent as zero and masked in the live diff. Everything
  else gotc reproduces as tc does.

## Contents

- [Summary](#summary)
- [W64–W75. tc_filter_modify and its helpers](#w64w75-tc_filter_modify-and-its-helpers)
- [W76–W95. u32](#w76w95-u32)
- [W96–W109. fw, route, matchall and flow](#w96w109-fw-route-matchall-and-flow)
- [W110–W121. The action frame and gact](#w110w121-the-action-frame-and-gact)
- [W122. The rt_names caches](#w122-the-rt_names-caches)
- [K49–K55. Kernel notes](#k49k55-kernel-notes)

## Summary

| lead | where (v7.2.0) | what | pinned by | gotc |
|---|---|---|---|---|
| W64 | tc_filter.c:171-187 | an empty kind word sends no TCA_KIND; the kernel refuses (`get` refuses it itself) | ng-001 | same |
| W65 | tc_filter.c:93,191 | `dev` is cut to 15 bytes silently: a 16-byte altname is looked up by its prefix | ec-077, ng-002 | same |
| W66 | tc_filter.c:196-202 | no dev and no block: a link dump, then ifindex 0 is sent (K49) | ng-003 | same |
| W67 | tc_filter.c:200 | `block 5 parent 1:` passes every check; the block index overwrites the parent | ec-078 | same |
| W68 | tc_filter.c:87,131,144 | the duplicate checks test for non-zero: `pref 0 pref 5`, `parent none ingress` | ec-079, ec-080 | same |
| W69 | tc_filter.c:207-220 | `Garbage instead of arguments` and its `help` can't be reached | ng-004 | same |
| W70 | tc_filter.c:194,206,233 | the device is looked up before parse_fopt: `dev nosuch … u32 bogus` names only the device; exit codes 1, 2, 255 by path | ng-005 | same |
| W71 | tc_filter.c:172 | the kind is cut to 15 bytes silently and sent cut | ng-006 | same |
| W72 | m_estimator.c:44,49 | invarg's arguments are swapped: `argument "invalid estimator interval" is wrong: estimator` | ng-007 | same |
| W73 | tc_filter.c:47 | chain usage has a stray `]` and omits chain, pref, protocol and the template words | ng-008 | same |
| W74 | tc_util.c:108-131 | get_tc_classid with no `:` has no range check: `classid 100000001` is 0:1, `parent 1ffffffff` root | ec-081, ec-082, ng-009 | same |
| W75 | lib/ll_map.c:259 | the `if%u` fallback takes trailing text: `dev if1junk` is ifindex 1 | ec-083 | same |
| W76 | f_u32.c:51-68 | get_u32_handle stores each field in a `__u32` before its range test: `handle 100000800::5` is 800::5 | ec-084 | same |
| W77 | f_u32.c:47 | `memcmp("0x", str, 2)` reads two bytes of `ht ""` | ng-010 | same |
| W78 | f_u32.c:162-166 | pack_key16 shifts only at an aligned offset: `match u16 0x1234 0xffff at 1` matches bytes 2-3 | ec-085 | same |
| W79 | f_u32.c:489,509-520 | the no-value ip flags need two words left: `match ip nofrag` as the last words is `Illegal "match"` | ec-086, ng-011 | same |
| W80 | f_u32.c:576 | ip6 `icmp_code` has offmask 1, every other field 0, so it never merges with icmp_type | ec-087 | same |
| W81 | f_u32.c:663,685 | `tc_u32_mark.success` is never set: four bytes of stack are sent | ec-012 | zeroed |
| W82 | f_u32.c:678 | parse_mark steps past the mask with NEXT_ARG: `match mark V M` as the last words exits 255 | ng-012 | same |
| W83 | f_u32.c:665 | `match mark 5` is missarg: `argument "mark" is required` | ng-013 | same |
| W84 | f_u32.c:242,274,305,423 vs 674 | selector masks are base 16, mark's base 0: `match u32 1 255` sends mask 0x255 | ec-088 | same |
| W85 | f_u32.c:457-459 | ether addresses are `sscanf %hhx`: trailing text is taken, `1ff` is ff | ec-089, ec-090 | same |
| W86 | f_u32.c:751 | `offset plus` goes into the `__u16` off: `plus 70000` is 4464 | ec-091 | same |
| W87 | f_u32.c:759-766 | `offset at` goes into the `short` offoff after an even test on the int: `at 65538` is 2 | ec-092 | same |
| W88 | f_u32.c:776 | `offset shift` goes into the `__u8` offshift: `shift 258` is 2; `shift 300` is 44, which the kernel refuses | ec-093, ng-014 | same |
| W89 | f_u32.c:807-811 | `hashkey at` goes into the `short` hoff: `at 65536` is 0 and passes the %4 test | ec-094 | same |
| W90 | f_u32.c:1151 | sample's divisor ends in NEXT_ARG: `sample … divisor 16` as the last words exits 255 | ng-015 | same |
| W91 | f_u32.c:1118 | `if (handle && TC_U32_NODE(ht))` tests the filter's handle string: with none, `ht 2:3:4` is accepted | ec-095, ng-016 | same |
| W92 | f_u32.c:1093,1206-1213 | `order` has no 12-bit bound and is ORed into tcm_handle | ec-096, ng-017, ng-018 | same |
| W93 | f_u32.c:1158-1168 | `indev` keeps 16 bytes where dev keeps 15; a missing value is `Illegal indev`, rc 1, not NEXT_ARG's 255 | ng-019, ng-020 | same |
| W94 | f_u32.c:28-38 | explain omits ether, indev, order, police and flowid, and says "parsed at hexadecimal" | ng-021 | same |
| W95 | f_u32.c, f_fw.c, f_route.c, f_flow.c, f_matchall.c | no duplicate checks: each repeated classid, link, mark or realm adds another attribute | ec-097 | same |
| W96 | f_fw.c:48-63 | `handle 5/0xff fw` with no options returns before the nest: the mask is dropped (K50) | ng-022 | same |
| W97 | f_fw.c:60,75; f_route.c; f_flow.c | the nest is bounded at 4096 against a MAX_MSG buffer: past it, `exceeded bound` and the attribute is left out | unit (fwrite_test.go) | refused |
| W98 | f_route.c:110-115,127-130 | `order` is masked to 7 bits: `order 200` is 72 | ec-098 | same |
| W99 | f_route.c:25 | explain calls fromif a TAG and omits order, police and flowid | ng-023 | same |
| W100 | f_matchall.c:27-28 | explain is u32's: `SELECTOR := SAMPLE SAMPLE ...` and `FILTERID := X:Y:Z` | ng-024 | same |
| W101 | f_matchall.c:77-84 | skip_hw and skip_sw step with NEXT_ARG: either as the last word exits 255 | ng-025 | same |
| W102 | m_action.c:321-328 | a skip_sw after an action is the action's flag, not the filter's (K54) | ng-026, ng-027 | same |
| W103 | f_flow.c:108-109 | get_addend tests enum indices as bits: `keys proto-src addend 10.0.0.1` is taken, `keys nfct-src …` refused | ec-100, ng-028 | same |
| W104 | f_flow.c:110 | a bad addend reaches get_addr, which exits 1 with its own message | ng-029 | same |
| W105 | f_flow.c:188 | addend is checked against the keys so far: `addend X key src` is refused, the reverse taken | ng-030 | same |
| W106 | f_flow.c:161 | a bad `and` says `Illegal "mask"` | ng-031 | same |
| W107 | f_flow.c:72-76,246 | nkeys counts duplicates: `map key src,src` is "multiple keys" | ng-032 | same |
| W108 | f_flow.c:250 | MODE is always sent, map unless `hash`: `change … divisor 16` turns a hash filter into map | ec-101 | same |
| W109 | f_flow.c:252-255 | MASK and XOR are sent only when not the identity, so a change can't reset them | ec-102 | same |
| W110 | m_gact.c:77,111-115 | a probability get_u16 refuses prints `pp.pval`, which nothing set | ng-033 | refused |
| W111 | m_action.c:344-359 | `action drop action` prints `parse_action: bad value (0:(null))!` | ng-034 | same |
| W112 | m_action.c:209-305 | the cookie is never reset: `drop cookie aabb action pass` sends it on both | ec-103 | same |
| W113 | m_action.c:222-342 | no TCA_ACT_MAX_PRIO check: 33 actions are sent, and the kernel refuses them (K51) | ng-035 | same |
| W114 | m_action.c:122-128,248-268 | an unknown kind is parsed by gact but sent under its own name: `… cookie aa index 5` sends KIND "index" | ng-036, ng-037 | same |
| W115 | tc_util.c:421-431 | jump counts are checked only against 0x0FFFFFFF: `jump 0` and `jump 512` are sent | ec-104, ec-105, ng-038 | same |
| W116 | m_action.c:140-148,241 | new_cmd is tested first: `action d` is delete, not drop | ng-039 | same |
| W117 | m_action.c:235-329 | only `classid`/`flowid` end the list; any other word is another action; the modifiers' order is fixed | ec-106, ng-040 | same |
| W118 | m_gact.c:92-144 | gact's order is control, random, index; `h` after the control is gact help, rc 255 | ng-041, ng-042 | same |
| W119 | m_action.c:239,284-311 | invarg messages end in `\n` (a blank line); `cookie ""` is silent; `action help` is rc 1, `action drop help` 255 | ec-107, ng-043–ng-045 | same |
| W120 | m_gact.c:117-121 | `Illegal probability val  0x%x`: two spaces, and hex for decimal input | ng-046 | same |
| W121 | m_gact.c:89,108,126,142 | gact's usage, invarg and NEXT_ARG `exit(-1)` on the parse path, which ends a `-force` batch | ng-064 | same |
| W122 | lib/rt_names.c:473-503 | rtnl_rtrealm_a2n's cache keeps the last name found but every parse writes `res`: `from cosmos to 3 from cosmos` sends FROM 3 | ec-099 | same |
| F5 | f_basic.c, f_cgroup.c, f_matchall.c | strtol handles, on the write path: `handle 0x10zz` is 0x10 | ec-108 | same |
| F6 | f_u32.c:40-73 | get_u32_handle ignores what follows the node id, on the write path: `800::5x` | ec-109 | same |

## W64–W75. tc_filter_modify and its helpers

- **W64, W71.** The first word that is not a keyword is the kind, strncpy'd into `k[16]` (so cut to 15 bytes) and
  looked up with get_filter_kind, which always returns a util: a kind tc does not link gets a stub whose parse_nofopt
  takes no options. An empty word gives `k[0] == 0`, and `if (k[0])` skips TCA_KIND, so the kernel answers `Filter
  kind and protocol must be specified` (ng-001, rc 2). A cut kind is sent cut: `matchallmatchallxx` is
  `matchallmatchal`, `TC classifier not found` (ng-006). tc_filter_get has `invarg("invalid filter name")` for the
  empty word; modify lacks it.
- **W65.** `strncpy(d, *argv, sizeof(d)-1)` into `d[IFNAMSIZ]`: a 17-byte altname is looked up as its first 15
  bytes, `Cannot find device "abcdefghijklmno"`, rc 1 (ng-002), naming text the user never typed. tc_class.c:74,408
  does the same; W1–W63 don't list it.
  - **Extended in increment 22:** mirred's `dev` is copied the same way, `strncpy(d, *argv, sizeof(d) - 1)` at
    m_mirred.c:197 (W162 in [iproute2-tc-action-write.md](iproute2-tc-action-write.md)).
- **W66.** With no `dev` and no `block`, modify calls ll_init_map (a link dump) and sends tcm_ifindex 0, which the
  kernel refuses with ENODEV (K49): `RTNETLINK answers: No such device`, `We have an error talking to the kernel`,
  rc 2 (ng-003). tc_filter_get refuses the case itself (`Must specify netdevice`).
- **W67.** `tcm_block_index` is a `#define` for `tcm_parent` (rtnetlink.h). `block 10 parent 1:` passes every check,
  then the block index is written over the parent without a word: the filter lands on block 10 (ec-078).
- **W68.** `if (prio) duparg(...)`, `if (req.t.tcm_parent) duparg(...)`, `if (d[0]) duparg(...)`: a first value of 0
  is not a value. `pref 0 pref 5` installs pref 5 (ec-079); `parent none ingress` installs on ingress (ec-080). W3's
  class for the qdisc `handle`.
  - **Extended in increment 22:** police's duparg tests rate64 != 0, so `police rate 0 rate 1mbit burst 10k` is accepted
    (W166 in [iproute2-tc-action-write.md](iproute2-tc-action-write.md)).
- **W69, W70.** get_filter_kind never returns NULL and the loop leaves only at the kind or the last word, so the
  no-kind `Garbage instead of arguments` and its `help` can't be reached; no kind at all is the kernel's refusal
  (ng-004). The device is looked up after the loop and before parse_fopt, so `dev nosuch ingress pref 1 u32 bogus`
  reports only `Cannot find device "nosuch"`, rc 1 (ng-005), and the parser's error is never seen. Exit codes by
  path: a missing device and every parse_fopt failure (its `help` too) 1; modify's own checks, invarg, duparg and
  NEXT_ARG 255; a kernel error 2; top-level `help` 0.
  - **Extended in increment 23:** the bpf filter's parse failures (`What is "X"?`, `Illegal "classid"`, `Unable to parse bpf command line`) take rc 1 by the same path (W319; tcact2write ng-147–ng-149, ng-152). See [increment 23](iproute2-tc-action-write.md#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W72.** m_estimator.c calls `invarg("invalid estimator interval", *argv)` with the arguments in the wrong order
  for `invarg(msg, arg)`, so `estimator zz 1s` prints `Error: argument "invalid estimator interval" is wrong:
  estimator`, rc 255 (ng-007). The same line serves qdisc and class writes; W7 looked only at the argv step.
- **W73.** `tc chain help` prints `[ block BLOCK_INDEX ] ]` and nothing of `chain`, `pref`, `protocol` or the kind
  and options a chain template takes (ng-008, rc 0).
- **W74.** get_tc_classid with no `:` stores strtoul's unsigned long into the `__u32` without a range check:
  `classid 100000001` is 0:1 (ec-081), `classid -1` is ffff:ffff (ec-082), and `parent 1ffffffff` is root, where
  htb has no class ffff (ng-009). With a colon both halves are range-checked as unsigned longs, so `100000001:1` is
  refused. This hits every `classid`, `flowid`, `baseclass` and `parent`.
  - **Extended in increment 22:** skbedit's `priority` is get_tc_classid too: `priority 10` is :10 (hex) and `100000001`
    wraps to :1 (W174 in [iproute2-tc-action-write.md](iproute2-tc-action-write.md), tcactwrite/ec-132–ec-135).
- **W75.** ll_name_to_index's last fallback is `sscanf(name, "if%u")`, which takes trailing text: `dev if1junk` is
  ifindex 1 (lo, ec-083) when no device has that name. The bridge write-up's ng-022 note is the same line.
  - **Extended in increment 22:** mirred's `dev if3junk` redirects to ifindex 3 the same way (W162 in
    [iproute2-tc-action-write.md](iproute2-tc-action-write.md), tcactwrite/ec-119).

## W76–W95. u32

- **W76.** get_u32_handle's `htid`, `hash` and `nodeid` are `__u32`, and `htid = strtoul(...)` narrows before `if
  (htid >= 0x1000)`. `handle 100000800::5` is 800::5 (ec-084); `link 100000002:` is 2:. gotc's shared
  getU32Handle narrows the same way, on the get path too.
- **W77.** `memcmp("0x", str, 2)` on `ht ""` reads a byte past the string's terminator; the first byte already
  differs, so glibc's answer is deterministic: `Illegal "ht"`, rc 1 (ng-010).
- **W78.** pack_key16 shifts the value up by 16 only when `(off & 3) == 0`, then aligns `off`. At offset 1 or 3 the
  key matches the low half of the aligned word, bytes 2-3, not the bytes asked for: `match u16 0x1234 0xffff at 1`
  sends key 00001234/0000ffff at 0 (ec-085). The man page asks for no alignment. em_u32 (increment 21) has the same
  shape.
- **W79.** parse_ip returns -1 unless two words are left, even for the flags that take no value: `match ip nofrag`
  as the last words is `Illegal "match"`, rc 1 (ng-011); with any word after it, it works (ec-086).
- **W80.** parse_ip6's `icmp_code` passes offmask 1 to parse_u8 (f_u32.c:576); `icmp_type` and every other fixed
  field pass 0. pack_key merges keys only on equal off and offmask, so `match ip6 icmp_type 128 0xff match ip6
  icmp_code 0 0xff` sends two keys at offset 40 (ec-087), and with `offset` the kernel adds `off2 & 1` to the second.
- **W81.** parse_mark's `struct tc_u32_mark mark` is not initialised and `success` is never written; the 12 bytes go
  out with four bytes of stack. The kernel ignores `success` on input (cls_u32.c:1182-1187). gotc sends zero; the
  live diff masks those four bytes (ec-012).
- **W82, W83.** parse_mark is `missarg("mark")` (exit 255, `Error: argument "mark" is required`) when the mask is
  missing (ng-013), and NEXT_ARG after the mask, so a mark that ends the line exits 255 with `Command line is not
  complete` (ng-012).
- **W84.** parse_u32/u16/u8 read the mask with `get_u32(..., 16)` and parse_mark with base 0: `match u32 1 255` sends
  mask 0x255 without a word (ec-088), `match u8 6 255` is refused (0x255 > 0xff), `match mark 1 ff` is `Illegal
  "mark" mask`.
- **W85.** parse_ether_addr is `sscanf("%hhx:%hhx:%hhx:%hhx:%hhx:%hhx")`: anything after the sixth byte is ignored
  (`aa:bb:cc:dd:ee:ffzz`, ec-089), and each part is strtoul cut to a byte (`1ff` is ff, `-1` is ff, ec-090).
  - **Extended in increment 22:** skbmod's dmac and smac are `sscanf %hhx` per byte as well: `…:01:junk` and
    `0x02:1aa:-1:…` are accepted (W196 in [iproute2-tc-action-write.md](iproute2-tc-action-write.md),
    tcactwrite/ec-202, ec-203).
- **W86–W89.** parse_offset and parse_hashkey read ints with get_integer and store them in narrower fields:
  `plus` into the `__u16` off (`70000` is 4464, ec-091); `at` into the `short` offoff, after an even test on the int
  (`65538` is 2, ec-092); `shift` into the `__u8` offshift (`258` is 2 and accepted, ec-093; `300` is 44, which the
  kernel refuses, ng-014); hashkey `at` into the `short` hoff after its %4 test (`65536` is 0, ec-094).
- **W90.** The sample arm's `divisor` ends in NEXT_ARG, so `sample ip src 10.0.0.1/32 divisor 16` as the last words
  exits 255 (ng-015).
- **W91.** `if (handle && TC_U32_NODE(ht))`: `handle` is the filter's handle string, not the `ht` value. Commit
  82e6efe2 ("tc: Coding style fixes", 2016) renamed the local `handle` to `ht` and missed this test. With no filter
  handle, `ht 2:3:4` is accepted and the node bits dropped (HASH 0x00203000, ec-095); with one, it is refused
  (ng-016). `link` (f_u32.c:1105) tests its own value.
- **W92.** `order` is get_u32 with no 12-bit bound and ORed into tcm_handle after the loop: `handle 800:: order
  0x1005` sends 800:1:5, which the kernel keeps as 800::5 (ec-096); `order 0x801000` with no handle names table 8, which the kernel refuses
  (ng-017). The contradiction check runs only when the handle has a node (ng-018).
- **W93.** `indev`'s buffer is `IFNAMSIZ + 1`, so it keeps 16 bytes where `dev` keeps 15; the kernel refuses 16 with
  `Interface name too long` (ng-019). A missing value is `Illegal indev`, rc 1 (ng-020), where NEXT_ARG would give
  255. fw's indev is the same.
- **W94.** explain (ng-021) omits ether, indev, order, police and flowid, and ends `CLASSID is parsed at
  hexadecimal input`.
- **W95.** None of the five parsers checks for a repeated keyword. Each repeated classid, link, divisor, indev, mark,
  to, from, keys or rshift adds another attribute, and the kernel's nla_parse keeps the last: `classid 1:1 classid
  1:2` installs 1:2 (ec-097). u32's `ht`, `order` and flags take the last value locally.
  - **Increment 21:** basic and cgroup don't check either. A second classid or `match` wins (tcematch ec-136), and
    with both police and action the kernel keeps the police alone (K59, ec-139) ([iproute2-tc-ematch-write.md](iproute2-tc-ematch-write.md)).
  - **Extended in increment 23:** cls_bpf has no repeat check either: a second classid is sent as a second TCA_BPF_CLASSID (W317, tcact2write ec-245). See [increment 23](iproute2-tc-action-write.md#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
  - **Extended in increment 24:** flower has no repeat check either: `ip_proto tcp dst_port 80 ip_proto udp` sends both, and the kernel keeps the last, so the filter matches all UDP (W346, tcflowerwrite ec-104–ec-106). See [increment 24](iproute2-tc-flower-write.md#lead-entries).

## W96–W109. fw, route, matchall and flow

- **W96.** fw_parse_opt parses `HANDLE/MASK`, then `if (argc == 0) return 0` before it opens the nest and adds
  TCA_FW_MASK, so `handle 5/0xff fw` sends the handle without the mask, and the kernel refuses a handle with no
  options with a bare EINVAL (K50, ng-022).
- **W97.** fw, route and flow pass 4096 as addattr's maxlen while the request buffer is MAX_MSG (16384). Past 4096
  bytes (a long action list), addattr_l prints `addattr_l ERROR: message exceeded bound of 4096`, the callers ignore
  the -1 and the request goes out without that attribute. gotc refuses a request tc would truncate (W6's rule).
  - **Increment 21:** a large flow `match` hits the same bound: tcematch ec-137's two 300-rule canids send a 4900-byte
    request without MODE, DIVISOR and BASECLASS, and its readback ends in EMSGSIZE (K62, [iproute2-tc-ematch-write.md](iproute2-tc-ematch-write.md)).
  - **Extended in increment 23:** increment 23 meets the same ignored bound in actions: gate's per-entry nest is held to 1024 of the whole message (W293, tcact2write ec-196–ec-199), and a bpf program past 16384 drops PARMS or OPS (W307, tcact2write ng-120–ng-122). Since 23W gotc copies each addattr_l error and drop and sends what fits, here too. See [increment 23](iproute2-tc-action-write.md#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W98.** route's `order` is shifted and masked into the handle's 0x7F00 without a check: `order 200` is 72 in the
  handle, 0xffff4804 (ec-098).
- **W99, W100.** route's explain says `fromif TAG` (a device name) and omits order, police and flowid (ng-023).
  matchall's explain is u32's, with a SELECTOR and an X:Y:Z FILTERID it has neither of (ng-024); basic's is the same,
  for increment 21.
  - **Extended in increment 24:** flower's usage has the same kind of mismatch: `MASKED-LLADDR` used and `MASKED_LLADDR` defined, about 15 metavariables never defined, and u32's `FILTERID := X:Y:Z` (W407, source only). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W101.** matchall's `skip_hw` and `skip_sw` arms step with NEXT_ARG, so either as the last word exits 255 with
  `Command line is not complete` (ng-025). u32's step with the loop's own argv++.
- **W102.** After an action, parse_action takes `skip_sw` and `skip_hw` as the action's TCA_ACT_FLAGS. `matchall
  action drop skip_sw` sends the action SKIP_SW with no filter flags, which the kernel refuses (K54, ng-026,
  ng-027); the user meant the filter's.
- **W103–W105.** get_addend accepts an address only when `keys & (FLOW_KEY_SRC | FLOW_KEY_DST | FLOW_KEY_NFCT_SRC |
  FLOW_KEY_NFCT_DST)`. Those are enum indices (0, 1, 9, 10), OR'd to 0xb, while `keys` holds `1 << index`: the test
  passes for src, dst and proto-src, and fails for nfct-src and nfct-dst. `map key proto-src addend 10.0.0.1` sends
  ADDEND 0x0a000001 (ec-100), `map key nfct-src addend 10.0.0.1` is `Illegal "addend"` (ng-028). The code dates
  from 2008. A bad address goes through get_addr, which exits 1 with `Error: any valid address is expected rather
  than "foo".` (ng-029), never `Illegal "addend"`. The test reads the keys parsed so far, so `addend X key src` is
  refused and the reverse taken (ng-030). The kernel's cls_flow has the same enum-for-bit test (K55).
- **W106, W107.** A bad `and` value prints `Illegal "mask"` (ng-031). nkeys counts each listed key, duplicates too:
  `map key src,src` is `Invalid mode "map" for multiple keys` (ng-032) though KEYS has one bit.
- **W108.** TCA_FLOW_MODE is always sent, map unless `hash` is given. `filter change … flow divisor 16` on a hash
  filter turns it into a map filter, and with KEYS not resent the kernel's map check passes and perturb is cleared
  (cls_flow.c:480-487, ec-101).
- **W109.** MASK and XOR are sent only when they differ from the identity (~0, 0), and the kernel keeps the old ones
  on change (cls_flow.c:470-471), so `change … and 0xffffffff` leaves an earlier `and 0xff` in place (ec-102).

## W110–W121. The action frame and gact

- **W110.** parse_gact's `struct tc_gact_p pp` is not initialised and get_u16 writes nothing on failure, so
  `random determ pass abc`, or a missing value, prints `Illegal probability val 0x<stack>` (ng-033: `0x1000` on the
  host). gotc refuses the case rather than print a value it can't know.
- **W111.** `action drop action`: the second `action` sets eap and the loop ends, so parse_action prints `bad action
  empty 1`, then its bad_val line with `*argv` past the end: `parse_action: bad value (0:(null))!` (ng-034). glibc
  prints a NULL `%s` as `(null)`.
- **W112.** `act_ck` and `act_ck_len` are parse_action's locals, set by a `cookie` and never reset, so every later
  action of the list sends the cookie too: `action drop cookie aabb action pass` (ec-103). `cookie ""` sets the
  length to 0 and turns it off again.
- **W113.** parse_action numbers actions 1, 2, … with no TCA_ACT_MAX_PRIO (32) check; 33 actions are sent and the
  kernel refuses the whole filter, `Only 32 actions supported per filter` (K51, ng-035).
  - **Extended in increment 22:** a delete has no bound either: 33 actions in `tc actions delete` are all sent, and the
    kernel deletes 32 and silently keeps the 33rd (W179 and K8's extension, tcactwrite/ec-231). A standalone add of 33
    is refused as K51 is, `Only 32 actions supported per filter` (K71, ng-083).
- **W114.** A word that is not a control word is the kind, and get_action_kind falls back to gact's util when no
  `m_<kind>.so` or `<kind>_action_util` exists, but TCA_ACT_KIND keeps the typed word. After `action drop cookie
  aa`, `index 5` is a second action of kind "index" with gact's PARMS {index 5} and the sticky cookie; the kernel
  can't load act_index (`Failed to load TC action module`, ng-036). `action foo` is `Bad action type foo` and gact's
  usage, rc 255 (ng-037). The `noact` stub is dead code: CONFIG_GACT is always set.
  - **Extended in increment 22:** the kinds' own parsers hand words on as kinds too: mirred's `dev d1 blockid 5` reads
    blockid as a kind (W161, ng-028), and ctinfo's unconsumed statemask `0x1junk` is `Bad action type 0x1junk` (W208,
    ng-056), both in [iproute2-tc-action-write.md](iproute2-tc-action-write.md).
  - **Extended in increment 23:** bpf takes `drop` as a mode word, not a gact control (W312, tcact2write ng-134). See [increment 23](iproute2-tc-action-write.md#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
  - **Extended in increment 24:** flower has no police: `police rate 1mbit burst 10k` is `What is "police"?` and the usage, rc 1 (W338, tcflowerwrite ng-018). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W115.** parse_action_control checks a jump count only against TC_ACT_EXT_VAL_MASK: `jump 0` and `jump 512` are
  sent (ec-104, ec-105) and fail only at run time. A gact `random … goto chain 5` is built and sent; the workbench
  kernel has no CONFIG_GACT_PROB (ng-038, EOPNOTSUPP).
- **W116.** new_cmd (a prefix of change, replace, delete, get or add) is tested before the control words, so `action
  d` is delete, not drop: parse_action returns with the table's nest open and matchall says `What is "d"?` (ng-039).
  `c`, `r`, `re`, `g` and `a` are the same.
- **W117.** Only an exact `classid` or `flowid` ends the action list (ec-106); any other word starts another action.
  `action drop act pass` is `Bad action type act` and gact's usage, rc 255 (ng-040). After each action the modifiers
  are taken in a fixed order, cookie, hw_stats, no_percpu, skip flags, and a modifier out of that order is a new
  action.
  - **Extended in increment 22:** each kind takes its control word and then `index`, in that order, and a word out of
    order is another action: mirred redirect takes no control (W158), `skbedit mark 1 index 5 pipe` is skbedit then a
    gact pipe (W175), and `simple sdata x index 5 drop` is two actions (W190), all in
    [iproute2-tc-action-write.md](iproute2-tc-action-write.md).
  - **Extended in increment 23:** gate's maxoctets keeps get_size's partial value past 32 bits and leaves the word, which starts the next action: `5G` becomes `Bad action type 5G` (W295). See [increment 23](iproute2-tc-action-write.md#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
  - **Extended in increment 24:** flower's action list ends the same way, so a key after `action` is an action kind (`action drop ip_proto tcp`: `Bad action type ip_proto`, rc 255; W339, tcflowerwrite ng-019), and `action drop classid 1:1 action pass` is two tables, of which the kernel keeps the last (W347, ec-107). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W118.** gact takes control, then random, then index: `action drop index 5 random determ pass 10` makes `random`
  a new action (ng-041). After the control word, `h` is gact's help, rc 255 (ng-042), where parse_action would read
  `h` as `hw_stats`.
- **W119.** `invarg("cookie must be a hex string\n", …)` and `invarg("value is invalid\n", …)` end in a blank line
  (ng-045). `cookie ""` sends no cookie and says nothing (ec-107). `action help` is `Illegal "action"`, rc 1
  (ng-043); `action drop help` is gact's usage, rc 255 (ng-044).
- **W120.** `Illegal probability val  0x%x` has two spaces and prints the decimal input in hex: 10001 is `0x2711`
  (ng-046).
- **W121.** gact's usage() and parse_action's invarg and NEXT_ARG call exit(-1) on the parse path, so in `tc -force
  -batch` one bad action ends the batch before its next line (ng-064); an ordinary parse failure returns 1 and
  `-force` goes on. W4's and the bridge write-up's B30 class.
  - **Extended in increment 22:** police and four other invarg/duparg paths (W185, tcactwrite/ng-092), and skbmod's,
    sample's and mpls' usage and missarg paths (W201, ng-093), exit(-1) the same way and end a `-force` batch; see
    [iproute2-tc-action-write.md](iproute2-tc-action-write.md).
  - **Extended in increment 24:** flower's exits: get_prefix's exit(1) (W403) and invarg's exit(-1) for vlan_ethtype, cvlan_ethtype, ppp_proto and ct_label, mpls's missarg and every NEXT_ARG (W405) end a `-force` batch, while a -1 return carries on (tcflowerwrite ng-085, ng-086, ng-087). See [increment 24](iproute2-tc-flower-write.md#lead-entries).

## W122. The rt_names caches

rtnl_rtrealm_a2n (lib/rt_names.c:473-503) keeps two statics: `cache`, the last name it found in the table, and
`res`. A name found sets both. A number parsed with strtoul sets `res` and leaves `cache`. So once a name is cached,
any number parsed after it changes what the name means: route `from cosmos to 3 from cosmos` sends FROM 0 (cosmos is realm 0), TO 3,
FROM 3, and the kernel keeps `from 3` (ec-099). One command needs a repeated word to show it; a batch shows it with
ordinary lines, since the statics last the whole process.

The same two statics, written the same way, are in rtnl_rtprot_a2n (:267), rtnl_rtscope_a2n (:405),
rtnl_rttable_a2n (:552), rtnl_dsfield_a2n (:646), rtnl_group_a2n (:713), and the nl_proto (:827) and
protodown_reason (:894) lookups. They are reachable from `ip`: on the host's ip 7.2.0,

```
route add 10.1.0.0/24 dev d0 proto static
route add 10.2.0.0/24 dev d0 proto 99
route add 10.3.0.0/24 dev d0 proto static
```

in one `ip -batch` installs the third route with `proto openr` (99). 22f67c8b7332 (2026-11-27, F26's fix) changes
rtnl_tab_initialize only; every cache is as at v7.2.0.

## K49–K55. Kernel notes

- **K49.** A filter with tcm_ifindex 0 is refused in __tcf_qdisc_find with ENODEV (cls_api.c:1212 at v7.4-rc4): W66's
  `RTNETLINK answers: No such device` (ng-003).
- **K50.** fw_change refuses a filter with a handle and no TCA_OPTIONS with a bare EINVAL and no extack
  (cls_fw.c:254-256): W96's dropped mask surfaces as `RTNETLINK answers: Invalid argument` (ng-022).
- **K51.** tcf_action_init refuses a 33rd action with `Only 32 actions supported per filter`, EINVAL
  (act_api.c:1515-1520); the sweep had guessed nla_parse would drop it silently (ng-035).
- **K52.** Only a classifier with tmplt_create (flower) takes a chain template: `chain add … u32 …` is EOPNOTSUPP,
  `Chain templates are not supported with specified classifier` (cls_api.c:3136, ng-053). tc builds the template
  with u32's parser all the same.
- **K53.** cls_matchall has one filter per prio and no change: an existing filter's `change` or `replace` is EEXIST
  (cls_matchall.c:179, ng-049, ng-050).
- **K54.** tcf_action_init refuses an action whose skip flags differ from the filter's: `Mismatch between action and
  filter offload flags` (act_api.c:1559,1577), which W102 hits (ng-026, ng-027).
- **K55.** flow_change (cls_flow.c:435-438) means to refuse the sk-uid and sk-gid keys outside init_user_ns, but tests
  `keymask & (FLOW_KEY_SKUID | FLOW_KEY_SKGID)`: enum indices 14 and 15, OR'd to 0xf, where keymask holds `1 <<
  index`. In a user namespace the keys src, dst, proto and proto-src are refused with EOPNOTSUPP, and sk-uid and
  sk-gid, the keys the check is for, are accepted. Seen on the host (kernel 7.3.3, `unshare -rn`: `keys dst`
  refused, `keys sk-uid` accepted); the workbench runs in init_user_ns, so the corpus can't show it. The test is
  from a6c6796c7127 (2012). W103 is the same mistake in tc.
