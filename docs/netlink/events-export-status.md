# Kernel network events: the export — implementation status

**Last updated:** 2026-12-04

**Summary:**
- The plan is in [events-export.md](events-export.md) — TODO-SOON §14, the
  export path for the five rtnetlink event families the events arc parsed.
- The arc follows the closed events plan's shape: [goip-parity-events.md](goip-parity-events.md)
  through Tier EG (V377–V401), the gobridge arc (V096–V109, V402), and the
  goip-parity plans before those.
- Tier EXM is next: the destination policy measured from the committed event
  corpora — the constants, and the test that pins them.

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
| [Tier EXM](events-export.md#tier-exm-the-policy-measured) | the constants, measured from the corpora | EXM-T02 | not started | — |
| [Tier EXP](events-export.md#tier-exp-the-proto) | the messages, the generation, the conversion | EXP-T02 | not started | — |
| [Tier EXD](events-export.md#tier-exd-the-destination) | the producer, the config, the self-test gate | EXD-T03 | not started | — |
| [Tier EXC](events-export.md#tier-exc-clickhouse) | the table, the topic, the flavor | EXC-T03 | not started | — |
| [Tier EXU](events-export.md#tier-exu-the-close) | §14 resolved, the deferrals unwound | EXU-T01 | not started | — |

## Task checklist

| Done | Task | Work | State | Evidence |
|---|---|---|---|---|
| [ ] | [EXM-T01](events-export.md#exm-t01-the-corpora-are-the-workload) | measure the corpora | not started | — |
| [ ] | [EXM-T02](events-export.md#exm-t02-the-constants-and-the-test-that-pins-them) | the constants, and the test that pins them | not started | — |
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

## Decision log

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
