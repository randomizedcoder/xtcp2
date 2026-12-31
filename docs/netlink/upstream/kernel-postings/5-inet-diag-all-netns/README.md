# Kernel 5: host-wide TCP socket dumps (all network namespaces)

**Sent to netdev 2026-12-22 12:01 PST** — [RFC PATCH net-next 0/6](rfc-net-next/0000-cover-letter.patch)
([lore](https://lore.kernel.org/netdev/20261222200147.131735-1-dave.seddon.ca@gmail.com/), seen on lore by Dave 2026-12-22), based on net-next `73726e7bf8e6`. Dave approved the send
("Send now", 2026-12-22). Seven mails, each accepted for 21 addresses; the record is
[verify/send-log.txt](verify/send-log.txt). net-next was closed until 2027-01-04, which still allows RFCs, so
replies may be slow. [send.sh](send.sh) does a dry run only and is kept as a record; do not send these files again.

The kernel branch is `inet-diag-all-netns-bounded` in `~/Downloads/net-next-diag-bounded`. The working files,
guest definitions and full logs are in `kernel/inet-diag-all-netns/` of the xtcp2 checkout (not yet in the repo).

## Cover revision of 2026-12-22

Text only, after a review of the 2026-12-21 copy. The six patches and every number are unchanged.

- The empty-table cost item now names the 1.26 s request on the BPI-F3 and asks whether the walk should stop
  on a pending signal. The walk calls `cond_resched()` and has no signal check.
- The benefit table says how it was measured: netlink sockets opened beforehand, 32 requests on 16 sockets
  against 2 requests on one.
- The private-table sentence is corrected: 15 namespaces have a private 4,096-bucket table and the host keeps
  its 1,048,576-bucket table.
- The wake-up table reports the median and the 99th percentile, not the worst value.
- Shorter: the patch list is gone (the shortlog has it), and the walk and testing lists are condensed.

## What changed from the 2026-12-10 draft

| Item | Before | Now |
|---|---|---|
| Base | net-next `82560a7ce5dd` | net-next `73726e7bf8e6` |
| Patches | 7 | 6: the array-reuse patch landed 2026-12-18 as `7294d37c32bd` |
| Sysctl `net.core.sock_diag_all_netns` | cover asked whether to keep it | kept as the feature's own switch (Dave, 2026-12-21) |
| `listns()` claim | from reading the code | new selftest case `test_socket_only_netns` shows it |
| Cover | four questions | one question, a "What I may have wrong" list, one AI sentence naming Claude, Codex and GLM 5.3 (Dave, 2026-12-21) |
| Cost table | with and without the array-reuse patch | plain numbers, measured again on the new base, x86-64 and arm64 |
| Benefit | not in the cover | per-namespace loop against one host-wide dump, measured on a Pi 5 guest |
| Selftest | 37 cases | 38 cases; a review on 2026-12-21 found `test_private_netns_dies_mid_walk` could pass wrongly and two constants were not portable, both fixed |
| Sign-off | none | `Signed-off-by: Dave Seddon` added when formatting; Dave to confirm |
| Recipients | netdev, Christian Brauner, containers list | `get_maintainer.pl` without git fallback, plus Christian Brauner for nstree |

## Results on net-next `73726e7bf8e6` plus the series

KVM guests, one at a time, 2026-12-21: x86-64 on the build host, arm64 on a Raspberry Pi 5 (cross-built kernel,
run with QEMU on the Pi; the Pi's own system was not changed). Kernel patches 1 to 5 did not change between the
selftest versions.

| Guest | Selftest version | Result |
|---|---|---|
| default (lockdep, DEBUG_NET) | 38 cases, with the review fixes | 38 pass |
| KASAN | 38 cases, with the review fixes | 38 pass, no report |
| arm64 on a Pi 5 (lockdep, DEBUG_NET) | 38 cases, with the review fixes | 38 pass, no warning |
| riscv64, Banana Pi BPI-F3 itself, not a guest (lockdep, DEBUG_NET) | 38 cases, with the review fixes | 38 pass, no warning |
| riscv64, BPI-F3 itself (KASAN) | 38 cases, with the review fixes | 38 pass, no report |
| arm64, Raspberry Pi 5 itself, not a guest (lockdep, DEBUG_NET) | 38 cases, with the review fixes | 38 pass, no warning |
| modular INET_DIAG | 37 cases | 37 pass |
| stress | 37 cases | 37 pass |
| no CONFIG_SYSCTL | mode check | pass: request refused, local dump has no cookie |
| no CONFIG_NET_NS | mode check | pass: host-wide equals local, every record has the cookie |
| SELinux | 5 checks | pass, including a per-type policy that denies type 22 |
| i686 decoder | build-time check | builds |
| KCSAN | 37 cases | 37 pass; 7 reports (lockdep against `pipe_poll` ×6 and `run_posix_cpu_timers` ×1), no series function in any stack; the guest's gate counts any report as a failure |
| KCSAN control (unpatched) | 4 cases | pass, 0 reports; runs far fewer cases, so not a like-for-like comparison |

Cost of empty private tables, CPU time of one IPv4 request, median of ten:

| Empty private tables | x86-64 ms | Pi 5 ms | MemAvailable drop (x86-64) |
|---|---:|---:|---:|
| 16 x 65,536 | 1.67 | 1.93 | 12 MB |
| 16 x 1M | 27.12 | 21.65 | 134 MB |
| 1 x 16M | 27.15 | 21.62 | 131 MB |
| 8 x 16M | 199.83 | 172.12 | 1.0 GB |

Wake-up delay of a 1 ms sleeper on the reader's CPU, 8 x 16M fixture (p50/p99/max):

| | x86-64 | Pi 5 |
|---|---|---|
| no reader | 0.07/0.10/0.32 ms | 0.06/0.07/0.77 ms |
| reader polling | 0.40/0.41/0.58 ms | 3.00/3.01/4.05 ms |

The Pi figure is close to one 4 ms tick less the 1 ms sleep. Why the x86-64 guest differs is not known.

Benefit, Pi 5 guest: CPU ms of one IPv4 plus IPv6 poll over 16 namespaces, 512 sockets reported, median of 21.

| Tables | Per-namespace loop | One host-wide dump |
|---|---:|---:|
| shared, 16,384 buckets | 6.09 | 4.48 |
| shared, 1,048,576 buckets | 52.36 | 7.50 |
| private, 4,096 buckets each (host table 1,048,576) | 8.28 | 7.50 |

Ordinary dumps, Pi 5 guest: local dump of 100,003 sockets, CPU ms, median of ten, two boots each in alternating
order. Unpatched base 83.69 and 83.67; with the series 80.60 and 84.70.

Runs directly on the boards, 2026-12-22. The test kernels were started with kexec; the installed systems were
not changed. On the BPI-F3 the kernel uses the board's own config with loaded drivers built in, and the board's
own 7.2.0-rc1 kernel skips the selftest cleanly. One kexec from the test kernel back into 7.2.0-rc1 hung the
board (illegal-instruction faults in userspace); every later cycle returned with a normal reboot.

BPI-F3 timings, non-debug kernels, CPU ms:

| Measurement | Unpatched (two boots) | With the series (two boots) |
|---|---:|---:|
| Ordinary dump, 100,008 sockets | 565.18, 565.33 | 568.67, 568.76 |
| Ordinary dump, 1,006 sockets | 6.88, 6.88 | 7.03, 7.02 |

| Empty private tables | One IPv4 host-wide request |
|---|---:|
| 16 x 65,536 | 11.20 |
| 16 x 1M | 159.21 |
| 1 x 16M | 158.95 |
| 8 x 16M | 1263.97 |

Wake-up delay with the 8 x 16M fixture (p50/p99/max): no reader 0.06/0.23/3.00 ms, reader polling
1.96/1.98/2.09 ms.

| Tables, 16 namespaces, 515 sockets reported | Per-namespace loop | One host-wide dump |
|---|---:|---:|
| shared, 65,536 buckets | 105.80 | 49.64 |
| shared, 1,048,576 buckets | 409.01 | 68.65 |
| private, 4,096 buckets each (host table 1,048,576) | 86.63 | 69.04 |

The board had three established sockets of its own during the run, so the benefit benchmark there counts what
exists before it starts; the diff is kept with the logs.

The same timings on the x86-64 host on 2026-12-21 are not used: another kernel build was running there (load
average 13 to 33), and the patched guest was also half as fast at plain connection setup.

Checks on the files in `rfc-net-next/`: `git am` on a clean `73726e7bf8e6` gives the same tree as the tested
branch (`21f9e04d52dd`); [checkpatch --strict](verify/checkpatch.txt) reports only the MAINTAINERS advisory on
patch 6; the [dry run](verify/dry-run.txt) lists seven mails.

## Not done

- Modular, stress and KCSAN guests were not run again with the 38-case selftest.
- The Pi 5 direct run was the selftest only. The mainline kernel got the Pi's vendor device tree through kexec and did not find the SD card or Ethernet, so the log went to the NVMe and no timings were taken there.
- No 500,013-socket ordinary dump anywhere on this base.
- The cursor fixture and per-commit builds were not run on this base.
- Lock hold times were not measured.

## Open before a send

- Dave reads the cover and confirms the sign-off and the recipient list (20 addresses and lists besides Dave, with Matt Mathis added at Dave's request on 2026-12-21; `get_maintainer.pl` also names Randy Dunlap and the bpf list, left out).
- net-next is closed until 2027-01-04. RFCs are allowed, but the vxlan RFC already went out on 2026-12-21.
