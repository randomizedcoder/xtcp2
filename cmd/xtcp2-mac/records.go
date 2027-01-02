package main

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp"
	"github.com/randomizedcoder/xtcp2/pkg/recordfmt"
)

// records.go: the record output. A poll's sockets become the records the
// Linux daemon produces (pkg/bsdtcp.Mapper), one Envelope per poll unless a
// cap splits it, in one of three formats: jsonl, csv (the columns xtcp2
// prints) or protobuflist (one length-delimited Envelope after another,
// what ClickHouse reads).

// The -marshal values that print records.
const (
	marshalJSONL        = "jsonl"
	marshalCSV          = "csv"
	marshalProtobufList = "protobuflist"
)

// recordWriter writes records in one format.
type recordWriter struct {
	marshal string
	header  bool // whether the CSV header has been written
}

func newRecordWriter(marshal string) *recordWriter {
	return &recordWriter{marshal: marshal}
}

// write maps the poll's sockets and writes their records. Counter is the
// socket's 1-based position in the poll, kept even for a socket the mapper
// skips. It returns how many sockets had no TCP control block and how many
// had a state with no Linux value, for the poll's log line.
func (rw *recordWriter) write(w io.Writer, m *bsdtcp.Mapper, sockets []bsdtcp.Socket, at time.Time, tcpNow uint32) (noTCB, unknown uint64, err error) {
	beforeTCB, beforeUnknown := m.NoTCB, m.StateUnknown
	records := make([]*xtcp_flat_record.XtcpFlatRecord, 0, len(sockets))
	for i := range sockets {
		r, err := m.Map(&sockets[i], at, uint64(i+1), tcpNow)
		if errors.Is(err, bsdtcp.ErrNoTCB) {
			continue // counted by the mapper, logged by the poll
		}
		if err != nil {
			return m.NoTCB - beforeTCB, m.StateUnknown - beforeUnknown, fmt.Errorf("socket %d: %w", i, err)
		}
		records = append(records, r)
	}
	noTCB, unknown = m.NoTCB-beforeTCB, m.StateUnknown-beforeUnknown

	for _, env := range splitEnvelopes(records) {
		var b []byte
		switch rw.marshal {
		case marshalJSONL:
			b, err = recordfmt.MarshalEnvelopeJSONL(env)
		case marshalCSV:
			b, err = recordfmt.MarshalEnvelopeTable(env, recordfmt.AllColumns(), ',', !rw.header)
			rw.header = true
		case marshalProtobufList:
			b, err = recordfmt.AppendEnvelopeProtobufList(nil, env)
		default:
			err = fmt.Errorf("unknown -marshal %q", rw.marshal)
		}
		if err != nil {
			return noTCB, unknown, err
		}
		if _, err := w.Write(b); err != nil {
			return noTCB, unknown, err
		}
	}
	return noTCB, unknown, nil
}

// splitEnvelopes groups records into Envelopes under the same two caps the
// Linux daemon flushes on: rows per Envelope and serialized bytes. The byte
// total is the rows' own wire sizes, which is the whole Envelope's, since
// Envelope has only the row field. An empty poll is no Envelope.
func splitEnvelopes(records []*xtcp_flat_record.XtcpFlatRecord) []*xtcp_flat_record.Envelope {
	var (
		out   []*xtcp_flat_record.Envelope
		cur   *xtcp_flat_record.Envelope
		bytes int
	)
	for _, r := range records {
		if cur != nil && (len(cur.Row) >= recordfmt.EnvelopeFlushThresholdRows || bytes > recordfmt.EnvelopeFlushThresholdBytes) {
			cur = nil
		}
		if cur == nil {
			cur = &xtcp_flat_record.Envelope{}
			out = append(out, cur)
			bytes = 0
		}
		cur.Row = append(cur.Row, r)
		bytes += recordfmt.EnvelopeRowBytes(r)
	}
	return out
}
