# iproute2: `ip ila`, `ip sr` and `ip ioam` (IL, SR, IO)

**Status:** recorded only. Nothing here has been sent anywhere.

**Found:** 2026-12-09, in workbench breadth waves W4 (ila) and W6 (sr, ioam) (`docs/netlink/coverage-status.md`,
"Workbench breadth").

**Code checked:** iproute2 v7.3.0-63-gd7e038f9 (ip/ipila.c, ip/ipseg6.c, ip/ipioam6.c), linux v7.4-rc4.
**Seen live:** workbench kernel 7.3.1, ip 7.2.0. Rows are under `pkg/xtcpnl/testdata/7_3_1/ws/{ila,sr,ioam}/`.

## ila (ip/ipila.c)

### IL1: the text list runs its columns together

- **Site:** ipila.c:116-128 (`print_ila_mapping`). The csum-mode and ident-type columns are printed with no
  separator between them.
- **Trigger:** `ip ila add loc_match 2001:db8:1:2 loc 2001:db8:3:4 dev d0`, then `ip ila list`.
- **Outcome:** `2001:db8:1:2        2001:db8:3:4        d0              no-actionuse-format`.
- **Pinning row:** `ilaobj/list`.
- **goip:** to match ip's bytes.
- **Status:** confirmed.

### IL2: the message for a missing loc_match is misspelt

- **Site:** ipila.c:241: `"ila: missing locator0match\n"`.
- **Trigger:** `ip ila add loc 2001:db8:3:4`.
- **Outcome:** the message reads `locator0match`, and the request is still sent (IL3).
- **Pinning row:** `ilaobj/err-no-loc-match`.
- **Status:** confirmed.

### IL3: a parse error is printed, and the request is sent anyway

- **Site:** `do_add` and `do_del` (ipila.c:264-286) call `ila_parse_opt` and ignore its return value.
  `ila_parse_opt` returns -1 after printing `missing locator`, `missing locator0match`, `Bad csum-mode: X` or
  `Bad ident-type: X` (ipila.c:186-242), and `do_add` goes on to `rtnl_talk` with whatever attributes were
  added so far.
- **Trigger:** `ip ila add loc_match 2001:db8:1:9` (no `loc`); `ip ila add loc_match ... loc ... csum-mode frob`.
- **Outcome:** `ila: missing locator` (or `Bad csum-mode: frob`) on stderr. An ILA_CMD_ADD is still sent, and
  the exit status is the kernel's answer: rc 0 when the kernel accepts the partial request.
- **Pinning rows:** `ilaobj/err-no-loc`, `ilaobj/err-csum-mode`, each with a list readback that shows what the kernel
  kept.
- **goip:** to match ip (send the partial request), recorded here.
- **Status:** confirmed. New in W4.

### Note: every `ila del` exits 0

Already recorded in earlier work: a del of a mapping that isn't there exits 0. Pinned again by
`ilaobj/del-missing`.

### IL4: the kernel stores the empty add

See `kernel-ila-add-requires-nothing.md`. IL3's empty ILA_CMD_ADD is acked, and the list then shows
`0:0:0:0  0:0:0:0  *`. That holds for a missing `loc`, a missing `loc_match` (the given `loc` is lost too,
because the parse returns before any attribute is added), a bad csum-mode, a bad ident-type and a bad locator
word.

## sr (ip/ipseg6.c)

The W6 `sr` family reads each secret from a per-row file on stdin; `getpass` with no tty prints its prompt
`Enter secret for HMAC key ID (blank to delete): ` and reads the line.

### SR1: SECRETLEN is a u8, so a 256-byte secret deletes the key and longer ones wrap

- **Site:** ipseg6.c:153 `addattr8(..., SEG6_ATTR_SECRETLEN, strlen(opts.pass))`. The kernel treats SECRETLEN 0
  as a delete (net/ipv6/seg6.c, `seg6_genl_sethmac`).
- **Trigger:** with key 3 set, `ip sr hmac set 3 sha1` reading a 256-character secret; a 300-character secret
  for key 4.
- **Outcome:** the 256-character secret sends SECRETLEN 0, and the kernel deletes key 3 (rc 0, key 3 gone from
  the show). The 300-character secret sends SECRETLEN 44 and the first 44 bytes are stored.
- **Pinning rows:** `sr/secret-256`, `sr/secret-300`.
- **goip:** to match ip's u8 truncation (parity), recorded here.
- **Status:** confirmed.

### SR2: a valid 64-byte secret is shown truncated, with a warning

- **Site:** ipseg6.c:61-67. The show path prints at most 63 bytes and warns `HMAC secret length 64 > 63,
  truncated`, although the kernel stores and returns up to 64 (SEG6_HMAC_SECRET_LEN).
- **Trigger:** set key 3 with a 64-byte secret, then show.
- **Outcome:** 63 characters printed, plus the warning on stderr.
- **Pinning row:** `sr/secret-64`.
- **Status:** confirmed.

### SR3: trailing words are ignored

- **Trigger:** `ip sr hmac show junk`; `ip sr tunsrc set ::1 junk`.
- **Outcome:** rc 0 each; `junk` is ignored.
- **Pinning rows:** `sr/show-junk`, `sr/tunsrc-junk`.
- **Status:** confirmed.

## ioam (ip/ipioam6.c)

### IO1: trailing words are ignored

- **Trigger:** `ip ioam namespace del 1 junk`.
- **Outcome:** rc 0, and namespace 1 is deleted.
- **Pinning row:** `ioam/del-junk`.
- **Status:** confirmed.

### IO2: `data` is parsed in base 0, `wide` in base 16

- **Site:** ipioam6.c:290-305. `data` goes through `get_u32(..., 0)`, and `wide` through `get_u64(..., 16)`.
- **Trigger:** `ip ioam namespace add 5 wide 10`; `ip ioam namespace add 6 data 10`.
- **Outcome:** `wide 0x0000000000000010` (sixteen) and `data 0x0000000a` (ten): the same word means two
  different numbers.
- **Pinning rows:** `ioam/wide-hex`, `ioam/data-dec`.
- **goip:** to match ip.
- **Status:** confirmed.

### Note: ioam kernel refusals exit 1

A duplicate namespace, a del of a missing one and a set of a missing schema all print the kernel's error and exit
1, where most objects' kernel refusals exit 2. Pinned by `ioam/err-ns-dup`, `ioam/err-ns-del` and
`ioam/err-set-noschema`.
