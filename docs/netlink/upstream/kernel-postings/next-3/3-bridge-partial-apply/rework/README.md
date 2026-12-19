# Kernel next-3/3 rework (2026-12-16): three bounds in the port policy

**Not sent. Nothing here was mailed or pushed anywhere.**

Plan item 3: replace the 139-line validate-first patch in [../patches](../patches) with bounds in `br_port_policy`
for the three settings whose error code does not change. Unlike the vxlan and l2tp attempts, this one is smaller:
[policy-bounds-wip.diff](policy-bounds-wip.diff) is +11/-5 in three files.

| Setting | Bound | Error before and after |
|---|---|---|
| `IFLA_BRPORT_COST` | 1 to 65535 | `ERANGE` |
| `IFLA_BRPORT_PRIORITY` | at most 63 | `ERANGE` |
| `IFLA_BRPORT_GROUP_FWD_MASK` | bit 1 (MAC pause) not set | `EINVAL` |

## What was run

[demo.sh](demo.sh) is a table. Each row makes a new bridge and port, sends one request with `hairpin on` and one
other setting, and compares "accepted or refused" and the hairpin value afterwards. Both entry paths are used:
`bridge link set` (`IFLA_PROTINFO`) and `ip link set ... type bridge_slave` (`IFLA_INFO_SLAVE_DATA`).

| Kernel | Rows passing | Log |
|---|---|---|
| net `57f37cc793dc` (stock) | 12 of 18 | [log](demo-stock.txt) |
| net + policy bounds | 18 of 18 | [log](demo-patched.txt) |

The six failing rows on stock are the six refused requests that leave hairpin on. The twelve control rows (a bad
value alone is refused; boundary values 1, 65535, 0, 63, 0 and 0xfffd are accepted) pass on both.

One mistake of ours the controls caught: `bridge link set cost 0` is not sent by iproute2 at all, so that row was
wrong and was removed. A cost of 0 is tested through `ip link` only.

The only visible difference besides the six rows: on the `ip link` path the refusal now has a message ("integer out
of range", "reserved bit set"). The `bridge link` path passes no extack and prints the same text as before.

The build has no warnings. The last change to the diff (one blank line removed) was made after the run.

## Independent review (a reviewer given the patch and the tree, not our conclusion)

| Finding | Answer |
|---|---|
| The bounds are enforced on both paths, the error codes are unchanged, the mask and the limits are right, the policy has no other user | Accepted |
| Incomplete: after this, a request can still fail late for state, multicast router, EHT hosts limit and backup port, and a flush still happens before later failures | True. The patch must not be described as fixing partial application. It narrows it for three settings |
| Not a fix: bridge precedent treats moving a check into the policy as cleanup (`170afa71e3a2`, `54fc83a17285`), for net-next, no `Fixes:` | Accepted: net-next, no `Fixes:`, no stable |
| No bridge commit was found that treats a partly applied refused request as a bug | Accepted. Ask, do not assert |
| The setters' own checks stay because sysfs and ioctl use them; the mask check in `br_setport()` can no longer trigger | Say why they stay; offer to remove the mask check |
| `br_setlink()` passes no extack to the parser | Leave; could be a second small patch if asked |
| Stray blank line left in `br_stp_if.c`; the mask entry breaks after `=` | Blank line removed. Line break left: one line would be over 80 columns |

## Result

- Candidate: this patch, as an ordinary net-next cleanup titled as validation in the policy, with the hairpin demo
  as the illustration. The 139-line draft stays in [../patches](../patches) as the fallback.
- To ask in the cover, not to patch: would the same be wanted for state (above 4), multicast router and the EHT hosts
  limit, where the error would change from `EINVAL` to `ERANGE`?
- Not done: commit message, selftest rows in an existing bridge test, the bridge selftests on stock and patched,
  the lore search.
