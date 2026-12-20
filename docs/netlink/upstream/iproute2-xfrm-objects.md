# iproute2: `ip xfrm state` and `ip xfrm policy` objects (X23-X34)

**Status:** recorded only. Nothing here has been sent anywhere.

These findings continue the X numbering of the crafted-reply sweep's `iproute2-xfrm-print-paths.md` (X1-X22,
recorded separately).
They come from the workbench's first captures of the xfrm objects themselves.

## Found in workbench breadth W5 (2026-12-09)

The W5 `xfrmobj` family captured `ip xfrm state` and `ip xfrm policy` adds, updates, gets, deletes, lists,
counts and flushes on the workbench (kernel 7.3.1, ip 7.2.0), each row in a fresh namespace. Rows are under
`pkg/xtcpnl/testdata/7_3_1/ws/xfrmobj/`. The planning sweep's XS1-XS6 are numbered X23-X28 here, and X29 is new.

### X23 (XS1). `seq` is sent in network order

- **Site:** xfrm_state.c:163 parses `seq` with `get_be32`. The kernel stores `xfrm_usersa_info.seq` in host order
  (net/xfrm/xfrm_user.c:1022 copies it as-is, and allocspi's lookup at :1937 compares it as a host integer).
- **Trigger:** `ip xfrm state add src 192.0.2.1 dst 192.0.2.2 proto esp spi 0x130 seq 1 enc "cbc(aes)" KEY`.
- **Outcome:** rc 0. `ip -s xfrm state list` shows `seq 0x16777216`: 1 byte-swapped is 0x01000000, which is
  16777216. An allocspi `seq` given the same way would never match.
- **Pinning row:** `xfrmobj/seq-1`.
- **goip:** to match ip (parity).
- **Status:** confirmed.

### X24 (XS2). `output-mark 0 mask M` sends the mask alone, which the kernel ignores

- **Site:** xfrm_state.c:758-762 sends XFRMA_OUTPUT_MARK only `if (output_mark.v)`, and XFRMA_SET_MARK_MASK
  `if (output_mark.m)`. A zero mark with a mask sends the mask alone, and the kernel reads the mask only together
  with the mark.
- **Trigger:** `ip xfrm state add ... spi 0x131 output-mark 0 mask 0xff enc ...`.
- **Outcome:** rc 0. The readback shows no `output-mark` line, so the mask is lost. Marking with 0 under a mask
  (clearing bits) can't be expressed. This is the C14 class, like X20.
- **Pinning row:** `xfrmobj/output-mark-0`.
- **Status:** confirmed.

### X25 (XS3). The encap template's pad bytes are not zeroed (lead)

- **Site:** xfrm_state.c:361 declares `struct xfrm_encap_tmpl encap;` on the stack and fills only its fields,
  so the padding after `encap_dport` goes on the wire as whatever the stack held.
- **Pinning rows:** `xfrmobj/state-add-encap`, `xfrmobj/encap-pad`. `TestWsXfrmObjCorpus` logs the pad bytes of
  each captured XFRMA_ENCAP.
- **Status:** lead. On the workbench the bytes may happen to be zero. The defect is in the code either way.

### X26 (XS4). `count` ignores what follows

- **Site:** xfrm_state.c:1517-1519 (`count` goes to `xfrm_sad_getinfo(argc, argv)`, which reads no argument), and
  xfrm_policy.c:1344 for policy.
- **Trigger:** `ip xfrm state count bogus`; `ip xfrm policy count bogus`.
- **Outcome:** rc 0 and the counts.
- **Pinning rows:** `xfrmobj/count-bogus`, `xfrmobj/policy-count-bogus`.
- **Status:** confirmed.

### X27 (XS5). `list proto gre key K` filters on the key's low 16 bits

- **Site:** ipxfrm.c:1363-1367 splits a GRE key into `sel->sport = htons(uval >> 16)` and
  `sel->dport = htons(uval & 0xffff)`, but sets only `filter.upspec_dport_mask`, so the list compares the low
  half alone.
- **Trigger:** policies with `proto gre key 0x10005` and `proto gre key 0x20005`, then `ip xfrm policy list proto
  gre key 0x10005`.
- **Outcome:** both policies print (`key 131077` and `key 65541`).
- **Pinning row:** `xfrmobj/gre-key-filter`.
- **goip:** to match ip.
- **Status:** confirmed.

### X28 (XS6). `flag bogus` (dropped)

- **Lead:** the flag parser misreports an unknown flag.
- **Outcome on ip 7.2.0:** `Error: argument "bogus" is wrong: unknown`, rc 255. That message is accurate.
- **Pinning row:** `xfrmobj/err-flag`.
- **Status:** dropped.

### X29. The `-s` state line prints `seq` as decimal behind `0x`

- **Site:** ipxfrm.c:968: `fprintf(fp, "seq 0x%08u ", xsinfo->seq);`. `%08u` is decimal, so `seq 0x00000010`
  means sixteen, not 0x10, while every other field on the line and the anti-replay line (`seq 0x%x`, :828) is
  hex.
- **Trigger:** any `ip -s xfrm state list`. With X23's `seq 1` it prints `seq 0x16777216`.
- **Pinning row:** `xfrmobj/seq-1` (its `-s` readback).
- **goip:** to match ip's bytes.
- **Status:** confirmed. New in W5; a sibling of X19's format nits.

## W16: write paths (2026-12-20)

The W16 `xfrmx` family (`tools/nlcapgen/matrix_xfrmx.go`) captured the write forms W5's `xfrmobj` left out, one
row per lead of the W16 bug-class sweep (XW1-XW5), on two fresh workbench boots (kernel 7.3.1, ip 7.2.0). The
two boots gave the same rc, stderr, stdout and readbacks for all 18 rows. Rows are under
`pkg/xtcpnl/testdata/7_3_1/ws/xfrmx/`, and the requests and replies are pinned by `TestWsXfrmxCorpus`. goip's
replay is `internal/goip/testdata/ws-w5.txt` (`# xfrmx: 26 same, 5 differ`). The five differences are the four
refusals' stderr and allocspi's stdout; no write differs in bytes.

Code checked: iproute2 v7.3.0-88 (`ee771593`), and the GitHub mirror's HEAD of 2026-12-16 has the same lines;
linux v7.4-rc4 (`b6a9fa34ce41`). A sixth lead, the duplicate check that names the keyword (`dir`, `coa`), is
tc's W3 and is recorded there (see "Extended in W16" in
[next-postings/tc-write/W03-duplicate-handle-message](next-postings/tc-write/W03-duplicate-handle-message/README.md)).
The kernel find is [kernel-xfrm-state-update-drops-fields.md](kernel-xfrm-state-update-drops-fields.md) (KX1).

### X30 (XW1). An unknown policy word is reported as a duplicate

- **Site:** ip/xfrm_policy.c:348-351 (`xfrm_policy_modify`): the loop's last `else` takes any word as the
  selector, and when a selector was already parsed it calls `duparg("unknown", *argv)`.
- **Class:** C10.
- **Trigger:** `ip xfrm policy add src 10.0.0.0/24 dst 10.0.1.0/24 dir out frob`.
- **Outcome:** `Error: duplicate "unknown": "frob" is the second value.`, rc 255, no request. `frob` was given
  once, and nothing is named "unknown".
- **Expected:** `invarg("unknown", *argv)`'s `Error: argument "frob" is wrong: unknown`, as `xfrm_policy_list`
  (:644) and `xfrm_policy_get_or_delete` (:869) say for the same word.
- **Pinning row:** `xfrmx/xw1-policy-unknown-word`.
- **goip:** refuses with its own message (a stderr-only difference in ws-w5.txt).
- **Fix sketch:** `invarg("unknown", *argv)` when `selp` is set. +1/-1.
- **Status:** confirmed.

### X31 (XW2). `replay-seq-hi` and `replay-oseq-hi` are dropped without ESN

- **Site:** ip/xfrm_state.c:333-344 parse both words; :609-628 send them only in the ESN branch (`flag esn`, or a
  `replay-window` over 32). The other branch sends XFRMA_REPLAY_VAL with `seq` and `oseq` alone.
- **Class:** C9.
- **Trigger:** `ip xfrm state add … spi 0x140 replay-seq-hi 5 enc …` (likewise `replay-oseq-hi 5`).
- **Outcome:** rc 0. The NEWSA carries neither XFRMA_REPLAY_VAL nor XFRMA_REPLAY_ESN_VAL, and the readback says
  `seq 0x0`. The control row (`flag esn replay-window 64 replay-seq-hi 5`) sends `seq_hi 5`, and the kernel keeps
  it (`seq-hi 0x5`).
- **Expected:** a refusal ("replay-seq-hi needs flag esn"). The high words mean nothing to a non-ESN SA, and ip
  already refuses the reverse mismatch (`flag esn` without a `replay-window`, :589-593).
- **Pinning rows:** `xfrmx/xw2-seq-hi-no-esn`, `xfrmx/xw2-oseq-hi-no-esn`; controls `xfrmx/xw2-seq-hi-esn` and
  `xfrmx/xw2-seq-no-esn` (`seq 5` in REPLAY_VAL).
- **goip:** the same bytes (a faithful copy).
- **Also seen:** ip sends the ESN attribute as the bare 24-byte struct with `bmp_len` 2 and no bitmap words.
  The kernel accepts that form (net/xfrm/xfrm_user.c:163-164) and zero-fills the bitmap (:816-817). That's not
  a bug, but `xtcpnl`'s parser had refused it until W16.
- **Fix sketch:** after the loop, `if ((seq_hi || oseq_hi) && !(flags & XFRM_STATE_ESN) && replay_window <= 32)`
  refuse.
- **Status:** confirmed.

### X32 (XW3). Most state words take a second value silently

- **Site:** ip/xfrm_state.c:314-464. Only `coa` (:380), `ctx` (:399) and the algorithm types have a `duparg`.
  `reqid`, `if_id` (:449), `tfcpad` (:454), `replay-window`, `replay-seq*`, `output-mark`, `extra-flag` and `mark`
  overwrite.
- **Class:** C9, the same as fib FX1.
- **Trigger:** `if_id 1 if_id 2`, `mode tunnel tfcpad 16 tfcpad 32`, `reqid 1 reqid 2`.
- **Outcome:** rc 0 and one attribute with the last value: XFRMA_IF_ID 2, XFRMA_TFCPAD 32, reqid 2. The readbacks
  show the same. A second `coa` is refused (rc 255).
- **Pinning rows:** `xfrmx/xw3-if-id-dup`, `xfrmx/xw3-tfcpad-dup`, `xfrmx/xw3-reqid-dup`; the contrast is
  `xfrmx/xw3-coa-dup`.
- **goip:** the same bytes.
- **Fix sketch:** a `duparg` per word, after `NEXT_ARG` (W3's order).
- **Status:** confirmed. Low impact: the last value wins, which is what a script that repeats a word expects.

### X33 (XW4). allocspi with min above max (dropped)

- **Lead:** the kernel might accept an empty range.
- **Outcome:** ip refuses first: ip/xfrm_state.c:874-877 prints `value after "min" is larger than value after
  "max"`, rc 1, and sends nothing. The kernel refuses it too: `xfrm_alloc_spi`'s "Invalid SPI range: min > max"
  (net/xfrm/xfrm_state.c:2686). `min 0x300 max
  0x300` takes spi 0x300.
- **Pinning rows:** `xfrmx/xw4-allocspi-min-gt-max`, `xfrmx/xw4-allocspi-min-eq-max`.
- **Status:** dropped. Both sides check it. The message lacks ip's usual `Error:` prefix, which C10 nits like it
  are not worth a patch on their own.

### X34 (XW5). A policy index of the wrong direction (dropped)

- **Lead:** `policy add … dir out index N` where N's low three bits name another direction.
- **Outcome:** ip sends N as given. The kernel refuses `index 8` (low bits 0, `in`) with EINVAL and `Policy index
  doesn't match direction` (`verify_newpolicy_info`, net/xfrm/xfrm_user.c:2067-2068), rc 2. It keeps `index 9`
  (low bits 1, `out`): the readback's NEWPOLICY has index 9.
- **Pinning rows:** `xfrmx/xw5-index-wrong-dir`, `xfrmx/xw5-index-right-dir`.
- **Status:** dropped. It works as designed and the extack says why.

