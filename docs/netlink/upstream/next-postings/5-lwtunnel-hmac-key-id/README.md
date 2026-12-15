# Posting 5: seg6/seg6local silently drop an invalid HMAC key ID

Tier 1 row 5 in [summary.md](../../summary.md). Write-up:
[iproute2-lwtunnel-encap-parsing.md](../../iproute2-lwtunnel-encap-parsing.md),
bug #3. Drafted and tested; effort XS.

## The bug

The seg6 and seg6local parsers ignore `get_u32()` failures when reading an
HMAC key ID. Values such as `hmac x` and `hmac 4294967296` leave the ID at
zero, so ip installs the route without the requested HMAC protection.

Fix in hand: `0001-seg6-seg6local-refuse-an-invalid-hmac-key-id.patch`
(copied from [iproute2-lwtunnel/](../../iproute2-lwtunnel/)), +4/-2.
`Fixes: e8493916a8ed` and `Fixes: 8db158b9caac` tags in the draft.

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch: `0001-seg6-reject-an-invalid-hmac-key-id.patch`. +4/-2, unchanged code. Subject shortened to `seg6: reject an invalid hmac key id`.

- [x] Repro (`unshare -rn`, dev lo). Stock: `seg6 ... hmac x` and
      `hmac 4294967296` exit 0 and install without hmac, and so does `seg6local
      action End.B6 srh segs ... hmac x`. Patched rejects all three; `hmac 5`
      still works.
- [x] checkpatch clean apart from the known noise (`Assisted-by`, `--no-tree`
      Fixes ids).
- [x] Message carries a paste-able example (`... encap seg6 mode encap segs
      2001:db8::1 hmac x` on `dev lo`), run on plain builds: stock rc 0 and no
      hmac in the route; patched rejects it.
- [ ] On the day: `git fetch`; if `origin/main` moved, re-apply, re-run
      `format-patch`, re-read the diff. Then `git send-email` the file here.

## Send order

Fifth of the 13 planned postings, drafted. It touches the same file as postings
2 and 4 (`ip/iproute_lwtunnel.c`) but doesn't depend on them. It waits only to
stay within the two-open-postings limit. Posting 6 follows this one.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: the result of `get_u32()` (or another `get_*()` number parser) is ignored.
Search: `git grep -n -E '^\s*(get_(u|s|be|x)?[0-9a-z_]*|get_addr[0-9a-z_]*|get_prefix[0-9a-z_]*|get_time[0-9a-z_]*|get_rate[0-9a-z_]*|get_size[0-9a-z_]*|ll_addr_a2n|hex2mem|parse_percent|strtou?l+|...)\(' origin/main -- ':!include' ':!testsuite'`
(statements that start with the call; 121 hits read), and `git grep -n -E '\bato(i|l|ll)\(' origin/main`.

| Site | Verdict | How checked |
|---|---|---|
| ip/iproute_lwtunnel.c:1016, 1569 | SAME BUG, fixed by this posting | ran |
| 82 bare `get_addr()` / `get_prefix()` calls (ip/, bridge/) | different semantics: both exit on a bad value | by reading (lib/utils.c) |
| ip/ipmacsec.c:1397 `get_icvlen()` | already guarded: void helper that calls `invarg()` | by reading |
| rdma/utils.c:185 bare `strtol()` | different semantics: only `endp`/`errno` are wanted | by reading |
| tc/f_flower.c:2693, tc/m_tunnel_key.c:578 bare `hex2mem()` | different semantics: print path, converting the tool's own hex string | by reading |
| tc/q_red.c:150, tc/q_gred.c:241 `get_rate(&rate, "10Mbit")` | different semantics: constant input | by reading |
| `atoi()`/`atol()`: 52 sites (bridge/vlan.c 11, bridge/fdb.c 4, bridge/mdb.c 4, misc/arpd.c 4, tipc 10, ...) | related, not the same idiom: no error return to ignore | counted only |

Result: none for the pattern (no other ignored `get_*()` result in the tree). `atoi()` without validation is tree-wide (52 sites): separate cleanup.

## 2026-12-08: re-triaged, rebased to iproute2-next, ready, not sent

Rule check: it needs an invalid value on the command line, so by Stephen's standard it is not a fix. `[PATCH
iproute2-next]`, both `Fixes:` tags dropped, subject unchanged (`seg6: reject an invalid hmac key id`). Cc David, Stephen.
Code unchanged. The earlier draft is in `old/`. Review copy mailed to Dave.

On next `06b62d17`:

| Check | Stock | Patched |
|---|---|---|
| `verify/probe.sh TREE`, 13 rows (seg6 and seg6local End.B6) | 7 fail | 0 fail |
| flake `static` on `ip/iproute_lwtunnel.c` | same findings | 0 new |
| checkpatch, applies alone to next | | clean, yes |

## 2026-12-08 (later): review applied, ready, not sent

- **`hmac 0`** parsed fine and `parse_srh()` treats 0 as "no HMAC", so the first next draft still installed an
  unauthenticated route for it. Now `get_u32(...) || !hmac` in both parsers. 0 is not a key id: the kernel's
  `seg6_genl_sethmac()` returns `-EINVAL` for it. This does change `hmac 0` from accepted to refused.
- **`hmac -1`** is refused only where `unsigned long` is 64 bits; on 32-bit `get_u32()` takes it as 4294967295. That is
  `get_u32()` behaviour tree-wide, so the claim was dropped from the patch note; the probe row stays, labelled.

Probe is now 16 rows: stock 10 fail, patched 0. Static 0 new, checkpatch `--strict` clean. First next draft in `old/`.

## 2026-12-08 (evening): `hmac 0` kept, flagged for the maintainers

Dave's decision: keep the `hmac 0` rejection because it is a real foot gun, and say in the posting that it is a
behaviour change that needs careful consideration. A paragraph below the `---` line now says so, gives the two
supporting facts (ip-route(8) does not document 0 as "none"; the kernel refuses key id 0 with `-EINVAL`) and offers
to drop that part. Code unchanged. Fresh review copy mailed to Dave. Not sent to netdev.

## 2026-12-08 (night): flipped, `hmac 0` stays valid

Dave's decision, replacing the two sections above: `hmac 0` is a supported input and keeps working. 0 is the "no HMAC"
value by design: `parse_srh()` tests `if (hmac)` before adding the TLV, and the kernel cannot hold a key 0
(`seg6_genl_sethmac()` returns `-EINVAL`), so `hmac 0` can only mean "none" and a script that always passes
`hmac $KEYID` relies on it. The reviewer's P1 (reject `!hmac`) is therefore not taken.

The patch is back to the `get_u32()` result check alone, in both parsers. The message now says `"hmac 0" is unchanged`,
and the "needs a careful look" paragraph is gone. The version that refused 0 is `old/0001-rejects-zero.patch`.

On next `06b62d17`:

| Check | Stock | Patched |
|---|---|---|
| `verify/probe.sh TREE`, 16 rows; the three 0 rows expect `rc 0: no hmac` | 7 fail | 0 fail |
| The command in the message (`hmac x`) | rc 0, route with no hmac | refused, rc 255 |
| flake `static` on `ip/iproute_lwtunnel.c` (clang, clang-tidy, cppcheck, gcc analyzer) | | 0 new |
| checkpatch `--strict`; `git am` on next gives the tested tree | | clean, yes |

Review copy mailed to Dave. Not sent to netdev.

Possible follow-up, not drafted: a man page line in ip-route(8) saying key id 0 means no HMAC.

## 2026-12-08 (night, later): negative numbers mentioned, to be sent separately

The note below `---` now says that `get_u32()` takes some negative numbers (`hmac -18446744073709551611` installs
key 5) and that this will be sent separately because it is in the helper and changes every caller. Confirmed through
`ip` on next `06b62d17`, stock and patched alike. The probe gained a row recording that behaviour, so it is 17 rows:
stock 7 fail, patched 0. Code unchanged; checkpatch `--strict` clean. Review copy mailed to Dave. Not sent to netdev.
The helper finding is under "Action items" in `summary.md`.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 1 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

Lore: Maks Mishin sent the seg6local half of this in 2024 ("iproute_lwtunnel: Add check for result of get_u32 function", `20240707154928.20090-1-maks.mishinFZ@gmail.com`); Stephen asked him to fix the other unchecked `get_u32()` in the file too, and no v2 came. This patch fixes both sites, which is what Stephen asked for. Optional: one line below `---` naming that thread. Hangbin Liu's `[PATCH iproute2-next RFC] ip: lwtunnel: add OAM flag support for seg6` (2026-12-09) touches the same parser; no conflict today.

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
