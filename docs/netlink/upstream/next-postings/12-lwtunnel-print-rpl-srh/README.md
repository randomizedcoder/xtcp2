# Posting 12: `print_rpl_srh` and `print_srh` over-read

**2026-12-27:** no longer applies to iproute2 main `dd6815bf`; it applies to next `f12e5bf3`. Stephen's `fea9b027` ("ip: lwtunnel: check for the seg6 HMAC TLV before reading it") changed the HMAC part of `print_srh()`: it tests `hdrlen` against `first_segment` and the TLV type and length, but not the attribute's payload length. `print_rpl_srh()` and `print_encap_rpl()` are unchanged on main. So this draft needs a rework on main before any review: what is left is the rpl half, and whether a length check against the attribute is still wanted in `print_srh()`. Not sent.

Tier 1 row 12 in [summary.md](../../summary.md). Write-up:
[iproute2-nexthop-rpl-readback-overreads.md](../../iproute2-nexthop-rpl-readback-overreads.md),
bug #1. Drafted and tested; effort XS.

## The bug

`print_rpl_srh` (`ip/iproute_lwtunnel.c:286`) prints
`srh->segments_left` × 16-byte addresses from `RPL_IPTUNNEL_SRH` without
checking that the attribute's payload holds `8 + segments_left * 16` bytes. A
sender can set `segments_left` to 255 in an 8-byte attribute carrying no
addresses; ip then reads past the attribute while printing 255 addresses from
whatever follows the header. Introduced by `9f91f1b7` (2020-05-20). Reachable
from crafted bytes (`ip monitor file`); a trusted kernel echoes a header it
validated.

Over `rtnl_from_file` the read usually stays inside the 16384-byte stack
buffer and leaks uninitialised bytes into the printed output (valgrind:
conditional jump in `inet_ntop`); pushed to the buffer's end it runs off it.

## The fix

Bound the loop by what the attribute holds (`RTA_PAYLOAD`), ~3 lines.

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch (widened 2026-11-28, see Sibling check below): `0001-iproute_lwtunnel-check-the-srh-length-before-printin.patch`. +19/-3: in `print_encap_rpl`, skip the segments unless the payload holds `8 + segments_left * 16` bytes; `print_srh` (seg6, seg6local) gets the payload length and makes the same test, and checks the HMAC TLV offset. The 2026-11-23 patch (+5, rpl only) is replaced.

- [x] Repro with a crafted RTM_NEWROUTE (RPL SRH, 8 bytes, segments_left 255)
      through `ip monitor file`. Stock prints `segs 255 [ :: :: ... ]`, and
      valgrind reports 2040 uninitialised reads. Patched prints `encap rpl` with
      no segs. A well-formed one-segment header prints the same on both.
- [x] checkpatch clean apart from the known noise (`Assisted-by`, `--no-tree`
      Fixes ids).
- [ ] On the day: `git fetch`; if `origin/main` moved, re-apply, re-run
      `format-patch`, re-read the diff. Then `git send-email` the file here.

## Send order

Twelfth of the 13 planned postings. Same file as postings 2, 4, 5 and 6
(`ip/iproute_lwtunnel.c`) but the print path, far from their parser hunks;
still, rebase on `origin/main` after they land.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a segment count taken from the SRH itself drives the print loop, with no check against the attribute's payload.
Search: `git grep -n -E 'RTA_DATA\(' origin/main -- ip/iproute_lwtunnel.c` (9 hits read),
`git grep -n -E '(memcpy|print_hex|hexstring_n2a)\(.*RTA_DATA\(' origin/main` (lengths read).

| Site | Verdict | How checked |
|---|---|---|
| ip/iproute_lwtunnel.c:317 `print_encap_rpl()` | SAME BUG, the original posting | ran (crafted message, stock ASan) |
| ip/iproute_lwtunnel.c:104 `print_srh()`, called from `print_encap_seg6()` (266) | SAME BUG: `first_segment` 255 in an 8-byte SRH prints 256 addresses from past the attribute. **Widened.** | ran: stock ASan stack-buffer-overflow READ; patched prints no segs |
| ip/iproute_lwtunnel.c:540 `print_encap_seg6local()` | SAME BUG, same function. **Widened.** | ran: stock ASan stack-buffer-overflow READ |
| ip/iproute_lwtunnel.c:123-128, HMAC TLV at `((hdrlen + 1) << 3) - 40` | SAME BUG: with the HMAC flag and `hdrlen` 0 the offset wraps. **Widened.** | ran: stock plain build SIGSEGV (rc 139) |
| ip/iproute_lwtunnel.c:266 `tuninfo->mode` on a payload under 4 bytes | SAME BUG. **Widened.** | ran: stock ASan READ of size 1 |
| ip/ipseg6.c:71 `memcpy(secret, RTA_DATA(attrs[SEG6_ATTR_SECRET]), slen)` | same class, different fix: `slen` comes from SEG6_ATTR_SECRETLEN, not from the attribute; generic netlink reply only | by reading |
| ip/ipioam6.c:92, 122 | different: the payload length is used, but it is not bounded by the fixed destination array (`data[IOAM6_MAX_SCHEMA_DATA_LEN]`, `data[IOAM6_TRACE_DATA_SIZE_MAX]`); generic netlink reply only | by reading |
| ip/iproute_lwtunnel.c:389 (ioam6 trace), 605-664 (geneve/vxlan/erspan opts) | cannot tell: fixed-size reads without a payload test; not crafted | by reading |

Result: widened (+3 sites: `print_srh()` for seg6 and seg6local, its HMAC TLV, and the 4-byte `mode` read). Follow-up:
ip/ipseg6.c:71, ip/ipioam6.c:92 and 122.

Widened patch: `0001-iproute_lwtunnel-check-the-srh-length-before-printin.patch`, subject
`iproute_lwtunnel: check the srh length before printing`, +19/-3, `Fixes:` e8493916a8ed, 8db158b9caac, 9f91f1b7b81d.
`print_srh()` takes the payload length; the rpl hunk is unchanged. To/Cc unchanged.

- [x] 16 crafted RTM_NEWROUTE files (`mkinput-srh.py` in this folder; `*-end` variants put the SRH at the end of
      `rtnl_from_file()`'s 16384-byte buffer) through `ip monitor file`:
      | File | Stock | Patched (plain and ASan) |
      |---|---|---|
      | `rpl-short`, `seg6-short`, `seg6local-short` | rc 0, `segs 255`/`256 [ :: :: ...` | rc 0, no segs |
      | `rpl-short-end`, `seg6-short-end`, `seg6local-short-end` | ASan stack-buffer-overflow READ of size 16 | rc 0, no segs |
      | `seg6-hmac-end` (HMAC flag, `hdrlen` 255) | ASan stack-buffer-overflow READ of size 4 | rc 0, segs, no hmac |
      | `seg6-hmac-under` (HMAC flag, `hdrlen` 0) | SIGSEGV, also on the plain build (rc 139) | rc 0, segs, no hmac |
      | `seg6-tiny-end` (2-byte payload) | ASan READ of size 1 | rc 0, `encap seg6` |
      | `rpl-ok`, `seg6-ok`, `seg6-ok-hmac`, `seg6local-ok` | segs (and `hmac 1234`) printed | identical |
- [x] Live routes (`unshare -rn`, `encap seg6 mode encap segs A,B hmac 5` and `mode inline`): `ip -6 route show` and
      `-j` output identical on stock and patched. rpl and seg6local End.B6 could not be installed in this kernel.
- [x] Builds with no warnings (plain and ASan). checkpatch: 0 errors, 0 warnings.
- [x] Applies alone to `origin/main` with `git am`. It touches the print path only; postings 2, 2b, 4, 5 and 6 change
      parser hunks in the same file and do not overlap.
