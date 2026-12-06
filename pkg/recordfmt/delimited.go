package recordfmt

// Length-delimited protobuf framing, generic over the message: the
// ProtobufList wire ClickHouse reads (varint(size) || bytes). The record
// path's Envelope encoding (AppendEnvelopeProtobufList) is the established
// consumer; the events exporter (pkg/xtcp/events_export.go) needs the same
// framing for its own Envelope type, so the pair lives here once.

import (
	"fmt"
	"slices"

	"google.golang.org/protobuf/encoding/protowire"
)

// vtSized is the vtprotobuf pair the delimited encoding needs. Every
// generated message under gen/go has it (the vtproto plugin's SizeVT and
// MarshalToSizedBufferVT).
type vtSized interface {
	SizeVT() int
	MarshalToSizedBufferVT([]byte) (int, error)
}

// AppendDelimited appends the length-delimited protobuf encoding of msg —
// varint(size) || bytes — to dst and returns the extended slice. The
// events exporter uses it for its Envelope; the record path's
// AppendEnvelopeProtobufList (marshal_envelope.go) delegates here. Pass
// nil for a fresh allocation, or dst[:0] to reuse a buffer.
func AppendDelimited[T vtSized](dst []byte, msg T) ([]byte, error) {
	size := msg.SizeVT()
	dst = protowire.AppendVarint(dst, uint64(size))
	n := len(dst)
	dst = slices.Grow(dst, size)[:n+size]
	if _, err := msg.MarshalToSizedBufferVT(dst[n : n+size]); err != nil {
		return dst[:n], fmt.Errorf("recordfmt: MarshalToSizedBufferVT: %w", err)
	}
	return dst[:n+size], nil
}

// NextDelimited reads one length-delimited message back off src: the bytes
// of one varint-framed message plus everything after it. The reader a
// destination file's consumer walks; AppendDelimited's inverse. An empty or
// truncated src is an error, never a silent short read — a consumer that
// needs to tolerate a torn final message checks len(src) first.
func NextDelimited(src []byte) (msg []byte, rest []byte, err error) {
	size, n := protowire.ConsumeVarint(src)
	if n <= 0 {
		return nil, nil, fmt.Errorf("recordfmt: NextDelimited: no varint at head of %d bytes", len(src))
	}
	if n+int(size) > len(src) {
		return nil, nil, fmt.Errorf("recordfmt: NextDelimited: message %d bytes past end (have %d)", size, len(src)-n)
	}
	return src[n : n+int(size)], src[n+int(size):], nil
}
