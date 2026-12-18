# iproute2 tc ematch writes: a lexer that shares one buffer among its tokens, a parser that undoes what it never took, and state that outlives the line

**Status (2026-11-29, increment 21):**

- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in
  this directory. No patch, no PR, no sign-off.
- **Drafted (2026-12-15):** W123, W124 and W127 as a three-patch `[PATCH iproute2]` series on main `ee771593` —
  [series 17](next-postings/series-17-tc-ematch-lexer/), unsent; its patch 3 supersedes posting 18 (F25). W152 is
  moot: `tc: remove the ipt ematch` (`b80dcc4c`) is in iproute2-next, so W153-W154 leave the queue with it.
- **Scope:**
  - tc's ematch grammar: `tc/emp_ematch.l` (flex) and `tc/emp_ematch.y` (bison), and the parse side of
    `tc/m_ematch.c` and `tc/m_ematch.h` (parse_ematch, flatten_tree, parse_tree, the map lookup, em_parse_error).
  - The match modules: `tc/em_cmp.c`, `em_nbyte.c`, `em_u32.c`, `em_meta.c` and `em_canid.c`, plus `em_ipset.c` and
    `em_ipt.c` as far as their parse paths are reached.
  - The parse_fopt of basic (`tc/f_basic.c`) and cgroup (`tc/f_cgroup.c`), and flow's `match` arm (`tc/f_flow.c`).
  - lib/libnetlink.c's addraw_l.
- **Numbering:** leads continue [iproute2-tc-filter-write.md](iproute2-tc-filter-write.md) at **W123**, and kernel notes
  continue at **K56**.
- **Source:**
  - Line numbers are iproute2 **v7.2.0**, the version the corpus was captured with. Kernel behaviour is from the
    corpus (kernel 7.3.1) and linux **v7.4-rc4**.
  - **"At HEAD"** means the GitHub mirror's `main` on 2026-11-29 (`35033e4713fe`), checked with
    `gh api repos/iproute2/iproute2/commits?path=...&since=2026-08-17`.
  - None of the files above has a commit since v7.2.0, except lib/libnetlink.c. Its seven commits include
    `cf4eec518462` (addattr_l zeroes its padding) and `1c154a5bb409` (rta_addattr_l zeroes its padding). None of the
    seven touches addraw_l or its bound. **Every finding is present at HEAD.**
- **How they were found:**
  - The plan's bug-class sweep ([bug-classes.md](bug-classes.md)) over the files above listed W123–W155. Writing the
    capture rows and porting the code then confirmed or narrowed each lead.
  - gotc (built with `gotc_write`) replays 243 of the 257 tcematch rows byte for byte and refuses the other 14 by
    name. It also matches 245 tdc filter writes exactly ([gotc-status.md](../gotc-status.md), V057). So every captured
    finding is reproduced by an independent implementation.
  - The port models flex 2.6.4's buffer and bison 3.8.2's tables, including the state they carry from one parse to
    the next. The two batch rows that depend on that state (W128, W129) matched on the first run.
- **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/tcematch/` (257 rows), kernel 7.3.1, tc 7.2.0. "ec-N" and "ng-N" below
  are its rows. Every expected outcome was first checked on the host's tc 7.2.0 under `unshare -rn`. For the em
  modules the host doesn't load, `strace -e inject=sendmsg` made the request fail once it was built.
- **What gotc refuses:** the leads where tc reads or writes memory it doesn't own, or hangs:
  - W123, W124's realloc case, W125, W126 and W127;
  - W128's container case and W132's reads past strbuf;
  - trees past their bound, which tc truncates and sends (W97, W151).

  ipt and ipset are refused by name. Everything else gotc reproduces as tc does.

## Contents

- [Summary](#summary)
- [W123–W130. The lexer, the parser and their state](#w123w130-the-lexer-the-parser-and-their-state)
- [W131–W145. The modules](#w131w145-the-modules)
- [W146–W151. basic, cgroup, flow and the tree's size](#w146w151-basic-cgroup-flow-and-the-trees-size)
- [W152–W155. ipt and ipset](#w152w155-ipt-and-ipset)
- [Extensions to earlier leads](#extensions-to-earlier-leads)
- [K56–K62. Kernel notes](#k56k62-kernel-notes)
- [Bug-class candidates](#bug-class-candidates)

## Summary

| lead | where (v7.2.0) | what | pinned by | gotc |
|---|---|---|---|---|
| W123 | emp_ematch.l:57-63,131 | strbuf_append_charp tests `index < size` once, then copies the whole run: a quoted run past strbuf's 512 bytes writes past the heap block; after an escape, tc aborts | ec-102, ec-103, ec-104, ng-100 (rc 134) | refused |
| W124 | emp_ematch.l:73-90; m_ematch.h:24-35 | every quoted token points into one shared strbuf: the next string overwrites the last, and growing strbuf frees it under them | ec-105, ec-106, ec-126, ec-144, ng-098, ng-099, ng-101 (rc 139) | same; realloc refused |
| W125 | em_meta.c:175 | the type-mask walk tests `p`, not `*p`: a value on the left reads .rodata and prints `BUG: Unknown map character` | ng-068 | refused |
| W126 | m_ematch.c:221,227 | parse_tree's `buf[64]` is uninitialised and strncpy(…, 63) leaves it unterminated: a kind of 63+ bytes is read past its end | ng-016, ng-017, ng-018 | refused (63+) |
| W127 | emp_ematch.l:22-24; m_ematch.c:363-365 | a first word of 8191+ bytes: `match argument too long.`, then the undo puts argv back on `match`, so the kind calls parse_ematch for ever | ng-096, ng-097 (the forms that end) | refused (the hang) |
| W128 | emp_ematch.y:32-35; m_ematch.c:367-371 | an empty tree keeps the previous parse's `ematch_root`: a batch resends the last line's tree, and one holding a container loops in flatten_tree | ec-143 | same; container refused |
| W129 | emp_ematch.l (flex state) | no yyrestart and no BEGIN(INITIAL): what the last parse left in flex's buffer, or an open `"`, starts the next line's tree | ng-111, ng-112, ng-113 | same |
| W130 | em_meta.c:252-265 | a value on the right returns before the adopt and compatibility block: the usage's own `meta(dev eq "eth0")` sends INT\|DEV against VAR\|VALUE, which the kernel refuses (K58) | ng-067, ec-126 | same |
| W131 | em_u32.c:85-89 | `at nexthdr+ 4` as two words never sets offmask: absolute offset 4 | ec-107 | same |
| W132 | em_u32.c:79-84 | `nexthdr+abc` goes through an unchecked strtoul (offset 0); a quoted `"nexthdr+4"` is copied len+1 bytes from strbuf | ec-108, ec-109 | same; reads past strbuf refused |
| W133 | em_u32.c:111-122 | u16 at an odd offset isn't shifted: `u32(u16 0x1122 0xffff at 1)` matches bytes 2-3; u8 at 6 lands in byte 6 of word 4 as meant | ec-110, ec-111, ec-112 | same |
| W134 | em_u32.c:99-126,136 | no range check before htonl: `u32 0x100000001` is 1, `at 0x100000000` is 0 | ec-113, ec-114 | same |
| W135 | em_cmp.c:123-128; em_nbyte.c:90; em_meta.c:151,324 | unsigned long narrowed with no check: `at 65536` is 0, `eq 300` on a u8 is kept, `mask 0x100000000` is no mask, `eq -2` is accepted while `-1` is refused, `shift 256` is 0, nbyte `at 65537` is 1 | ec-115–ec-120, ng-032, ng-081 | same |
| W136 | em_nbyte.c:88 | the 12-bit len: a 4096-byte needle is len 0, which the kernel matches on every packet (K60); 4097 is 1 | ec-121, ec-122, ec-123, ng-082 | same |
| W137 | m_ematch.h:92-102 | parse_layer reads the first letter only: `layer nonsense` is network, `layer tcp` transport, `layer lnk` link | ec-124, ec-125 | same |
| W138 | em_cmp.c:117 | cmp's unknown-word error says `nbyte: unknown parameter` | ng-033 | same |
| W139 | em_meta.c:31-32 | the usage names ids that don't exist (`indev`, `tcindex`); each is `meta: unknown meta id` | ng-069, ng-070 | same |
| W140 | em_canid.c:47,125,128; em_meta.c:270 | messages with their own `\n` give a blank line; canid's usage has U+2019 quotes; canid's PARSE_ERR echoes the advanced iterator; tc caps canid at 400 rules where the kernel takes 500 | ec-130, ng-075, ng-076 | same |
| W141 | emp_ematch.l:104-114 | `invalid octale escape sequence`; `"\0123"` is refused because `\\[0-9]+` is the longer match; the hex `> 0xFF` check is dead | ng-077, ng-078, ng-079 | same |
| W142 | emp_ematch.l:122-131 | no `<lexstr>` rule takes a raw newline: flex ECHOes it to stdout and drops it from the needle | ec-127 | same |
| W143 | m_ematch.c:40-48,88-125,235-241 | the map lookup: `Unable to find ematch` when neither file exists; EACCES or a bad line fails with no fallback; the id is an int stored in a u16 | (by reading; no capture) | same |
| W144 | m_ematch.c:139,549-551 | bstrtoul takes trailing junk (`at 12abc` is 12); `dlopen("em_%s.so")` ignores TC_LIB_DIR; trees and bstrs leak per command | ec-128 | same |
| W145 | em_canid.c:58-64 | no range or junk check: `sff 0x80000123` sets EFF_FLAG on an sff rule, `0x12g` is 0x12, `eff -1` is 0x1fffffff | ec-129 | same |
| W146 | f_flow.c:158-171,228; emp_ematch.l:133 | the lexer reads the word after the tree as an operator: `match 'cmp(…)' and 0xff` is a Parse error | ng-083, ng-084 | same |
| W147 | f_basic.c:43-49; f_cgroup.c:28-34 | the handle is strtol with only a LONG_MIN/MAX check: `08`, `foo` and `''` are 0, `1:2` is 1, `-1` is 0xffffffff; `del … handle 08 basic` deletes the whole prio | ec-131–ec-135, ng-107 | same |
| W148 | f_basic.c:52-53 | `basic` with no words sends no TCA_OPTIONS, which the kernel refuses (K57); cgroup always sends a nest | ng-085, ng-107 | same |
| W149 | f_basic.c:60-85; f_cgroup.c:43-58 | a trailing `match`, `classid`, `action` or `police`: NEXT_ARG, rc 255, which ends a `-force` batch | ng-086–ng-089 | same |
| W150 | f_basic.c:22-33; f_cgroup.c:14-18; f_flow.c:17-35 | basic's explain is u32's (SELECTOR, FILTERID) and omits police and flowid; cgroup's and flow's omit police; `help` is an exact compare, so `h` is `What is "h"?` | ng-090–ng-094 | same |
| W151 | m_ematch.c:217,375-384 | a tree past MAX_MSG prints addattr and addraw errors, carries on and sends truncated matches; the kernel refuses (K61) | ng-095 | refused |
| W152 | em_ipt.c:83-167 | `basic match 'ipt(-m mark --mark 1)'` aborts: `free(): invalid size`, rc 134 | ng-108 | refused by name |
| W153 | em_ipt.c:71-80 | the hook is PRE_ROUTING only for parent 0xFFFF0000: clsact and block filters get POST_ROUTING | — (W152 first) | refused by name |
| W154 | em_ipt.c:95-139 | `optind` is never reset between ipt() calls or batch lines; the default branch prints a NULL optarg | — (W152 first) | refused by name |
| W155 | em_ipset.c:76,211 | the set is looked up while parsing: as non-root, `Can't open socket to ipset.`, then `unknown set name` | ng-109, ng-110 | refused by name |

## W123–W130. The lexer, the parser and their state

- **W123.** strbuf starts at 512 bytes (calloc) and grows by 512. strbuf_append_char grows it as needed.
  strbuf_append_charp, the run rule's append, tests `strbuf_index < strbuf_size` once and then memcpys the whole run.
  - A quoted run of 512 bytes fits exactly (ec-103). One of 513 writes one byte past the block (ec-104, rc 0: glibc
    noticed nothing).
  - An escape first, then a run, writes further: 510 bytes, `\x41`, then 40 more (ng-100). tc aborts with
    `malloc(): invalid size (unsorted)`, rc 134.
  - An escape after a run that exactly fills strbuf takes the grow path, so `"<512 bytes>\x41"` sends a 513-byte needle
    (gotc's test; checked on the host tc 7.2.0).
- **W124.** A quoted token is `bstr_new(strbuf, strbuf_index)`. bstr_new keeps the pointer and copies nothing, and
  every string starts again at strbuf's index 0. So each quoted token holds a length into the one buffer that the
  next string overwrites:
  - **nbyte:** `nbyte("abc" at 0) or nbyte("xy" at 0)` sends `xyc` as the first needle (ec-105). `meta("d0abc" eq
    dev) or nbyte("xy" at 0)` does the same to meta (ec-106).
  - **meta:** `meta("a" eq "b")` sends `"b" eq "b"`. The kernel keeps it, and it matches every packet. The readback
    prints `meta(b eq b)` (ec-126).
  - **cmp:** `cmp("u8" at "0" eq "1")` reads its alignment as `18`, the last string's `1` over the first's `u8`
    (ng-098).
  - **Kinds:** a quoted kind is overwritten too. `nbyte("cmpzz" at 0) or "cmp"(…)` looks up `cmpzz`: `cmp` over
    the first three bytes, then the needle's `zz` up to strbuf's NUL (ng-099). strbuf also outlives the line: ec-144's
    batch quotes a kind on line 2 over line 1's needle.
  - **Growing strbuf** reallocs it under the earlier tokens:
    - `nbyte("ab" at 0) or nbyte("<511 bytes>\x41\x42" at 0)`: on the host, tc sends the freed block's first bytes
      (`c0 9d`) as the first needle.
    - In the guest, ng-101's form crashes, SIGSEGV, rc 139.

  gotc keeps the shared buffer, so `xyc` and the rest are reproduced. It refuses the realloc.
- **W125.** em_meta.c's is_compatible walks the mask with `for (p = mask; p; p++)`, testing the pointer, never `*p`.
  `meta("x" eq priority)` puts a VAR value on the left against an INT id. The walk then runs past the mask string's
  NUL into .rodata and prints `BUG: Unknown map character '<c>'` for each byte it reads. In the guest it eventually
  finds a byte that passes. The kernel then refuses the result, `RTNETLINK answers: Operation not supported` (ng-068,
  rc 2).
- **W126.** parse_tree copies the kind with `strncpy(buf, t->args->data, sizeof(buf)-1)` into an uninitialised
  `char buf[64]`, then passes buf to get_ematch_kind and `Unknown ematch "%s"`. A kind of 62 bytes is terminated by the copy (ng-018, `Unknown ematch`). A kind of 63+ bytes leaves
  buf unterminated, and the lookup reads past it (ng-016, ng-017; the stack happened to hold a NUL). A quoted kind is read from
  strbuf to its first NUL, past the token's length (W124's ng-099). This is the AC10 pattern.
- **W127.** YY_INPUT refuses a word when flex's `max_size <= strlen + 1`. It prints `match argument too long.` and
  returns 0 without taking the word, so the parse ends empty. parse_ematch then undoes the look-ahead (`argc++,
  argv--`) unconditionally:
  - **After a tree:** the undo lands on the tree's last word, which is F25's `What is "cmp(u8 at 0 eq 1)"?` (ng-096,
    rc 1).
  - **As the first word:** the undo lands back on `match`. basic's loop sees `match` again and calls parse_ematch on
    the same words, which refuses the same word, for ever. The corpus can't hold a hang. gotc refuses it, and
    `TestTcEmatchSpace` keeps an 8191-byte first word out of every row.
- **W128.** The grammar's `input: /* empty */ | expr` action sets `ematch_root = $1` only for a non-empty expr. An
  empty tree (`match '"'`, or a word that reaches EOF in lexstr) keeps the global from the last parse:
  - **In a batch:** line 2's flow sends line 1's basic tree as its own (ec-143).
  - **A tree holding a container:** flatten_tree runs again over a chain it has already linked. The child list is
    then appended to itself, and the next walk never ends. gotc refuses that case.
- **W129.** flex keeps its buffer and start condition across parse_ematch calls. Nothing calls yyrestart or
  BEGIN(INITIAL). Text read past the token that ended a parse stays for the next one, and so does an open `"`:
  - `match "cmp(u8 at 0 eq 1)" "x not"`: line 1 fails on `x` (`What is "x not"?`). Under `-force`, line 2's tree
    starts with the leftover `not` and is sent inverted (ng-111).
  - `match '"abc'`: line 2 opens inside the string, so its tree is the rest of line 1 and the start of line 2, and
    line 2 fails on `1:1` (ng-112).
  - Without `-force`, the batch stops at line 1 (ng-113).
- **W130.** parse_object returns as soon as it has a quoted string or a number. The adopt and compatibility block
  only runs for an id, so a value on the right never adopts the left's type:
  - `meta(dev eq "d0")` sends INT\|DEV against VAR\|VALUE, which the kernel refuses with EINVAL (ng-067, K58). The
    usage's own example is `meta(dev eq "eth0")`.
  - The same pair written the other way, `meta("d0abc" eq dev)`, adopts VAR for dev and is accepted (ec-106).

## W131–W145. The modules

- **W131.** em_u32 tests `!bstrcmp(a, "nexthdr+")` for the two-word form and then reads the offset from the next
  word, but never sets offmask. `u32(u8 6 0xff at nexthdr+ 4)` matches at absolute offset 4 (ec-107).
- **W132.** The one-word form copies `len + 1` bytes of `nexthdr+N` into a buffer and strtouls it unchecked.
  `nexthdr+abc` is offset 0 with offmask set (ec-108). For a quoted `"nexthdr+4"` the copy reads strbuf one byte past
  the token. strbuf held a NUL there, so the capture matched (ec-109). gotc refuses only when strbuf holds no NUL to
  stop the copy.
- **W133.** For u16, the key and mask are shifted by 16 only when `offset & 3 == 0`, and then the offset is aligned
  down. An offset of 1 or 3 leaves the halfword in bytes 2-3: `u16 0x1122 0xffff at 1` and `at 3` match bytes 2-3
  of word 0 (ec-110, ec-111). u8 does shift by `(offset & 3)`, so `u8 0x11 0xff at 6` lands in byte 6 (ec-112). This
  is W78's shape in em_u32.
- **W134.** The key, mask and offset are unsigned longs with no range check before htonl:
  - `u32 0x100000001 0xffffffff at 0` is key 1 (ec-113);
  - `at 0x100000000` is offset 0 (ec-114).
- **W135.** cmp, nbyte and meta narrow unsigned longs with no check:
  - `cmp(u8 at 65536 eq 300)` is offset 0, and keeps 300 against a byte, so it never matches (ec-115);
  - `mask 0x100000000` is mask 0, which the kernel treats as no mask (ec-116);
  - `eq -2` is 0xff…fe, accepted (ec-117), while `eq -1` is ULONG_MAX, bstrtoul's error value (ng-032, `cmp: invalid
    value`);
  - `meta(priority shift 256 eq 1)` is shift 0 (ec-118), and `mask 0x100000000` is no mask (ec-119);
  - nbyte's `at 65537` is 1 (ec-120), and `at -1` is refused (ng-081).
- **W136.** em_nbyte assigns the needle's length to `len:12`:
  - **4095 bytes** fill the field (ec-121).
  - **4096 bytes** send len 0. The kernel accepts that and matches every packet (K60, ec-122).
  - **4097 bytes** send len 1 (ec-123).
  - **An empty quoted needle** is refused by tc itself (`nbyte: needle length is 0`, ng-082). Its echo shows the
    empty token as `>><<`.
- **W137.** parse_layer switches on the first character: `l`, `n`, `t`, else a number.
  - `layer nonsense` is network (ec-124).
  - `layer tcp` is transport, and `layer lnk` is link (ec-125).
- **W138.** cmp's default arm reports `nbyte: unknown parameter`, copied from em_nbyte (ng-033).
- **W139.** meta's usage lists `indev` and `tcindex`, which aren't in its table. Both are `meta: unknown meta id`
  (ng-069, ng-070).
- **W140.**
  - meta's `unknown meta id` and canid's `Improperly formed CAN ID & mask` end in `\n`, and em_parse_error adds its
    own, so there is a blank line (ng-069, ng-075).
  - canid's usage quotes `’sff’` and `’eff’` with U+2019.
  - canid's PARSE_ERR passes the advanced iterator as args, so its echo starts at the failing word (ng-076).
  - tc's rule array doubles from 25 while it is at most half of EM_CANID_RULES_MAX, so 400 rules pass (ec-130) and
    401 are `Too many arguments on input`. The kernel takes 500.
- **W141.** The escape rules:
  - `\\[0-7]{1,3}` checks `> 0xFF` (`octal escape sequence out of range`, ng-077).
  - `\\[0-9]+` prints `invalid octale escape sequence` (ng-078). It is also the longer match for `\0123`, so a valid
    three-digit octal followed by a digit is refused (ng-079).
  - `\\x[0-9a-fA-F]{1,2}` can't exceed 0xFF, so its range check is dead.
- **W142.** `<lexstr>` has rules for `"`, backslash escapes and `[^\\"\n]+`, but none for a raw newline. flex's
  default rule ECHOes it to stdout: ec-127's stdout is one blank line. The needle is sent without the newline (`ab`).
- **W143.** lookup_map_id (and the read side's lookup_map) opens CONF_ETC_DIR's ematch_map, then CONF_USR_DIR's, and
  falls back only when fopen fails with ENOENT:
  - When neither file exists, the message is `Unable to find ematch` (not "no map file").
  - EACCES, or a line that doesn't parse, ends the lookup with no fallback and no message of its own.
  - The id is parsed as an int and stored in the u16 kind.

  gotc models the lookup. There is no capture, since the workbench has both files.
- **W144.**
  - bstrtoul is strtoul with only an empty-string check. `cmp(u8 at 12abc eq 1zz)` is at 12, eq 1, and u32's `at 4x`
    is 4 (ec-128).
  - `dlopen("em_%s.so")` uses the bare name, so it ignores TC_LIB_DIR.
  - Trees and bstrs are never freed.
- **W145.** canid's ID and mask go through sscanf `%x` with no range or trailing check (ec-129):
  - `sff 0x80000123` keeps bit 31, the EFF flag, so the readback prints `eff 0x123:0x7FF`.
  - `sff 0x12g` is 0x12.
  - `eff -1` is 0x1fffffff.

## W146–W151. basic, cgroup, flow and the tree's size

- **W146.** parse_ematch's tree is whatever the lexer reads up to its look-ahead. A word after the tree that is a
  grammar operator (`and`, `or`, `not`) joins the tree. `flow … match 'cmp(…)' and 0xff` then fails as `Parse
  error: syntax error` at `>>0xff<<`, because the `and` meant for flow's `map key mark and 0xff` was taken
  (ng-083, ng-084). Flow's `and`/`or` must come before `match`.
- **W147.** basic and cgroup parse the handle with strtol and refuse only LONG_MIN and LONG_MAX:
  - `08` (octal), `foo` and `''` are 0, and the kernel then allocates handle 1 (ec-131, ec-134).
  - `1:2` is 1 (ec-132), `-1` is 0xffffffff (ec-133), and `0x1zz` is 1 (ec-135).
  - On delete, `handle 08` is handle 0, which removes every filter of the prio. gotc's test pins that request.
    ng-107 is the add with no options.
- **W148.** f_basic.c returns before addattr_nest when argc is 0, so `basic` alone sends no TCA_OPTIONS. The kernel
  refuses that with EINVAL (K57, ng-085, ng-107). cgroup opens its nest first and always sends one.
- **W149.** Every arm that takes a value steps with NEXT_ARG. So a trailing `classid` (ng-086), `match`, `action`
  or `police` exits 255 with `Command line is not complete` (ng-087–ng-089), which ends even a `-force` batch.
- **W150.**
  - basic's explain is u32's: it shows SELECTOR and FILTERID, and omits police and flowid (ng-090). This is the half
    of W100 left to increment 21.
  - cgroup's explain omits police (ng-092), and so does flow's.
  - `help` is a strcmp, so `basic h` is `What is "h"?` (ng-091).
  - cgroup has no classid: `What is "classid"?` (ng-094).
  - basic's bad classid is `Illegal "classid"` (ng-093).
- **W151.** parse_tree adds each match with addraw_l against MAX_MSG and its nest headers with addattr_l, ignoring
  both functions' -1:
  - A tree past 16384 bytes (six 400-rule canids) prints `addraw_l ERROR: message exceeded bound of 16384`.
  - The request goes out with the matches that fit, under headers that count all of them. The kernel refuses it
    with EINVAL (K61, ng-095).

  gotc refuses a request tc would truncate (W6's rule).

  Replayed 2026-12-15 on an ASan build of `ee771593` (stock): ng-095 gives the recorded one
  `addraw_l ERROR: message exceeded bound of 16384` and `RTNETLINK answers: Invalid argument`, rc 2 — no crash. The
  same `addattr_nest` hazard B110 crashes on in `bridge/vni.c` is here in principle (`parse_tree` ignores the nest's
  failure too, and a failed nest returns one past the message), but reaching it needs the tree to land exactly full
  at a nest boundary; it was not demonstrated. Recorded in
  [posting 30](next-postings/30-bridge-vni-list-overflow/)'s README as the same-hazard note.

## W152–W155. ipt and ipset

- **W152.** `basic match 'ipt(-m mark --mark 1)' classid 1:1` aborts in em_ipt's parse with `free(): invalid size`,
  SIGABRT, rc 134, on the host's tc 7.2.0 and in the guest (ng-108). The cause wasn't traced. gotc refuses the kind
  by name.
- **W153.** em_ipt_hook returns PRE_ROUTING only when `tcm_parent == TC_H_MAJ(TC_H_INGRESS)` (0xFFFF0000, an
  `ingress` qdisc's filter). A clsact ingress filter (parent 0xFFFFFFF2) or a block filter (0xFFFFFFFF) gets
  POST_ROUTING, against which the kernel refuses a PRE-only match. This is found
  by reading; W152 aborts first.
- **W154.** em_ipt drives iptables' getopt_long but never resets `optind`, so a second ipt() in a tree or a batch
  starts mid-argv. Its default branch prints `optarg`, which is NULL for an option without an argument. This is found
  by reading; W152 aborts first.
- **W155.** em_ipset resolves the set name with an ipset socket while parsing, so the kernel's tc side is never asked:
  - As root, and in a user namespace, an unknown set is `ipset: unknown set name 'foo'` (ng-109, ng-110).
  - As a plain user on the host, tc first prints `Can't open socket to ipset.` (checked with the host's tc 7.2.0).
    The failure to open the socket is reported as an unknown set. gotc refuses the kind by
  name.

## Extensions to earlier leads

- **F25** ([iproute2-tc-filter.md](iproute2-tc-filter.md)): the unconditional undo after a tree that ends the line
  gives `What is "<tree>"?` for basic, cgroup and flow (ng-019, ng-020, ng-021).
- **W95** ([iproute2-tc-filter-write.md](iproute2-tc-filter-write.md)): basic and cgroup have no duplicate checks
  either. `classid 1:1 classid 1:2 match A match B` keeps classid 1:2 and tree B (ec-136). With both police and
  action, the kernel keeps police and drops the action silently (K59, ec-139). gotc refuses police by name, as in 20.
- **W97**: flow's 4096 bound also catches a large `match`. ec-137's tree, two 300-rule canids (4840 bytes), overflows
  it. tc drops what flow adds after the tree (MODE, DIVISOR, BASECLASS: three `addattr_l ERROR` lines) and sends a
  4900-byte request, which the kernel accepts as a map-mode filter. gotc refuses it. The readback then
  can't be dumped (K62).
- **K2** ([iproute2-tc-filter.md](iproute2-tc-filter.md)): cls_cgroup has one filter per prio and protocol, and its
  get always returns NULL:
  - `change` is `Need both RTM_NEWTFILTER and NLM_F_CREATE to create a new filter` (ng-103);
  - delete-by-handle is `Specified filter handle not found` (ng-104);
  - a second handle is ENOENT (ng-105);
  - no handle is EINVAL (ng-106).

## K56–K62. Kernel notes

- **K56.** 7.3.1's tcf_em_tree_dump ignores nla_put_nohdr's failure. W136's 4095-byte needle is dumped with its
  match header alone, and tc prints `NByte header size mismatch`. Fixed by v7.4-rc1's `528de6832b21`.
  `TestWsTcFilterKinds` accepts such a match.
- **K57.** basic_change refuses a filter with no TCA_OPTIONS with a bare EINVAL (cls_basic.c:183-184 at v7.4-rc4): W148's
  `RTNETLINK answers: Invalid argument` (ng-085, ng-107).
- **K58.** em_meta_change refuses operands whose types differ with EINVAL: `meta(priority eq "x")` (ng-066) and
  W130's `meta(dev eq "d0")` (ng-067). Two VAR values are accepted (ec-126).
- **K59.** cls_basic and cls_cgroup run tcf_exts_validate_ex, whose police branch comes first: with both
  TCA_*_POLICE and TCA_*_ACT present it keeps the police and never looks at the actions (cls_api.c:3454). `police … action pass` stores only the police (ec-139). The kernel
  gives no error.
- **K60.** em_nbyte_change checks only that the data holds the header and len bytes (em_nbyte.c:27-29), so len 0 is
  accepted, and em_nbyte_match's memcmp of zero bytes always matches (em_nbyte.c:52). W136's
  4096-byte needle installs a match-everything filter (ec-122).
- **K61.** A tree whose LIST holds fewer matches than HDR's nmatches is refused with EINVAL in tcf_em_tree_validate
  (ematch.c:376-377).
  This is how W151's truncated request ends (ng-095).
- **K62.** ec-137's flow filter can't be listed. The kernel accepts its 4900-byte request. `tc -d filter show dev d1
  parent 1:` then gets the 72-byte chain head and an NLMSG_DONE carrying -EMSGSIZE, and tc prints its own `Error:
  Buffer too small for object.` (libnetlink.c:758) and `Dump terminated`.
  - The kernel's first dump skb is max(NLMSG_GOODSIZE, max_recvmsg_len) (af_netlink.c:2310-2321 at v7.4-rc4).
  - tc's first recv is a zero-length MSG_PEEK (libnetlink.c:828-831).
  - So a filter that doesn't fit a page-sized skb can't be listed by tc. 21L's probe confirms the threshold on the
    workbench: a basic filter of `canid(400 rules) or canid(k rules)` adds for every k and lists for k = 0, 25 and
    50, then fails the same way for k = 75, 100, 150, 200, 300 and 400. That is between 3600 and 3800 bytes of
    rules, about one 4 KiB page less skb overhead. ec-137 (4840 bytes of tree) is past it, and ec-130 (one 400-rule
    canid) is under it.
  - The kernel accepts a filter that tc's own `filter show` can't list. Which side should give way (the kernel
    sizing the first dump skb from the object, or tc's first read) is open.
  - **Extended in W13:** an IPv4 multipath route of more than about 460 hops is the same for `ip route show
    table all` (K12 in [kernel-route-dump-oversized-multipath.md](kernel-route-dump-oversized-multipath.md)).

  gotc's read side prints the same for the same pcap.

## Bug-class candidates

For the user's review; [bug-classes.md](bug-classes.md) is unchanged.

- **A look-ahead undone unconditionally:** a parser takes one word too many and steps back without checking whether
  it took one (F25, W127, W146).
- **A token that aliases a shared buffer:** a lexer returns pointers into a buffer it reuses or reallocs (W124, and
  W132's read past the token).
- **A loop that tests the pointer, not what it points at:** `for (p = s; p; p++)` (W125).
- **Parser state that outlives the line:** globals and generated-scanner state survive into the next batch line
  (W128, W129, W154; W122's rt_names cache is the same shape).
