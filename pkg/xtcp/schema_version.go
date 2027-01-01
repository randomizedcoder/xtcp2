package xtcp

import "github.com/randomizedcoder/xtcp2/pkg/recordfmt"

// XtcpFlatRecordSchemaVersion is the record format epoch, declared in
// pkg/recordfmt beside the record type so every collector can stamp it.
// nix/lib/xtcp2-schema-version.nix reads the declaration there.
const XtcpFlatRecordSchemaVersion = recordfmt.XtcpFlatRecordSchemaVersion

// XtcpNetlinkEventsSchemaVersion is the events' own record format epoch —
// the same rules XtcpFlatRecordSchemaVersion follows, stamped into every
// NetlinkEvent so consumers can route to per-version tables. Independent of
// the record epoch: the two schemas evolve separately, and each carries its
// own history.
//
// History:
//
//	1  2026-12-04: the five families' headers and scalar attributes, presence
//	   pairs, and the nlmsghdr + netns provenance wrapper (the nested payloads
//	   — the per-kind link nests, RTA_MULTIPATH, the stats blocks — are
//	   presence bits; each is a later block, not an epoch bump).
const XtcpNetlinkEventsSchemaVersion = 1
