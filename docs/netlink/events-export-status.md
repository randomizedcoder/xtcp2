# Kernel network events: the export — implementation status

**Last updated:** 2026-12-04

**Summary:**
- The plan is in [events-export.md](events-export.md) — TODO-SOON §14, the
  export path for the five rtnetlink event families the events arc parsed.
- The arc follows the closed events plan's shape: [goip-parity-events.md](goip-parity-events.md)
  through Tier EG (V377–V401), the gobridge arc (V096–V109, V402), and the
  goip-parity plans before those.
- Tier EXM is done (V403): the destination policy measured from the committed
  event corpora — the constants (`pkg/xtcp/events_export_policy.go`) and the
  test that pins them (`TestEventsExportPolicyInputs`, `pkg/xtcpnl`). One
  plan premise was falsified by the measurement: the kernel sends **one
  notification per datagram**, every corpus, both kernel eras, every family —
  the flush policy is the batching. Next: Tier EXP, the proto.

## Contents

- [Update rules](#update-rules)
- [Phase states](#phase-states)
- [Task checklist](#task-checklist)
- [Verification ledger](#verification-ledger)
- [Decision log](#decision-log)

## Update rules

- States are `not started`, `in progress`, `blocked`, `done` or `deferred`. There are no percentages.
- A task is `done` only when its gates have passed and the evidence is in the [ledger](#verification-ledger).
- Evidence IDs (`V###` for code and VM runs, `DOC###` for docs) are immutable and append-only. The next free ID is V403; the next free DOC is DOC038.
- Task IDs (`EXM`, `EXP`, `EXD`, `EXC`, `EXU` with `-Tmm` suffixes) are never renumbered.

## Phase states

| Phase | Work | Closed by | State | Evidence |
|---|---|---|---|---|
| [Tier EXM](events-export.md#tier-exm-the-policy-measured) | the constants, measured from the corpora | EXM-T02 | done | V403 |
| [Tier EXP](events-export.md#tier-exp-the-proto) | the messages, the generation, the conversion | EXP-T02 | not started | — |
| [Tier EXD](events-export.md#tier-exd-the-destination) | the producer, the config, the self-test gate | EXD-T03 | not started | — |
| [Tier EXC](events-export.md#tier-exc-clickhouse) | the table, the topic, the flavor | EXC-T03 | not started | — |
| [Tier EXU](events-export.md#tier-exu-the-close) | §14 resolved, the deferrals unwound | EXU-T01 | not started | — |

## Task checklist

| Done | Task | Work | State | Evidence |
|---|---|---|---|---|
| [x] | [EXM-T01](events-export.md#exm-t01-the-corpora-are-the-workload) | measure the corpora | done | V403 |
| [x] | [EXM-T02](events-export.md#exm-t02-the-constants-and-the-test-that-pins-them) | the constants, and the test that pins them | done | V403 |
| [ ] | [EXP-T01](events-export.md#exp-t01-the-messages) | the messages | not started | — |
| [ ] | [EXP-T02](events-export.md#exp-t02-generation-and-conversion) | generation and conversion | not started | — |
| [ ] | [EXD-T01](events-export.md#exd-t01-the-producer) | the producer | not started | — |
| [ ] | [EXD-T02](events-export.md#exd-t02-the-config-and-the-flag) | the config and the flag | not started | — |
| [ ] | [EXD-T03](events-export.md#exd-t03-the-gate) | the self-test gate | not started | — |
| [ ] | [EXC-T01](events-export.md#exc-t01-the-table) | the table | not started | — |
| [ ] | [EXC-T02](events-export.md#exc-t02-the-epoch-and-the-topic) | the epoch and the topic | not started | — |
| [ ] | [EXC-T03](events-export.md#exc-t03-the-gate) | the flavor | not started | — |
| [ ] | [EXU-T01](events-export.md#exu-t01-the-record) | the close | not started | — |

## Verification ledger

| ID | Task | Evidence |
|---|---|---|
| V403 | EXM | **Measured:** `TestEventsExportPolicyInputs` (`pkg/xtcpnl/xtcpnl_events_export_policy_test.go`) walks the committed event corpora — the five 7.1.4 oneshot pcaps (a 41-second boot window; the base pcap the union of the four family splits, 355 = 66+125+44+120) and the 66 ev rows at both iproute2 versions — and pins the measured shape: events, datagrams, the per-event body sizes, the peak 100 ms and 1 s windows, the quiet gaps. **The finding that reshaped the tier:** one notification per datagram, every corpus, both kernel eras, every family (max events per datagram = 1, asserted over all 71 pcaps) — the plan's premise that the kernel batches notifications into one recvmsg is falsified; the flush policy is the batching. **The numbers:** the boot flood peaks at 56 events in 100 ms (60 in the worst second); a churn row's whole window peaks at 17; the quiet gaps run to 16.69 s (steady state); the event bodies run 40 bytes (the smallest route/nsid event) to 1548 (a full link event), median 40-116. **The constants** (`pkg/xtcp/events_export_policy.go`): `EventsFlushIntervalCst` = 1 s (the locality consumer's own chosen latency, the §13 close's "within a 1s debounce"; a lone event waits at most this), `EventsFlushThresholdRowsCst` = 64 (above the 56-per-100 ms boot peak, ~4× the churn rows' worst window), `EventsFlushThresholdBytesCst` = 64 KiB (~41 of the widest 1548-byte rows; the record path's rows-primary/bytes-secondary pair). The queue needs no events-specific depth: the destination's default (16 envelopes) holds over 1.5 s of the measured worst flood, and drop-oldest is the record path's answer. The test's walk treats a zero nlmsghdr as end-of-datagram padding (the 7.1.4 oneshot zero-pads its records — measured at base-pcap record 515) and is manual, not `WalkNlMsgsHdr`, because the latter's seq filter drops exactly the userspace-caused notifications (`IsRtnetlinkNotification`'s own documented trap). The crafted monitor files carry no timestamps, so they are EXP's round-trip inputs, not this measurement's. Gates: `go test ./pkg/xtcpnl/ -run TestEventsExportPolicyInputs`, both full suites, vet both modes, gofmt, `lint-baseline`, `test-goip-docs`, `netlink-audit`, `nix-fmt`. |

## Decision log

- **2026-12-04: one notification per datagram — the premise corrected (EXM,
  V403).** The tier expected the kernel to batch notifications into one
  recvmsg. The corpora falsify it: every datagram in every committed event
  capture holds exactly one notification. The flush policy is the only
  batching; the rows cap is what turns a flood into envelopes, and the
  interval is what flushes the lone event. The plan text is amended in the
  same PR as the measurement.
- **2026-12-04: 1 s, the sibling's own latency (EXM, V403).** The flush
  interval matches the locality consumer's 1 s debounce (the §13 close) — the
  export's freshness matches its sibling consumer's, and 1 s spans none of
  the measured quiet gaps (16.69 s the longest) while a flood never reaches
  it (the 56-per-100 ms peak hits the rows cap first).
- **2026-12-04: measured, not copied (§14's own rule).** The record path's
  flush triggers are rows, bytes and the poll cycle; events have no cycle, so
  the time interval is the one genuinely new trigger, and its constant — like
  the caps — is measured from the committed event corpora before any producer
  code exists (EXM), with a test that pins the measured shape.
- **2026-12-04: presence as an explicit `has_` bool.** The record proto carries
  no presence fields — its socket data is always dumped fresh, so absence and
  zero were never distinguishable. The events' render semantics differ:
  `HasOperState` separates `IF_OPER_UNKNOWN` from an absent attribute, and the
  parser structs already carry the pair. The proto mirrors the pair (a
  `has_`-prefixed bool beside the value) rather than adopting proto3
  `optional`, which the tree's protos do not use: the Go structs, the wire and
  the ClickHouse columns stay in step with the record proto's naming rules.
- **2026-12-04: two listeners, not a fan-out.** `-eventsEnable` runs its own
  `rtnlmon` beside `-localityEvents`'s. The composition is simple, both
  consumers are independently off by default, and the second socket is only a
  cost if EXM measures one — the refactor is a named follow-up, not a
  prerequisite.
