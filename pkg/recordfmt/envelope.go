package recordfmt

import (
	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
	"google.golang.org/protobuf/encoding/protowire"
)

// Envelope size safety valves, the defaults of the Linux daemon's envelope
// flush thresholds (pkg/xtcp). Two independent thresholds, the first to trip
// wins. Row count is the primary knob: cheap to track and predictable, and
// the default aligns with ClickHouse's kafka_max_rows_per_message. The byte
// cap is the secondary net for records with huge fields. It measures the
// uncompressed serialized bytes.
//
// They live here because every collector that builds Envelopes caps them
// the same way: the Linux daemon and the macOS collector, which does not
// build on the Linux package.
const (
	EnvelopeFlushThresholdBytes = 768 * 1024
	EnvelopeFlushThresholdRows  = 10000
)

// envelopeRowFieldNumber is the field number of `repeated XtcpFlatRecord
// row = 10` in the Envelope message.
const envelopeRowFieldNumber = 10

// EnvelopeRowBytes returns one row's exact contribution to
// proto.Size(Envelope): the repeated-field tag, the length prefix and the
// row's own serialized size. Envelope has only the row field, so summing
// this over the rows is the Envelope's size, which lets a byte cap be
// checked in O(1) per append instead of a size walk per check.
func EnvelopeRowBytes(r *xtcp_flat_record.XtcpFlatRecord) int {
	return protowire.SizeTag(envelopeRowFieldNumber) + protowire.SizeBytes(r.SizeVT())
}
