package recordfmt

// The generic delimited pair (AppendDelimited/NextDelimited): the
// ProtobufList wire ClickHouse reads, over both the record's and the
// events' Envelope types — varint(size) || bytes, and the reader that
// walks a destination file back. The record's framing was verified against
// ClickHouse's own artifacts (proto/clickhouse_protolist); this pins the
// generic pair to the same bytes and the read-back.

import (
	"testing"

	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_flat_record"
	"github.com/randomizedcoder/xtcp2/gen/go/xtcp_netlink_events"
)

func TestDelimitedRoundTrip(t *testing.T) {
	t.Run("positive: the record's Envelope, two messages in one buffer", func(t *testing.T) {
		var buf []byte
		want := []*xtcp_flat_record.Envelope{
			{Row: []*xtcp_flat_record.XtcpFlatRecord{{Hostname: "a"}, {Hostname: "b"}}},
			{Row: []*xtcp_flat_record.XtcpFlatRecord{{Hostname: "c"}}},
		}
		for _, e := range want {
			var err error
			buf, err = AppendDelimited(buf, e)
			if err != nil {
				t.Fatalf("append: %v", err)
			}
		}
		rest := buf
		for i, e := range want {
			msg, next, err := NextDelimited(rest)
			if err != nil {
				t.Fatalf("read %d: %v", i, err)
			}
			got := &xtcp_flat_record.Envelope{}
			if err := got.UnmarshalVT(msg); err != nil {
				t.Fatalf("read %d: %v", i, err)
			}
			if got.Row[0].Hostname != e.Row[0].Hostname {
				t.Fatalf("read %d: hostname %q, want %q", i, got.Row[0].Hostname, e.Row[0].Hostname)
			}
			rest = next
		}
		if len(rest) != 0 {
			t.Fatalf("%d bytes left over after the last message", len(rest))
		}
	})

	t.Run("positive: the events' Envelope (the exporter's type)", func(t *testing.T) {
		var buf []byte
		want := []*xtcp_netlink_events.Envelope{
			{Row: []*xtcp_netlink_events.NetlinkEvent{{Netns: "pod-abc", NlmsgSeq: 1}}},
			{Row: []*xtcp_netlink_events.NetlinkEvent{{Netns: "netns:[42]", NlmsgSeq: 2}}},
		}
		for _, e := range want {
			var err error
			buf, err = AppendDelimited(buf, e)
			if err != nil {
				t.Fatalf("append: %v", err)
			}
		}
		rest := buf
		for i, e := range want {
			msg, next, err := NextDelimited(rest)
			if err != nil {
				t.Fatalf("read %d: %v", i, err)
			}
			got := &xtcp_netlink_events.Envelope{}
			if err := got.UnmarshalVT(msg); err != nil {
				t.Fatalf("read %d: %v", i, err)
			}
			if got.Row[0].Netns != e.Row[0].Netns || got.Row[0].NlmsgSeq != e.Row[0].NlmsgSeq {
				t.Fatalf("read %d: %v, want %v", i, got.Row[0], e.Row[0])
			}
			rest = next
		}
		if len(rest) != 0 {
			t.Fatalf("%d bytes left over after the last message", len(rest))
		}
	})

	t.Run("boundary: an empty message is a valid delimiter payload", func(t *testing.T) {
		buf, err := AppendDelimited(nil, &xtcp_netlink_events.Envelope{})
		if err != nil {
			t.Fatalf("append: %v", err)
		}
		msg, rest, err := NextDelimited(buf)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if len(msg) != 0 || len(rest) != 0 {
			t.Fatalf("empty message round trip: msg %d bytes, rest %d bytes", len(msg), len(rest))
		}
	})
}
