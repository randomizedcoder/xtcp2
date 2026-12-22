# Kernel 5: host-wide TCP socket dumps (all network namespaces)

**Not sent.** Draft of 2026-12-21: [RFC PATCH net-next 0/6](rfc-net-next/0000-cover-letter.patch), based on
net-next `73726e7bf8e6`. [send.sh](send.sh) does a dry run only. Sending needs Dave's explicit word; the approval
for the vxlan RFC does not cover this one.

The kernel branch is `inet-diag-all-netns-bounded` in `~/Downloads/net-next-diag-bounded`. The working files,
guest definitions and full logs are in `kernel/inet-diag-all-netns/` of the xtcp2 checkout (not yet in the repo).

## What changed from the 2026-12-10 draft

| Item | Before | Now |
|---|---|---|
| Base | net-next `82560a7ce5dd` | net-next `73726e7bf8e6` |
| Patches | 7 | 6: the array-reuse patch landed 2026-12-18 as `7294d37c32bd` |
| Sysctl `net.core.sock_diag_all_netns` | cover asked whether to keep it | kept as the feature's own switch (Dave, 2026-12-21) |
| `listns()` claim | from reading the code | new selftest case `test_socket_only_netns` shows it |
| Cover | four questions | one question, a "What I may have wrong" list, one AI sentence |
| Cost table | with and without the array-reuse patch | plain numbers, measured again on the new base |
| Sign-off | none | `Signed-off-by: Dave Seddon` added when formatting; Dave to confirm |
| Recipients | netdev, Christian Brauner, containers list | `get_maintainer.pl` without git fallback, plus Christian Brauner for nstree |

## Results on net-next `73726e7bf8e6` plus the series

x86-64 KVM guests, one at a time, 2026-12-21. Kernel patches 1 to 5 did not change between the two selftest
versions.

| Guest | Selftest version | Result |
|---|---|---|
| default (lockdep, DEBUG_NET) | 38 cases | 38 pass |
| KASAN | 38 cases | 38 pass, no report |
| modular INET_DIAG | 37 cases | 37 pass |
| stress | 37 cases | 37 pass |
| no CONFIG_SYSCTL | mode check | pass: request refused, local dump has no cookie |
| no CONFIG_NET_NS | mode check | pass: host-wide equals local, every record has the cookie |
| SELinux | 5 checks | pass, including a per-type policy that denies type 22 |
| i686 decoder | build-time check | builds |
| KCSAN | 37 cases | 37 pass; 7 reports (lockdep against `pipe_poll` ×6 and `run_posix_cpu_timers` ×1), no series function in any stack; the guest's gate counts any report as a failure |
| KCSAN control (unpatched) | 4 cases | pass, 0 reports; runs far fewer cases, so not a like-for-like comparison |

Cost of empty private tables, CPU time of one IPv4 request, median of ten:

| Empty private tables | ms | MemAvailable drop |
|---|---:|---:|
| 16 x 65,536 | 1.67 | 12 MB |
| 16 x 1M | 27.12 | 134 MB |
| 1 x 16M | 27.15 | 131 MB |
| 8 x 16M | 199.83 | 1.0 GB |

Wake-up delay of a 1 ms sleeper on the reader's CPU, 8 x 16M fixture (p50/p99/max): no reader 0.07/0.10/0.32 ms,
reader polling 0.40/0.41/0.58 ms.

Checks on the files in `rfc-net-next/`: `git am` on a clean `73726e7bf8e6` gives the same tree as the tested
branch (`19dc83445c95`); [checkpatch --strict](verify/checkpatch.txt) reports only the MAINTAINERS advisory on
patch 6; the [dry run](verify/dry-run.txt) lists seven mails.

## Not done

- Ordinary per-namespace dumps, series against stock, were not measured on this base.
- Modular, stress and KCSAN guests were not run again with the 38-case selftest.
- The cursor fixture and per-commit builds were not run on this base.
- Lock hold times were not measured.
- No test outside x86-64 KVM guests.

## Open before a send

- Dave reads the cover and confirms the sign-off and the recipient list (20 addresses and lists besides Dave, with Matt Mathis added at Dave's request on 2026-12-21; `get_maintainer.pl` also names Randy Dunlap and the bpf list, left out).
- net-next is closed until 2027-01-04. RFCs are allowed, but the vxlan RFC already went out on 2026-12-21.
