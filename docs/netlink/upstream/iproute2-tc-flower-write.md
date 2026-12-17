# iproute2 tc flower writes: a keyword chain that captures common prefixes, a MAC length nobody checks, and option buffers one byte short

**Status (2026-12-02, increment 24: 24C captures, 24W gotc, 24B write-up, 24L live diff):**

- **Drafted (2026-12-16):** W370, W372, W383-W386 and W387 as a four-patch `[PATCH iproute2]` series on main
  `ee771593` — [series 18](next-postings/series-18-tc-flower-parse/), unsent. The same-family printer bugs
  FL11/FL12 (the crafted-reply `enc_opts`/ct_label mask overreads) stay in the show path and are not in it.
- **Not submitted to netdev.** Drafts for the user's review, recorded only here, like the rest of this directory.
- **Scope:** the parse side of `tc/f_flower.c` (explain, the helpers from flower_parse_eth_addr to flower_parse_cfm,
  and flower_parse_opt, lines 1640-2333), with the parts of `lib/ll_addr.c`, `lib/utils.c` and `tc/tc_filter.c` it
  reaches. `tc chain add … flower` templates use the same parser. `filter get` with flower keys (FL21) is a read path
  and is left for a later increment.
- **Numbering:** leads continue at **W321**; kernel notes at **K90**. The sweep listed W321–W410 and K90–K112;
  capturing found no lead outside them.
- **Source:** iproute2 **v7.2.0** line numbers (`f_flower.c` unless named), read with `git show`; kernel behaviour from
  the corpus (kernel 7.3.1) and linux **v7.4-rc4**'s `net/sched/cls_flower.c`.
- **Live diff (24L):** on the workbench, tc 7.2.0 and gotc matched on 252 of 265 rows (the 262 tcflowerwrite rows,
  tcfwrite ec-116 and the two tdc flower rows); the other 13 are gotc's refusals by name. tc matched the corpus on every row, so each kernel
  answer K90–K112 cite recurred on a second boot, and the crash rows crashed again.
- **HEAD check (24B, 2026-12-02):** iproute2's GitHub mirror at main `d7e038f99479` (`gh api …/compare/v7.2.0...main`:
  98 commits, v7.3.0 among them), with `gh api "repos/iproute2/iproute2/commits?path=<file>&since=2026-08-17"` for
  each file cited here.
  - **No commit after v7.2.0:** `tc/f_flower.c`, `tc/tc_util.c` and `man/man8/tc-flower.8`. Every lead in f_flower.c
    is open at HEAD.
  - **lib/ll_addr.c, 5faf18f672c1 (2026-08-23, in v7.3.0):** seven groups and trailing junk are refused (W374). A
    short MAC still writes only the bytes it parses and returns their count, which flower still ignores, so W370
    stands. arg is no longer written, so W406's MAC `:` NULs are gone at HEAD.
  - **lib/utils.c:** 552d9842b1f4 (resolve_address's cache), e11870d5b941 (a realloc leak) and fde561a2a135
    (getcmdline frees its buffer on a missing continuation line). get_prefix, get_addr, the get_u* parsers and
    get_u64's errno test are unchanged, so W363, W397 and W403 stand.
  - **tc/tc_filter.c, d7ea8edfd9d5 (2026-11-30):** `filter show … help` now returns after the usage. The modify path
    and the statics are unchanged, so W342 and W343 stand.
  - **lib/libnetlink.c:** the receive path and opening seq changed, and cf4eec518462 zeroes addattr_l's alignment
    padding. Its bound check is unchanged, so W341 stands.
  - **Kernel:** torvalds/linux at `d06ce6f1eb5e` (2026-12-03) has no commit after v7.4-rc4 in `cls_flower.c`,
    `cls_api.c`, `act_api.c`, `pkt_cls.h` or the flow dissector, so K90–K112 stand.
  - **Increment 23's record:** its m_action.c fix (W182) was seen as c4d6334c55aa; main has since been rewritten and
    carries it as 55c024f3475a. [iproute2-tc-action-write.md](iproute2-tc-action-write.md) now says so.
- **Notation:** **F4** is `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower`, and **F[p]** the same with
  `protocol p`. **(R)** marks a lead where tc reads or writes memory it doesn't own, crashes, or relies on UB: gotc
  refuses those by name.
- **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/tcflowerwrite/` (262 rows), kernel 7.3.1, tc 7.2.0. "ec-N" and "ng-N" in
  this doc are its rows.
  - The 174 ec rows are sent and accepted (rc 0).
  - Of the 88 ng rows, 23 are kernel refusals (rc 2) and 47 are tc's own -1 (rc 1, nothing sent). ng-087 is the
    `-force` batch whose line 1 fails and whose line 2 is sent. 12 rows exit(-1) (rc 255), 3 are fortify aborts
    (rc 134) and 2 are segfaults (rc 139).
  - **Two batches on one boot** agree on every row's rc, stdout, stderr and readback, and on every request byte for
    byte (seq and pid zeroed), apart from W370's stack bytes. ec-066 (`dst_mac aa`) read `aa:3d:ff:7f:00:00` and
    `aa:47:fc:7f:00:00`; ec-068 (`arp_sha aa`) differed the same way. The route dump pcaps differ only in seq, pid
    and the actions' install and lastuse times.
  - **W406 recapture:** in the first capture, ec-171–ec-173's line 2 copied 32 bytes that ended before line 1's
    NULs. `simple`'s DEF_DATA is x, the NUL makeargs writes over getline's `\n`, getline's own NUL, and then 29 bytes
    of line 1, while flower's keys sit past byte 64. Line 2 now starts with spaces, which move sdata's word over the
    keys. ec-171–ec-173 were rewritten and ec-174 (ip_flags and enc_flags) was added. Those four rows were captured
    twice on a second boot (identical) and replace the first capture's three. `TestTcFlowerWriteSpace` checks that
    each window covers its line's NULs.
- **What the trial batches changed (corrected here, not silently re-pinned):**
  - **W383, W385, W386** are fortify aborts (`*** buffer overflow detected ***: terminated`, rc 134), not stack smashes
    or SIGSEGV. At 4091 and 4092 bytes geneve does not overflow: tc sends the option and the kernel refuses it with
    `Attribute failed policy validation` (ERANGE).
  - **W341:** the key past 16384 is dropped as predicted, but the request is not sent: parse_done's addattr32s fail
    after it and return -1 (rc 1).
  - **W342:** `replace` with no protocol defaults to protocol all, so a `dst_ip` key is `Illegal "dst_ip"`. Without a
    key, the kernel's `Protocol mismatch for filter with specified priority.` is reached (K110).
  - **W392:** the user mask's version must be `0xff`. `ff` is not base 0, so it is tc's `Illegal`, not the kernel's
    mismatch.
  - **K98:** tc refuses the mix of the old and new MPLS forms first (`Can't set "mpls" if "mpls_label", …`), so the
    kernel's EBADMSG can't be reached through tc.
- **gotc (24W):** every lead is copied, x86 behaviour included, apart from the (R) leads, which gotc refuses by name
  (`gotc: not implemented: …`, rc 255, nothing sent):
  - **W370 and W372** once the parse succeeds, since tc would then send the stack bytes or the undefined shift;
  - **W383–W387** at the point where tc aborts, segfaults or writes past its 4096-byte buffer (W395's dead copy is
    refused with W384);
  - **W397**'s all-ones SEID only after a failed batch line: gotc does not track which earlier calls leave ERANGE in
    errno, so it refuses where tc's answer depends on it. Outside a batch, and after lines that succeeded, the SEID is
    sent.

## Contents

- [Summary](#summary)
- [Lead entries](#lead-entries)
- [K90–K112. Kernel notes](#k90k112-kernel-notes)
- [Bug-class candidates](#bug-class-candidates)

## Summary

| lead | where (v7.2.0) | what the capture shows | rows | status | gotc |
|---|---|---|---|---|---|
| W321 | :1706 vs :1977 | `i`, `ip` and `ip_` select ip_flags, not ip_proto: `F4 ip tcp` is `Illegal "ip_flags"`, rc 1 | ng-001 | confirmed | copied (24W) |
| W322 | :1727 | `skip` and `skip_` select skip_hw (skip_sw needs `skip_s`): SKIP_HW is sent silently and the readback shows skip_hw | ec-098 | confirmed | copied (24W) |
| W323 | :2046 vs :2056 | `t` and `tc` select tcp_flags: `ip_proto icmp t 8` sends TCP_FLAGS 0x8, which the kernel drops outside TCP (K97), so the filter matches all ICMP | ec-116 | confirmed | copied (24W) |
| W324 | :2082 vs :2275 | `a` selects arp_tip, not action: `F4 a drop` is `Illegal "arp_tip"`; under protocol arp it is get_prefix's `Error: inet prefix is expected rather than "drop".`, exit(1) | ng-002, ng-003 | confirmed | copied (24W) |
| W325 | :1957 | `d` and `dst` select dst_mac: `F4 dst 10.0.0.1` is the dotted MAC 0a:00:00:01 plus two stack bytes (W370; both runs read 00:00) | ec-069 | confirmed | copied (24W) |
| W326 | :1676… | other prefix winners: `c` classid, `co` code, `ct` ct_state, `v` verbose, `e` enc_dst_ip, `g` geneve_opts; each is sent as that key | ec-099, ec-100, ec-101, ec-102, ec-103, ec-117 | confirmed | copied (24W) |
| W327 | :1716,1764,2072… | ten keywords are strcmp, the rest matches(): `num_of_vlan 1` and `ct_labels 1` are `What is`, the usage, rc 1 | ng-004, ng-005 | confirmed | copied (24W) |
| W328 | :434-467 | ip_proto mixes names and hex: `t` is tcp, `a` is 0x0a and `e` 0x0e (hex digits), while esp and ah are exact (`es` is `Illegal "ip_proto"`) | ec-113, ec-114, ec-115, ng-006 | confirmed | copied (24W) |
| W329 | :464 | `ip_proto 17` is 0x17 (23), not UDP, so `dst_port 53` after it is `Illegal "dst_port"` | ng-007 | confirmed | copied (24W) |
| W330 | :826-841 | `dst_port 80` before ip_proto is a bare `Illegal "dst_port"`; a range is checked for min ≥ max first (`5-1` and `5-5` print `max value should be greater than min value`) | ng-008, ng-009, ng-046 | confirmed | copied (24W) |
| W331 | :668-679 | `type 8` before `ip_proto icmp` is a bare `Illegal "icmp type"` | ng-010 | confirmed | copied (24W) |
| W332 | :526-550 | `dst_ip` under protocol all and `arp_tip` under ip are a bare `Illegal "dst_ip"` / `Illegal "arp_tip"`, while ip_proto explains itself | ng-011, ng-012 | confirmed | copied (24W) |
| W333 | :473 | `ip_proto tcp` under protocol arp prints `Illegal "eth_type" for ip proto` (an attribute, not `protocol`) and then `Illegal "ip_proto"` | ng-013 | confirmed | copied (24W) |
| W334 | :1764 vs :1777 | `vlan_id 5 num_of_vlans 1` is refused (`Can't set "vlan_id" if ethertype isn't 802.1Q or 802.1AD and num_of_vlans is 0`); the reverse order is accepted (K109) | ec-076, ng-014 | confirmed | copied (24W) |
| W335 | :192 vs :1777 | vlan_ethtype tests the moving eth_type: under 802.1q a second `vlan_ethtype` is refused, since the first moved eth_type to ip | ng-015 | confirmed | copied (24W) |
| W336 | :2148-2168 | ppp_proto must come before every L3 key: `ppp_proto ip ip_proto tcp` is accepted, `ip_proto tcp ppp_proto ip` is W333's two lines | ec-089, ng-016 | confirmed | copied (24W) |
| W337 | :1597-1622 | cfm under another protocol prints `Can't set attribute if ethertype isn't CFM`, naming no attribute | ng-017 | confirmed | copied (24W) |
| W338 | :2289 | `police` is `What is "police"?` and the usage, rc 1: flower has no police | ng-018 | confirmed | copied (24W) |
| W339 | :2277; m_action.c | keys after `action` are action kinds: `action drop ip_proto tcp` is `Bad action type ip_proto` and gact's usage, rc 255 | ng-019 | confirmed | copied (24W) |
| W340 | :2299-2328 | emission order: the loop's attributes, then FLAGS always, KEY_FLAGS and its mask only for a non-zero mask, ENC_FLAGS, ETH_TYPE last unless protocol all (ec-109: IPV4_DST, its mask, FLAGS, KEY_FLAGS, its mask, ETH_TYPE; ec-108 under all: FLAGS alone); TCA_OPTIONS is type 2 with no NLA_F_NESTED | ec-108, ec-109 | confirmed | copied (24W) |
| W341 | loop; :2299-2328 | the loop ignores addattr's result, so a key past 16384 prints `addattr_l ERROR` and is dropped. *Corrected:* the request is then not sent: parse_done's addattr32s fail too and return -1, rc 1 | ng-020 | confirmed, corrected | copied (24W) |
| W342 | tc_filter.c:70-82; :2324 | `filter change … handle 1 flower dst_ip …` with no protocol sends ETH_TYPE 0: the kernel keeps protocol ip and stores `eth_type 0000`, so the filter never matches. *Corrected:* `replace` never reaches the kernel with a key (replace defaults to protocol all, so `dst_ip` is `Illegal "dst_ip"`); without a key it is `Protocol mismatch for filter with specified priority.` (K110) | ec-169, ng-021 | confirmed, corrected | copied (24W) |
| W343 | tc_filter.c:239-245,310-352 | get and show leave tc_filter.c's statics set: in a batch, line 2's `filter show` drops the `parent ffff:` a fresh show prints | ec-170 | confirmed | copied (24W) |
| W344 | :1759-1763 | `indev nosuch` is not checked by tc: `Error: Network device not found.`, rc 2 (K111) | ng-022 | confirmed | copied (24W) |
| W345 | :1693-1701 | hw_tc is strtoul into a __u32: `4294967297` wraps to 1 (readback hw_tc 1); 4294967295 and 17 are `TC index exceeds max range` | ec-096, ng-023, ng-024 | confirmed | copied (24W) |
| W346 | whole loop | no duparg: each repeat is appended and the kernel keeps the last (`ip_proto tcp dst_port 80 ip_proto udp` matches all UDP; `classid 1:1 hw_tc 2` keeps hw_tc 2) | ec-104, ec-105, ec-106 | confirmed | copied (24W) |
| W347 | :2275 | `action drop … action pass` sends two ACT nests; the readback has only pass | ec-107 | confirmed | copied (24W) |
| W348 | :1475-1587 | `mpls lse … mpls lse …` and `depth 1 depth 2` send both; the kernel keeps the last | ec-082, ec-083 | confirmed | copied (24W) |
| W349 | :1589-1638 | `cfm mdl 3 cfm op 1` sends two CFM nests; only op survives | ec-086 | confirmed | copied (24W) |
| W350 | :2229-2263 | `geneve_opts … vxlan_opts 5` sends two ENC_OPTS pairs; the readback shows only vxlan | ec-158 | confirmed | copied (24W) |
| W351 | :1727 | `skip_sw skip_hw` is FLAGS 3: EINVAL with no extack (K107) | ng-025 | confirmed | copied (24W) |
| W352 | :230-261,2303 | ip_flags ORs across repeats (`frag` then `firstfrag` is frag/firstfrag); within one value the last wins (`frag/nofrag` is nofrag) | ec-141, ec-142 | confirmed | copied (24W) |
| W353 | :2046 | tcp_flags with no ip_proto, or under udp, is sent and dropped by the kernel (K97) | ec-125, ec-126 | confirmed | copied (24W) |
| W354 | :1986-2005 | ip_tos under protocol all and ip_ttl under arp are sent and dropped (K97) | ec-130, ec-131 | confirmed | copied (24W) |
| W355 | :2112-2131 | arp_sha and arp_tha are not checked for ARP: under ip they are sent and dropped | ec-091 | confirmed | copied (24W) |
| W356 | :1562,1589,230,395 | empty values are accepted and match everything: `mpls action drop`, `cfm action drop`, `ip_flags /`, `ip_flags ''` and `ct_state ''` | ec-081, ec-085, ec-143, ec-144, ec-153 | confirmed | copied (24W) |
| W357 | usage :118 | the NOTE says only CLASSID and IP-PROTO are hex; spi, tcp_flags, the geneve, gtp and pfcp fields and the tos mask are hex too, and several keys are base 0 (W358, W359, W361, W377) | ng-031 | confirmed | copied (24W) |
| W358 | :904-913 | tos and ttl are base 10 then base 16, with a hex mask: `ip_tos 16/16` is 16/0x16, `1a` is 26 and `ip_ttl 010` is 10 | ec-127, ec-128 | confirmed | copied (24W) |
| W359 | :816-852 | ports are base 10, masked ports base 0: `010` is 10, `010/0xffff` is 8, `0x50` is refused and `0x50/0xffff` is 80 | ec-132, ec-133, ec-134, ng-045 | confirmed | copied (24W) |
| W360 | :784-821 | `dst_port 80/0xff00-90` sends 80/0xff00 and drops `-90` silently | ec-135 | confirmed | copied (24W) |
| W361 | :199; utils.c | vlan_ethtype, cvlan_ethtype and ppp_proto numbers are base 0: `0x800` and `2048` are ip, `800` is 0x320, `88a8` is invarg, rc 255 | ec-072, ec-073, ec-074, ec-088, ng-032 | confirmed | copied (24W) |
| W362 | usage :64 | the usage says `ppp_proto ipv4`; tc knows only `ip`: invarg, rc 255 | ng-033 | confirmed | copied (24W) |
| W363 | utils.c:490 | `dst_ip 010.0.0.1` is 8.0.0.1; `10.1` is 10.1.0.0 | ec-136, ec-137 | confirmed | copied (24W) |
| W364 | :1716 | `l2_miss 2` passes tc: ERANGE with no extack (policy max 1) | ng-034 | confirmed | copied (24W) |
| W365 | :1606 | `cfm mdl 8` passes tc: `Error: integer out of range.` (K99) | ng-035 | confirmed | copied (24W) |
| W366 | :681-699 | `ip_proto udp spi 1` passes tc: `Error: Protocol must be either ESP or AH.` (K95) | ng-036 | confirmed | copied (24W) |
| W367 | :1490 | `mpls lse depth 8` passes tc: `Error: Invalid MPLS depth.` (K98) | ng-037 | confirmed | copied (24W) |
| W368 | :496-514 | `dst_ip any` sends a 0-byte IPV4_DST and mask, and `enc_dst_ip any` a 0-byte ENC_IPV6_DST: both ERANGE with no extack (K92) | ng-038, ng-039 | confirmed | copied (24W) |
| W369 | :572-715,933-952 | an icmp mask is base 10 (`type 8/0xff` is refused); `arp_op 3` is refused; l2tpv3_sid and enc_key_id are base 10; enc_dst_port has no mask form | ng-040, ng-041, ng-042, ng-043, ng-044 | confirmed | copied (24W) |
| W370 | :140-149; ll_addr.c:79 | **(R)** the returned length is not checked: `dst_mac aa` sends `aa` and five stack bytes (`aa:3d:ff:7f:00:00` and `aa:47:fc:7f:00:00` in two runs); `dst_mac 1.2.3.4` sends 4 bytes and 2 stack bytes; arp_sha likewise. Still present at HEAD | ec-066, ec-067, ec-068 | confirmed (stack bytes differ between runs) | refused by name (24W) |
| W371 | :151-170 | a short MAC mask reuses the key's buffer: `00:11:22:33:44:55/ff` is ff:11:22:33:44:55 | ec-061 | confirmed | copied (24W) |
| W372 | :154-161 | **(R)** `/49`–`/64` are defined but wrong (`/49` is 7f:ff:ff:ff:ff:ff, `/64` 00:00:ff:ff:ff:ff); `/0` and `/65` are UB shifts, which x86 sends as 00:00:ff:ff:ff:ff and 80:00:00:00:00:00 | ec-057, ec-058, ec-059, ec-060 | confirmed | refused by name for /0 and /65+; /49–/64 copied (24W) |
| W373 | :154,163 | `/0x30` fails base 10 and becomes a 1-byte mask (30:11:22:33:44:55); `/255.255.255.0` a 4-byte mask plus the key's tail (ff:ff:ff:00:44:55) | ec-062, ec-063 | confirmed | copied (24W) |
| W374 | ll_addr.c:61-83 | seven groups and `…55junk` are accepted at v7.2.0, sent as the first six bytes (refused at HEAD, 5faf18f672c1) | ec-064, ec-065 | confirmed | copied (24W) |
| W375 | :199-200,193 | `vlan_ethtype bogus` is invarg, rc 255; cvlan_ethtype's message names vlan_ethtype | ng-059, ng-060 | confirmed | copied (24W) |
| W376 | :136-204 | merged into W335 (eth_type against tc_proto) and W370 (the dotted MAC behind W325); no row of its own | — | merged | copied (24W) |
| W377 | :264-308 | ct_zone and ct_mark are base 0: `ct_zone 010` is 8, `ct_mark 0x10/010` is 16/0x8 | ec-147 | confirmed | copied (24W) |
| W378 | :352-358 | a mask that is too long prints `argument "01" is wrong: 2 Max allowed size 32`, naming the key and its length | ng-062, ng-063 | confirmed | copied (24W) |
| W379 | :362-367 | `ct_label zz` is invarg (`labels must be a hex string`, then a blank line from the embedded `\n`), rc 255; `Illegal "ct_label"` can't be reached | ng-064 | confirmed | copied (24W) |
| W380 | :361-363 | odd ct_label lengths: `123` sends 1 byte (0x12); `1` sends 0 bytes with a 16-byte ff mask, so the filter matches label 0 | ec-149, ec-150 | confirmed | copied (24W) |
| W381 | :365-373 | `ct_label 01/` sends a 0-byte mask, which the kernel zero-fills: the readback shows no label, so the filter matches every label | ec-151 | confirmed | copied (24W) |
| W382 | :395-421 | `ct_state +trk-trk` is +trk (a `-` never clears a `+`); tc checks no combination (K94) | ec-152 | confirmed | copied (24W) |
| W383 | :1271-1299 | **(R)** geneve's bound checks `key_len+strlen` while 9+len bytes are written. *Corrected:* a 4096-byte option is a fortify abort (`*** buffer overflow detected ***: terminated`, rc 134), not a stack smash; at 4091 and 4092 tc does not overflow, and the kernel refuses with `Attribute failed policy validation` | ng-072, ng-073, ng-074 | confirmed, corrected | refused by name (24W) |
| W384 | :1332-1455 | **(R)** vxlan, erspan, gtp and pfcp check `strlen > 4096`, so exactly 4096 passes and strcpy writes 4097 bytes: the 4096-byte vxlan option is sent, rc 0, with no abort (a silent one-byte overflow); 4095 is sent too | ec-161, ec-162 | confirmed | refused by name (24W) |
| W385 | :1376-1378 | **(R)** `erspan_opts 1` (no `:` or `/`): NULL minus str as a memcpy length. *Corrected:* a fortify abort, rc 134, not SIGSEGV | ng-070 | confirmed, corrected | refused by name (24W) |
| W386 | :1377-1382 | **(R)** erspan's memcpy into mask[4096] runs before the length check: a fortify abort, rc 134 | ng-071 | confirmed | refused by name (24W) |
| W387 | :1129-1161 | **(R)** `gtp_opts 1` and `1:2/ff`: strlen(NULL), SIGSEGV, rc 139; `gtp_opts 1:2:3` drops the 3 silently | ec-165, ng-075, ng-076 | confirmed | refused by name; the dropped third field copied (24W) |
| W388 | :997-1006 | geneve DATA drops an odd nibble silently (`008800220` is 00880022); 3 bytes is the kernel's `…data is less than 4 bytes long.` | ec-156, ng-065 | confirmed | copied (24W) |
| W389 | :960,1307 | geneve's ENC_OPTS and option nests lack NLA_F_NESTED (0x54, 0x1), which vxlan, erspan, gtp and pfcp set (vxlan: 0x8054, 0x8002); the kernel accepts both | ec-155 | confirmed | copied (24W) |
| W390 | :1236-1299 | the geneve mask is never checked: a 4-field mask is `Unknown "geneve_opts" type`, then `Illegal "geneve_opts"` | ng-066 | confirmed | copied (24W) |
| W391 | :1109 | `erspan_opts 1:2:3:4:5` prints `Unknown "geneve_opts" type` (a copy-paste), then `Illegal "erspan_opts"` | ng-067 | confirmed | copied (24W) |
| W392 | :1376-1379 | erspan's default mask copies the key's version; a user mask with version 0xff is `Error: Tunnel key erspan option ver is incorrect.` *Corrected:* the mask must be `0xff`, since `ff` is not base 0 | ng-068 | confirmed, corrected | copied (24W) |
| W393 | :1062-1101 | erspan fields are base 0 and unchecked: `2:0:2:64` is stored as dir 0 and hwid 0 under mask 1 and 63; `3:1:0:0` is `ver is incorrect` (K102) | ec-164, ng-069 | confirmed | copied (24W) |
| W394 | :1033 | `vxlan_opts 0x10000` is sent; the kernel ANDs it with 0x0048ffff and stores 0 (K101) | ec-160 | confirmed | copied (24W) |
| W395 | :1339-1344 | vxlan's `key[]` copy is dead code, though still an overflow site (W384); no row, source only | — | confirmed (source) | refused by name with W384 (24W) |
| W396 | :1138-1150 | gtp fields are hex with no range check: `gtp_opts ff:ff` stores QFI 0xff, past its 6 bits | ec-166 | confirmed | copied (24W) |
| W397 | :1199; utils.c:319-338 | pfcp `1:-1` gives seid 0xffffffffffffffff (strtoull wraps). get_u64 checks a stale errno: after a batch line that left ERANGE (`hw_tc 99999999999999999999`), `pfcp_opts 1:1`'s default mask is `Illegal "pfcp_opts"` | ec-167, ng-088 | confirmed | refused by name after a failed batch line; otherwise copied (24W) |
| W398 | :1452; cls_flower.c:1511 | `pfcp_opts 1` leaves seid all-ones under a full mask in the kernel (K104); a stray `;;` at :1195 | ec-168 | confirmed | copied (24W) |
| W399 | :1549-1551 | `mpls lse label 5` is missarg `"depth" is required`, rc 255; the return after it is dead | ng-077 | confirmed | copied (24W) |
| W400 | :1488-1532 | inside lse, `t` is tc, `l` label, `d` depth and `b` bos: `t 64` is `Illegal "tc"` | ng-078 | confirmed | copied (24W) |
| W401 | :1492-1538 | the messages lack mpls context (`Illegal "tc"`); `mpls lse depth` at the end of the line is NEXT_ARG, rc 255 | ng-079 | confirmed | copied (24W) |
| W402 | :113 | the usage `CFM := { mdl LEVEL \| op OPCODE }` reads as one-of, but both are taken (`cfm mdl 7 op 255`); a bare `cfm` is NEXT_ARG, rc 255 | ng-080 | confirmed | copied (24W) |
| W403 | :487; utils.c:788 | `dst_ip 1.2.3.400` is get_prefix's `Error: inet prefix is expected rather than "1.2.3.400".`, exit(1), which ends a `-force` batch; `Illegal "dst_ip"` can't be reached | ng-081 | confirmed | copied (24W) |
| W404 | :491-494 | `Illegal "eth_type" for ip address` is dead: a v4 address under ipv6 is get_prefix's `inet6 prefix is expected` first | ng-082 | confirmed | copied (24W) |
| W405 | :1762,200,2158,358-367,1550 | the exits: get_prefix's exit(1) and invarg's exit(-1) end a `-force` batch (rc 1, rc 255); a -1 return carries on to line 2, which is sent | ng-085, ng-086, ng-087 | confirmed | copied (24W) |
| W406 | :788,272,302,346,1265,1331…,230; ll_addr.c:65 | NULs left in argv persist in a batch line: the port `-`, the `/` of ct_zone, ct_mark, ct_label, vxlan and the flags, geneve's `,` and the MAC `:`; each shows in line 2's 32-byte DEF_DATA (at HEAD the MAC `:` NULs are gone, 5faf18f672c1) | ec-171, ec-172, ec-173, ec-174 | confirmed | copied (24W) |
| W407 | :65-111 | the usage's metavariables do not match (`MASKED-LLADDR` used, `MASKED_LLADDR` defined; about 15 never defined); `FILTERID := X:Y:Z` is u32's | — | confirmed (source) | copied (24W) |
| W408 | :50-120 | the usage omits hw_tc, flowid, port `MIN-MAX` and `PORT/MASK` and the ip_flags values, shows required values as optional, and keeps the stale "one mask per prio" (05cd271fd61a) | — | confirmed (source) | copied (24W) |
| W409 | tc-flower.8 | the man page omits num_of_vlans, ct_*, spi, esp and ah, calls ip_tos, vlan_ethtype and ppp_proto hex, and repeats the stale NOTE | — | confirmed (source) | — (man page) |
| W410 | :448-462,850,1156,1670 | other dead branches (repeated eth_type checks, `mask_type < 0`, gtp's default arm); `ip_flags no` and `ip_flags tuncsum` are a bare `Illegal "ip_flags"` | ng-083, ng-084 | confirmed | copied (24W) |

## Lead entries

One entry per lead, generated from the summary table and the tcflowerwrite rows it names: **Trigger and outcome** is
each pinning row's exact command (a batch's lines after `with b.txt:`), tc's rc, the first lines of its stderr,
and what became of the request (from the row's classification). Where and what are as in the summary; the status
includes 24W's replay and 24B's HEAD check.

### The option loop and dispatch: W321–W345

- **W321** (:1706 vs :1977): `i`, `ip` and `ip_` select ip_flags, not ip_proto: `F4 ip tcp` is `Illegal "ip_flags"`, rc 1
  - **Trigger and outcome:**
    - ng-001: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip tcp` → rc 1; stderr `Illegal "ip_flags"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W322** (:1727): `skip` and `skip_` select skip_hw (skip_sw needs `skip_s`): SKIP_HW is sent silently and the readback shows skip_hw
  - **Trigger and outcome:**
    - ec-098: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower skip action drop` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W323** (:2046 vs :2056): `t` and `tc` select tcp_flags: `ip_proto icmp t 8` sends TCP_FLAGS 0x8, which the kernel drops outside TCP (K97), so the filter matches all ICMP
  - **Trigger and outcome:**
    - ec-116: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto icmp t 8` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W324** (:2082 vs :2275): `a` selects arp_tip, not action: `F4 a drop` is `Illegal "arp_tip"`; under protocol arp it is get_prefix's `Error: inet prefix is expected rather than "drop".`, exit(1)
  - **Trigger and outcome:**
    - ng-002: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower a drop` → rc 1; stderr `Illegal "arp_tip"` (tc fails it after the device lookup)
    - ng-003: `tc filter add dev d0 ingress pref 1 protocol arp handle 1 flower a drop` → rc 1; stderr `Error: inet prefix is expected rather than "drop".` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W325** (:1957): `d` and `dst` select dst_mac: `F4 dst 10.0.0.1` is the dotted MAC 0a:00:00:01 plus two stack bytes (W370; both runs read 00:00)
  - **Trigger and outcome:**
    - ec-069: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst 10.0.0.1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W326** (:1676…): other prefix winners: `c` classid, `co` code, `ct` ct_state, `v` verbose, `e` enc_dst_ip, `g` geneve_opts; each is sent as that key
  - **Trigger and outcome:**
    - ec-099: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower c 1:1` → rc 0; stderr empty (sent and accepted)
    - ec-100: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower v` → rc 0; stderr empty (sent and accepted)
    - ec-101: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower e 10.0.0.1` → rc 0; stderr empty (sent and accepted)
    - ec-102: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower g 0102:80:00880022` → rc 0; stderr empty (sent and accepted)
    - also ec-103, ec-117
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W327** (:1716,1764,2072…): ten keywords are strcmp, the rest matches(): `num_of_vlan 1` and `ct_labels 1` are `What is`, the usage, rc 1
  - **Trigger and outcome:**
    - ng-004: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower num_of_vlan 1` → rc 1; stderr `What is "num_of_vlan"?`; `Usage: ... flower\t[ MATCH-LIST ] [ verbose ]`; `\t\t\t[ skip_sw | skip_hw ]` (tc fails it after the device lookup)
    - ng-005: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ct_labels 1` → rc 1; stderr `What is "ct_labels"?`; `Usage: ... flower\t[ MATCH-LIST ] [ verbose ]`; `\t\t\t[ skip_sw | skip_hw ]` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W328** (:434-467): ip_proto mixes names and hex: `t` is tcp, `a` is 0x0a and `e` 0x0e (hex digits), while esp and ah are exact (`es` is `Illegal "ip_proto"`)
  - **Trigger and outcome:**
    - ec-113: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto t dst_port 80` → rc 0; stderr empty (sent and accepted)
    - ec-114: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto a` → rc 0; stderr empty (sent and accepted)
    - ec-115: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto e` → rc 0; stderr empty (sent and accepted)
    - ng-006: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto es` → rc 1; stderr `Illegal "ip_proto"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W329** (:464): `ip_proto 17` is 0x17 (23), not UDP, so `dst_port 53` after it is `Illegal "dst_port"`
  - **Trigger and outcome:**
    - ng-007: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto 17 dst_port 53` → rc 1; stderr `Illegal "dst_port"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W330** (:826-841): `dst_port 80` before ip_proto is a bare `Illegal "dst_port"`; a range is checked for min ≥ max first (`5-1` and `5-5` print `max value should be greater than min value`)
  - **Trigger and outcome:**
    - ng-008: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_port 80 ip_proto tcp` → rc 1; stderr `Illegal "dst_port"` (tc fails it after the device lookup)
    - ng-009: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_port 5-1` → rc 1; stderr `max value should be greater than min value`; `Illegal "dst_port"` (tc fails it after the device lookup)
    - ng-046: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto tcp dst_port 5-5` → rc 1; stderr `max value should be greater than min value`; `Illegal "dst_port"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W331** (:668-679): `type 8` before `ip_proto icmp` is a bare `Illegal "icmp type"`
  - **Trigger and outcome:**
    - ng-010: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower type 8 ip_proto icmp` → rc 1; stderr `Illegal "icmp type"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W332** (:526-550): `dst_ip` under protocol all and `arp_tip` under ip are a bare `Illegal "dst_ip"` / `Illegal "arp_tip"`, while ip_proto explains itself
  - **Trigger and outcome:**
    - ng-011: `tc filter add dev d0 ingress pref 1 protocol all handle 1 flower dst_ip 10.0.0.1` → rc 1; stderr `Illegal "dst_ip"` (tc fails it after the device lookup)
    - ng-012: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower arp_tip 10.0.0.1` → rc 1; stderr `Illegal "arp_tip"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W333** (:473): `ip_proto tcp` under protocol arp prints `Illegal "eth_type" for ip proto` (an attribute, not `protocol`) and then `Illegal "ip_proto"`
  - **Trigger and outcome:**
    - ng-013: `tc filter add dev d0 ingress pref 1 handle 1 flower ip_proto tcp` → rc 1; stderr `Illegal "eth_type" for ip proto`; `Illegal "ip_proto"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W334** (:1764 vs :1777): `vlan_id 5 num_of_vlans 1` is refused (`Can't set "vlan_id" if ethertype isn't 802.1Q or 802.1AD and num_of_vlans is 0`); the reverse order is accepted (K109)
  - **Trigger and outcome:**
    - ec-076: `tc filter add dev d0 ingress pref 1 protocol 802.1q handle 1 flower num_of_vlans 1 vlan_id 5` → rc 0; stderr empty (sent and accepted)
    - ng-014: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower vlan_id 5 num_of_vlans 1` → rc 1; stderr `Can't set "vlan_id" if ethertype isn't 802.1Q or 802.1AD and num_of_vlans is 0` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W335** (:192 vs :1777): vlan_ethtype tests the moving eth_type: under 802.1q a second `vlan_ethtype` is refused, since the first moved eth_type to ip
  - **Trigger and outcome:**
    - ng-015: `tc filter add dev d0 ingress pref 1 protocol 802.1q handle 1 flower vlan_ethtype ip vlan_ethtype ipv6` → rc 1; stderr `Can't set "vlan_ethtype" if ethertype isn't 802.1Q or 802.1AD and num_of_vlans is 0` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W336** (:2148-2168): ppp_proto must come before every L3 key: `ppp_proto ip ip_proto tcp` is accepted, `ip_proto tcp ppp_proto ip` is W333's two lines
  - **Trigger and outcome:**
    - ec-089: `tc filter add dev d0 ingress pref 1 protocol ppp_ses handle 1 flower ppp_proto ip ip_proto tcp` → rc 0; stderr empty (sent and accepted)
    - ng-016: `tc filter add dev d0 ingress pref 1 protocol ppp_ses handle 1 flower ip_proto tcp ppp_proto ip` → rc 1; stderr `Illegal "eth_type" for ip proto`; `Illegal "ip_proto"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W337** (:1597-1622): cfm under another protocol prints `Can't set attribute if ethertype isn't CFM`, naming no attribute
  - **Trigger and outcome:**
    - ng-017: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower cfm mdl 1` → rc 1; stderr `Can't set attribute if ethertype isn't CFM` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W338** (:2289): `police` is `What is "police"?` and the usage, rc 1: flower has no police
  - **Trigger and outcome:**
    - ng-018: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower police rate 1mbit burst 10k` → rc 1; stderr `What is "police"?`; `Usage: ... flower\t[ MATCH-LIST ] [ verbose ]`; `\t\t\t[ skip_sw | skip_hw ]` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W339** (:2277; m_action.c): keys after `action` are action kinds: `action drop ip_proto tcp` is `Bad action type ip_proto` and gact's usage, rc 255
  - **Trigger and outcome:**
    - ng-019: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower action drop ip_proto tcp` → rc 255; stderr `Bad action type ip_proto`; `Usage: ... gact <ACTION> [RAND] [INDEX]`; `Where: \tACTION := reclassify | drop | continue | pass | pipe |` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W340** (:2299-2328): emission order: the loop's attributes, then FLAGS always, KEY_FLAGS and its mask only for a non-zero mask, ENC_FLAGS, ETH_TYPE last unless protocol all (ec-109: IPV4_DST, its mask, FLAGS, KEY_FLAGS, its mask, ETH_TYPE; ec-108 under all: FLAGS alone); TCA_OPTIONS is type 2 with no NLA_F_NESTED
  - **Trigger and outcome:**
    - ec-108: `tc filter add dev d0 ingress pref 1 protocol all handle 1 flower skip_hw` → rc 0; stderr empty (sent and accepted)
    - ec-109: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_flags frag dst_ip 10.0.0.1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W341** (loop; :2299-2328): the loop ignores addattr's result, so a key past 16384 prints `addattr_l ERROR` and is dropped. *Corrected:* the request is then not sent: parse_done's addattr32s fail too and return -1, rc 1
  - **Trigger and outcome:**
    - ng-020: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower action pedit ex munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offs … (9711 bytes)` → rc 1; stderr `addattr_l ERROR: message exceeded bound of 16384`; `addattr_l ERROR: message exceeded bound of 16384` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed, corrected.
- **W342** (tc_filter.c:70-82; :2324): `filter change … handle 1 flower dst_ip …` with no protocol sends ETH_TYPE 0: the kernel keeps protocol ip and stores `eth_type 0000`, so the filter never matches. *Corrected:* `replace` never reaches the kernel with a key (replace defaults to protocol all, so `dst_ip` is `Illegal "dst_ip"`); without a key it is `Protocol mismatch for filter with specified priority.` (K110)
  - **Trigger and outcome:**
    - ec-169: `tc filter change dev d0 ingress pref 1 handle 1 flower dst_ip 10.0.0.1 action pass` → rc 0; stderr empty (sent and accepted)
    - ng-021: `tc filter replace dev d0 ingress pref 1 handle 1 flower action pass` → rc 2; stderr `Error: Protocol mismatch for filter with specified priority.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copied (24W).
  - **Status:** confirmed, corrected.
- **W343** (tc_filter.c:239-245,310-352): get and show leave tc_filter.c's statics set: in a batch, line 2's `filter show` drops the `parent ffff:` a fresh show prints
  - **Trigger and outcome:**
    - ec-170: `tc -batch b.txt with b.txt: filter get dev d0 ingress pref 1 protocol ip handle 1 flower / filter show dev d0 ingress` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W344** (:1759-1763): `indev nosuch` is not checked by tc: `Error: Network device not found.`, rc 2 (K111)
  - **Trigger and outcome:**
    - ng-022: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower indev nosuch` → rc 2; stderr `Error: Network device not found.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W345** (:1693-1701): hw_tc is strtoul into a __u32: `4294967297` wraps to 1 (readback hw_tc 1); 4294967295 and 17 are `TC index exceeds max range`
  - **Trigger and outcome:**
    - ec-096: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower hw_tc 4294967297` → rc 0; stderr empty (sent and accepted)
    - ng-023: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower hw_tc 4294967295` → rc 1; stderr `TC index exceeds max range` (tc fails it after the device lookup)
    - ng-024: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower hw_tc 17` → rc 1; stderr `TC index exceeds max range` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.

### Duplicates and keys the kernel ignores: W346–W356

- **W346** (whole loop): no duparg: each repeat is appended and the kernel keeps the last (`ip_proto tcp dst_port 80 ip_proto udp` matches all UDP; `classid 1:1 hw_tc 2` keeps hw_tc 2)
  - **Trigger and outcome:**
    - ec-104: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto tcp dst_port 80 ip_proto udp` → rc 0; stderr empty (sent and accepted)
    - ec-105: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower classid 1:1 hw_tc 2` → rc 0; stderr empty (sent and accepted)
    - ec-106: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_ip 10.0.0.1 dst_ip 10.0.0.2` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W347** (:2275): `action drop … action pass` sends two ACT nests; the readback has only pass
  - **Trigger and outcome:**
    - ec-107: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower action drop classid 1:1 action pass` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W348** (:1475-1587): `mpls lse … mpls lse …` and `depth 1 depth 2` send both; the kernel keeps the last
  - **Trigger and outcome:**
    - ec-082: `tc filter add dev d0 ingress pref 1 protocol mpls_uc handle 1 flower mpls lse depth 1 label 100 mpls lse depth 2 label 200` → rc 0; stderr empty (sent and accepted)
    - ec-083: `tc filter add dev d0 ingress pref 1 protocol mpls_uc handle 1 flower mpls lse depth 1 depth 2 label 5` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W349** (:1589-1638): `cfm mdl 3 cfm op 1` sends two CFM nests; only op survives
  - **Trigger and outcome:**
    - ec-086: `tc filter add dev d0 ingress pref 1 protocol cfm handle 1 flower cfm mdl 3 cfm op 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W350** (:2229-2263): `geneve_opts … vxlan_opts 5` sends two ENC_OPTS pairs; the readback shows only vxlan
  - **Trigger and outcome:**
    - ec-158: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower geneve_opts 0102:80:00880022 vxlan_opts 5` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W351** (:1727): `skip_sw skip_hw` is FLAGS 3: EINVAL with no extack (K107)
  - **Trigger and outcome:**
    - ng-025: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower skip_sw skip_hw` → rc 2; stderr `RTNETLINK answers: Invalid argument`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W352** (:230-261,2303): ip_flags ORs across repeats (`frag` then `firstfrag` is frag/firstfrag); within one value the last wins (`frag/nofrag` is nofrag)
  - **Trigger and outcome:**
    - ec-141: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_flags frag ip_flags firstfrag` → rc 0; stderr empty (sent and accepted)
    - ec-142: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_flags frag/nofrag` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W353** (:2046): tcp_flags with no ip_proto, or under udp, is sent and dropped by the kernel (K97)
  - **Trigger and outcome:**
    - ec-125: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower tcp_flags 0x2` → rc 0; stderr empty (sent and accepted)
    - ec-126: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto udp tcp_flags 0x2` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W354** (:1986-2005): ip_tos under protocol all and ip_ttl under arp are sent and dropped (K97)
  - **Trigger and outcome:**
    - ec-130: `tc filter add dev d0 ingress pref 1 protocol all handle 1 flower ip_tos 0x10` → rc 0; stderr empty (sent and accepted)
    - ec-131: `tc filter add dev d0 ingress pref 1 protocol arp handle 1 flower ip_ttl 64` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W355** (:2112-2131): arp_sha and arp_tha are not checked for ARP: under ip they are sent and dropped
  - **Trigger and outcome:**
    - ec-091: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower arp_sha 02:00:00:00:00:01 arp_tha 02:00:00:00:00:02` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W356** (:1562,1589,230,395): empty values are accepted and match everything: `mpls action drop`, `cfm action drop`, `ip_flags /`, `ip_flags ''` and `ct_state ''`
  - **Trigger and outcome:**
    - ec-081: `tc filter add dev d0 ingress pref 1 protocol mpls_uc handle 1 flower mpls action drop` → rc 0; stderr empty (sent and accepted)
    - ec-085: `tc filter add dev d0 ingress pref 1 protocol cfm handle 1 flower cfm action drop` → rc 0; stderr empty (sent and accepted)
    - ec-143: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_flags /` → rc 0; stderr empty (sent and accepted)
    - ec-144: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_flags ''` → rc 0; stderr empty (sent and accepted)
    - also ec-153
  - **gotc:** copied (24W).
  - **Status:** confirmed.

### Bases, wraps and ranges: W357–W369

- **W357** (usage :118): the NOTE says only CLASSID and IP-PROTO are hex; spi, tcp_flags, the geneve, gtp and pfcp fields and the tos mask are hex too, and several keys are base 0 (W358, W359, W361, W377)
  - **Trigger and outcome:**
    - ng-031: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower help` → rc 1; stderr `Usage: ... flower\t[ MATCH-LIST ] [ verbose ]`; `\t\t\t[ skip_sw | skip_hw ]`; `\t\t\t[ action ACTION-SPEC ] [ classid CLASSID ]` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W358** (:904-913): tos and ttl are base 10 then base 16, with a hex mask: `ip_tos 16/16` is 16/0x16, `1a` is 26 and `ip_ttl 010` is 10
  - **Trigger and outcome:**
    - ec-127: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_tos 16/16` → rc 0; stderr empty (sent and accepted)
    - ec-128: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_tos 1a ip_ttl 010` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W359** (:816-852): ports are base 10, masked ports base 0: `010` is 10, `010/0xffff` is 8, `0x50` is refused and `0x50/0xffff` is 80
  - **Trigger and outcome:**
    - ec-132: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto tcp dst_port 010` → rc 0; stderr empty (sent and accepted)
    - ec-133: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto tcp dst_port 010/0xffff` → rc 0; stderr empty (sent and accepted)
    - ec-134: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto tcp dst_port 0x50/0xffff` → rc 0; stderr empty (sent and accepted)
    - ng-045: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto tcp dst_port 0x50` → rc 1; stderr `Illegal "dst_port"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W360** (:784-821): `dst_port 80/0xff00-90` sends 80/0xff00 and drops `-90` silently
  - **Trigger and outcome:**
    - ec-135: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto tcp dst_port 80/0xff00-90` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W361** (:199; utils.c): vlan_ethtype, cvlan_ethtype and ppp_proto numbers are base 0: `0x800` and `2048` are ip, `800` is 0x320, `88a8` is invarg, rc 255
  - **Trigger and outcome:**
    - ec-072: `tc filter add dev d0 ingress pref 1 protocol 802.1q handle 1 flower vlan_ethtype 0x800` → rc 0; stderr empty (sent and accepted)
    - ec-073: `tc filter add dev d0 ingress pref 1 protocol 802.1q handle 1 flower vlan_ethtype 2048` → rc 0; stderr empty (sent and accepted)
    - ec-074: `tc filter add dev d0 ingress pref 1 protocol 802.1q handle 1 flower vlan_ethtype 800` → rc 0; stderr empty (sent and accepted)
    - ec-088: `tc filter add dev d0 ingress pref 1 protocol ppp_ses handle 1 flower ppp_proto 0x21` → rc 0; stderr empty (sent and accepted)
    - also ng-032
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W362** (usage :64): the usage says `ppp_proto ipv4`; tc knows only `ip`: invarg, rc 255
  - **Trigger and outcome:**
    - ng-033: `tc filter add dev d0 ingress pref 1 protocol ppp_ses handle 1 flower ppp_proto ipv4` → rc 255; stderr `Error: argument "ipv4" is wrong: invalid ppp_proto` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W363** (utils.c:490): `dst_ip 010.0.0.1` is 8.0.0.1; `10.1` is 10.1.0.0
  - **Trigger and outcome:**
    - ec-136: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_ip 010.0.0.1` → rc 0; stderr empty (sent and accepted)
    - ec-137: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_ip 10.1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W364** (:1716): `l2_miss 2` passes tc: ERANGE with no extack (policy max 1)
  - **Trigger and outcome:**
    - ng-034: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower l2_miss 2` → rc 2; stderr `RTNETLINK answers: Numerical result out of range`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W365** (:1606): `cfm mdl 8` passes tc: `Error: integer out of range.` (K99)
  - **Trigger and outcome:**
    - ng-035: `tc filter add dev d0 ingress pref 1 protocol cfm handle 1 flower cfm mdl 8` → rc 2; stderr `Error: integer out of range.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W366** (:681-699): `ip_proto udp spi 1` passes tc: `Error: Protocol must be either ESP or AH.` (K95)
  - **Trigger and outcome:**
    - ng-036: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto udp spi 1` → rc 2; stderr `Error: Protocol must be either ESP or AH.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W367** (:1490): `mpls lse depth 8` passes tc: `Error: Invalid MPLS depth.` (K98)
  - **Trigger and outcome:**
    - ng-037: `tc filter add dev d0 ingress pref 1 protocol mpls_uc handle 1 flower mpls lse depth 8 label 1` → rc 2; stderr `Error: Invalid MPLS depth.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W368** (:496-514): `dst_ip any` sends a 0-byte IPV4_DST and mask, and `enc_dst_ip any` a 0-byte ENC_IPV6_DST: both ERANGE with no extack (K92)
  - **Trigger and outcome:**
    - ng-038: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_ip any` → rc 2; stderr `RTNETLINK answers: Numerical result out of range`; `We have an error talking to the kernel` (sent; the kernel refuses)
    - ng-039: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower enc_dst_ip any` → rc 2; stderr `RTNETLINK answers: Numerical result out of range`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W369** (:572-715,933-952): an icmp mask is base 10 (`type 8/0xff` is refused); `arp_op 3` is refused; l2tpv3_sid and enc_key_id are base 10; enc_dst_port has no mask form
  - **Trigger and outcome:**
    - ng-040: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto icmp type 8/0xff` → rc 1; stderr `Illegal "icmp type"` (tc fails it after the device lookup)
    - ng-041: `tc filter add dev d0 ingress pref 1 protocol arp handle 1 flower arp_op 3` → rc 1; stderr `Illegal "arp_op"` (tc fails it after the device lookup)
    - ng-042: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto l2tp l2tpv3_sid 0x10` → rc 1; stderr `Illegal "l2tpv3 session id"` (tc fails it after the device lookup)
    - ng-043: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower enc_key_id 0x64` → rc 1; stderr `Illegal "enc_key_id"` (tc fails it after the device lookup)
    - also ng-044
  - **gotc:** copied (24W).
  - **Status:** confirmed.

### MAC addresses: W370–W376

- **W370** (:140-149; ll_addr.c:79): **(R)** the returned length is not checked: `dst_mac aa` sends `aa` and five stack bytes (`aa:3d:ff:7f:00:00` and `aa:47:fc:7f:00:00` in two runs); `dst_mac 1.2.3.4` sends 4 bytes and 2 stack bytes; arp_sha likewise. Still present at HEAD
  - **Trigger and outcome:**
    - ec-066: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac aa` → rc 0; stderr empty (sent and accepted)
    - ec-067: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 1.2.3.4` → rc 0; stderr empty (sent and accepted)
    - ec-068: `tc filter add dev d0 ingress pref 1 protocol arp handle 1 flower arp_sha aa` → rc 0; stderr empty (sent and accepted)
  - **gotc:** refused by name (24W).
  - **Status:** confirmed (stack bytes differ between runs).
- **W371** (:151-170): a short MAC mask reuses the key's buffer: `00:11:22:33:44:55/ff` is ff:11:22:33:44:55
  - **Trigger and outcome:**
    - ec-061: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 00:11:22:33:44:55/ff` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W372** (:154-161): **(R)** `/49`–`/64` are defined but wrong (`/49` is 7f:ff:ff:ff:ff:ff, `/64` 00:00:ff:ff:ff:ff); `/0` and `/65` are UB shifts, which x86 sends as 00:00:ff:ff:ff:ff and 80:00:00:00:00:00
  - **Trigger and outcome:**
    - ec-057: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 02:00:00:00:00:01/49` → rc 0; stderr empty (sent and accepted)
    - ec-058: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 02:00:00:00:00:01/64` → rc 0; stderr empty (sent and accepted)
    - ec-059: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 02:00:00:00:00:01/0` → rc 0; stderr empty (sent and accepted)
    - ec-060: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 02:00:00:00:00:01/65` → rc 0; stderr empty (sent and accepted)
  - **gotc:** refused by name for /0 and /65+; /49–/64 copied (24W).
  - **Status:** confirmed.
- **W373** (:154,163): `/0x30` fails base 10 and becomes a 1-byte mask (30:11:22:33:44:55); `/255.255.255.0` a 4-byte mask plus the key's tail (ff:ff:ff:00:44:55)
  - **Trigger and outcome:**
    - ec-062: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 00:11:22:33:44:55/0x30` → rc 0; stderr empty (sent and accepted)
    - ec-063: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 00:11:22:33:44:55/255.255.255.0` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W374** (ll_addr.c:61-83): seven groups and `…55junk` are accepted at v7.2.0, sent as the first six bytes (refused at HEAD, 5faf18f672c1)
  - **Trigger and outcome:**
    - ec-064: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 00:11:22:33:44:55:66` → rc 0; stderr empty (sent and accepted)
    - ec-065: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 00:11:22:33:44:55junk` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W375** (:199-200,193): `vlan_ethtype bogus` is invarg, rc 255; cvlan_ethtype's message names vlan_ethtype
  - **Trigger and outcome:**
    - ng-059: `tc filter add dev d0 ingress pref 1 protocol 802.1q handle 1 flower vlan_ethtype bogus` → rc 255; stderr `Error: argument "bogus" is wrong: invalid vlan_ethtype` (tc fails it after the device lookup)
    - ng-060: `tc filter add dev d0 ingress pref 1 protocol 802.1ad handle 1 flower vlan_ethtype 802.1q cvlan_ethtype bogus` → rc 255; stderr `Error: argument "bogus" is wrong: invalid vlan_ethtype` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W376** (:136-204): merged into W335 (eth_type against tc_proto) and W370 (the dotted MAC behind W325); no row of its own
  - **Trigger and outcome:** no corpus row; merged into W335 and W370, whose rows pin it.
  - **gotc:** copied (24W).
  - **Status:** merged.

### ct: W377–W382

- **W377** (:264-308): ct_zone and ct_mark are base 0: `ct_zone 010` is 8, `ct_mark 0x10/010` is 16/0x8
  - **Trigger and outcome:**
    - ec-147: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ct_zone 010 ct_mark 0x10/010` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W378** (:352-358): a mask that is too long prints `argument "01" is wrong: 2 Max allowed size 32`, naming the key and its length
  - **Trigger and outcome:**
    - ng-062: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ct_label 01/0000000000000000000000000000000000` → rc 255; stderr `Error: argument "01" is wrong: 2 Max allowed size 32` (tc fails it after the device lookup)
    - ng-063: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ct_label 0000000000000000000000000000000000` → rc 255; stderr `Error: argument "0000000000000000000000000000000000" is wrong: 34 Max allowed size 32` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W379** (:362-367): `ct_label zz` is invarg (`labels must be a hex string`, then a blank line from the embedded `\n`), rc 255; `Illegal "ct_label"` can't be reached
  - **Trigger and outcome:**
    - ng-064: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ct_label zz` → rc 255; stderr `Error: argument "zz" is wrong: labels must be a hex string` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W380** (:361-363): odd ct_label lengths: `123` sends 1 byte (0x12); `1` sends 0 bytes with a 16-byte ff mask, so the filter matches label 0
  - **Trigger and outcome:**
    - ec-149: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ct_label 123` → rc 0; stderr empty (sent and accepted)
    - ec-150: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ct_label 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W381** (:365-373): `ct_label 01/` sends a 0-byte mask, which the kernel zero-fills: the readback shows no label, so the filter matches every label
  - **Trigger and outcome:**
    - ec-151: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ct_label 01/` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W382** (:395-421): `ct_state +trk-trk` is +trk (a `-` never clears a `+`); tc checks no combination (K94)
  - **Trigger and outcome:**
    - ec-152: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ct_state +trk-trk` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.

### Enc options: W383–W398

- **W383** (:1271-1299): **(R)** geneve's bound checks `key_len+strlen` while 9+len bytes are written. *Corrected:* a 4096-byte option is a fortify abort (`*** buffer overflow detected ***: terminated`, rc 134), not a stack smash; at 4091 and 4092 tc does not overflow, and the kernel refuses with `Attribute failed policy validation`
  - **Trigger and outcome:**
    - ng-072: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower geneve_opts 0102:80:000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000 … (4167 bytes)` → rc 2; stderr `Error: Attribute failed policy validation.`; `We have an error talking to the kernel` (sent; the kernel refuses)
    - ng-073: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower geneve_opts 0102:80:000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000 … (4168 bytes)` → rc 2; stderr `Error: Attribute failed policy validation.`; `We have an error talking to the kernel` (sent; the kernel refuses)
    - ng-074: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower geneve_opts 0102:80:000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000 … (4172 bytes)` → rc 134; stderr `*** buffer overflow detected ***: terminated` (tc crashes after the device lookup)
  - **gotc:** refused by name (24W).
  - **Status:** confirmed, corrected.
- **W384** (:1332-1455): **(R)** vxlan, erspan, gtp and pfcp check `strlen > 4096`, so exactly 4096 passes and strcpy writes 4097 bytes: the 4096-byte vxlan option is sent, rc 0, with no abort (a silent one-byte overflow); 4095 is sent too
  - **Trigger and outcome:**
    - ec-161: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower vxlan_opts 000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000 … (4170 bytes)` → rc 0; stderr empty (sent and accepted)
    - ec-162: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower vxlan_opts 000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000 … (4171 bytes)` → rc 0; stderr empty (sent and accepted)
  - **gotc:** refused by name (24W).
  - **Status:** confirmed.
- **W385** (:1376-1378): **(R)** `erspan_opts 1` (no `:` or `/`): NULL minus str as a memcpy length. *Corrected:* a fortify abort, rc 134, not SIGSEGV
  - **Trigger and outcome:**
    - ng-070: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower erspan_opts 1` → rc 134; stderr `*** buffer overflow detected ***: terminated` (tc crashes after the device lookup)
  - **gotc:** refused by name (24W).
  - **Status:** confirmed, corrected.
- **W386** (:1377-1382): **(R)** erspan's memcpy into mask[4096] runs before the length check: a fortify abort, rc 134
  - **Trigger and outcome:**
    - ng-071: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower erspan_opts 11111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111111 … (5078 bytes)` → rc 134; stderr `*** buffer overflow detected ***: terminated` (tc crashes after the device lookup)
  - **gotc:** refused by name (24W).
  - **Status:** confirmed.
- **W387** (:1129-1161): **(R)** `gtp_opts 1` and `1:2/ff`: strlen(NULL), SIGSEGV, rc 139; `gtp_opts 1:2:3` drops the 3 silently
  - **Trigger and outcome:**
    - ec-165: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower gtp_opts 1:2:3` → rc 0; stderr empty (sent and accepted)
    - ng-075: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower gtp_opts 1` → rc 139; stderr empty (tc crashes after the device lookup)
    - ng-076: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower gtp_opts 1:2/ff` → rc 139; stderr empty (tc crashes after the device lookup)
  - **gotc:** refused by name; the dropped third field copied (24W).
  - **Status:** confirmed.
- **W388** (:997-1006): geneve DATA drops an odd nibble silently (`008800220` is 00880022); 3 bytes is the kernel's `…data is less than 4 bytes long.`
  - **Trigger and outcome:**
    - ec-156: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower geneve_opts 0102:80:008800220` → rc 0; stderr empty (sent and accepted)
    - ng-065: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower geneve_opts 0102:80:0088002` → rc 2; stderr `Error: Tunnel key geneve option data is less than 4 bytes long.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W389** (:960,1307): geneve's ENC_OPTS and option nests lack NLA_F_NESTED (0x54, 0x1), which vxlan, erspan, gtp and pfcp set (vxlan: 0x8054, 0x8002); the kernel accepts both
  - **Trigger and outcome:**
    - ec-155: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower geneve_opts 0102:80:00880022` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W390** (:1236-1299): the geneve mask is never checked: a 4-field mask is `Unknown "geneve_opts" type`, then `Illegal "geneve_opts"`
  - **Trigger and outcome:**
    - ng-066: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower geneve_opts 0102:80:00880022/ffff:ff:ffffffff:ff` → rc 1; stderr `Unknown "geneve_opts" type`; `Illegal "geneve_opts"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W391** (:1109): `erspan_opts 1:2:3:4:5` prints `Unknown "geneve_opts" type` (a copy-paste), then `Illegal "erspan_opts"`
  - **Trigger and outcome:**
    - ng-067: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower erspan_opts 1:2:3:4:5` → rc 1; stderr `Unknown "geneve_opts" type`; `Illegal "erspan_opts"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W392** (:1376-1379): erspan's default mask copies the key's version; a user mask with version 0xff is `Error: Tunnel key erspan option ver is incorrect.` *Corrected:* the mask must be `0xff`, since `ff` is not base 0
  - **Trigger and outcome:**
    - ng-068: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower erspan_opts 2:0:1:3/0xff:0:1:3` → rc 2; stderr `Error: Tunnel key erspan option ver is incorrect.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copied (24W).
  - **Status:** confirmed, corrected.
- **W393** (:1062-1101): erspan fields are base 0 and unchecked: `2:0:2:64` is stored as dir 0 and hwid 0 under mask 1 and 63; `3:1:0:0` is `ver is incorrect` (K102)
  - **Trigger and outcome:**
    - ec-164: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower erspan_opts 2:0:2:64` → rc 0; stderr empty (sent and accepted)
    - ng-069: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower erspan_opts 3:1:0:0` → rc 2; stderr `Error: Tunnel key erspan option ver is incorrect.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W394** (:1033): `vxlan_opts 0x10000` is sent; the kernel ANDs it with 0x0048ffff and stores 0 (K101)
  - **Trigger and outcome:**
    - ec-160: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower vxlan_opts 0x10000` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W395** (:1339-1344): vxlan's `key[]` copy is dead code, though still an overflow site (W384); no row, source only
  - **Trigger and outcome:** no corpus row; source only: the copy is dead code, and its overflow is W384's (ec-162).
  - **gotc:** refused by name with W384 (24W).
  - **Status:** confirmed (source).
- **W396** (:1138-1150): gtp fields are hex with no range check: `gtp_opts ff:ff` stores QFI 0xff, past its 6 bits
  - **Trigger and outcome:**
    - ec-166: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower gtp_opts ff:ff` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W397** (:1199; utils.c:319-338): pfcp `1:-1` gives seid 0xffffffffffffffff (strtoull wraps). get_u64 checks a stale errno: after a batch line that left ERANGE (`hw_tc 99999999999999999999`), `pfcp_opts 1:1`'s default mask is `Illegal "pfcp_opts"`
  - **Trigger and outcome:**
    - ec-167: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower pfcp_opts 1:-1` → rc 0; stderr empty (sent and accepted)
    - ng-088: `tc -force -batch b.txt with b.txt: filter add dev d0 ingress pref 1 protocol ip handle 1 flower hw_tc 99999999999999999999 / filter add dev d0 ingress pref 2 protocol ip handle 1 flower pfcp_opts 1:1` → rc 1; stderr `TC index exceeds max range`; `Command failed b.txt:1`; `Illegal "pfcp_opts"` (tc fails it after the device lookup)
  - **gotc:** refused by name after a failed batch line; otherwise copied (24W).
  - **Status:** confirmed.
- **W398** (:1452; cls_flower.c:1511): `pfcp_opts 1` leaves seid all-ones under a full mask in the kernel (K104); a stray `;;` at :1195
  - **Trigger and outcome:**
    - ec-168: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower pfcp_opts 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.

### MPLS and CFM: W399–W402

- **W399** (:1549-1551): `mpls lse label 5` is missarg `"depth" is required`, rc 255; the return after it is dead
  - **Trigger and outcome:**
    - ng-077: `tc filter add dev d0 ingress pref 1 protocol mpls_uc handle 1 flower mpls lse label 5` → rc 255; stderr `Error: argument "depth" is required` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W400** (:1488-1532): inside lse, `t` is tc, `l` label, `d` depth and `b` bos: `t 64` is `Illegal "tc"`
  - **Trigger and outcome:**
    - ng-078: `tc filter add dev d0 ingress pref 1 protocol mpls_uc handle 1 flower mpls lse depth 1 t 64` → rc 1; stderr `Illegal "tc"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W401** (:1492-1538): the messages lack mpls context (`Illegal "tc"`); `mpls lse depth` at the end of the line is NEXT_ARG, rc 255
  - **Trigger and outcome:**
    - ng-079: `tc filter add dev d0 ingress pref 1 protocol mpls_uc handle 1 flower mpls lse depth` → rc 255; stderr `Command line is not complete. Try option "help"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W402** (:113): the usage `CFM := { mdl LEVEL | op OPCODE }` reads as one-of, but both are taken (`cfm mdl 7 op 255`); a bare `cfm` is NEXT_ARG, rc 255
  - **Trigger and outcome:**
    - ng-080: `tc filter add dev d0 ingress pref 1 protocol cfm handle 1 flower cfm` → rc 255; stderr `Command line is not complete. Try option "help"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.

### Exit paths, NULs, usage and dead code: W403–W410

- **W403** (:487; utils.c:788): `dst_ip 1.2.3.400` is get_prefix's `Error: inet prefix is expected rather than "1.2.3.400".`, exit(1), which ends a `-force` batch; `Illegal "dst_ip"` can't be reached
  - **Trigger and outcome:**
    - ng-081: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_ip 1.2.3.400` → rc 1; stderr `Error: inet prefix is expected rather than "1.2.3.400".` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W404** (:491-494): `Illegal "eth_type" for ip address` is dead: a v4 address under ipv6 is get_prefix's `inet6 prefix is expected` first
  - **Trigger and outcome:**
    - ng-082: `tc filter add dev d0 ingress pref 1 protocol ipv6 handle 1 flower dst_ip 1.2.3.4` → rc 1; stderr `Error: inet6 prefix is expected rather than "1.2.3.4".` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W405** (:1762,200,2158,358-367,1550): the exits: get_prefix's exit(1) and invarg's exit(-1) end a `-force` batch (rc 1, rc 255); a -1 return carries on to line 2, which is sent
  - **Trigger and outcome:**
    - ng-085: `tc -force -batch b.txt with b.txt: filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_ip 1.2.3.400 / filter add dev d0 ingress pref 2 protocol ip handle 1 flower action pass` → rc 1; stderr `Error: inet prefix is expected rather than "1.2.3.400".` (tc fails it after the device lookup)
    - ng-086: `tc -force -batch b.txt with b.txt: filter add dev d0 ingress pref 1 protocol 802.1q handle 1 flower vlan_ethtype bogus / filter add dev d0 ingress pref 2 protocol ip handle 1 flower action pass` → rc 255; stderr `Error: argument "bogus" is wrong: invalid vlan_ethtype` (tc fails it after the device lookup)
    - ng-087: `tc -force -batch b.txt with b.txt: filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip tcp / filter add dev d0 ingress pref 2 protocol ip handle 1 flower action pass` → rc 1; stderr `Illegal "ip_flags"`; `Command failed b.txt:1` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W406** (:788,272,302,346,1265,1331…,230; ll_addr.c:65): NULs left in argv persist in a batch line: the port `-`, the `/` of ct_zone, ct_mark, ct_label, vxlan and the flags, geneve's `,` and the MAC `:`; each shows in line 2's 32-byte DEF_DATA (at HEAD the MAC `:` NULs are gone, 5faf18f672c1)
  - **Trigger and outcome:**
    - ec-171: `tc -batch b.txt with b.txt: filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_proto tcp dst_port 10-20 ct_zone 2/3 ct_mark 1/0xff / actions add action simple sdata x` → rc 0; stderr empty (sent and accepted)
    - ec-172: `tc -batch b.txt with b.txt: filter add dev d0 ingress pref 1 protocol ip handle 1 flower vxlan_opts 1/9 geneve_opts 1:2:00880022,3:4:00a000b0 / actions add action simple sdata x` → rc 0; stderr empty (sent and accepted)
    - ec-173: `tc -batch b.txt with b.txt: filter add dev d0 ingress pref 1 protocol ip handle 1 flower dst_mac 2:0:0:0:0:1 ct_label 01/ff / actions add action simple sdata x` → rc 0; stderr empty (sent and accepted)
    - ec-174: `tc -batch b.txt with b.txt: filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_flags frag/firstfrag enc_flags tundf/tunoam / actions add action simple sdata x` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copied (24W).
  - **Status:** confirmed.
- **W407** (:65-111): the usage's metavariables do not match (`MASKED-LLADDR` used, `MASKED_LLADDR` defined; about 15 never defined); `FILTERID := X:Y:Z` is u32's
  - **Trigger and outcome:** no corpus row; source only: the usage text, which gotc prints verbatim.
  - **gotc:** copied (24W).
  - **Status:** confirmed (source).
- **W408** (:50-120): the usage omits hw_tc, flowid, port `MIN-MAX` and `PORT/MASK` and the ip_flags values, shows required values as optional, and keeps the stale "one mask per prio" (05cd271fd61a)
  - **Trigger and outcome:** no corpus row; source only: the usage text, which gotc prints verbatim.
  - **gotc:** copied (24W).
  - **Status:** confirmed (source).
- **W409** (tc-flower.8): the man page omits num_of_vlans, ct_*, spi, esp and ah, calls ip_tos, vlan_ethtype and ppp_proto hex, and repeats the stale NOTE
  - **Trigger and outcome:** no corpus row; source only: the man page.
  - **gotc:** — (man page).
  - **Status:** confirmed (source).
- **W410** (:448-462,850,1156,1670): other dead branches (repeated eth_type checks, `mask_type < 0`, gtp's default arm); `ip_flags no` and `ip_flags tuncsum` are a bare `Illegal "ip_flags"`
  - **Trigger and outcome:**
    - ng-083: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_flags no` → rc 1; stderr `Illegal "ip_flags"` (tc fails it after the device lookup)
    - ng-084: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 flower ip_flags tuncsum` → rc 1; stderr `Illegal "ip_flags"` (tc fails it after the device lookup)
  - **gotc:** copied (24W).
  - **Status:** confirmed.


## K90–K112. Kernel notes

cls_flower.c at v7.4-rc4, each checked against a 24C row.

| note | what | rows | status |
|---|---|---|---|
| K90 | fl_change parses TCA_OPTIONS with a NULL extack, so a policy failure is a bare errno: EINVAL for FLAGS 3, ERANGE for `l2_miss 2` and a 0-byte address. The enc option nests are parsed with an extack (`Attribute failed policy validation`) | ng-025, ng-034, ng-038, ng-072 | confirmed |
| K91 | ETH and ARP addresses are `.len = ETH_ALEN`, a minimum, so W370's stack bytes are stored and read back | ec-066–ec-068 | confirmed |
| K92 | a 0-byte IPv4 or IPv6 address is ERANGE | ng-038, ng-039 | confirmed |
| K93 | CT_LABELS is at most 16 bytes, zero-filled: a 1-byte label reads back as `12000000…`, a 0-byte mask as no label | ec-149–ec-151 | confirmed |
| K94 | fl_validate_ct_state: `no trk, so no other flag can be set.` and `new and est are mutually exclusive.` (EOPNOTSUPP for a missing CONFIG option did not occur on the workbench) | ng-055, ng-056 | confirmed |
| K95 | SPI only under ESP or AH: `Protocol must be either ESP or AH.` | ng-036 | confirmed |
| K96 | port ranges need min < max; tc checks first (`max value should be greater than min value`), so there is no gap | ng-009, ng-046 | confirmed (tc first) |
| K97 | ip, L4, tcp_flags and arp keys outside their protocol are accepted and dropped: none reads back | ec-116, ec-125, ec-126, ec-130, ec-131, ec-091 | confirmed |
| K98 | MPLS depth 1–7 (`Invalid MPLS depth.`); an empty MPLS_OPTS is accepted. Old and new forms together would be EBADMSG, but tc refuses the mix first | ng-037, ec-081, ng-051 | confirmed; EBADMSG unreachable through tc |
| K99 | CFM mdl max 7 with an extack (`integer out of range.`); an empty nest is accepted | ng-035, ec-085 | confirmed |
| K100 | geneve DATA of 4–127 bytes in multiples of 4: a longer option is `Attribute failed policy validation.`, a total past 255 `Tunnel options exceeds max size.`, 3 bytes `…data is less than 4 bytes long.` | ng-057, ng-058, ng-065 | confirmed |
| K101 | vxlan gbp is ANDed with 0x0048ffff: `0x10000` reads back 0, the mask as 4784127 | ec-160, ec-158 | confirmed |
| K102 | erspan version 1 or 2 (`ver is incorrect`), with the version mismatch check; dir and hwid are truncated by their bitfields | ng-068, ng-069, ec-164 | confirmed |
| K103 | gtp needs both fields | — | dropped: tc segfaults on a missing field before sending (W387), so tc can't reach it |
| K104 | pfcp's missing seid stays all-ones under the full mask | ec-168 | confirmed |
| K105 | duplicate attributes: the last wins | ec-104–ec-107, ec-082, ec-083, ec-086, ec-158 | confirmed |
| K106 | the key flags need their mask; enc src port and an enc dst port mask are supported, but tc never sends them | ec-109 | confirmed (tc sends both flags and mask) |
| K107 | skip_sw with skip_hw is EINVAL (W351); skip_sw on dummy is EOPNOTSUPP (extends K69) | ng-025, ng-026 | confirmed |
| K108 | duplicates: the same handle is `Filter already exists.`; the same key under a new handle is a bare EEXIST; `change` to a different mask is a bare EINVAL | ng-027, ng-028, ng-029 | confirmed |
| K109 | num_of_vlans makes ETH_TYPE the outer TPID, so `protocol ip num_of_vlans 1 vlan_id 5` is accepted | ec-076, ec-077 | confirmed |
| K110 | protocol 0 is a wildcard on change (W342 stores `eth_type 0000`); replace with another protocol is `Protocol mismatch for filter with specified priority.` | ec-169, ng-021 | confirmed |
| K111 | indev (pkt_cls.h:565-584): `Network device not found.` (ENODEV); the other message, `Interface name too long` (EINVAL), is behind tc's check_ifname (under IFNAMSIZ) | ng-022 | confirmed; the long-name message unreachable through tc (source) |
| K112 | chain templates: a filter whose mask doesn't fit is `cls_flower: Mask does not fit the template.`; one that fits is accepted | ng-030, ec-049, ec-050 | confirmed |

## Bug-class candidates

For the user. bug-classes.md is untouched.

- **A returned length that isn't checked:** a short parse is sent at full width with stack bytes (W370; pedit's W232
  checks the same call's length).
- **A bound check on the input length while a longer derived string is written:** geneve checks `strlen` but writes
  `9+len` (W383), and the other option kinds check `> 4096` for a 4096-byte buffer (W384).
- **A keyword chain where an earlier, unrelated keyword captures a common prefix:** `ip`, `a`, `t`, `d` and `skip`
  (W321–W326).
- **Context-dependent keys accepted without their context,** which the kernel then drops (W353–W355).
- **A parser that reads `errno` without resetting it,** which carries state between batch lines (W397).
