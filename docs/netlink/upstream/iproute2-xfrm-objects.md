# iproute2: `ip xfrm state` and `ip xfrm policy` objects (X23-X29)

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
