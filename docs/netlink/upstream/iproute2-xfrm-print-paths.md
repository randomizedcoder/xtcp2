# iproute2 `ip xfrm` print paths: a crafted AEAD crashes `ip`, `nokeys` does not hide keys, iptfs prints as `mode 5` — 22 findings from the crafted-reply sweep

**Status (2026-12-06):**

- **Not submitted to netdev** — no longer true for the crash cluster: **X1, X2 and X3 were sent 2026-12-08 as [series 6](next-postings/series-6-xfrm-reply-lengths/README.md)** (`[PATCH iproute2 0/3] ip xfrm: check reply lengths before reading past them`, on `origin/main` `06b62d17`, To netdev, Cc Stephen Hemminger and David Ahern), with the user's approval. **X12 is drafted as [posting 23](next-postings/23-xfrm-monitor-nokeys/README.md)**, verified and held for a review slot. Everything else below stays recorded only, like the other write-ups in this directory. No other patch, PR or sign-off.
- **Source:** the local `~/Downloads/iproute2` checkout, `d7e038f9` (`v7.3.0-63-gd7e038f9`, `origin/main` at 2026-12-06). The kernel side is the local `~/Downloads/linux` checkout, `b6a9fa34ce41` (v7.4-rc4).
- **How they were found:** the xfrm increment of [bug-classes.md](bug-classes.md)'s checklist — C3, C6 and C10 over `ip/ipxfrm.c`, `ip/xfrm_state.c`, `ip/xfrm_policy.c` and `ip/xfrm_monitor.c` — with every load-bearing claim replayed live. The oracle is `ip xfrm monitor file FILE` (rtnl_from_file): a file of raw netlink messages walked through the same printers a live monitor uses, so a reply no kernel sends can be printed anyway. The host `ip` is 7.2.0; the four files at `d7e038f9` differ from 7.2.0 only in the `cpu-acquire` policy flag (ipxfrm.c) and a help cleanup, so the oracle's output is the pin's. The 34 crafted rows are checked into the repo as `internal/goip/testdata/xfrm-crafted/`, run by `TestXfrmMonitorCrafted`.
- **Reachability:** most of this is crafted-only — the kernel's `xfrma_policy` enforces a minimum length for every attribute, so a stock kernel cannot send a short one (see [the kernel side](#the-kernel-side-checked-and-mostly-clean)). Those findings are marked *crafted*. The exceptions are live today: X12 (`nokeys` leaks keys), X13 and X14 (the kernel sends attributes ip never prints), X21 (`-batch` ends early) and, from a security view, X1 and X2 — a crafted reply is one `ip xfrm monitor file`, or one buggy kernel, away.

## Contents

- [Summary](#summary)
- [The findings](#the-findings)
  - [X1. The AEAD and auth-trunc printers read and `alloca` before any length check](#x1-the-aead-and-auth-trunc-printers-read-and-alloca-before-any-length-check)
  - [X2. An ESN context's `bmp_len` is read past the payload](#x2-an-esn-contexts-bmp_len-is-read-past-the-payload)
  - [X3. A security context prints its claimed length past the payload, after flagging it](#x3-a-security-context-prints-its-claimed-length-past-the-payload-after-flagging-it)
  - [X4. A truncated attribute's `return` drops every attribute after it](#x4-a-truncated-attributes-return-drops-every-attribute-after-it)
  - [X5. Eight attributes read at a fixed width with no length check](#x5-eight-attributes-read-at-a-fixed-width-with-no-length-check)
  - [X6. A truncated `XFRMA_POLICY_TYPE` prints its type anyway, twice](#x6-a-truncated-xfrma_policy_type-prints-its-type-anyway-twice)
  - [X7. NEWAE and MAPPING are printed with no length check at all](#x7-newae-and-mapping-are-printed-with-no-length-check-at-all)
  - [X8. `seq 0x%08u`: decimal digits under an `0x` prefix](#x8-seq-0x08u-decimal-digits-under-an-0x-prefix)
  - [X9. `%d` on unsigned: the icv and trunc lengths, and the key's bits](#x9-d-on-unsigned-the-icv-and-trunc-lengths-and-the-keys-bits)
  - [X10. DELSA's short-attribute diagnostic names the policy path](#x10-delsas-short-attribute-diagnostic-names-the-policy-path)
  - [X11. There is no JSON anywhere](#x11-there-is-no-json-anywhere)
  - [X12. `nokeys` does not hide keys on SA and policy events](#x12-nokeys-does-not-hide-keys-on-sa-and-policy-events)
  - [X13. Attributes the kernel dumps that ip never prints](#x13-attributes-the-kernel-dumps-that-ip-never-prints)
  - [X14. iptfs prints as `mode 5`](#x14-iptfs-prints-as-mode-5)
  - [X15. The monitor's usage omits `file`](#x15-the-monitors-usage-omits-file)
  - [X16. The monitor drops every printer's failure, and the getinfo callers drop theirs](#x16-the-monitor-drops-every-printers-failure-and-the-getinfo-callers-drop-theirs)
  - [X17. `An error :-)`](#x17-an-error--)
  - [X18. `invarg` messages ending in `\n`, nine sites](#x18-invarg-messages-ending-in-n-nine-sites)
  - [X19. Format nits: `0x%0x`, `%08d` for a length, a double space](#x19-format-nits-0x0x-08d-for-a-length-a-double-space)
  - [X20. A mark whose mask and value do not overlap is dropped from the request](#x20-a-mark-whose-mask-and-value-do-not-overlap-is-dropped-from-the-request)
  - [X21. `xfrm state|policy list` ends the whole `-batch`](#x21-xfrm-statepolicy-list-ends-the-whole--batch)
  - [X22. SPDinfo's truncation diagnostics print the tail's length](#x22-spdinfos-truncation-diagnostics-print-the-tails-length)
- [The kernel side: checked, and mostly clean](#the-kernel-side-checked-and-mostly-clean)
- [Prioritized: what to fix first](#prioritized-what-to-fix-first)
- [Negative results, so nobody rescans](#negative-results-so-nobody-rescans)
- [What it means for goip](#what-it-means-for-goip)

## Summary

| # | Where | Class | Fault | Since | Reach |
|---|---|---|---|---|---|
| X1 | ipxfrm.c:535-568 | C3, C12 | a crafted AEAD's `alg_key_len` is `alloca`'d and copied before any check: 2 GiB of it crashes `ip`, a short one reads past | 1758a81f (2008-09-17) | crafted |
| X2 | ipxfrm.c:841-871 | C3 | an ESN context's `bmp_len` words are read past the payload and printed as hex | 0151b56d (2014-10-20) | crafted |
| X3 | ipxfrm.c:937-948 | C3 | a security context's `ctx_len` is printed past the payload, and the truncated branch reads on | 60500553 (2021-03-09) | crafted |
| X4 | ipxfrm.c:739, 784, 802, 821, 841, 877 | C3, C14 | a truncated attribute's `return` suppresses every attribute after it | eaa34ee3 (2005-01-17) | crafted |
| X5 | ipxfrm.c:635, 640, 687, 895, 903, 911, 923, 985 | C3 | eight attributes read at a fixed width with no payload check | each attr's own commit | crafted |
| X6 | ipxfrm.c:1079-1085; xfrm_policy.c:139-146 | C3 | a truncated `XFRMA_POLICY_TYPE` prints `(ERROR truncated)` then its type anyway | sub-policy era | crafted |
| X7 | xfrm_monitor.c:218-235, 241-257 | C3 | NEWAE and MAPPING are printed with no length check, the only printers without one | 15ac4cdc (2005-03-22) | crafted |
| X8 | ipxfrm.c:968; xfrm_monitor.c:72 | C2 | `seq 0x%08u`: decimal digits under an `0x` prefix, beside `spi 0x%08x` | ≤15ac4cdc (2005-03-22) | live |
| X9 | ipxfrm.c:513, 548, 566 | C2 | `%d` on `unsigned int`: the icv and trunc lengths print `-1` for `0xffffffff` | 2008 | crafted |
| X10 | xfrm_state.c:1038 | C10 | the DELSA short-`XFRMA_SA` diagnostic says `XFRM_MSG_DELPOLICY: too short XFRMA_POLICY len` | 669ae748 (2005-11-07) | crafted |
| X11 | all four files | C5 | no `new_json_obj` anywhere: `-j xfrm …` prints text and exits 0 | 2004 | live |
| X12 | xfrm_monitor.c:27, 183 | C14 | `nokeys` is threaded to the report printer only; SA and policy events print keys anyway | a6af9f2e (2019-01-18) | live |
| X13 | ipxfrm.c (their absence) | coverage | the kernel dumps `XFRMA_MTIMER_THRESH`, `XFRMA_NAT_KEEPALIVE_INTERVAL` and the six `XFRMA_IPTFS_*`; ip prints none of them | v5.17 / v6.11 / v6.14 | live |
| X14 | ipxfrm.c:291-307 | C10 | `XFRM_MODE_IPTFS` prints as the bare number `5` | f69eb4f65c58 (v6.14) | live |
| X15 | xfrm_monitor.c:22-24 | C10 | the monitor's usage omits the `file` word its parser takes | f9cb3a2f (2005-03-22) | live |
| X16 | xfrm_monitor.c:274-299; state.c:1435; policy.c:1139, 1266 | C8 | monitor drops every printer's `-1`; the SAD/SPD/getdefault callers drop the printers' too, rc 0 | 2005 | crafted |
| X17 | xfrm_state.c:931, 1137; xfrm_policy.c:715 | C10 | `An error :-)` as the diagnostic, three paths | aba5acdf (2004-04-15) | crafted |
| X18 | nine sites, below | C10 | `invarg` messages ending in `\n`, one blank line each | various | live |
| X19 | ipxfrm.c:851; xfrm_monitor.c:314, 205-208 | C10 | `0x%0x` (a zero flag with no width), `%08d` for a length, a double space | various | crafted |
| X20 | xfrm_state.c:908, 1112; xfrm_policy.c:678 | C14 | a mark with `m & v == 0` — `mark 0`, disjoint masks — is dropped from the request | ee675e87 (2010-02-23) | live |
| X21 | xfrm_state.c:1363; xfrm_policy.c:960; ipxfrm.c:29 | C16 | `list` ends the whole `-batch` with `exit(0)`; the global filter is never reset besides | 2005 | live |
| X22 | xfrm_policy.c:989, 1008, 1021, 1034; xfrm_state.c:1399 | C10 | SPDinfo's truncation diagnostics print the message tail's length, not the attribute's | various | crafted |

## The findings

### X1. The AEAD and auth-trunc printers read and `alloca` before any length check

`ip/ipxfrm.c:535-550` (aead), `:552-568` (auth-trunc), at `d7e038f9`:

```c
static void xfrm_aead_print(struct xfrm_algo_aead *algo, int len, ...)
{
	struct xfrm_algo *base_algo = alloca(sizeof(*base_algo) + algo->alg_key_len / 8);

	memcpy(base_algo->alg_name, algo->alg_name, sizeof(base_algo->alg_name));
	base_algo->alg_key_len = algo->alg_key_len;
	memcpy(base_algo->alg_key, algo->alg_key, algo->alg_key_len / 8);

	__xfrm_algo_print(base_algo, XFRMA_ALG_AEAD, len, fp, prefix, 0, nokeys);
	fprintf(fp, " %d", algo->alg_icv_len);
```

The caller (`xfrm_xfrma_print`, `:711-715`) passes `RTA_PAYLOAD(rta)` as `len` — but `len` is only checked *inside* `__xfrm_algo_print`, after the `alloca` and both `memcpy`s. `alg_key_len` is an unvalidated `unsigned int` from the message:

- `alg_key_len = 0x7ffffff8` → `alloca(68 + 268435455)`, a quarter-gigabyte stack allocation that **crashes `ip`** — verified live, `ip xfrm monitor file` with row `aead-keylen-huge` dies with SIGSEGV (rc 139).
- `alg_key_len = 16` over a 72-byte payload (the header alone) → `memcpy` reads the 2 key bytes **past the attribute** and `__xfrm_algo_print` prints them as hex — row `aead-keylen16-nokey` prints `aead rfc4106(gcm(aes)) 0x0000 64`, the two bytes being the message buffer's zeros. On a real socket the bytes past the attribute are the rest of the message: **key material printed from wherever the attribute ends**.

`xfrm_auth_trunc_print` is the same code with `alg_trunc_len` for `alg_icv_len`.

The kernel's `xfrma_policy` for `XFRMA_ALG_AEAD`/`XFRMA_ALG_AUTH_TRUNC` is `{ .len = sizeof(struct …) }` — a *minimum* of 72; `alg_key_len` is never validated against the payload on any path. Since 1758a81f, "ip: xfrm: Add AEAD support" (2008-09-17).

**Fix shape:** one `if (RTA_PAYLOAD(rta) < sizeof(*algo) + algo->alg_key_len / 8)` before the `alloca` in each printer, printing the existing `(ERROR truncated)`.

### X2. An ESN context's `bmp_len` is read past the payload

`ip/ipxfrm.c:841-871`: the only length check is

```c
if (RTA_PAYLOAD(tb[XFRMA_REPLAY_ESN_VAL]) < sizeof(*replay)) { … (ERROR truncated); return; }
```

and then, with no bound of `bmp_len` against the payload:

```c
for (i = replay->bmp_len, j = 0; i; i--) { … fprintf(fp, "%08x ", replay->bmp[i - 1]); }
```

`bmp_len` is a `__u32` from the message. Row `esn-bmplen1000`: a 24-byte payload with `bmp_len = 1000` makes `ip` read 4000 bytes past the attribute and print them — 125 lines of `00000000`, the file buffer's zeros on the row, and whatever follows the message on a live socket. A `bmp_len` past the receive buffer crashes (the row's 1000 stays inside rtnl_from_file's 16 KiB; bigger values walk off it). Same class as X1: the kernel's policy is a minimum (`sizeof(struct xfrm_replay_state_esn)`) and `bmp_len` is trusted. Since 0151b56d, "xfrm: add support of ESN and anti-replay window" (2014-10-20).

**Fix shape:** `if (replay->bmp_len > (RTA_PAYLOAD(…) - sizeof(*replay)) / 4) → (ERROR truncated)`.

### X3. A security context prints its claimed length past the payload, after flagging it

`ip/ipxfrm.c:937-948`:

```c
if (RTA_PAYLOAD(attr) < sizeof(*sctx))
	fprintf(fp, "(ERROR truncated)");

sctx = RTA_DATA(attr);
fprintf(fp, "%.*s %s", sctx->ctx_len, (char *)(sctx + 1), _SL_);
```

Two faults in five lines: the truncated branch prints the flag and reads on (the same shape as X6), and the `%.*s` precision is `ctx_len` — the length the *message claims*, not the payload's. Row `secctx-ctxlen100`: `ctx_len = 100` over a 3-byte context prints `abc` — stopped only by the NUL the attribute's padding happens to hold; a live socket's next message follows with no such mercy, and the context runs into it. Commit 60500553 (2021-03-09, "limit the length of the security context name when printing") introduced this exact form — the limit it added is the wire's own claim.

**Fix shape:** check `ctx_len` against `RTA_PAYLOAD(attr) - sizeof(*sctx)`; in the truncated branch, `return`.

### X4. A truncated attribute's `return` drops every attribute after it

In `xfrm_xfrma_print`, six of the truncated-attribute branches end the *whole function*, not the attribute: ENCAP `:739-743`, COADDR `:784-788`, LASTUSED `:802-806`, REPLAY_VAL `:821-825`, REPLAY_ESN_VAL `:841-845` and OFFLOAD_DEV `:877-881` all print `(ERROR truncated)` and `return` — suppressing IF_ID, TFCPAD, SA_DIR, SA_PCPU, and each other. Row `encap-short-skips`: a 3-byte `XFRMA_ENCAP` before an `XFRMA_IF_ID` prints `encap (ERROR truncated)` and **no `if_id` line** — a field the user set simply vanishes. Since eaa34ee3 (2005-01-17) or earlier — the `return`s are as old as the flags.

**Fix shape:** `continue` the attribute loop (each block already prints its own prefix), as `__xfrm_algo_print`'s `goto fin` does within itself.

### X5. Eight attributes read at a fixed width with no length check

Every other attribute printer in `xfrm_xfrma_print` checks `RTA_PAYLOAD` before casting; these eight do not, each reading its fixed width from whatever the payload is:

- `XFRMA_OUTPUT_MARK` — ipxfrm.c:635 (`rta_getattr_u32`)
- `XFRMA_SET_MARK_MASK` — :640
- `XFRMA_MARK` — :687-691 (`m->v`, `m->m` struct deref)
- `XFRMA_IF_ID` — :895
- `XFRMA_TFCPAD` — :903
- `XFRMA_SA_DIR` — :911 (`u8`)
- `XFRMA_SA_PCPU` — :923
- `XFRMA_SA_EXTRA_FLAGS` — :985

Row `extraflags-short` (under `-s`): a 2-byte `XFRMA_SA_EXTRA_FLAGS` prints `extra_flag dont-encap-dscp 4` — the `4` being the two bytes past the attribute. The kernel's policy is `NLA_U32`/`NLA_U8` for all of these, so a live kernel cannot send a short one; the fault shows on crafted replies (and, one day, a kernel bug). **Fix shape:** the one-line `if (RTA_PAYLOAD < sizeof)` each, printing `(ERROR truncated)`.

### X6. A truncated `XFRMA_POLICY_TYPE` prints its type anyway, twice

`ip/ipxfrm.c:1079-1085` (`xfrm_policy_info_print`, reached from the monitor's ACQUIRE printer, xfrm_monitor.c:69) and `ip/xfrm_policy.c:139-146` (`xfrm_policy_flush_print`):

```c
if (RTA_PAYLOAD(tb[XFRMA_POLICY_TYPE]) < sizeof(*upt))
	fprintf(fp, "(ERROR truncated)");

upt = RTA_DATA(tb[XFRMA_POLICY_TYPE]);
fprintf(fp, "%s ", strxf_ptype(upt->type));
```

Both print the flag and read `upt->type` anyway — the first byte past a too-short attribute. Rows `acquire-ptype-short` (a 2-byte attribute prints `ptype (ERROR truncated)9 `) and `fluspolicy-ptype-short` (a 1-byte one prints `Flushed policy ptype (ERROR truncated)sub `). The instructive contrast is three lines away: `xfrm_policy_print` itself checks the same attribute, prints `too short XFRMA_POLICY_TYPE len` on stderr and `return -1` (xfrm_policy.c:528-533) — the correct pattern, in the same file, unreachable from these two copies.

**Fix shape:** `return -1` in both, as the third copy does.

### X7. NEWAE and MAPPING are printed with no length check at all

`ip/xfrm_monitor.c:218-235` (`xfrm_ae_print`) and `:241-257` (`xfrm_mapping_print`) cast `NLMSG_DATA(n)` and read `flags`, `sa_id`, `reqid`, `old_saddr`, `new_saddr`, `old_sport`, `new_sport` with no `nlmsg_len` check at all — the only printers in the three files without one. Rows `newae-short` and `mapping-short` (8 bytes of 48 and 64): `ip` prints whole lines of them — `Async event  (0x0) \n\tsrc ??? dst ???  reqid 0x0 protocol hopopt  SPI 0x0` — every field past the message body, here the receive buffer's zeros, `???` being `rt_addr_n2a`'s family-0 output. On a live socket the fields come from the message that happens to follow. Since 15ac4cdc (2005-03-22, the monitor's birth).

**Fix shape:** the standard `len -= NLMSG_SPACE(sizeof(…)); if (len < 0)` both, `BUG: wrong nlmsg len` as the siblings print.

### X8. `seq 0x%08u`: decimal digits under an `0x` prefix

`ip/ipxfrm.c:968` (state, under `-s`) and `ip/xfrm_monitor.c:72` (acquire, under `-s`):

```c
fprintf(fp, "seq 0x%08u ", xsinfo->seq);
```

`%08u` is decimal. A sequence number of 255 prints `seq 0x00000255` — which reads as hex 597. Two lines above, the same function prints the SPI correctly: `spi 0x%08x`. Row `newsa-seq-255`, verified live on both. Since ≤15ac4cdc (2005-03-22) or earlier. **Fix shape:** `0x%08x` twice.

### X9. `%d` on unsigned: the icv and trunc lengths, and the key's bits

`ip/ipxfrm.c:513` (`" (%d bits)", algo->alg_key_len`), `:548` (`fprintf(fp, " %d", algo->alg_icv_len)`), `:566` (`fprintf(fp, " %d", algo->alg_trunc_len)`) — all three fields are `unsigned int`. Row `authtrunc-trunc-neg`: `alg_trunc_len = 0xffffffff` prints `auth-trunc cmac(aes) 0x0102 -1`. Kernel-attainable values are small, so this is cosmetic at worst — but `%u` is the correct conversion. **Fix shape:** three `%u`s.

### X10. DELSA's short-attribute diagnostic names the policy path

`ip/xfrm_state.c:1038` — the finding the netshaper sweep recorded as lead X2, now with its row:

```c
if (RTA_PAYLOAD(tb[XFRMA_SA]) < sizeof(*xsinfo)) {
	fprintf(stderr, "Buggy XFRM_MSG_DELPOLICY: too short XFRMA_POLICY len\n");
```

A state-path diagnostic copied from `xfrm_policy.c:554` with neither name changed. Row `delsa-short-sa` prints `Deleted ` on stdout and `Buggy XFRM_MSG_DELPOLICY: too short XFRMA_POLICY len` on stderr — the word POLICY twice where the code means SA. Since 669ae748 (2005-11-07). **Fix shape:** `XFRM_MSG_DELSA: no/short XFRMA_SA` — one line.

### X11. There is no JSON anywhere

The sweep's other lead. No `new_json_obj` in `xfrm_state.c`, `xfrm_policy.c` or `xfrm_monitor.c`; `ip -j xfrm state show` prints text and exits 0, and so does `ip -j xfrm monitor file` (verified live, row `newsa-auth` under `-j`). Every printer is `fprintf` — there are no JSON keys to keep half-alive, unlike netshaper's N2, but also no mode to grow into. The kernel and the API are stable; this is 400 lines of printers that a `new_json_obj`/`print_*` conversion would have to touch as a unit. Recorded as the C5 class: the tool accepts `-j` and ignores it, everywhere, since 2004.

### X12. `nokeys` does not hide keys on SA and policy events

`ip/xfrm_monitor.c:27` (`static bool nokeys;`) is threaded to exactly one printer: the REPORT path's `xfrm_xfrma_print(tb, family, fp, "  ", nokeys, true)` (`:183`). The SA events go through `xfrm_state_print` (`:280`, no `nokeys` argument exists for it), the policy events likewise, the ACQUIRE printer likewise.

Verified live: `ip xfrm monitor nokeys file <a NEWSA with an auth-trunc key>` prints **the key** — `auth-trunc hmac(sha256) 0x01020304 128`. So does a live monitor: the kernel's SA notify (`xfrm_notify_sa`, net/xfrm/xfrm_user.c:4124-4177) runs the same `copy_to_user_state_extra` as a dump, and `copy_to_user_auth` (`:1277`) sends the key — unless `/proc/sys/net/…/xfrm…`'s redact is set, `xfrm_redact()`. An operator running `ip xfrm monitor nokeys` to keep keys out of a log gets keys in the log. Since a6af9f2e (2019-01-18), "xfrm: add option to hide keys in state output" — the option never reached the monitor's own events. **Fix shape:** pass `nokeys` to the state and policy printers from `xfrm_accept_msg`, as the report path already does.

### X13. Attributes the kernel dumps that ip never prints

`xfrm_xfrma_print` has no branch for three things the kernel sends on every SA dump (`copy_to_user_state_extra`, net/xfrm/xfrm_user.c:1404-1533):

- `XFRMA_MTIMER_THRESH` (`:1495-1500`, when `mapping_maxage` is set) — since 4e484b3e969b, **v5.17** (2021-12-22)
- `XFRMA_NAT_KEEPALIVE_INTERVAL` (`:1506-1510`) — since f531d13bdfe3, **v6.11** (2024-05-27)
- the six `XFRMA_IPTFS_*` — since f69eb4f65c58, **v6.14** (2024-11-14), via `x->mode_cbs->copy_to_user`

`ip xfrm state list` drops all of them silently: a NAT-keepalive interval, a mapping timer and a whole IPTFS configuration are invisible. iproute2's own uapi copy knows all seven constants — the gap is the printers, and the parser (no set words for them either; `grep -rn iptfs ip/` finds nothing). Row `unprinted-attrs` shows the silence: six attributes sent, one SA printed, none of them in it. This is the same shape as the P-series' "fields never printed": not a wrong print, a missing one. **Fix shape:** seven more `if (tb[…])` blocks; the IPTFS six at least want a decision on layout.

### X14. iptfs prints as `mode 5`

`ip/ipxfrm.c:291-307`, the mode switch: `transport`, `tunnel`, `ro`, `in_trigger`, `beet` — then `default: fprintf(fp, "%u", mode)`. `XFRM_MODE_IPTFS` is 5 in iproute2's own uapi copy (include/uapi/linux/xfrm.h:161) but not in the switch, so an IPTFS SA — any since v6.14 — prints `mode 5`. Row `unprinted-attrs` shows it live. **Fix shape:** one `case XFRM_MODE_IPTFS: fprintf(fp, "iptfs"); break;`.

### X15. The monitor's usage omits `file`

`ip/xfrm_monitor.c:22-24`:

```c
"Usage: ip xfrm monitor [ nokeys ] [ all-nsid ] [ all | OBJECTS | help ]\n"
"OBJECTS := { acquire | expire | SA | aevent | policy | report }\n"
```

The parser takes `file` (`:336`, `matches(*argv, "file")`) — the mode this whole sweep's oracle is — and the usage, which lists `nokeys`, `all-nsid` and `all`, does not mention it. The netshaper N1 class: help text behind the parser. Since f9cb3a2f (2005-03-22) — the word and the omission are the same age. **Fix shape:** `[ file FILE ]` in the first line.

### X16. The monitor drops every printer's failure, and the getinfo callers drop theirs

`xfrm_accept_msg` (xfrm_monitor.c:274-299) calls every printer and `return 0` — the `-1` a printer returns for `BUG: wrong nlmsg len` never reaches `rtnl_from_file`'s error propagation. Rows `newsa-len-short`, `delsa-no-sa`, `delsa-short-sa`, `getdefault-short`: the BUG line goes to stderr, **the walk goes on, and the exit status is 0**. For a listen, continuing past one bad message is defensible; but the same file through `ip monitor file`'s rtnl_from_file *would* stop (rc 255) if accept_msg propagated — the propagation exists and is nullified.

The getinfo callers do the same without the defense: `xfrm_state.c:1435` (`print_sadinfo(answer, …);` — return dropped, so "BAD SAD info returned" goes to **stdout** and rc is 0), `xfrm_policy.c:1139` (`print_spdinfo`), `:1266` (`xfrm_policy_default_print`). **Fix shape:** `return` the printers' values from accept_msg's cases; take the return at the three call sites and `exit(1)` on it.

### X17. `An error :-)`

`ip/xfrm_state.c:931` (allocspi), `:1137` (state get), `ip/xfrm_policy.c:715` (policy get):

```c
if (xfrm_state_print(answer, (void *)stdout) < 0) {
	fprintf(stderr, "An error :-)\n");
	exit(1);
}
```

The joke placeholder survived twenty-two years (aba5acdf, 2004-04-15). It prints after a reply too short to be an SA — the crafted-row territory of X4/X7. **Fix shape:** name the fault, `xfrm_state_print failed` would do; the exit status (1) is already right.

### X18. `invarg` messages ending in `\n`, nine sites

`invarg()` appends its own newline, so a message ending in `\n` leaves a blank line after the error. Nine sites, all live on the write paths:

- `ip/ipxfrm.c:652, 664` — `MARK value is invalid\n`, `MASK value is invalid\n`
- `ip/xfrm_state.c:128, 147` — `ALGO-KEYMAT value makes buffer overflow\n` (twice)
- `ip/xfrm_state.c:445, 516` — `mask value is invalid\n`, `ALGO-TYPE value is invalid\n`
- `ip/xfrm_policy.c:183, 300, 847` — `LEVEL value is invalid\n`, `ACTION value is invalid\n` (twice)

The mptcp #6 class. **Fix shape:** drop the `\n` in each string, nine one-line diffs.

### X19. Format nits: `0x%0x`, `%08d` for a length, a double space

Three, all cosmetic, all shown by the rows:

- `ip/ipxfrm.c:851`: `" seq-hi 0x%x, seq 0x%x, oseq-hi 0x%0x, oseq 0x%0x"` — the zero flag with no width is a no-op, and the four fields in one line use two different no-op paddings. Presumably `%08x` was meant, as the bitmap line below uses.
- `ip/xfrm_monitor.c:314`: `"Unknown message: %08d 0x%08x 0x%08x\n"` — the **length** in decimal beside type and flags in hex; every sibling (`ipmonitor.c`, `__do_xfrm_state_print`'s "Not a state") prints all three in hex. Row `unknown-getsadinfo` shows `00000020` for a 32-byte message — reading as hex 32 only because 32 is a palindrome in this encoding by luck.
- `ip/xfrm_monitor.c:205-208` (`xfrm_usersa_print`): `"dst %s "` then `" reqid 0x%x"` — a double space before `reqid`, and the `SPI` capitalized here where the state printer's `spi` is lower case.

**Fix shape:** `%08x` ×2, `%08x`, and the spacing, three lines.

### X20. A mark whose mask and value do not overlap is dropped from the request

`ip/xfrm_state.c:908` (allocspi), `:1112` (get/delete), `ip/xfrm_policy.c:678` (get/delete):

```c
if (mark.m & mark.v) { … addattr_l(…, XFRMA_MARK, &mark, …) … }
```

`ip xfrm state get … mark 0` parses a mark of v=0, m=0xffffffff, and `m & v == 0` — so **no `XFRMA_MARK` attribute is sent at all**, and the get matches any SA at that tuple, marked or not. A disjoint mask (`mark 0x2 mask 0x1`) goes the same way. The kernel would honor the dropped filter: `__xfrm_state_lookup_exact` (net/xfrm/xfrm_state.c:1220-1222) passes `mark->v, mark->m` to a strict `x->mark.v == mark && x->mark.m == mask` (`xfrm_state_mark_matches`, :1180-1187). Since ee675e87 (2010-02-23, "xfrm: policy by mark") — the guard is as old as mark support. The C14 class: a filter that passes what it should reject. **Fix shape:** send the attribute whenever the user named a mark; the kernel's own zero-mark semantics are what the kernel says they are, not what ip chooses to withhold.

### X21. `xfrm state|policy list` ends the whole `-batch`

Two halves, one live-verified:

1. **The `exit(0)`.** `xfrm_state_list_or_deleteall` ends with `exit(0)` (`ip/xfrm_state.c:1363`), not `return`; `xfrm_policy_list_or_deleteall` the same (`ip/xfrm_policy.c:960`), and the deleteall and error paths in both end in `exit(1)`/`exit(2)`. `ip -batch` runs its lines in one process, so a batch with an xfrm list line runs that line and **silently drops the rest** — verified live on this host: `-batch` with `xfrm state list` then `addr show lo` prints no `lo` (and a dump refusal, this host being unprivileged, ends it rc 1; on a privileged host the rc is 0 — worse, the batch looks fine). The bridge B30/B31 class, word for word.
2. **The never-reset filter.** `struct xfrm_filter filter;` is a global (`ip/ipxfrm.c:29`) that `list`/`deleteall` set fields of and nothing ever clears. Latent today — the `exit(0)` gets there first — but the first fix of half 1 exposes it: a second list line would filter by the first's `dst`. `preferred_family` carries over the same way (the state list sets it from the parsed ID).

**Fix shape:** `return 0` where the `exit(0)`s are (batch's error handling relies on rc), `memset(&filter, 0, sizeof(filter))` at each list entry — the bridge series' B28-B31 fixes are the template.

### X22. SPDinfo's truncation diagnostics print the tail's length

`ip/xfrm_policy.c:989, 1008, 1021, 1034` — `print_spdinfo`'s four truncation branches all print

```c
fprintf(stderr, "SPDinfo: Wrong len %d\n", len);
```

where `len` is the message *tail's* remaining length, not the offending attribute's payload — so four different truncations print the same wrong number, and none says which attribute. The sibling `print_sadinfo` at least varies its text; its "BAD SAD info returned" still goes to **stdout** (`xfrm_state.c:1399`, `fprintf(fp, …)` with `fp` stdout) rather than stderr, and its caller drops the `-1` (X16). `GETSADINFO`/`GETSPDINFO` replies are not monitor-replayable, so these are source-read only. **Fix shape:** print `RTA_PAYLOAD(tb[…])` and name the attribute.

## The kernel side: checked, and mostly clean

The sweep's kernel cross-check (C1, C3, C15), `net/xfrm/xfrm_user.c` at `b6a9fa34ce41` (v7.4-rc4):

- **The policy is a floor, not a shape.** `xfrma_policy` (`:3717-3760`) sets `.len = sizeof(…)` for the struct attributes and `NLA_U32`/`NLA_U8` for the scalars — every X4/X5/X1 short attribute is refused by a live kernel, and the *inner* lengths (`alg_key_len`, `bmp_len`, `ctx_len`) are validated nowhere. So ip's trust is one kernel bug away from being a vulnerability: a bad `copy_to_user_*` (a truncated skb, a driver quirk) prints past the message, and X1's `alloca` makes it a crash.
- **The dump sends what ip ignores.** `copy_to_user_state_extra` (`:1404-1533`) sends `XFRMA_MTIMER_THRESH`, `XFRMA_NAT_KEEPALIVE_INTERVAL` and the IPTFS attributes (X13); `xfrm_notify_sa` (`:4124`) reuses it, so the monitor's events carry keys and all (X12).
- **Marks are exact.** `xfrm_state_mark_matches` (`net/xfrm/xfrm_state.c:1180-1187`) compares both value and mask, `x->mark.v == mark && x->mark.m == mask` — the filter ip's guard drops (X20) is meaningful to the kernel.
- **No duplicate attributes, no out-of-policy fields** in the corpus — the C15 scan is clean; nothing here for the kernel-notes file.

## Prioritized: what to fix first

1. **X1, with X2 and X3.** The crafted-crash cluster, one series: check the payload before the `alloca`/`memcpy`/loop/`%.*s` (X1, X2, X3), each printing the existing `(ERROR truncated)`. Small, mechanical, and each is a one-line review; X1 is the crash.
2. **X12.** The `nokeys` leak: one `nokeys` argument threaded from `xfrm_accept_msg` to the state and policy printers, as the report printer already takes it. The only finding that mis-leads an operator's key handling today, on any kernel since 2019.
3. **X4.** The drop-the-rest `return`s: six `continue`s, each block already printing its own prefix. A field the user set vanishing from the output is worse than a wrong one.
4. **X13 and X14.** The IPTFS age: seven `if (tb[…])` blocks and one `case`. Small in code, large in coverage — today an IPTFS SA prints six of its parameters nowhere, on every kernel since v6.14, and the numbers say v6.11 (`NAT_KEEPALIVE`) and v5.17 (`MTIMER_THRESH`) too.
5. **X10, X15, X17, X18, X19.** The text cluster: five one-line diagnostics/usage/format fixes, one commit, the netshaper send shape (nothing sent until the user decides).
6. **X7, X5, X6, X9, X22.** The remaining crafted-only cluster: two length checks (X7), eight one-line presence checks (X5), two `return -1`s (X6), three `%u`s (X9), four better SPDinfo diagnostics (X22).
7. **X21.** The batch fix: two `return 0`s and a `memset`, bridge-B28-B31 shaped. It touches every list path, so it goes after the printer fixes that share the files.
8. **X11.** The JSON conversion, if ever: 400 lines of `fprintf` → `print_*` across three files, with the C6/C7 checklist live as it happens. The biggest of these, and the only one that wants a design decision first — which keys, and whether `-j` lands before or after the X13 attributes do.

## Negative results, so nobody rescans

- **C1, widths:** every `rta_getattr_*`/`mnl_attr_get_*` in the four files matches its policy width. The C1 scan's only yield was X5's *absent* checks.
- **C4, unbounded indexes:** none — the flag and share printers switch and print the number as `%u`; no reply value indexes a table.
- **C6, unbalanced JSON:** nothing to be unbalanced (X11).
- **C12 besides X1:** no NULL keys (no `print_*` calls at all), no zero divisors, no function-pointer calls.
- **C13, headers before the dump:** the state/policy list prints no header; `print_sadinfo`/`print_spdinfo` print after the reply.
- **The keep paths** (`xfrm_state_keep`, `xfrm_policy_keep`): length checks present and correct, both filter before building the delete, both bail on buffer space. The MARK copy from a crafted short attribute is the same X5 shape in a request; noted, not numbered.
- **Static buffers:** `strxf_mask32`/`strxf_share`/`strxf_ptype`/`strxf_limit`/`strxf_time` are all static, but no call site passes two of the same buffer to one `fprintf` — checked each printer.
- **`getprotobynumber(0)` → `hopopt`** (row `newae-short`'s `protocol hopopt`): not a fault — `/etc/protocols` names it, and goip's rt-names work (the [rt](iproute2-rt-names-table-load.md) doc's territory).
- **The `mark 0` filter semantics** were checked against the kernel before recording X20 (see the kernel side): the kernel would apply the filter ip drops.

## What it means for goip

The crafted corpus is in the repo: 34 files under `internal/goip/testdata/xfrm-crafted/`, one message each (two for the ctx_len row), replayed by `TestXfrmMonitorCrafted` (`internal/goip/obj_xfrm_crafted_test.go`) through `goip xfrm monitor file` — the same walker G7-T05 built. Each row's expected text is what `ip xfrm monitor file` printed on the same file, pinned from the live oracle, except where goip refuses what ip overreads (below).

- **Twenty-three rows are byte for byte ip**, the positives and boundaries — the AEAD and ESN printers, every tail attribute, the marks, the EXPIRE event, the getdefault, the unknown message — **and ip's faults are replicated**: goip prints `seq 0x00000255` as ip's `%08u` does (X8), `mode 5` (X14), `dir other (0)` for a value the kernel's own policy refuses, `-1` for a `0xffffffff` trunc length (X9), the key under `nokeys` (X12), and the `Unknown message` line with its decimal length (X19). The parity policy holds on crafted input: goip prints ip's output, faults included.
- **Eleven rows diverge, by design.** Where ip reads past a lying length and prints what it finds, goip's strict decoder refuses the attribute — one line on stderr, `xtcpnl: malformed xfrm attribute: …`, the walk going on as ip's does — and where ip reads a struct with no check at all (X7's NEWAE and MAPPING), goip ends the walk rather than print fields from beyond the message. The two stances were already goip's (the aevent/mapping refusals are commented in `obj_xfrm_monitor.go`); the corpus pins them, so a change in either direction shows as a red row.
- **X1's crash cannot happen in goip** — there is no `alloca`, and the refusal is the row's expected outcome. That asymmetry is the point of the corpus: the crafted row that kills `ip` prints one refusal line in goip.
- **X13 is a live divergence waiting.** On a v6.14+ kernel with an IPTFS SA, ip prints `mode 5` and nothing else; goip prints the same today (the row pins it). When the X13/X14 fix lands upstream — or when goip decides to print what the kernel sends — the corpus's `unprinted-attrs` row is where the change gets caught.
- **X20 and X21 are not monitor rows**: the mark guard and the batch `exit(0)` live on request paths, outside the file walker. G7-T02's write captures pinned the request bytes for the marks ip does send; the dropped-mark row would want a `-batch`-shaped one, left for whenever the X20 fix is decided.

## Extended in increment WS (workbench breadth W5, 2026-12-09)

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
