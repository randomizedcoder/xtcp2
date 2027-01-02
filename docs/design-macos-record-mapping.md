# macOS to `XtcpFlatRecord`: the mapping

Status: **approved** 2026-12-31, **implemented** in `pkg/bsdtcp/map.go` and
`tables.go` and in `cmd/xtcp2-mac`, and merged as #551 on 2027-01-02. The
table below has replaced "The mapping table", "Conversions" and the
checklist in [design-macos-tcp-collection.md](design-macos-tcp-collection.md).

Goal of the change: `xtcp2-mac` turns each decoded socket into the same
`XtcpFlatRecord` the Linux daemon produces, so Mac rows and Linux rows land in
one `xtcp.xtcp_flat_records` table with nothing downstream changed.

## Summary

- Of 122 payload fields, 21 are exact, 16 are derived, 5 need unit conversion,
  1 is a candidate and 79 stay zero because XNU lacks an equivalent.
- The socket's kernel address is never written to a record. The cookie is a
  hash of it, salted with the boot session UUID; `-cookie raw` turns that
  off.
- **A bug in #538 was found while drafting: every port is byte-swapped.**
  `parse.go:308` reads `inp_lport` and `inp_fport` little-endian; the kernel
  stores them in network order. `xtcp2-mac` shows the sshd listener as `5632`
  (22), DNS as `13568` (53), HTTPS as `47873` (443), on the Mac and in the
  fixture decode on Linux. The unit tests encode ports little-endian too, so
  they pass. Fix first, as its own PR (see [PR order](#pr-order)).
- Six rows of the existing table change: family and addresses for a
  dual-stack socket, `snd_ssthresh` (it is in bytes), the timer rules,
  `tcp_info_rcv_ssthresh` (a different quantity, now zero), and the byte
  counters (now filled, with arithmetic).
- Checks 2, 4, 7, 8 and 9 of the old checklist are settled (see
  [Evidence](#evidence)). The mirror needs **macOS 13 or later**.

## Terms

- `mss` is `t_maxseg`. Every `x / mss` below yields 0 when `mss` is 0.
- `inflight = snd_nxt - snd_una` and all other sequence and timer
  arithmetic is 32-bit unsigned wrap-safe, as in the kernel.
- `unsent = max(0, so_snd.sb_cc - inflight)`.
- `tx_bytes` and `rx_bytes` come from `SO_STATS_DATA` (slot 0 of
  `xsockstat_n`). Slot 1 counts buffer space failures. The mapper ignores
  all slots except 0.
- `idle(v)` converts a `tcp_now`-based value: `max(0, int32(v - tcp_now))`
  milliseconds.

## Which sockets become rows

| Socket | Row |
|---|---|
| Has a TCP control block | One row. |
| `TCPS_TIME_WAIT` | One row with only the `inet_diag_msg` fields and the cookie; `rqueue`, `wqueue`, `tcp_info_*`, `sk_mem_info_*` and `inet_diag_shutdown` stay zero, because Linux attaches no attributes to a TIME_WAIT socket. `uid` is the socket's real owner (Linux reports 0 there). |
| No TCP control block (`TCP == nil`) | No row; the `pcblist_no_tcb` counter is bumped and logged once per poll. XNU only produces this on an attach race, so the state cannot be known and is not guessed. |

## Metadata

| Field | Value |
|---|---|
| `schema_version` (1) | `recordfmt.XtcpFlatRecordSchemaVersion` (2). The constant moves from `pkg/xtcp` to `pkg/recordfmt`, which builds on Darwin; `pkg/xtcp` keeps an alias. |
| `daemon_version` (2) | The `version` string from `-ldflags`, stamped as the other binaries stamp it. |
| `platform` (3, new), `kernel_version` (4, new) | `"darwin"` and `uname -r` (`27.3.0`). Linux stamps `"linux"` and its own `uname -r`. |
| `timestamp_ns` (10) | The read time for the whole poll. Replay uses the current time if `read_time_ns` is absent or zero. |
| `hostname` (20), `location` (21), `label` (50), `tag` (51) | As collected today. |
| `host_boot_id` (23) | `kern.bootsessionuuid`, already collected. It also salts the cookie hash. On Linux only the treatment attribution stamper fills this field (`pkg/treatment/attribution/index.go:114`, from `/proc/sys/kernel/random/boot_id`); the plain daemon leaves it empty. |
| `record_counter` (60) | 1-based position of the socket in the poll, as on Linux. |
| Everything else | Zero or empty: no netns, container, socket fd, netlinker, uplink or enrichment on the Mac. |

## The mapping table

### `inet_diag_msg` (1001-1017)

| Field | # | Source | Rule | Fidelity |
|---|---|---|---|---|
| `inet_diag_msg_family` | 1001 | `xso_family` | `AF_INET` (2) or `AF_INET6` (10), the socket's family. For socketless TIME_WAIT with family zero, use the single IPv4 or IPv6 flag in `inp_vflag`. Missing or ambiguous flags return `ErrFamily`. | exact |
| `inet_diag_msg_state` | 1002 | `t_state` | `TCPS_*` to `TCP_*`: CLOSED 7, LISTEN 10, SYN_SENT 2, SYN_RECEIVED 3, ESTABLISHED 1, CLOSE_WAIT 8, FIN_WAIT_1 4, FIN_WAIT_2 5, CLOSING 11, LAST_ACK 9, TIME_WAIT 6. Any other value maps to `TCP_CLOSE` and increments `state_unknown`. | exact |
| `inet_diag_msg_timer` | 1003 | `t_timer[]`, `so_options` | First rule that matches, which is Linux's own order: `TCPT_REXMT` armed gives 1; `TCPT_PERSIST` armed gives 4 (the zero-window probe); `TCPT_KEEP` armed **and** `SO_KEEPALIVE` set gives 2; `TCPT_2MSL` armed gives 3; otherwise 0. XNU arms the keep timer on every established socket, Linux only with `SO_KEEPALIVE`, so the option is part of the test. | derived |
| `inet_diag_msg_retrans` | 1004 | `t_rxtshift` | `t_rxtshift` when the timer is 1, else 0. Linux reports `icsk_probes_out` for timers 2 and 4, which XNU does not export. | derived |
| `inet_diag_msg_socket_source_port`, `..._destination_port` | 1005, 1006 | `inp_lport`, `inp_fport` | Network order on the wire, read big-endian (#541). | exact |
| `inet_diag_msg_socket_source`, `..._destination` | 1007, 1008 | `inp_dependladdr`, `inp_dependfaddr` | Always 16 bytes, as on Linux. IPv6 PCB: the 16 bytes as stored. IPv4-only PCB on an `AF_INET` socket: the 4 bytes, then 12 zero bytes. IPv4-only PCB on an `AF_INET6` socket: `::ffff:` then the 4 bytes. The address is at offset 12 of the slot in every case. | exact |
| `inet_diag_msg_socket_interface` | 1009 | | Linux reports the socket's bound device index, which XNU does not export. | zero |
| `inet_diag_msg_socket_cookie` | 1010 | `xso_so` | Per-boot socket identity, the role of `sock_gen_cookie`: FNV-1a-64 over the boot session UUID, then the 8 address bytes. A result of 0 reads as 1, so 0 still means no address. `-cookie raw` writes the address itself. The address is non-zero on every socket of a root read (88 of 88). | derived |
| `inet_diag_msg_expires` | 1013 | the slot that set `timer` | `idle(t_timer[slot])`, in ms as on Linux. `t_timer[]` holds absolute deadlines in `tcp_now` units, so the collector reads `CLOCK_UPTIME_RAW` (ms of uptime, truncated to 32 bits) right after the bytes arrive. | derived |
| `inet_diag_msg_rqueue` | 1014 | `so_rcv.sb_cc` or listener backlog | Unread bytes. LISTEN reports completed connections, computed as `so_qlen - so_incqlen` with negative inputs and results clamped to zero. | exact |
| `inet_diag_msg_wqueue` | 1015 | `so_snd.sb_cc` or `so_qlimit` | Buffered bytes including unacknowledged data. LISTEN reports the backlog limit clamped to zero or above. | exact |
| `inet_diag_msg_uid` | 1016 | `so_uid` | Direct. | exact |
| `inet_diag_msg_inode` | 1017 | | macOS sockets have no inode. | zero |

The dual-stack case, measured 2026-12-30 on macOS 27.3.1 with a `::` listener
and an IPv4 client: the listener has `xso_family = AF_INET6` and
`inp_vflag = INP_IPV4 | INP_IPV6`; the socket it accepted has
`xso_family = AF_INET6` but `inp_vflag = INP_IPV4` only. Linux reports that
accepted socket as family 10 with a `::ffff:` address. Taking the family from
the socket and building the mapped address gives the same row; the old rule
(`INP_IPV4` only means family 2) would give family 2 for it.

### `tcp_info` (1201-1276)

| Field | # | Source | Rule | Fidelity |
|---|---|---|---|---|
| `tcp_info_state` | 1201 | `t_state` | Same value as field 1002. | exact |
| `tcp_info_ca_state` | 1202 | `t_rxtshift`, `t_dupacks` | `t_rxtshift > 0` gives 4 (Loss); else `t_dupacks >= 3` gives 3 (Recovery); else `t_dupacks > 0` gives 1 (Disorder); else 0 (Open). | derived |
| `tcp_info_retransmits` | 1203 | `t_rxtshift` | The same counter as `icsk_retransmits`. | exact |
| `tcp_info_backoff` | 1205 | `t_rxtshift` | Linux keeps a separate backoff counter, usually equal. | derived |
| `tcp_info_options` | 1206 | `t_flags` | `TCPI_OPT_TIMESTAMPS` (1) if `TF_REQ_TSTMP` and `TF_RCVD_TSTMP`; `TCPI_OPT_SACK` (2) if `TF_SACK_PERMIT`; `TCPI_OPT_WSCALE` (4) if `TF_RCVD_SCALE`. | derived |
| `tcp_info_snd_wscale`, `tcp_info_rcv_wscale` | 1207, 1208 | `snd_scale`, `rcv_scale` | Direct. | exact |
| `tcp_info_rto` | 1215 | `t_rxtcur` | ms to us. | unit |
| `tcp_info_snd_mss` | 1217 | `t_maxseg` | Direct. | exact |
| `tcp_info_unacked` | 1219 | `snd_nxt - snd_una` | `inflight / mss`. | derived |
| `tcp_info_rcv_ssthresh` | 1229 | | Linux's value is a threshold that grows during the connection; `sb_hiwat` is a fixed buffer limit. The old table filled it from `sb_hiwat`; that compared two different quantities. | zero |
| `tcp_info_rtt`, `tcp_info_rttvar` | 1230, 1231 | `t_srtt`, `t_rttvar` | `(v >> shift) * 1000`, shifts 5 and 4. | unit |
| `tcp_info_snd_ssthresh` | 1232 | `t_snd_ssthresh` | XNU keeps it in **bytes**. `t_snd_ssthresh / mss`; the value `1073725440` (`TCP_MAXWIN << TCP_MAX_WINSHIFT`, "not reduced yet") becomes `4294967295`, which is what Linux reports for an unlimited threshold. The old row said "direct". | unit |
| `tcp_info_snd_cwnd` | 1233 | `t_snd_cwnd` | `t_snd_cwnd / mss` (bytes to segments). XNU keeps both a multiple of the MSS. | unit |
| `tcp_info_advmss` | 1234 | `t_maxseg` | Approximated by the negotiated MSS. | derived |
| `tcp_info_rcv_space` | 1237 | `so_rcv` | `sb_hiwat - sb_cc`, not below 0. | derived |
| `tcp_info_bytes_acked` | 1241 | `tx_bytes`, `so_snd.sb_cc` | `tx_bytes - sb_cc`: bytes handed to the socket minus the ones still unacknowledged. | derived |
| `tcp_info_bytes_received` | 1242 | `rx_bytes` | Direct. | exact |
| `tcp_info_segs_out`, `tcp_info_segs_in` | 1243, 1244 |  | Socket buffer operations do not measure TCP segments. | zero |
| `tcp_info_notsent_bytes` | 1245 | `so_snd.sb_cc`, `inflight` | `unsent`. | derived |
| `tcp_info_min_rtt` | 1246 |  | XNU uses `t_rttmin` as the RTO floor. The minimum observed RTT is unavailable. | zero |
| `tcp_info_bytes_sent` | 1255 | `tx_bytes`, `unsent` | `tx_bytes - unsent`. Linux's counter includes retransmitted bytes; this one cannot. | derived |
| `tcp_info_snd_wnd`, `tcp_info_rcv_wnd` | 1260, 1261 | `snd_wnd`, `rcv_wnd` | Direct, bytes. | exact |
| `tcp_info_probes`, `ato`, `rcv_mss`, `sacked`, `lost`, `retrans`, `fackets`, `last_*`, `pmtu`, `reordering`, `rcv_rtt`, `total_retrans`, `pacing_rate`, `max_pacing_rate`, `delivery_rate_app_limited`, `fastopen_client_fail`, `data_segs_*`, `delivery_rate`, `busy_time`, `rwnd_limited`, `sndbuf_limited`, `delivered`, `delivered_ce`, `bytes_retrans`, `dsack_dups`, `reord_seen`, `rcv_ooopack`, `rehash`, `total_rto*`, the Accurate-ECN fields, `ecn_mode`, `options2` | the other 46 | | Not in `xtcpcb_n`. | zero |

The derived byte counts (1241 and 1255) clamp subtraction at zero.

### Memory, options and classification (1100s-2000s)

| Field | # | Source | Rule | Fidelity |
|---|---|---|---|---|
| `mem_info_*` | 1101-1104 | | Deprecated on Linux. | zero |
| `inet_diag_cong`, `inet_diag_cong_enum` | 1300, 1301 | | `xtcpcb_n` has `cc_send` and `cc_recv`, but `in_pcblist.c` zeroes both on the way out, so the per-socket algorithm is not exported. A system default would be wrong for background sockets, which use another algorithm. | zero |
| `inet_diag_tos` | 1401 | `inp4_ip_tos` | For an IPv4-only PCB. | exact |
| `inet_diag_tclass` | 1402 | `inp_flow` | Bits 20-27 of `inp_flow`, which is in network byte order, for an IPv6 PCB. No socket of the root capture carries a traffic class, so the value is to confirm once against a socket with a known one. | candidate |
| `sk_mem_info_rmem_alloc`, `..._wmem_alloc` | 1501, 1503 | `sb_mbcnt` | mbuf bytes charged to each buffer. | derived |
| `sk_mem_info_rcvbuf`, `..._sndbuf` | 1502, 1504 | `sb_hiwat` | The buffer limits. | exact |
| `sk_mem_info_wmem_queued` | 1506 | `so_snd.sb_cc` | | derived |
| `sk_mem_info_fwd_alloc`, `..._optmem`, `..._backlog`, `..._drops` | 1505, 1507-1509 | | | zero |
| `inet_diag_shutdown` | 1600 | `so_state` | `SS_CANTRCVMORE` (0x20) gives 1 (`RCV_SHUTDOWN`); `SS_CANTSENDMORE` (0x10) gives 2 (`SEND_SHUTDOWN`). | exact |
| `vegas_info_*`, `dctcp_info_*`, `bbr_info_*` | 1701-1905 | | No per-algorithm export. | zero |
| `inet_diag_class_id` | 2001 | | Linux falls back to `sk_priority` when the socket has no classid, but `xsocket_n` has no priority member to read. | zero |
| `inet_diag_sockopt`, `inet_diag_cgroup_id` | 2002, 2003 | | Different layout; no cgroups. | zero |

## Conversions

All conversions are pure functions in `pkg/bsdtcp/tables.go`.

| From | To | Rule |
|---|---|---|
| `t_srtt`, `t_rttvar` | us | `(v >> TCP_RTT_SHIFT) * 1000`, `(v >> TCP_RTTVAR_SHIFT) * 1000` (shifts 5 and 4). `t_srtt` 985 reads 30 ms. |
| `t_rxtcur` | us | `v * 1000`. |
| `t_timer[slot]` | ms | `idle(v)` against `tcp_now`. |
| `t_snd_cwnd`, `t_snd_ssthresh`, `inflight` | segments | Divide by `mss`. |
| `inp_lport`, `inp_fport` | host order | `binary.BigEndian.Uint16`. |
| `t_state` | Linux state | The table in row 1002. |

Every TCP duration in `xtcpcb_n` is an integer number of milliseconds
(`TCP_RETRANSHZ = 1000`): resolution is 1 ms and nothing depends on
`kern.clockrate.hz`. The `hz` read stays in the JSONL host block as
information only.

## Package design

```go
// pkg/bsdtcp/map.go
type Meta struct {
	DaemonVersion, Hostname, Location, Label, Tag string
	Platform, KernelVersion, BootID              string
}

// Mapper maps with one set of metadata and keeps the two skip counters.
// RawCookie writes the address instead of its hash.
type Mapper struct {
	Meta          Meta
	RawCookie     bool
	StateUnknown, NoTCB uint64
}

// Map converts one decoded socket. tcpNowMS is the kernel's tcp_now (ms of
// uptime, truncated to 32 bits) read just after the bytes arrived; 0 when
// unknown, which leaves inet_diag_msg_expires zero. A socket without a TCP
// control block returns ErrNoTCB.
func (m *Mapper) Map(s *Socket, at time.Time, counter uint64, tcpNowMS uint32) (*xtcp_flat_record.XtcpFlatRecord, error)
```

- `pkg/bsdtcp/map.go` holds `Map`; `tables.go` holds the state table, the
  timer rules and the conversions. The package already builds on Darwin and
  stays pure Go; it gains a dependency on the generated record types only.
- `tcp_now` is read by the source that fetched the bytes (the sysctl source or
  the daemon client), with `unix.ClockGettime(unix.CLOCK_UPTIME_RAW)`, so the
  daemon protocol is unchanged. It travels with the poll's host facts, and a
  replay takes it from the sidecar.
- `XtcpFlatRecordSchemaVersion` moved from `pkg/xtcp` to `pkg/recordfmt` here,
  not in #547: `pkg/xtcp` does not build on Darwin. `pkg/xtcp` keeps an alias
  and `nix/lib/xtcp2-schema-version.nix` reads the new file.
- `xtcp2-mac` gains record output through `pkg/recordfmt`: `-marshal jsonl`
  and `csv` print the same columns `xtcp2` prints, and
  `-marshal protobuflist -dest file:poll.pb` writes one `Envelope` per poll.
  Today's socket dump becomes `-marshal socket`. One poll is one Envelope unless
  the daemon's two caps split it: 10 000 rows or 768 KiB, the defaults
  `pkg/xtcp` flushes on, now declared in `pkg/recordfmt` beside the schema
  version so both collectors share them. (`pkg/destship` was never extracted;
  the Mac command writes `stdout`, `null` and `file:` destinations itself.)
- `-cookie hash` (the default) or `raw` selects the cookie, and the log says
  which one at startup.
- `-capture` also writes `<capture>.meta.json` next to the raw bytes, with
  `read_time_ns`, `uptime_ms`, `hostname`, `kernel_version`,
  `os_version` and `boot_session`, which salts the cookie hash.
  `-replay` emits a single poll regardless of `-count` or `-frequency`.
  Uptime dates timers independently of the wall clock. Without a sidecar,
  `expires` stays zero and the command logs why. A capture is the kernel's raw reply and holds
  the addresses, so captures stay out of the repository unless sanitized,
  as today.

## Tests

Table-driven, each row with `description` and `expected`, on Linux.

| Area | Rows |
|---|---|
| State | All 11 `TCPS_*` values; 11, 255 and -1 give `TCP_CLOSE` and bump `state_unknown`. |
| Timers | Each slot alone; `REXMT` and `KEEP` both armed gives 1; `KEEP` without `SO_KEEPALIVE` gives 0 and with it 2; `PERSIST` and `KEEP` gives 4; a deadline in the past gives `expires` 0; a deadline just past a `tcp_now` wrap; `retrans` is 0 unless the timer is 1. |
| Family and addresses | IPv4 socket; IPv6 socket; dual-stack listener (`vflag` 3, `::`); socket accepted from it (`AF_INET6` socket, `vflag` 1) gives family 10 and `::ffff:`; unconnected socket gives zero bytes; every address is 16 bytes long. |
| Units | `t_srtt` 985 gives 30000 us; `t_rttvar` 130 gives 8000 us; `t_rxtcur` 305 gives 305000 us. |
| Division | `mss` 0 gives 0 for the three segment fields; cwnd 165411 with `mss` 1461 gives 113; ssthresh 1073725440 gives 4294967295; ssthresh 24560 with `mss` 1228 gives 20. |
| Sequence wrap | `snd_nxt` below `snd_una` after a wrap gives the right `inflight`. |
| Buffers | `sb_cc` below `inflight` gives `notsent_bytes` 0; `sb_hiwat` below `sb_cc` gives `rcv_space` 0. |
| Counters | Only slot 0 contributes bytes. Segment counts and minimum RTT stay zero. |
| Queues | Empty, partial and full backlogs, incomplete connections, inconsistent counts, negative values and connected socket buffers. |
| Options | Each `TF_*` bit alone and all three together. |
| Row rules | Socketless IPv4 and IPv6 TIME_WAIT rows retain only identity and diagnostic fields. A mixed poll retains both rows. A socket without a control block returns `ErrNoTCB`. |
| Zero fields | Every test row compares its record with one holding only the `expected` fields, so a field that should be zero and is not fails the test. |
| Metadata | `schema_version` 2, `platform`, `kernel_version`, the same `timestamp_ns` for a poll, counters 1 to n. |
| Cookie | The same address and salt give the same cookie; another salt gives another; an address of 0 gives 0; raw mode gives the address; no record in any test contains a raw address. |
| Replay | Counts 0, 1 and 3 each emit one poll without sleeping. Complete, partial and absent sidecars exercise timer and timestamp handling. Malformed JSON fails. |
| Fixture | `testdata/macos-27.3-arm64-root.bin` decodes to 89 rows, with the sshd and DNS listeners on ports 22 and 53, which also pins the port fix. |
| End to end | `-replay fixture -dest file:poll.pb -marshal protobuflist`, then `recordfmt.NextDelimited`, gives one envelope with 89 rows. |

## PR order

| PR | Content | After |
|---|---|---|
| 1. Port fix | `parse.go` reads both ports big-endian; the tests encode ports in network order; a fixture test asserts ports 22 and 53. | #541, merged; `inp_flow` in #543 |
| 2. Platform fields | Proto fields 3 and 4, `buf generate`, Linux stamps `platform` and `kernel_version`, the ClickHouse migration and `format_schemas` copy. | #547, merged |
| 3. This mapping | `map.go`, `tables.go`, the tests, the record output and the capture sidecar; the constant move; the two design documents updated. | #551, merged |

## Decisions

Settled 2026-12-31.

1. **Use the socket family** for dual-stack connections. A socketless TIME_WAIT PCB supplies the family through `inp_vflag`.
2. **`tcp_info_rcv_ssthresh` is 0**, by the table's rule that a filled field
   means the same quantity.
3. **`-marshal jsonl` and `csv` print records**; the socket dump is
   `-marshal socket`, for parity with `xtcp2`.
4. **`-capture` writes a sidecar** so that `-replay` can fill `expires`.
5. **`host_boot_id` is stamped** from the boot session UUID.
6. **`daemon_version` is the bare `version` string**, as on Linux.
7. **The cookie is hashed by default**; `-cookie raw` turns it off. An
   unprivileged reader gets no records at all, so without the hash raw kernel
   addresses would be written to the table. Linux's cookie is a counter, not
   an address.

## Evidence

| Check | Result | How |
|---|---|---|
| Ports | Byte-swapped | `xtcp2-mac -daemon ... -marshal jsonl` on the Mac and the fixture decode on Linux both show 5632, 13568 and 47873 for ports 22, 53 and 443; `parse.go:308`; the fixture holds `16 00` for port 22. |
| 2, units of RTT and RTO | Milliseconds | `TCP_RETRANSHZ = 1000` (`tcp_var.h:91`); a keepalive deadline matches the clock to 13 ms (next row). |
| `expires` clock | `CLOCK_UPTIME_RAW` is `tcp_now` | `tcp_now = microuptime()` in ms (`tcp_subr.c:651`). On the Mac, 40 keepalive deadlines read 5.6 s to 7,199,987 ms remaining against that clock, inside the 7,200,000 ms idle time. |
| 4, dual stack | Listener `vflag` 3; accepted socket `vflag` 1 with an `AF_INET6` socket | `nc -6 -l` on `::` with an IPv4 client, read through the daemon. |
| 7, congestion-control name | Not exported | `in_pcblist.c:284` sets `cc_send` and `cc_recv` to 0. Indices 1-4 would be newreno, background (ledbat), cubic and prague (`tcp_cc.h:108-113`). |
| 8, `xso_so` for root | Non-zero on 88 of 88 sockets | A daemon capture parsed with `bsdtcp.Parse`. |
| 9, minimum macOS | 13 | `xsocket_n` gained `so_gencnt` and `so_flags` between the last macOS 12 tag (xnu-8019.80.24) and macOS 13.0 (xnu-8792.41.9). The other seven structs are identical back to xnu-3248. On an older system the record length check fails by name. |
| `snd_ssthresh` unit | Bytes | 1073725440 on most sockets of the fixture is `TCP_MAXWIN << TCP_MAX_WINSHIFT`, set in `tcp_subr.c:1400`. |
| Linux timer and attribute rules | As in the table | `net/ipv4/inet_diag.c`, `inet_diag_msg_attrs_fill` and the timer block at lines 283-300, kernel 7.0; `tcp_diag.c` for TIME_WAIT rows. |

## Changes to design-macos-tcp-collection.md

Applied with #551:

- Rows 1001, 1003, 1004, 1007, 1008, 1013, 1202, 1229, 1232, 1241-1244, 1255,
  1501-1506 and the counters' "candidate" labels, as in this table.
- "Conversions": the `ticks x 1000 / hz` rules and the `hz` fallback go; the
  unit is milliseconds.
- "Pseudo code" and "Testing strategy": `readClockHz` and the `hz = 0` row go.
- "Comparing a Mac with a Linux host": the RTT resolution is 1 ms, not a
  10 ms tick.
- Rows 1239 and 1240 say XNU has no pacing; this XNU has `tcp_pacing.c`.
  The fields stay zero because `xtcpcb_n` does not export them.
- "Running on the Mac", check 5 ("`family=10` with a `::ffff:` address") is
  now the rule, and needs the socket's family to hold.
- The checklist: 2, 4, 7, 8 and 9 are settled, with the evidence above.
