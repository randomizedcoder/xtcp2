# Series 13: `ip -j ... show` of one entry prints text (MV1, TM1, RN1)

Write-ups: [iproute2-vrf.md](../../iproute2-vrf.md) MV1, [iproute2-tcp-metrics.md](../../iproute2-tcp-metrics.md)
TM1, [iproute2-rtnl-config-objects.md](../../iproute2-rtnl-config-objects.md) RN1. Rank 11 of the 2026-12-09
findings in [summary.md](../../summary.md).

**Status: drafted and tested 2026-12-11. Not sent, no review copy mailed.**

`[PATCH iproute2-next 0/4] ip: print JSON for show of one vrf, tcp_metrics or netconf entry` (three changes, then
an optional test patch), base iproute2-next `4ee530ba`. To netdev, Cc David Ahern, Stephen Hemminger. No `Fixes:`
tag.

| Patch | Finding | Change |
|---|---|---|
| 1/4 `ip: vrf: print JSON for show with a name` | MV1 | `ipvrf_show()`: the name branch used `printf()`; it now opens the JSON output and prints `name` and `table` as the list does; +7/-1 |
| 2/4 `ip: tcp_metrics: print JSON for show with an address` | TM1 | `tcpm_do_cmd()`: `new_json_obj()` / `delete_json_obj()` around `process_msg()` on the one-address path; +2 |
| 3/4 `ip: netconf: print JSON for show with a device and a family` | RN1 | `do_show()`: the same around `print_netconf2()` on the device-and-family path; +2 |
| 4/4 `testsuite: add -j show tests for vrf, netconf and tcp_metrics` | - | `tests/ip/vrf/show_json.t` (13 rows), `tests/ip/tcp_metrics/show_json.t` (12 rows), `tests/ip/netconf/show_json.t` (13 rows) |

All three reproduce on `4ee530ba`. RN1 needs both a device and a family (`ip -j -4 netconf show dev lo`); with a
device alone the dump path is used and already prints JSON.

Precedent: Matthieu Baerts's `e33f2e99` ("mptcp: limits: fix JSON support", 2026-11-09) fixed the same thing for
`ip -j mptcp limits show`.

## Decisions for Dave

- **Output under `-j` changes from text to JSON.** No command changes its exit status and nothing is refused. A
  script that passes `-j` and then parses the text would see different output. That is unlikely (the list form of
  each command already prints JSON), but it is the one behaviour change in the series.
- **JSON shape.** Each prints an array with one object, with the keys the list form uses (`name`, `table`; `dst`,
  `age`, ...; `family`, `interface`, ...). No key is new or renamed. The mptcp precedent used a plain object with
  no array because limits has no list form; these three have one, so the array matches it.
- **Each patch stands alone.** If Stephen or David want fewer, any of 1 to 3 can go by itself; patch 4 would lose
  that object's test file.
- **Patch 4, tcp_metrics test.** It needs a TCP connection to have an entry, and makes one with `nc` or
  `busybox nc`. With neither installed the test is skipped. If that is more than the testsuite wants, drop that one
  file.

## Checks (2026-12-11)

| Check | Result |
|---|---|
| Build, each patch | no new warnings (35, as stock, on the full build of patch 1; patches 2 and 3 rebuilt with 0) |
| Testsuite in a user namespace (`unshare -rn`), stock `ip` | FAILED: vrf 5 of 13, tcp_metrics 5 of 12, netconf 6 of 13 ([log](verify/testsuite-userns-each-patch.txt)) |
| Same, after patch 1, 2, 3 | vrf 0 from patch 1 on; tcp_metrics 0 from patch 2 on; netconf 0 after patch 3 |
| Same, patched, with busybox sh and bash `--posix` | PASS ([log](verify/testsuite-userns-shells.txt)) |
| tcp_metrics test with busybox nc, netcat-openbsd, netcat-gnu, libressl nc | PASS with each; SKIPPED with no nc at all |
| Testsuite as `testsuite/Makefile` runs it (`unshare -n`, root, QEMU) | same counts as the user namespace run, stock and after each patch; patched passes with dash, busybox sh and bash `--posix`; dmesg clean ([log](verify/testsuite-qemu.txt)) |
| The commands in the messages, as written ([script](verify/message-commands.sh)) | stock: text for the three one-entry commands; patched: JSON, and `json.load()` accepts it with and without `-p`; text without `-j` identical ([stock](verify/message-commands-stock.txt), [patched](verify/message-commands-patched.txt)) |
| Sibling sweep: 32 other `ip -j ... show/get/list` commands run on the patched build ([script](verify/sibling-sweep.sh), [log](verify/sibling-sweep.txt)) | none of those that could run here prints text. `ip xfrm` has no JSON at all (known, not this class). sr, ioam, fou and ila could not run in the user namespace |
| Static analysers on the three files | 0 new ([log](verify/static.txt)) |
| `checkpatch.pl --no-tree --strict` | 1 clean; 2 and 3 warn only about the quoted command output being over 75 characters; 4 reports only the execute bit on the `.t` files (the testsuite needs it) and the new-file MAINTAINERS reminder ([log](verify/checkpatch.txt)) |
| shellcheck (`-s sh`) on the three tests | clean |
| `git am` of 1-4 on a fresh `4ee530ba` | same tree as tested (`bb447d68`) |
| lore search (`ipvrf json`, `tcp_metrics json`, `netconf json iproute2`, `s:vrf s:json`, since 2026-06) and `git log` on the three files | no duplicate |

## Test rows

Each row has a description (`positive:`, `negative:`, `boundary:`, `corner:`) and the expected result: the exit
status, the form of the output (`json`, `json-pretty`, `text`, `none`) and how many times a marker (one per
entry) is in it, for example `rc 0: json 1`.

| File | positive | negative | boundary | corner |
|---|---|---|---|---|
| vrf (13) | list and one name, as text and as JSON; one name gives the object the list prints | a name that is not there (text, JSON); a device that is not a VRF | a name of 15 characters; table 4294967295 | pretty JSON; `-p` with no `-j` stays text; two names refused |
| tcp_metrics (12) | list and one address, as text and as JSON; one address gives the object the list prints | an address with no entry (text, JSON) | `ADDRESS/32` (one-entry path); a `/8` prefix (dump path) | pretty JSON; the `address` keyword; `-p` with no `-j` stays text |
| netconf (13) | device with both families and with IPv4, as text and as JSON; IPv6 JSON; IPv4 gives the object the list prints | a device that is not there (text, JSON) | a device name of 15 characters, IPv4 and IPv6 | pretty JSON; no device (dump path); `-p` with no `-j` stays text |

Rows that fail on stock are the `-j` rows on the one-entry path: vrf 5, tcp_metrics 5, netconf 6.

## Not covered

- `ip vrf identify`, `ip vrf pids` and `ip vrf exec` print text under `-j`. They have no list form and were left
  alone.
- TM2 (the `fopen_miss` key name) and MV2 to MV4 are not in this series: key names and exit codes are on the
  do-not-send list.
- The error paths are unchanged: a missing VRF, device or address still prints the error and no JSON.
- IPv6 tcp_metrics entries were not tested (the code path is the same).

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 5 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
