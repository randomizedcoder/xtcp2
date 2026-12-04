# rocm-ernic verification, round 2

Status: plan (2026-11-25). Follows [design-rocm-ernic-nics.md](design-rocm-ernic-nics.md), whose phases 0–4 put two emulated ionic NICs in the golden VM.

The emulator counts frames, never time, so the same workload gives the same faults. That makes it an exact outside witness for what xtcp2 reports. Round 1 compared guest counters only with each other; this round compares them, and xtcp2's TCP counters, with the emulator's own counts, fixes a bug found on the way, and pins the uplink choice with tests.

## Background

PR #335 put two ionic NICs in the golden VM:
- **ionic0** is in the root netns, is uplink 1, and has fault `eth_tx: every 50 drop`.
- **ionic1** is in netns golden-ernic-b, with fault `eth_rx: every 64 drop`.

Gaps found while planning:
1. **Egress metric bug:** `insertRoute` (`pkg/localnet/localnet.go:333`) lets a later route with the same prefix overwrite an earlier one. The kernel lists same-prefix routes in ascending metric order:
   - IPv4: `fib_find_alias`, net/ipv4/fib_trie.c:1006.
   - IPv6: `fib6_add_rt2node`, net/ipv6/ip6_fib.c:1212.

   So with two default routes, `enrich_socket_dest_egress_ifname` names the **highest**-metric route, the one the kernel uses last. The parsed `RouteInfo.Priority` (`pkg/xtcpnl/xtcpnl_rtmsg.go:108`) is never used.
2. **Emulator counts are lost:** rocm-ernic prints `Fault <site>: eligible X, fired Y` only on a clean SIGINT/TERM shutdown. Two things throw that away today:
   - `mkGoldenCaptureRunner`'s EXIT trap (`nix/microvms/lib.nix:1296`) runs `rm -rf "$STAGE"` before it stops the VM, which deletes `$STAGE/ernic/*.log`.
   - `ernic-run-many`'s `stop_group` (`nix/ernic/run-many.nix:138`) waits only for the group leader, then SIGKILLs the group. That can kill a server before it calls `report_faults`.
3. **Frames could be checked exactly against TCP counters:**
   - `tp->segs_out` counts every transmitted segment, including SYNs, pure ACKs and retransmits (net/ipv4/tcp_output.c:1758).
   - `segs_in` counts every received skb (include/net/tcp.h:2836); a child socket starts at 1 (tcp_minisocks.c:574).
   - With TSO/GSO/GRO off, one segment is one frame.
   - So the frames the emulator saw on `eth_tx` should equal the sum of the senders' `tcp_info_segs_out` as xtcp2 reports it.
4. **Two flakes predate this work:**
   - netem `loss_seen` fails in about 1 run in 5.
   - In 1 of 5 runs, one stray frame reaches ionic1.
5. **Uplinks:** `nicinfo.DefaultUplinks` (`pkg/nicinfo/uplinks.go:37`) never reads the metric. It relies on the kernel listing order and runs once at startup (`pkg/xtcp/enrich.go:111`). The tests' route helpers write metric 0 (v4) or a single fixed metric (v6), so nothing pins that reliance.

**Decisions:** one PR for all phases, the egress fix included; the golden ionic profile stays at 100000 Mb/s.

## Phase 0: spike (findings go in the doc; no code kept)

One capture with local hacks, to confirm:
1. A clean TERM (after the run-many fix) prints the `Fault` lines for ionic0 and ionic1.
2. Taking ionic0/ionic1 down after the final counter read freezes the counters: no frames are sent at poweroff.
3. On one capture, sum(client `segs_out`) for the 4 ionic clients equals `tx_packets + tx_dropped` on ionic0. If it is off by a constant, find the cause in the kernel source and record it with file:line.
4. A free PCI slot pair for ionic2/ionic3. Slot 0x1f is the only one known free, so the fallback is `-device pci-bridge,id=ernicbr,chassis_nr=1,addr=0x1f` with both NICs on `bus=ernicbr`.
5. The phase 5 `sequence` pattern finishes the 4 MiB transfer without a long stall.

## Phase 1: egress follows the lowest metric (Go)

- `routeEntry` gains `prio uint32` (from `ri.Priority`).
- `insertRoute` replaces an existing non-self entry only if the new route's `prio` is strictly lower. On equal prio the first one seen wins, which matches the kernel: its lookup takes the first alias in list order, and the dump order is the list order.
- The self-entry rule is unchanged. The comment cites the kernel lines above.
- **Golden VM row** in netns `golden-metric`:
  - two veths to `golden-metric-peer`, with default routes at metric 100 (`m1`) and 200 (`m2`);
  - a listener in the peer on 192.0.2.80 (lo), and one client connection to it;
  - row `egress_metric`: the client's egress is `m1`.
  - Red on main (it gives `m2`); recapture the fixture.

**T1 `TestLookupEgressMetric`** (`pkg/localnet/localnet_test.go`, in the existing BuildSnapshot style)

| name | category | description | input | expected |
|---|---|---|---|---|
| lowest_wins_dump_order | positive | the lower metric wins in the kernel's order | default m1 prio 100 then m2 prio 200 | egress m1 |
| lowest_wins_reverse | positive | order does not matter | m2 200 then m1 100 | egress m1 |
| specific_beats_metric | negative | longest prefix still beats metric | 10/8 prio 900 on eth1, default prio 1 on eth0; dst 10.1.1.1 | egress eth1 |
| equal_prio_first | boundary | equal metric keeps the first seen, like the kernel | m1 100 then m2 100 | egress m1 |
| prio_zero | boundary | metric 0 (no RTA_PRIORITY) is the lowest | m1 no prio, m2 prio 1 | egress m1 |
| self_kept | corner | a self /32 is never replaced by a lower-metric route | addr 10.0.0.5, route 10.0.0.5/32 prio 0 | LocalitySelf |
| v6_default | corner | IPv6 follows the same rule | ::/0 prio 1024 on m2, prio 256 on m1 | egress m1 |
| multipath_lower | corner | a lower-metric multipath route wins, with oif 0 | multipath prio 10, single-path prio 20 | egress empty (oif 0) |

## Phase 2: keep and read the emulator's counts

- **`nix/ernic/run-many.nix`:**
  - The fabric trap sends TERM to every server, then `wait`s for each one, up to 10 s, before exiting.
  - `stop_group` then needs no early SIGKILL.
  - New option `--pcap IFNAME`: tcpdump inside the fabric writes `DIR/<ifname>.pcap`; used in phase 4.
- **`nix/microvms/lib.nix` `mkGoldenCaptureRunner`:**
  - After `xtcp2-golden check`: power off the VM, `wait` on run-many, copy `$STAGE/ernic/*.log` next to `$LOG`, then run the host check.
  - The EXIT trap's `rm -rf "$STAGE"` moves after the VM stop.
  - The runner prints ROW lines, and fails on `ROW … FAIL`, as `mkFamiliesRunner` already does.
- **Guest (`golden-capture.sh`):**
  - After the last xtcp2 read, it prints one line: `GOLDEN_ERNIC_COUNTERS ionic0 tx=… dropped=… ionic1 rx=… segs_out=… segs_in=…`. The segs values are summed from the captured records, not from `ss`.
  - Then `ip link set ionic0 down`, and the same for ionic1 inside its netns.
- **Host check `ernic-oracle`:** a small shell script in `nix/microvms/scripts/` that parses the `Fault` lines and the COUNTERS line. Its pure logic is tested by T2 against fixture log text.

**T2 `checks.ernic-oracle`** (shell table, fixture log snippets; prints `ROW` lines)

| name | category | description | input | expected |
|---|---|---|---|---|
| tx_match | positive | the emulator's tx count equals the guest's | `eligible 14838, fired 296`; tx=14542 dropped=296 | PASS |
| rx_match | positive | rx eligible equals delivered plus dropped | rx `eligible 9000, fired 140`; ionic1 rx=8860 | PASS |
| fired_mismatch | negative | a guest counter that disagrees fails | fired 296, dropped=295 | FAIL `ionic0 fired 296 != tx_dropped 295` |
| no_fault_line | negative | a missing count (unclean stop) fails | log without a `Fault` line | FAIL `no Fault line for ionic0` |
| zero_eligible | boundary | a site that saw nothing is reported, not divided by zero | `eligible 0, fired 0` | FAIL `ionic0 saw no frames` |
| fired_equals_eligible | boundary | every frame dropped is still consistent | `eligible 50, fired 50`, tx=0 dropped=50 | PASS |
| two_sites | corner | lines for other sites or NICs are not mixed up | ionic0 and ionic1 logs, eth_tx and eth_rx sites | each compared with its own NIC |
| u64 | corner | large counts parse | eligible 18446744073709551615 | parsed exactly; no overflow |

## Phase 3: frame accounting, the emulator against xtcp2's TCP counters

These are new ROWs. Guest rows go in `golden-capture.sh`; the exact three-way comparison is in the host `ernic-oracle`.

| name | category | description | input | expected |
|---|---|---|---|---|
| segs_out_frames | positive | client segments equal ionic0 tx frames | sum `tcp_info_segs_out`, 4 ionic clients | == tx_packets + tx_dropped == emulator eligible (± the phase 0 constant) |
| segs_in_frames | positive | server segments equal ionic1 delivered frames | sum `tcp_info_segs_in` of the server children in golden-ernic-b | == ionic1 rx_packets (± constant) |
| retrans_covers_drops | boundary | every dropped data frame was retransmitted | sum `tcp_info_total_retrans`, ionic0 clients | ≥ ionic0 tx_dropped |
| bytes_retrans_mss | boundary | retransmitted bytes match the drops | sum `tcp_info_bytes_retrans` | ≥ tx_dropped × (mss − 1) |
| idle_segs_zero | negative | sockets not on ionic add no ionic frames | non-ionic rows | excluded; the sum is taken over ionic rows only |
| quiescent | corner | the counters are final when read | two reads 1 s apart | equal |

Any column that comes out exactly equal also gets a goldenrec unit row (`pkg/goldenrec/diff_test.go`) only if that column's diff rule changes; otherwise there is no Go change.

## Phase 4: the two flakes

- **Stray ionic1 frame:** run captures with `--pcap br-ernic` until it reproduces, identify the frame, and remove its source. Then `no_noise` again requires ionic1 rx to be 0 (red with the requirement restored, green after the fix).
- **netem `loss_seen` (TODO):** the row's detail now reports netem's own drop count per namespace (`tc -s qdisc`). It failed once in the last 8 captures. netem dropped 97 and 101 packets in golden-bulk-a and golden-bulk-b, yet the dctcp client had 0 retransmits over 4145 segments. The other three clients had 64 to 98, and in a passing run every client has 40 to 110. So the loss did not miss at random: one whole flow got through it. netem has no `ecn` option here, so it drops ECT packets as well. The cause is still open.
  - If found: fix it, and turn the row's per-client check into a table row.
  - If not found within the phase's captures: record it as a TODO in the Status section and keep going.

## Phase 5: one deterministic loss pattern on a single flow

- **New pair:** ionic2 in netns `golden-ernic-c` (10.0.5.15) and ionic3 in netns `golden-ernic-d` (10.0.5.16), both unmanaged, at PCI slots 0x1b and 0x1c. They are on their own fabric bridge, `br-ernic2`, so no frame of the first pair reaches them. The client's own namespace keeps the flow out of the root namespace's ionic0 rows, which select on destination port 4000.
- **ionic2 fault:** `eth_tx: sequence "0x500,1x1,0x500,1x3,0x500,1x8,0x60000"`. The counts are decimal (`1xK` repeats K times; src/ionic/ionic_fault.c upstream), 61512 events in all, so the pattern never repeats within the transfer. It drops frame 501 alone, then 1002-1004, then 1505-1512: 12 drops, all in the first half of the transfer's roughly 3100 frames.
- **Traffic:** one cubic `-bulk 4MiB` echo, the only traffic on either NIC, with keepalive off.
- **ROWs** (guest; the host oracle adds `oracle_tx`, `oracle_segs_out` and `oracle_segs_in` for ionic2 and ionic3):

| name | category | description | input | expected |
|---|---|---|---|---|
| seq_fired | boundary | exactly the pattern's drops | ionic2 tx_dropped (the oracle checks the emulator's fired) | 12 |
| seq_retrans | positive | xtcp2 sees the recovery | `tcp_info_total_retrans` of the flow | > 0 (pure ACK drops are never resent, so not ≥ 12) |
| seq_segs_out | positive | exact frame accounting on one flow | `tcp_info_segs_out` | == tx_packets + tx_dropped |
| seq_no_noise | corner | nothing on the pair before the transfer | ionic2 tx, ionic3 rx | 0 0 |
| seq_quiescent | corner | the counters are final when read | two reads 1 s apart | equal |
| seq_egress | negative | the flow is not attributed to uplink ionic0 | egress ifname | ionic2 |
| seq_no_rto | corner | short bursts recover without a timeout | `tcp_info_total_rto` | 0 (it was 0 in six of six captures, so it is asserted) |

- `DefaultFaultNetns` gains `golden-ernic-c` and `golden-ernic-d`, with red `TestDiff` rows first (`fault_ernic_c`, `fault_ernic_d`). `DefaultFaultEgress` is unchanged: the flow's sockets are already in fault namespaces.

## Phase 6: uplink corner cases (Go unit tests and documentation; no behavior change)

- **Fixtures:** `routeV4`/`routeV6` in `pkg/nicinfo/uplinks_test.go` gain a metric argument.
- **Header comment:** `DefaultUplinks` gets a comment saying it relies on the kernel listing order (ascending metric, with the file:lines above) and is evaluated once at startup.
- **Status section:** records that the uplink columns don't follow a runtime metric swap until restart (a TODO, not changed here).

**T6 additions to `TestDefaultUplinksFixture` / `TestParseDefaultRoutesV4`/`V6`**

| name | category | description | input | expected |
|---|---|---|---|---|
| kernel_order | positive | routes in kernel (metric) order give the uplinks in that order | eth1 100, eth0 200 | [eth1 eth0] |
| v4_before_v6 | positive | IPv4 defaults come before IPv6 ones whatever the metric | v4 eth0 1000, v6 eth1 1 | [eth0 eth1] |
| metric_ignored | negative | the parser does not reorder (it trusts the kernel) | eth0 200 listed before eth1 100 | [eth0 eth1], so the reliance is pinned |
| equal_metric | boundary | equal metric keeps the listing order | eth1 100, eth0 100 | [eth1 eth0] |
| none_physical_fallback | corner | no default route falls back to the sysfs NICs | empty route files, two sysfs NICs | PhysicalInterfaces order |
| same_nic_twice | corner | a NIC with v4 and v6 defaults counts once | eth0 in both | [eth0] |

## Critical files

- `pkg/localnet/localnet.go`, `pkg/localnet/localnet_test.go`
- `nix/ernic/run-many.nix`, `nix/checks/ernic-run-many.nix` (new rows: `clean_stop` positive: a fake server's shutdown line reaches the log; `pcap` positive; `pcap_no_fabric` negative: `--pcap` without a bridge is rejected)
- `nix/microvms/lib.nix` (`mkGoldenCaptureRunner`), `nix/microvms/scripts/{golden-capture,golden-workload}.sh`, new `nix/microvms/scripts/ernic-oracle.sh`, `nix/checks/ernic-oracle.nix` (registered in `nix/checks/default.nix`)
- `nix/microvms/golden-ernic.nix` (ionic2/ionic3), `nix/microvms/mkVm.nix` (golden-metric veths if they live in networkd)
- `pkg/goldenrec/diff.go` + test, `pkg/nicinfo/uplinks.go` (comment) + `uplinks_test.go`
- `pkg/xtcp/testdata/golden/{coverage.json,7_3_1/*}` (recapture), `nix/README.md`, `CHANGELOG.md`, `docs/design-rocm-ernic-tests.md`, `docs/README.md`

## Verification

1. `TMPDIR=/tmp go test ./pkg/localnet/... ./pkg/nicinfo/... ./pkg/goldenrec/...`, red then green per phase; then `go test ./...`.
2. `nix build .#checks.x86_64-linux.{ernic-oracle,ernic-run-many,ernic-nics,golden-records}`.
3. Golden: five captures, with every ROW PASS (guest and host), `xtcp2-golden diff` clean pairwise, and the oracle three-way equality in every capture.
4. `checks.vm-all` still passes (the run-many change touches only golden; the ionic VM checks use `ernic-run`).
5. The full nix check list before pushing: gofmt, go-vet, nix-fmt, lint-baseline, golangci ×3, redteam-lint, golden-records, test-fuzz-all, ernic-*, upstream-pins. No shellcheck disables, no nolint.
6. Re-run the fleet shape-diff and report it in chat (the speed stays 100000).

## Process

- One PR; the doc lands first, then one test-first series per phase, each red commit before its fix.
- Captures: one VM at a time, after checking the host load and the forwarded ports.
- A Status section is added at the end with the phase 0 findings and the measurements.

## Status

### Findings

- **Egress metric (phase 1):** fixed. `insertRoute` now keeps the lower metric, and on a tie the first route seen, as the kernel orders the routes (`fib_find_alias`, net/ipv4/fib_trie.c:1006; `fib6_add_rt2node`, net/ipv6/ip6_fib.c:1212). The golden row `egress_metric` checks it in netns golden-metric-a, which has default routes over m1 (metric 100) and m2 (metric 200).
- **Emulator counts (phase 2):** kept. The fabric's TERM trap waits for every server before it stops tcpdump. The runner powers the VM off and stops run-many before it deletes the stage, and copies the server logs and any pcap next to the transcript (`<log>.ernic/`). `ernic-oracle` then compares each fault site with the guest's counters; it has been exact in every capture.
- **Frame accounting (phase 3):** exact, with no constant. The emulator's `eth_tx` eligible count on ionic0 equals the sum of `tcp_info_segs_out` over the root namespace's sockets out of ionic0, and ionic1's delivered frames equal the sum of `tcp_info_segs_in` in golden-ernic-b. For example, one capture had eligible 14948 and segs_out 14948, and rx 14422 and segs_in 14422. Two sources of extra frames had to go first:
  - **TCP keepalive:** Go's default of 15 s sent a probe and its ACK on every connection after xtcp2's last poll, 2 frames per flow on each side. The ernic workload now passes `-keepalive -1s`, a new flag on tcp_client and tcp_server.
  - **The stray ionic1 frame:** a Linux bridge with multicast snooping on joins 224.0.0.106 (all-snoopers) when it comes up (`br_dev_open`, net/bridge/br_device.c:174) and floods an IGMPv3 report to every port. The pcap showed it. The fabric bridges now run with `mcast_snooping 0`, and `no_noise` again requires 0 frames on both NICs before the transfers.
- **A dropped SYN (found later):** in 2 of 12 captures `oracle_segs_out` was 1 or 2 short, while the kernel's own sum (`ss`, printed beside xtcp2's) agreed with xtcp2. The pcap on tap-ionic0 showed one SYN with no reply, and a new connection from another port 1 s later. ionic1 had dropped the SYN (every 64th frame). tcp_client's 1 s dial timeout then closed that socket just as the kernel's first SYN retransmit came due (`TCP_TIMEOUT_INIT`, include/net/tcp.h:174), and the closed socket's `segs_out` was lost. The ernic clients now use `-dialTimeout 30s`, so the kernel resends the SYN on the same socket.
- **Dropped rows:** `retrans_covers_drops` and `bytes_retrans_mss` were not added. The bulk transfers are echoes, so some dropped frames are pure ACKs for the echoed data, and TCP never retransmits those. Retransmits can therefore be fewer than the drops.
- **netem `loss_seen`:** the row's detail now reports netem's own drop count per namespace (`tc -s qdisc`). No failure has happened since, so the cause is still open (TODO).
- **Uplinks (phase 6):** `DefaultUplinks` trusts the kernel's listing order (ascending metric), puts IPv4 before IPv6, and runs once at startup (pkg/xtcp/enrich.go). `TestDefaultUplinksMetric` pins that behavior. Done in round 4: auto-detected uplinks are re-read every `locality_refresh_interval` (`refreshUplinks`; unchanged lists cost one `/proc` read, the stamp is swapped whole), so a metric swap moves them with egress and locality. The golden capture's `uplink_follows_metric` row swaps the e1000e's route in front of ionic0's after poll 2 and checks a later poll. `applyEnrichment` with the atomic stamp: 18.2 to 20.1 ns/op against 17.9 to 18.2 before (host load 5 to 9), 0 allocs.
- **Keepalive probe in flight (diff flake, TODO):** in one of five captures, `xtcp2-golden diff` reported an idle `golden-cc-a` connection with `inet_diag_msg_retrans` 1 and `tcp_info_probes` 1, but `total_retrans` 0 and nothing unacked. The poll caught Go's default 15 s keepalive probe before its ACK: the probe sets `icsk_probes_out` (net/ipv4/tcp_timer.c:844), `tcp_ack` clears it (net/ipv4/tcp_input.c:4430), and inet_diag reports it as `idiag_retrans` while the keepalive timer is pending (net/ipv4/inet_diag.c:295). This predates this work. A fix is `-keepalive 1h` on the idle workloads: the keepalive timer still shows (`inet_diag_msg_timer` 2), but no probe is sent during a capture.
- **Captures:** five, all 47 rows PASS on each (one at host load 18.6), with the oracle exact on all four NICs every time. `xtcp2-golden diff` is clean between captures 1, 3, 4 and 5; capture 2 differs only by the keepalive probe above. The sequence flow sent about 3100 frames with 12 drops, retransmitted 11 or 12 times (an 11 means one drop was a pure ACK), and never had an RTO, so `seq_no_rto` is asserted.
- **After the SYN fix:** eight more captures with a pcap on tap-ionic0. In seven, every row passed and the oracle was exact on all four NICs. The eighth failed only `loss_seen`, the netem TODO above, and aborted before the oracle ran.

# Round 3: close the two golden flakes, strict diff on the sequence flow

Status: done (2026-11-27). Round 2 left three TODOs (Status, above). This round closes the keepalive flake, adds exact netem rows that tell an xtcp2 bug from a flow that saw no loss, fixes a dctcp ECN fallback the hunt found, and makes the sequence flow exact. The netem `loss_seen` flake is not closed: it recurred once in 20 captures with the kernel agreeing, cause unknown (Round 3 status, TODO; found and fixed in round 4). The uplink TODO stays open (fixed in round 4).

## Phase 0: kernel findings

- **Retransmit counters agree per socket and per namespace.** `__tcp_retransmit_skb`'s caller adds the same `segs` to `TCP_MIB_RETRANSSEGS` and `tp->total_retrans` (net/ipv4/tcp_output.c:3710, :3713), and a TLP probe goes through the same path (net/ipv4/tcp_output.c:3279). A SYN-ACK retransmit counts `TCP_MIB_RETRANSSEGS` and `req->num_retrans` (net/ipv4/tcp_output.c:4722), and the child socket starts with `total_retrans = req->num_retrans` (net/ipv4/tcp_minisocks.c:591). So in a fresh netns, `TcpRetransSegs` equals the sum of `tcp_info_total_retrans`, as long as no socket was closed before the poll.
- **`TCP_MIB_OUTSEGS` leaves out retransmits:** it counts a segment only if it ends past `snd_nxt` or carries no data (net/ipv4/tcp_output.c:1754).
- **netem drops ECT packets too.** Without the `ecn` option a loss event drops the packet whatever its ECN bits (net/sched/sch_netem.c:481-487). So ECN doesn't explain the dctcp flow with 0 retransmits.

## Phase 1: keepalive 1h on every idle golden workload

Every tcp_client and tcp_server in `golden-workload.sh` that doesn't already pass `-keepalive -1s` gets `-keepalive 1h`, the containers through `TCP_CLIENT_ARGS`/`TCP_SERVER_ARGS`. The keepalive timer still shows (`inet_diag_msg_timer` 2), but no probe goes out during a capture, so the fixture should not change.

## Phase 2: netem `loss_seen`

- The bulk clients get `-dialTimeout 30s`. A netem-dropped SYN plus the 1 s dial timeout closes a socket, and its counters go with it.
- `loss_seen`'s detail adds the kernel's per-socket `retrans`/`segs_out` and ECN flags (`ss -tin`), and `nstat -az TcpRetransSegs TcpOutSegs` per namespace.
- New rows: `netem_retrans_a` and `netem_retrans_b` (xtcp2's sum of `total_retrans` == the namespace's `TcpRetransSegs`), and `netem_kernel_agrees` (xtcp2 == `ss` per client).
- Hunt with up to 20 captures. If the kernel shows retransmits and xtcp2 doesn't, it's an xtcp2 bug (red unit test, then fix). If both show 0, the flow saw no loss: fix the workload. If nothing fails, the TODO stays with the new evidence.

## Phase 3: one-way sequence flow

- tcp_server `-discard` reads and drops; tcp_client `-bulkOneWay` writes the `-bulk` bytes, then waits for the peer to close. With nothing coming back, every dropped frame is a data segment.
- `seq_retrans` becomes exact (`total_retrans` == 12), and a new row `seq_server_no_retrans` checks the server's is 0.
- golden-ernic-c/d leave `DefaultFaultNetns`, so the diff compares them. Any column that still varies over five captures goes in a narrower `DefaultSeqNetns` exemption, with its cause.

Tests (table-driven, red first): tcp_server discard (discard reads all, echo default, empty, with `-holdEOF`, flag parse); tcp_client one-way (writes n, peer close, echo default, needs `-bulk`, one byte, peer reset); `pkg/goldenrec` diff (c and d compared, b still exempt, explicit `FaultNetns`, ionic0 egress exempt).

## Round 3 status

- **Keepalive (phase 1):** fixed. Every idle golden socket uses `-keepalive 1h`. That also explained a fixture oddity: 120 idle rows had nonzero `sk_mem_info_drops`. A keepalive probe carries `snd_una - 1` (net/ipv4/tcp_output.c:4610), the peer's `tcp_sequence` calls it an old sequence (net/ipv4/tcp_input.c:4890), and the discard path adds it to `sk_drops` (`tcp_drop_reason`, net/ipv4/tcp_input.c:5345). Without probes those rows read 0. The coverage requirement still holds: 9 or 10 rows per capture keep nonzero drops from the netem listeners' SYN-ACK path.
- **netem (phase 2):** xtcp2 agrees with the kernel exactly. In all 20 hunt captures (5, then 15 more), xtcp2's sum of `total_retrans` equaled each namespace's `TcpRetransSegs` (for example 201 and 280), and each client's equaled `ss`'s.
- **netem `loss_seen`, recurred once in 20 (TODO):** in capture 14 the cubic client had 0 retransmits over 3779 segments while bbr, dctcp and vegas, on the same path, had 67 to 137. The netem rows passed and `ss` showed 0 as well, so xtcp2 reported the kernel correctly: the flow saw no loss. netem's drops were low on both sides (80 and 103, against 129 to 159 and 149 to 218 in the passing captures), short by about 2 % of one flow's segments each way, as if the cubic flow's packets in both directions skipped netem. The cause is not found; that capture kept no records. The row now also prints each client's and server's RTT (10 ms or more through netem's 5 ms each way; 10.0 to 10.9 for clients, about 15.5 for servers in a passing capture) and netem's sent count beside the namespace's OutSegs + RetransSegs. In a passing capture, sent + dropped was about 120 below OutSegs + RetransSegs on each side (15027 against 15151, 14443 against 14563), so that baseline does not close either; the next failure's numbers compare against it. TODO: make the next one investigable. The guest stops at the first failing row, before it dumps records, so a failed capture keeps none; on a `loss_seen` failure it should still dump them, with `tc -s qdisc`, `ip -s link` and the full `ss -tie` lines of golden-bulk-a/b. A packet trace (headers only, golden-bulk-a's veth0) would settle whether the flow crossed netem, but at about 30000 packets it is too large for the console and needs another way out of the guest.
- **dctcp fell back to dctcp-reno, once in 20 (fixed):** `xtcp2-golden diff` flagged capture 19's dctcp bulk pair as `dctcp-reno` with no ECN. A SYN netem drops is resent without ECE/CWR when `tcp_ecn_fallback` is set (net/ipv4/tcp_output.c:3698-3705, `tcp_ecn_clear_syn` in include/net/tcp_ecn.h), and dctcp without ECN falls back to dctcp-reno (net/ipv4/tcp_dctcp.c:112-115). golden-bulk-a now sets `net.ipv4.tcp_ecn_fallback=0` (per netns, net/ipv4/tcp_ipv4.c:3449). A lost SYN-ACK is covered too: the listener's first resend still sets ECE, because `tcp_rtx_synack` runs before `num_timeout++` (net/ipv4/inet_connection_sock.c:1120-1125, `tcp_ecn_make_synack`); only two lost in a row would still fall back (about 0.04 % of captures; not a guarantee). New row `bulk_dctcp_ecn` fails the capture if it does.
- **One-way sequence flow (phase 3):** exact. `total_retrans` was 12 for 12 drops in all five captures, with no RTO, and the server's was 0. ionic2's eligible frames equaled the client's `segs_out` (2913 to 2915).
- **Strict diff:** golden-ernic-c/d are compared. Only `tcp_info_rwnd_limited` differed, on the client in two of four captures: the discarding server reads as fast as it is scheduled, so whether its window ever held the sender back depends on host load. It is the one column in `goldenrec.seqColumns`. With it, `xtcp2-golden diff` was clean on all six pairs of the four full captures.
- **Captures:** five. In four, all 52 guest rows passed and the oracle was exact on all four NICs, at host load 7 to 24. The first failed only `netem_kernel_agrees`, on formatting (the query helper strips spaces, so the lists now use commas); its values agreed. A sixth timed out at host load 61 (`GOLDEN_DONE not seen within 600 s`) and is not counted. The fixture is recaptured. Then 15 more for the netem hunt, at host load 5 to 19: 14 passed all 52 rows, capture 14 failed `loss_seen` only (above), and `xtcp2-golden diff` against the fixture was clean for 13 of the 14 that kept records, capture 19 being the dctcp fallback. One more with the ECN fix and the new detail passed all 53 rows.
- **Uplinks:** unchanged, still TODO (round 2 Status).
- **Checks:** the list passes but for three failures this branch does not cause. `deadnix` (unused bindings in nix/ernic/oracle.nix and run-many.nix) and `go-sec` (tools/ipfeed-fixture) fail on main 7e1e4c3f9 too (TODO). `test-go-race` failed once in `TestOnDemandRace/ttl-edge` (pkg/linkmonitor) at host load near 120; it passed three of three with `-race` afterwards.

# Round 4: `loss_seen` found, a failed capture keeps its records

Status: done (2026-11-27). The uplink TODO is fixed separately (uplinks follow a route change on `locality_refresh_interval`).

## Round 4 status

- **A failed capture keeps its records.** When a row fails, the guest still writes the manifest, adds a `FAILED` file naming the rows, prints `GOLDEN_DUMPING` and emits the dump, then fails. The runner decodes it into `<transcript>.failed/`, never into the output dir, so a failed run can't overwrite the fixture. Forced row failure: exit 2, with `FAILED`, the manifest, `records.jsonl`/`parquet` and `uname` in `.failed/`, and no output dir. Forced shell-trap error: exit 2, no `.failed/`, as before.
- **Per-flow netem evidence.** tcpdump on golden-bulk-a's veth0 sees what left netem, so per client port, netem drops = `segs_out` - packets tapped. New rows `bulk_tap_complete` (tcpdump dropped none) and `netem_per_flow` (netem dropped from every bulk flow both ways). On a `loss_seen` failure, `bulk-a.pcap.gz` and `netem-diag.txt` (`tc -s qdisc`, `ip -s link`, `ethtool -k`, `ss -tienmO`, `nstat`) go out with the records.
- **`loss_seen` root cause: netem drew loss per skb, not per segment.** Turning tso/gso off on the veth with ethtool doesn't stop TCP from building GSO skbs: `sk_setup_caps` always adds `NETIF_F_GSO`, and with it the software GSO features (net/core/sock.c:2680-2684). netem segments a GSO skb only to corrupt it (net/sched/sch_netem.c:519). A loss draw drops the whole skb and counts one drop (net/sched/sch_netem.c:490-493), while the byte/packet stats count segments (`qdisc_pkt_segs`, include/net/sch_generic.h:977). A flow sending large skbs got few loss draws, so the chance it saw none was 0.98 to the power of its skb count, not of its segment count. The old-code hunt showed it directly: one flow with 223 drops one way and 8 the other. The fix is `ip link set veth0 gso_max_segs 1` on the bulk veths (`IFLA_GSO_MAX_SEGS`, net/core/rtnetlink.c:3332-3336); `tcp_tso_segs` clamps to `sk_gso_max_segs` (net/ipv4/tcp_output.c:2350), so every skb is one segment.
- **The round 3 baseline gap was the same cause.** netem's sent + dropped against the namespace's OutSegs + RetransSegs was about 120 apart; with one segment per skb it is about 12 (16733 vs 16722, 16432 vs 16419).
- **ECN fallback in the root netns (fixed).** The ernic dctcp client runs in the root netns, not golden-bulk-a, and in one old-code capture a dropped SYN turned it into dctcp-reno. `tcp_ecn_fallback` is per netns, so the workload now sets it to 0 there too.
- **`seq_retrans` and DSACK (fixed).** One capture under load had `total_retrans` 13 for 12 drops, with `tcpi_dsack_dups` 1: a spurious retransmit (a TLP) the receiver reported as a duplicate. The row now checks `total_retrans - dsack_dups` == 12. `xtcp2-golden diff` no longer compares `tcp_info_dsack_dups` on the sequence rows (`goldenrec.seqColumns`, beside `rwnd_limited`), so the same capture doesn't then fail the diff; `total_retrans` stays compared.
- **Hunt, old code (17 captures, stopped once the cause was found):** no `loss_seen` failure. One `seq_retrans` (DSACK, above), one ernic dctcp-reno (above), one listener-drop diff (below), and three that timed out at host load 57 to 81 (environmental, not counted).
- **Hunt, with the fix (20 captures, host load 9 to 27):** all 55 rows passed in all 20. Every flow saw netem drops both ways, 60 to 128 per flow, about 2 % of its segments (before: as few as 8). `xtcp2-golden diff` against the fixture was clean in 19; the 20th is the listener flake below.
- **golden-opts-b IPv6 listener drops (fixed, follow-up):** `sk_mem_info_drops` on the dual-stack port-4000 listener read 1 or 0. In a capture that read 1, golden-opts-a made 8 active opens for its 7 clients, sent one RST, and golden-opts-b counted one `TcpExtEmbryonicRsts`. The tcp6 client's first SYN waited on neighbor discovery longer than its 1 s dial timeout, so Go abandoned the attempt and dialled again. The server's SYN-ACK for the abandoned attempt drew the client's RST. `tcp_check_req` reset the half-open request (`embryonic_reset`, net/ipv4/tcp_minisocks.c:964), and `tcp_v6_rcv` counted the segment on the listener (`discard_and_relse`, net/ipv6/tcp_ipv6.c:1944). A guest probe of 30 fresh veth pairs: in 4 of them the first ping6 right after link-up took about 1 s (the ND retransmit, `ND_RETRANS_TIMER`, include/net/ndisc.h:49), and every pair had already joined the solicited-node group. When the RST read 0 instead, the first solicitation had been answered in time. The old `total_rto` sighting is the same race: the kernel's 1 s SYN retransmit won instead of Go's timeout. `pair` now installs permanent neighbor entries on both ends (IPv4 and IPv6), so no handshake waits on ND: 30 of 30 first pings answered in under 0.05 ms, and the listener reads 0. The fixture was recaptured; that listener's drops are the only difference.
- **Why the first solicitation is lost (follow-up):** not the first end's noop qdisc, as first suspected (`tx_dropped` stayed 0). The second end, b, drops a's first NS for lack of a route: b's `ff00::/8` multicast route only appears once linkwatch has set b's operstate up and addrconf sees the link ready, which happens after `ip link set up` returns. Waiting for that route gave 60 of 60 fast first pings; without it, 8 of 60 stalled, all with the route missing. Code path, probe numbers and an upstream idea: [docs/kernel/veth-linkup-nd-loss.md](kernel/veth-linkup-nd-loss.md).
- **`TestPrintFlagsGolden` flake (fixed):** under `nix build .#checks.x86_64-linux.test-go-race` at host load about 50, the captured `printFlags` output lacked 17 consecutive lines (`linkMonitorSettle` through `linkMonitorErrorsWindow`), which were not in the build log either. Cause: an earlier test stopped a treatment-attribution `Watcher`, whose inotify reader goroutine (`pkg/treatment/attribution/watch.go`) kept polling and reading the int descriptor for up to 1 s after `Run` closed it. The capture pipe reused that number, and the reader took one buffered chunk. No data race is reported because the shared state is a kernel descriptor, not Go memory. The reader now owns an `*os.File`, and `Run` waits for it; `TestWatcherRunLeavesNoReader` fails on the old code.
- **Checks:** `deadnix` (nix/ernic/oracle.nix, run-many.nix) and `go-sec` (tools/ipfeed-fixture) failed on main 14d7e1c38 too; fixed by #357.
