package xtcp

import "time"

// The events export policy (docs/netlink/events-export.md, Tier EXM): the
// flush constants for the rtnetlink event producer, sized from the committed
// event corpora — measured, not copied from the record path (TODO-SOON.md
// §14: events are bursty and low-volume, the opposite shape to the steady
// per-poll record stream).
//
// The measurement (TestEventsExportPolicyInputs, pkg/xtcpnl, walking the
// 7.1.4 oneshot boot window and the 66 workbench ev rows at both iproute2
// versions — V403):
//
//   - The kernel sends one notification per datagram. Every corpus, both
//     kernel eras, every family: one event per recvmsg. The record path
//     flushes per poll cycle; events have no cycle, and nothing upstream
//     batches for them — the flush policy below is the batching.
//   - The boot flood peaks at 56 events in 100 ms (60 in the worst second);
//     a whole churn row's window peaks at 17. The rows cap sits above the
//     measured boot peak so a burst lands in one envelope, not one flush per
//     event.
//   - The quiet gaps run to 16.7 s (the oneshot's steady state). The interval
//     is what flushes a lone event — a single link-down — without waiting on
//     a cap the quiet will never reach. One second matches the locality
//     consumer's own chosen latency (the §13 close: notifications folded
//     "within a 1s debounce"); the export's freshness matches its sibling's.
//   - Event bodies run 40 bytes (the smallest route/nsid event) to 1548 (a
//     full link event), median 40-116. The bytes cap is the safety net for
//     the wide rows, the record path's own pattern (rows primary, bytes
//     secondary).
//
// The producer (Tier EXD) consumes these; the destination's queue needs no
// events-specific depth — the default (envelopeQueue's 16) holds over a
// second and a half of the measured worst flood, and the drop-oldest policy
// is the record path's answer to a slow sink.
//
// The knob surface (config events_flush_*) follows the record path's
// EnvelopeFlushThreshold{Rows,Bytes}: 0 means "use these constants".
const (
	// EventsFlushIntervalCst is the time trigger: an event may wait at most
	// this long in the envelope before it is flushed. The only trigger the
	// record path lacks a counterpart for (its cycle-end flush is its time
	// trigger).
	EventsFlushIntervalCst = 1 * time.Second

	// EventsFlushThresholdRowsCst is the rows cap. 64 sits above the boot
	// flood's measured 100 ms peak (56) with headroom, and four times over
	// the churn rows' worst window (17).
	EventsFlushThresholdRowsCst = 64

	// EventsFlushThresholdBytesCst is the bytes cap. 64 KiB is ~41 of the
	// widest measured events (the 1548-byte link row); with the rows cap it
	// bounds an envelope's memory at the flood scale.
	EventsFlushThresholdBytesCst = 64 * 1024
)
