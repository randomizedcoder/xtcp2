# iproute2 bugs: `ip route`/`ip nexthop` `encap` argument parsing (`seg6`, `seg6local`, `ila`, `xfrm`, `ioam6`, `rpl`)

**Status (2026-11-07):**

- **Review PR:** [randomizedcoder/iproute2#2](https://github.com/randomizedcoder/iproute2/pull/2), branch `lwt-encap-fixes-1`, head `be69593e425cbef2cd9ba85c9e6cbcac79634db2`, base `e4cd9f1df0d34b6ca43bff3ee83d9e3fe4e3e06f`.
- **Current drafts:** five patches for issues 1, 2, 3, 4 and 9, plus a short [cover letter](iproute2-lwtunnel/0000-cover-letter.patch). Code diffs match the PR commits; the email prose has been shortened locally.
- **Follow-up only:** issues 5–8 are in [iproute2-lwtunnel/followup/](iproute2-lwtunnel/followup/), based on PR #2's head and ending at `598bd9c3d9c221d56178ff0f58c4082f33271065`. They are not part of PR #2.
- **Upstream state:** this series does not depend on the padding patch. That patch ([PR #1](iproute2-rta-addattr-uninit-padding.md)) was sent 2026-11-03, has had no reply as of 2026-11-07, and is not on `main` (`e4cd9f1d`). When to post this series is undecided.
- **Not submitted to netdev.** These remain drafts for the user's careful review. GitHub titles and descriptions have not been updated by this review.
- **Evidence:** the original reproductions and nine-patch results below are historical. PR-reported results are distinguished from checks performed during this documentation update.
- **Source locations:** the analysis below uses the original `ba5565f2` source layout. The findings came from porting argument handling to goip; see [goip-lwt-srv6.md](../goip-lwt-srv6.md).

## Contents

- [Current PR and email drafts](#current-pr-and-email-drafts)
- [Summary](#summary)
- [Reproducing them](#reproducing-them)
- [1. `seg6local` `flavors next-csid` crashes at the end of the command](#1-seg6local-flavors-next-csid-crashes-at-the-end-of-the-command)
- [2. `encap xfrm` drops the rest of the command](#2-encap-xfrm-drops-the-rest-of-the-command)
- [3. `hmac` ignores a value it can't parse](#3-hmac-ignores-a-value-it-cant-parse)
- [4. `segs` is cut at 1023 bytes without an error](#4-segs-is-cut-at-1023-bytes-without-an-error)
- [5. `ila`'s short locator sends stack bytes](#5-ilas-short-locator-sends-stack-bytes)
- [6. A segment list of 128 or more wraps `hdrlen`](#6-a-segment-list-of-128-or-more-wraps-hdrlen)
- [7. `encap seg6` with no `mode` sends mode −1](#7-encap-seg6-with-no-mode-sends-mode-1)
- [8. `ioam6`'s trace and `seg6local`'s `srh` re-read the last word](#8-ioam6s-trace-and-seg6locals-srh-re-read-the-last-word)
- [9. An encap that doesn't fit the request is dropped, and the route added](#9-an-encap-that-doesnt-fit-the-request-is-dropped-and-the-route-added)
- [Results](#results)
- [How xtcp2 handles them](#how-xtcp2-handles-them)

## Current PR and email drafts

Proposed PR title: **lwtunnel: fix argument parsing and encapsulation error handling**.
The existing GitHub title still identifies this as “1/2: crash and silent misinstalls”.
This is a review copy in the author's fork, not an upstream submission.
One PR contains five separately reviewable commits: 30 insertions and 22 deletions
across three files. The padding fix in [PR #1](https://github.com/randomizedcoder/iproute2/pull/1)
is separate; neither PR depends on the other.

| Email | Issue in this document | PR commit | Draft |
|---|---|---|---|
| 1/5 | 1 | [`0cb09c88`](https://github.com/randomizedcoder/iproute2/commit/0cb09c8809b322ebfce6b76d9e3433f3ebfe7df9) | [seg6local: do not read past argv after the next-csid flavor](iproute2-lwtunnel/0001-seg6local-do-not-read-past-argv-after-the-next-csid-.patch) |
| 2/5 | 2 | [`d29b6070`](https://github.com/randomizedcoder/iproute2/commit/d29b6070f61ae685bdbcf4c9535a7abe4043c974) | [xfrm: stop at the first word that is not an xfrm option](iproute2-lwtunnel/0002-xfrm-stop-at-the-first-word-that-is-not-an-xfrm-opti.patch) |
| 3/5 | 3 | [`2837d6e6`](https://github.com/randomizedcoder/iproute2/commit/2837d6e6a1d21bafe1862e3179283d8c3d155c87) | [seg6, seg6local: refuse an invalid hmac key id](iproute2-lwtunnel/0003-seg6-seg6local-refuse-an-invalid-hmac-key-id.patch) |
| 4/5 | 4 | [`9b6c7f9a`](https://github.com/randomizedcoder/iproute2/commit/9b6c7f9aebd1cc670e26a9a863d594382e7ca0d2) | [seg6, seg6local, rpl: refuse a segs list longer than the buffer](iproute2-lwtunnel/0004-seg6-seg6local-rpl-refuse-a-segs-list-longer-than-th.patch) |
| 5/5 | 9 | [`be69593e`](https://github.com/randomizedcoder/iproute2/commit/be69593e425cbef2cd9ba85c9e6cbcac79634db2) | [ip route, ip nexthop: fail when the encap does not fit](iproute2-lwtunnel/0005-ip-route-ip-nexthop-fail-when-the-encap-does-not-fit.patch) |

The four follow-up drafts apply after the five PR #2 patches. Their order is
`get_addr64`, SRH length checks, required `mode`, then end-of-argv handling.
They use the corrected local commits: both seg6local and rpl check for a NULL
header, and only `mode` is required. The accepted form with a mode but no `segs`
must keep working.

The original nine-patch files are preserved unchanged in
[archive-2026-11-04-nine-patch-draft/](iproute2-lwtunnel/archive-2026-11-04-nine-patch-draft/).
They are superseded and are not the current submission set.

The refreshed emails preserve the existing commits' `Fixes:`, `Assisted-by:`
and `Signed-off-by:` trailers; this update creates no new sign-offs. The code
and original attribution are unchanged; Codex shortened the draft prose.
Review the complete messages before submission. Recipients follow the
"iproute2 bug etiquette?" thread: To netdev, Cc Stephen Hemminger and David
Ahern, as the padding patch was sent. The drafts carry no `To:`/`Cc:`
headers yet; add them at `git format-patch`/`--dry-run` time. The draft bodies
are shorter rewrites of the fork commits' messages (the code is identical), so
pick one wording before the dry run.

Review plan:

1. Validate against PR base `e4cd9f1d` and head `be69593e`, then check each commit's reproducer and valid control case.
2. Check omitted and invalid next-csid lengths, XFRM options before and after encap, invalid HMAC IDs in both parsers, and segment strings at the truncation boundary.
3. For encapsulation size errors, check both exit status and absence of a new route/nexthop; for replace, verify that the original object remains unchanged.
4. Keep one failure example, cause and fix per email. Add only test claims tied to the actual submitted revisions.
5. Have the user review the final subjects, bodies, recipients and threading before anything is sent.

## Summary

All are in `ip/iproute_lwtunnel.c` except 5, which is in `lib/utils.c`, and 9, which is in `ip/iproute.c` and `ip/ipnexthop.c`. They affect `ip route add/replace`, a route's `nexthop … encap`, and `ip nexthop add`, since all three call `lwt_parse_encap`.

| # | Bug | What the user sees | Severity |
|---|---|---|---|
| 1 | `flavors next-csid` (or `… lblen N`) as the last words | `ip` segfaults: it calls `strcmp` on `argv[argc]`, which is NULL | crash |
| 2 | `encap xfrm`'s loop has no `else break` | `… encap xfrm if_id 1 table 100 metric 7` goes into table main with no metric; rc 0 | wrong route installed, silently |
| 3 | `hmac`'s `get_u32` result isn't checked (`seg6`, `seg6local`) | `hmac 5x` sends no HMAC TLV and no HMAC flag; rc 0 | security option dropped, silently |
| 4 | `strlcpy` into `segbuf[1024]` isn't checked (`seg6`, `seg6local`, `rpl`) | the last segment changes (`…:9abc` becomes `…:9ab`); rc 0 | wrong route installed, silently |
| 5 | `get_addr64` leaves the groups it doesn't read uninitialized | a locator with fewer than 4 groups sends stack bytes (valgrind flags it) | info leak, nondeterministic request |
| 6 | `hdrlen` is a u8 and `ip` copies only the wrapped length (`seg6`, `seg6local`, `rpl`) | 128 segments send an 8-byte header claiming 128; the kernel answers a bare `EINVAL` | malformed request |
| 7 | `seg6`'s `mode` defaults to −1 and isn't required | `encap seg6 dev d0` sends mode `0xffffffff`; a bare `EINVAL` | confusing error |
| 8 | the step-back convention is broken at the end of argv | `… trace prealloc … size 12` last, or `srh segs S` last, is refused as "`12` is garbage" | valid command refused |
| 9 | `iproute_modify` and `ipnh_modify` ignore `lwt_parse_encap`'s and `addraw_l`'s returns | a route of 60 to 62 `seg6` segments, or a nexthop of 61 to 62, prints `addraw_l ERROR` and is added **without its encap**; rc 0 | encap dropped, route installed |

9 and 1–4 are the ones to report first. 1 crashes, and 9 and 2–4 install something other than what was asked, with rc 0. 9 installs a route without the requested SRv6 encapsulation, while a script checking the exit code sees success. Describe the missing encapsulation directly; SRv6 encapsulation is not encryption.

9 is not new to xtcp2. [goip-lwt-encap-status.md](../goip-lwt-encap-status.md)'s decision log already records that `ip` sends the route without its encap, and that goip refuses instead, but it was never written up for upstream. It came up again while checking what fix 6's `return NULL` would do: neither caller looks at the return.

## Reproducing them

Nothing here needs root. An unprivileged user and network namespace (`unshare -rn`) has its own loopback and routing tables, and `ip` parses before it sends, so the parsing bugs show either way:

```sh
unshare -rn sh -c 'ip link set lo up; <command>'
```

The requests were read with `strace -e trace=sendmsg -xx -s 600`. The uninitialized bytes were found with `valgrind -q --track-origins=yes` (both via `nix shell nixpkgs#strace nixpkgs#valgrind`).

## 1. `seg6local` `flavors next-csid` crashes at the end of the command

**Where:** `seg6local_parse_flavors`, lines 1413–1465.

```c
1435	if (flavors & (1 << SEG6_LOCAL_FLV_OP_NEXT_CSID)) {
1436		NEXT_ARG_FWD();                           /* argv++, argc--, unchecked */
1437		if (strcmp(*argv, "lblen") == 0){        /* *argv is argv[argc] == NULL at the end */
	...
1444			NEXT_ARG_FWD();                       /* same again after lblen's value */
1445		}
1447		if (strcmp(*argv, "nflen") == 0){
	...
1454			NEXT_ARG_FWD();
1455		}
1456		PREV_ARG();
```

`NEXT_ARG_FWD` (`include/utils.h:49`) steps without checking `argc`. When the flavor list is the last word, `*argv` is `argv[argc]`, the NULL that ends argv, and `strcmp(NULL, "lblen")` faults. The same happens after `lblen`'s value, at the `nflen` compare. After `nflen`'s value, the code steps forward and back without reading, so `nflen N` as the last words is fine.

**Repro:**

| command (after `ip -6 route add 2001:db8:2::/64 dev lo encap seg6local action End`) | result |
|---|---|
| `flavors next-csid` | `Segmentation fault (core dumped)`, rc 139 |
| `flavors next-csid lblen 32` | `Segmentation fault (core dumped)`, rc 139 |
| `flavors next-csid nflen 16` | rc 0 |
| `flavors next-csid lblen 32 nflen 16` | rc 0 |
| `flavors next-csid dev lo` (flavors not last) | parses; the word after is checked, then stepped back over |

**Fix:** look at the next word only if there is one, and drop the step back:

```c
	if (flavors & (1 << SEG6_LOCAL_FLV_OP_NEXT_CSID)) {
		if (NEXT_ARG_OK() && strcmp(argv[1], "lblen") == 0) {
			NEXT_ARG();
			NEXT_ARG();
			if (lbl_ok++)
				duparg2("lblen", *argv);
			if (get_u8(&lbl, *argv, 0))
				invarg("\"locator-block length\" value is invalid\n", *argv);
			ret = rta_addattr8(rta, len, SEG6_LOCAL_FLV_LCBLOCK_BITS, lbl);
		}

		if (NEXT_ARG_OK() && strcmp(argv[1], "nflen") == 0) {
			NEXT_ARG();
			NEXT_ARG();
			if (nfl_ok++)
				duparg2("nflen", *argv);
			if (get_u8(&nfl, *argv, 0))
				invarg("\"locator-node function length\" value is invalid\n", *argv);
			ret = rta_addattr8(rta, len, SEG6_LOCAL_FLV_LCNODE_FN_BITS, nfl);
		}
	}
```

`argv` ends on the last word consumed, as it does today after `PREV_ARG`, so the caller is unchanged. The `ret` of each `rta_addattr8` is still overwritten before it is checked, as it is today. That is a separate, minor issue.

## 2. `encap xfrm` drops the rest of the command

**Where:** `parse_encap_xfrm`, lines 2249–2296.

```c
2256	while (argc > 0) {
2257		if (!strcmp(*argv, "if_id")) {
	...
2268		} else if (!strcmp(*argv, "link_dev")) {
	...
2277		} else if (!strcmp(*argv, "help")) {
2278			lwt_xfrm_usage();
2279		}                                   /* no else break: any other word is skipped */
2280		if (ret)
2281			break;
2282		argc--; argv++;
2283	}
	...
2288	/* argv is currently the first unparsed argument,
2289	 * but the lwt_parse_encap() caller will move to the next,
2290	 * so step back
2291	 */
```

Every other encap parser ends its loop with `else break;`, so that the first word it doesn't know goes back to the route parser. `xfrm` has no `else`, so it skips every word to the end of argv. The comment at 2288 describes the intended behavior.

**Repro:**

```
$ ip route add 198.51.100.0/24 dev lo encap xfrm if_id 1 table 100 metric 7; echo rc=$?
rc=0
$ ip route show table main
198.51.100.0/24  encap xfrm if_id 1 dev lo scope link
$ ip route show table 100
Error: ipv4: FIB table does not exist.
```

`table 100` and `metric 7` are dropped, and the route goes into table main at metric 0. The same applies to `dev` itself: `… encap xfrm if_id 1 dev lo` sends no `RTA_OIF`, and the kernel answers "No such device" (rc 2). The command only works if everything else comes before `encap`. A typo is skipped as well: `if_ID 1` is passed over, and the command fails with the usage text for a missing `if_id`.

**Fix:**

```c
		} else if (!strcmp(*argv, "help")) {
			lwt_xfrm_usage();
		} else {
			break;
		}
```

## 3. `hmac` ignores a value it can't parse

**Where:** `parse_encap_seg6` line 1016, and `parse_encap_seg6local` line 1569:

```c
			get_u32(&hmac, *argv, 0);
```

`get_u32` (`lib/utils.c:341`) leaves `*val` unchanged and returns −1 on an empty string, trailing characters or overflow. The return value isn't checked, so `hmac` stays 0, which `parse_srh` reads as "no HMAC".

**Repro:** `ip -6 route add 2001:db8:3::/64 encap seg6 mode encap segs 2001:db8:9::1 hmac x dev lo` gives rc 0. The `SEG6_IPTUNNEL_SRH` sent is a 24-byte SRH with flags 0 and no HMAC TLV, the same as with `hmac` left out (`0x20 0x00 0x01 0x00 | 01 00 00 00 | 00 02 04 00 00 00 00 00 | 2001:db8:9::1`). `hmac 5x` and `hmac 4294967296` do the same. The user asked for HMAC protection on the path and got none, with no error.

**Fix**, in both places:

```c
			if (get_u32(&hmac, *argv, 0))
				invarg("\"hmac\" value is invalid\n", *argv);
```

## 4. `segs` is cut at 1023 bytes without an error

**Where:** `parse_encap_seg6` line 1011, `parse_encap_rpl` line 1120 and `parse_encap_seg6local` line 1561:

```c
			strlcpy(segbuf, *argv, sizeof(segbuf));   /* char segbuf[1024] */
```

The return value, the source length, isn't compared with the buffer size.

**Repro:** a `segs` list of 1024 characters: 25 copies of `2001:0db8:0000:0000:0000:0000:0000:0001,`, then `2001:db8::1234:5678:9abc`:

```
$ ip -6 route add 2001:db8:4::/64 encap seg6 mode encap segs <that> dev lo; echo rc=$?
rc=0
$ ip -6 route show 2001:db8:4::/64
… segs 26 [ 2001:db8::1 … 2001:db8::1234:5678:9ab ] dev lo …
```

The last segment installed is `2001:db8::1234:5678:9ab`, not `…:9abc`. If the cut falls where the rest isn't an address, the error names the fragment (`inet6 address is expected rather than "200"`), which doesn't tell the user what went wrong.

**Fix**, in all three places:

```c
			if (strlcpy(segbuf, *argv, sizeof(segbuf)) >= sizeof(segbuf))
				invarg("\"segs\" value is too long\n", *argv);
```

## 5. `ila`'s short locator sends stack bytes

**Where:** `get_addr64`, `lib/utils.c:518–551`:

```c
522	union {
523		__u16 v16[4];
524		__u64 v64;
525	} val;                                 /* not initialized */

527	for (i = 0; i < 4; i++) {
	...
537		val.v16[i] = htons(n);
539		if (*endp == '\0')
540			break;                         /* fewer than 4 groups: the rest stay as they were */
	...
548	*ap = val.v64;
```

A locator with one to three groups is accepted, and the groups not given are whatever was on the stack. The callers are `parse_encap_ila` (`ip/iproute_lwtunnel.c:1979`) and `ip ila add`'s `loc` and `loc_match` (`ip/ipila.c:184` and `192`).

**Repro:** `valgrind -q --track-origins=yes ip -6 route add 2001:db8:7::/64 encap ila 1:2 csum-mode no-action dev lo`:

```
Syscall param sendmsg(msg.msg_iov[0]) points to uninitialised byte(s)
   at sendmsg … by rtnl_talk … by iproute_modify …
 Uninitialised value was created by a stack allocation
   at get_addr64
```

In the run that was captured, the bytes happened to be zero (`ILA_ATTR_LOCATOR` `00 01 00 02 00 00 00 00`). Whether they are zero depends on what ran before.

**Fix:** zero the union, so a short locator means the missing low groups are 0:

```c
	union {
		__u16 v16[4];
		__u64 v64;
	} val = {};
```

Refusing fewer than four groups would be stricter. `ip-route(8)` describes the locator as 64 bits but doesn't say how many groups are required, and a script may rely on the short form, so zeroing is the safer change.

The same capture shows the separate `rta_addattr_l` padding bug in `ILA_ATTR_CSUM_MODE`'s 3 padding bytes (`c1 e4 03`); see [iproute2-rta-addattr-uninit-padding.md](iproute2-rta-addattr-uninit-padding.md).

## 6. A segment list of 128 or more wraps `hdrlen`

**Where:** `parse_srh` (lines 907–960, `seg6` and `seg6local`) and `parse_rpl_srh` (lines 1069–1098, `rpl`):

```c
922	srhlen = 8 + 16*nsegs;
933	srh->hdrlen = (srhlen >> 3) - 1;          /* __u8 */
936	srh->first_segment = nsegs - 1;           /* __u8 */
	...
1033	srhlen = (srh->hdrlen + 1) << 3;         /* the caller re-derives the length from the wrapped field */
```

`hdrlen` is `2 × nsegs`. At 128 segments that is 256, which wraps to 0, so the caller copies an 8-byte header with no segments. That fits the 1024-byte buffer, so the route bound doesn't catch it. With `hmac`, the wrap point moves by the TLV's 5 units. The largest header `hdrlen` can describe is 2048 bytes.

**Repro:** `segs` of 128 `::` (383 characters):

| encap | `ip` sends (the SRH attribute's payload) | result |
|---|---|---|
| `encap seg6 mode encap segs …` | mode 1, then `00 00 04 7f 7f 00 00 00`: `hdrlen` 0, `segments_left` 127, `first_segment` 127, no segments | `RTNETLINK answers: Invalid argument`, rc 2 |
| `encap rpl segs …` | `00 00 03 80 00 00 00 00`: `hdrlen` 0, `segments_left` 128, no segments | (this kernel lacks rpl, so "not supported"; one with rpl gets the malformed header) |

The recorded test kernel rejected the malformed `seg6` header without an explanatory message. Diagnostic wording is kernel-version dependent: the local Linux `46fec1c3029b` source has extack messages for truncated and invalid SRHs in `net/ipv6/seg6_iptunnel.c`.

**Fix:** refuse in `parse_srh` and `parse_rpl_srh`, before the allocation:

```c
	if (srhlen > 2048) {
		fprintf(stderr, "Too many segments\n");
		return NULL;
	}
```

Both `parse_encap_rpl` and `parse_encap_seg6local` must check the returned header for NULL before dereferencing it. The original draft omitted the seg6local check; follow-up commit `cbc6901b` includes both. Allocation failure can also reach these checks.

## 7. `encap seg6` with no `mode` sends mode −1

**Where:** `parse_encap_seg6`, line 974 `int encap = -1;` and line 1040 `tuninfo->mode = encap;`.

Only `segs` and `tunsrc` check that `mode` came first. `hmac` and `lookup` don't, and nothing checks after the loop. So `encap seg6 dev d0`, or `encap seg6 hmac 1 dev d0`, sends `SEG6_IPTUNNEL_SRH` with mode `0xffffffff` and one zero segment. `parse_srh` gets `encap` −1 as its `bool encap`, so it treats the header as encap mode's.

**Repro:** `ip -6 route add 2001:db8:2::/64 encap seg6 dev lo` gives `RTNETLINK answers: Invalid argument`, rc 2, with no extack message.

**Fix:** after the loop,

```c
	if (encap == -1)
		missarg("mode");
```

Do not require `segs`: the PR preparation recorded that `encap seg6 mode encap dev lo` already works. The old draft would reject that accepted form; follow-up commit `c0c3cc3f` requires only `mode`. The bare `EINVAL` above describes the recorded run; the local kernel source now reports an invalid mode through extack.

## 8. `ioam6`'s trace and `seg6local`'s `srh` re-read the last word

**Where:**
- `parse_encap_ioam6`'s trace loop, lines 1265–1300;
- `parse_encap_seg6local`'s `srh` arm, lines 1555–1570;
- both return with `*argvp = argv - 1` (lines 1332 and 1605).

Every encap parser returns with `argv` one before the first word it didn't use, because `lwt_parse_encap`'s caller steps forward. When these two loops reach the end of argv, though, they stop with `argv` on the last word they used, not past it:

```c
1265	while (NEXT_ARG_OK()) {        /* false with argv on the last value read, e.g. size's "12" */
1266		NEXT_ARG_FWD();
	...
1562			if (!NEXT_ARG_OK())
1563				break;           /* argv on segs' value; the loop's argc--/argv++ is skipped */
```

So the step back lands one word early, and the route parser reads the last word again, as a second destination.

**Repro:**

| command | result |
|---|---|
| `ip -6 route add 2001:db8:5::/64 dev lo encap ioam6 trace prealloc type 0x800000 ns 1 size 12` | `Error: either "to" is duplicate, or "12" is garbage.`, rc 255 |
| `ip -6 route add 2001:db8:6::/64 dev lo encap seg6local action End.B6 srh segs 2001:db8:9::1` | `Error: either "to" is duplicate, or "2001:db8:9::1" is garbage.`, rc 255 |

Both work with any word after them, such as `dev lo` moved to the end.

**Fix:** step past the last word when the loop ends at the end of argv, but not when it hit `break` on a word it doesn't know. In `parse_encap_ioam6`, a flag tells the two apart:

```c
	bool unparsed = false;
	...
		} else {
			unparsed = true;
			break;
		}
	}

	/* the loop ran out of words with argv on the last one it read;
	 * move past it, so the step back below lands on it
	 */
	if (!unparsed)
		NEXT_ARG_FWD();
```

In `parse_encap_seg6local`'s `srh` arm:

```c
			if (!NEXT_ARG_OK()) {
				NEXT_ARG_FWD();
				break;
			}
```

## 9. An encap that doesn't fit the request is dropped, and the route added

**Where:** `iproute_modify`, `ip/iproute.c:1524–1529`, and `ipnh_modify`, `ip/ipnexthop.c:1102–1108`:

```c
1524			lwt_parse_encap(rta, sizeof(buf), &argc, &argv,      /* return ignored */
1525					RTA_ENCAP, RTA_ENCAP_TYPE);
1527			if (rta->rta_len > RTA_LENGTH(0))
1528				addraw_l(&req.n, 1024                            /* return ignored */
1529					 , RTA_DATA(rta), RTA_PAYLOAD(rta));
```

The encap is built in its own `char buf[1024]`, then copied into the request, which is also 1024 bytes but already holds the header and the attributes before `encap`. So there is a window in which the encap fits `buf` but not the request. In that window `addraw_l` prints an error and returns −1, which is ignored, and the request goes out without the encap. A multipath hop's encap (`ip/iproute.c:1077`) does check the return.

When the encap doesn't fit `buf` either, `rta_addattr_l` fails inside the encap parser, and `lwt_parse_encap` returns before it moves `argv`. That return is ignored too, so the route parser reads the encap type as a route keyword. The command is refused, but with a message about something else.

**Repro** (`segs` of N addresses `2001:db8:9::1`, `…::2`, …, then `dev lo`; "encap installed" is from `ip -6 route show` / `ip nexthop show` afterwards):

| N | `ip -6 route add 2001:db8:4::/64 encap seg6 mode encap segs …` | `ip nexthop add id 1 encap seg6 mode encap segs …` |
|---|---|---|
| 59 | rc 0, encap installed | rc 0, encap installed |
| 60 | `addraw_l ERROR: message exceeded bound of 1024`, **rc 0, route installed without the encap** | rc 0, encap installed |
| 61, 62 | the same, **rc 0, no encap** | the same, **rc 0, no encap** |
| 63 short (`::1` …) | `rta_addattr_l: Error! max allowed bound 1024 exceeded`, then `either "to" is duplicate, or "seg6" is garbage`, rc 255 | `… argument "seg6" is wrong`, rc 255 |

Only `seg6` was tested. The code path is the same for every encap type, so any encap that can grow to near 1024 bytes (`encap ip` with many `geneve_opts`, say) should reach the window too.

**Fix:** fail in both places, as the multipath path does:

```c
			if (lwt_parse_encap(rta, sizeof(buf), &argc, &argv,
					    RTA_ENCAP, RTA_ENCAP_TYPE))
				return -1;

			if (rta->rta_len > RTA_LENGTH(0) &&
			    addraw_l(&req.n, 1024,
				     RTA_DATA(rta), RTA_PAYLOAD(rta)))
				return -1;
```

`ipnh_modify` gets the same change. `iproute_modify` and `ipnh_modify` returning −1 makes `ip` exit 1, with the error the bound check already printed.

## Results

### PR #2: recorded results and current verification limits

The existing PR description reports rootless `unshare -rn` comparisons against
`origin/main`: the next-csid crashes stop, XFRM retains table/metric/device,
invalid HMAC IDs and oversized strings are rejected, and oversized encapsulation
fails without installing a route or nexthop. Valid controls retain their behavior.
These are reported results, not runtime tests rerun during this documentation update.
The PR references `scratchpad/lwt-results.txt`, a 27-row table including the four
follow-up fixes; a copy is now in [results-2026-11-04/](iproute2-lwtunnel/results-2026-11-04/),
and the run is summarised below.

The documentation update checks that each refreshed patch retains its source
commit's diff and trailers, applies in order, and reconstructs the source tree.
It does not establish runtime behavior. The local nine-commit branch is not the
five-commit PR head.

### Verification run, 2026-11-04

Builds: stock `e4cd9f1d`, PR #2 head `be69593e`, follow-up head `598bd9c3`.
Logs and scripts are in [results-2026-11-04/](iproute2-lwtunnel/results-2026-11-04/).

- **Patch copies:** `git patch-id --stable` of each draft here matches its branch
  commit (5 in this directory, 4 in `followup/`). Each has `Fixes:`,
  `Assisted-by:` and `Signed-off-by:`.
- **Table** ([lwt-results.txt](iproute2-lwtunnel/results-2026-11-04/lwt-results.txt),
  28 rows, rootless `unshare -rn`): p1–p9 are the same in all three builds.
  PR #2 fixes b1a/b1b (rc 139 → 0), b2a (table 100, metric 7), b2b (rc 2 → 0),
  b3, b4 (refused), and b9a–b9c (rc 1, nothing installed). The follow-up fixes
  b6a/b6b/b6c (`Too many segments`), b7 (`"mode" is required`) and b8a/b8b. Two
  rows guard the follow-up corrections: b6c (`seg6local End.B6.Encaps`, 128
  segments) is rc 1 with no crash, and b7b (`mode encap`, no `segs`) stays rc 0.
  b5 at `598bd9c3` has one valgrind report, from `iproute_modify`: the padding
  bug of PR #1, which isn't on `origin/main`.
- **Testsuite, rootless** (`PREFIX='unshare -rn'`, full build): stock and
  `598bd9c3` are identical, 16 pass and 2 fail. The failures are
  `ip/netns/set_nsid*.t`, which need real root.
- **Big-endian** ([be-results.txt](iproute2-lwtunnel/results-2026-11-04/be-results.txt)):
  s390x cross-builds of stock and `598bd9c3` have no new warnings. qemu-user
  doesn't byte-swap attributes nested in `RTA_ENCAP`, so the kernel refuses
  every s390x encap with EINVAL. Instead, an `LD_PRELOAD` shim
  ([nldump.c](iproute2-lwtunnel/results-2026-11-04/nldump.c)) captures each
  request, and [be-compare.py](iproute2-lwtunnel/results-2026-11-04/be-compare.py)
  decodes x86 and s390x in their own byte order. At `598bd9c3` all 28 rows send
  the same request and give the same parse-time exit code. On stock only b5
  differs: `encap ila 1:2` sends a locator ending `00` on x86 and `0a` on s390x,
  the stack bytes the `get_addr64` follow-up zeroes.
- **Man page:** no change proposed. `ip-route(8)` already shows `mode` as
  required and KEYID as numeric. The segment limits come from iproute2's buffer
  sizes, which the man page shouldn't fix as behavior.
- **checkpatch:** the `Assisted-by:` trailer, which upstream accepts, and
  "prefer `strscpy`" on 4/5, which is kernel-only.

### Historical nine-patch run

The table below is the original record, retained for context. It predates the
five-patch split and follow-up corrections; it is not validation of the current
PR or of each patch applied independently.

On `ba5565f2`, stock against the original 9 patches, each built with nixpkgs' iproute2 recipe (`iproute2.overrideAttrs`, `src` a `git archive` of the tree, no other patches). Each row ran in a fresh `unshare -rn` namespace with `lo` up. "after" is the first line of `ip route show` / `ip nexthop show` for what the command added (segment lists shortened to `[..]`).

| id | description | stock | fixed |
|---|---|---|---|
| p1 | positive: `seg6` encap, one segment | rc 0, `encap seg6 mode encap segs 1` | the same |
| p2 | positive: `seg6` `hmac 5` | rc 0, `… hmac 5` | the same |
| p3 | positive: `next-csid lblen 32 nflen 16` last | rc 0, `flavors next-csid lblen 32 nflen 16` | the same |
| p4 | positive: `next-csid` then `dev lo` | rc 0, the kernel's default lengths | the same |
| p5 | positive: `xfrm` after `dev`, `table 100`, `metric 7` | rc 0, in table 100, metric 7 | the same |
| p6 | positive: a route at 59 segments | rc 0, `segs 59` | the same |
| p7 | positive: a nexthop at 60 segments | rc 0, `segs 60` | the same |
| p8 | positive: `ioam6` trace then `dev lo` | rc 2, "lwt encapsulation type not supported" (this kernel) | the same |
| p9 | positive: `seg6local` `srh segs` then `dev lo` | rc 0, `End.B6 segs 2` | the same |
| b1a | corner: `next-csid` last (1) | **rc 139, segfault** | rc 0, installed |
| b1b | corner: `next-csid lblen 32` last (1) | **rc 139, segfault** | rc 0, installed |
| b2a | negative: `encap xfrm if_id 1 table 100 metric 7` (2) | rc 0, **in table main, no metric** | rc 0, in table 100, metric 7 |
| b2b | negative: `encap xfrm if_id 1 dev lo` (2) | rc 2, "No such device" | rc 0, `dev lo` |
| b3 | negative: `hmac x` (3) | rc 0, **no HMAC** | rc 255, `argument "x" is wrong: "hmac" value is invalid` |
| b4 | boundary: `segs` of 1024 bytes (4) | rc 0, **`segs 26`, the last cut** | rc 255, `"segs" value is too long` |
| b6a | boundary: `seg6`, 128 `::` (6) | rc 2, bare "Invalid argument" | rc 1, `Too many segments`, nothing sent |
| b6b | boundary: `rpl`, 128 `::` (6) | rc 2 (sent; this kernel lacks `rpl`) | rc 1, `Too many segments`, nothing sent |
| b7 | negative: `encap seg6 dev lo` (7) | rc 2, bare "Invalid argument" | rc 255, `argument "mode" is required` |
| b8a | corner: `ioam6` trace last (8) | rc 255, `"12" is garbage` | rc 2: sent, and refused by this kernel as it lacks `ioam6` |
| b8b | corner: `srh segs S` last (8) | rc 255, `"2001:db8:9::1" is garbage` | rc 0, installed |
| b9a | boundary: a route at 60 segments (9) | rc 0, **installed without the encap** | rc 1, `addraw_l ERROR …`, nothing installed |
| b9b | boundary: a nexthop at 61 segments (9) | rc 0, **installed without the encap** | rc 1, `addraw_l ERROR …`, nothing installed |
| b9c | boundary: a route and a nexthop at 63 short segments (9) | rc 255, `"seg6" is garbage` / `argument "seg6" is wrong` | rc 1, `rta_addattr_l: Error! max allowed bound 1024 exceeded` |
| b5 | corner: `encap ila 1:2` under valgrind (5) | 1 `points to uninitialised` report, from `get_addr64` | 0 |
| b5b | positive: `encap ila 1:2:3:4` under valgrind | 0 | 0 |

`ba5565f2` already has the `rta_addattr_l` padding fix, so b5's fixed count is 0. On 7.2.0 the same patch leaves the one report the padding bug makes (`ILA_ATTR_CSUM_MODE`), whose origin is `iproute_modify`, not `get_addr64`.

The same series, written against v7.2.0 first, was also built on nixpkgs' 7.2.0 and gave the same results. That copy had an indentation slip in patch 3's `seg6local` hunk, which checkpatch caught. That indentation correction is present in the archived nine-patch drafts; the current drafts additionally include the corrections described above. `checkpatch.pl --no-tree` on the 9 patches reports only the missing `Signed-off-by:`, and `strlcpy`, which is kernel-only advice. The build has no new warnings in the files the patches touch.

**What hasn't been done:**
- iproute2's own `testsuite/` as real root. [root-run.sh](iproute2-lwtunnel/results-2026-11-04/root-run.sh) runs it, plus the table with `ila` loaded, in a fresh netns. It needs `sudo` from a terminal. `ioam6` rows can't reach this kernel either way (no `CONFIG_IPV6_IOAM6_LWTUNNEL`);
- a man-page update: none proposed (see the 2026-11-04 run); do not document `segs` as newly required;
- a check that no distro script relies on 2's or 8's old behavior. `xfrm` after `dev` and the other route options works the same before and after.

## How xtcp2 handles them

goip copies `ip` where the request is well-formed, and refuses where `ip` crashes or sends something malformed. Each case has a row in `internal/goip/lwt_encap_srv6_args_test.go` and a form in the `lwtx` workbench family ([goip-lwt-srv6.md](../goip-lwt-srv6.md)).

| # | goip |
|---|---|
| 1 | refused as "Command line is not complete" (`next-csid` last, and `lblen N` last) |
| 2 | copied: `xfrm` skips the rest, as `ip` does |
| 3 | copied: a bad `hmac` is `hmac 0` |
| 4 | copied: `lwtSegs` keeps the first 1023 bytes, as `strlcpy` does |
| 5 | sends zeros for the missing groups |
| 6 | refused with the route bound's message, before sending ([status doc](../goip-lwt-srv6-status.md), decision log) |
| 7 | copied: mode −1 and one zero segment |
| 8 | copied: the last word is read again |
| 9 | refused, exit 1, with `addraw_l`'s message, as the fix does (`TestRouteWriteSrv6`'s "one segment more is over it") |

If these are fixed upstream, goip's copies of 2, 3, 4, 7 and 8 should change to match, along with the forms that pin them.
