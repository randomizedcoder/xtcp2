package xtcpnl

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The EXM measurement (docs/netlink/events-export.md, Tier EXM): walk the
// committed event corpora and compute the export policy's inputs — the
// events per datagram (the kernel's own batching, the shape one recvmsg
// already carries), the burst windows (the peak rates a flush interval must
// let through without a per-event flush), the inter-datagram gaps (the idle
// a time trigger exists for) and the per-event body sizes (the bytes cap's
// floor). The corpora are captures, not synthetic: their pcap timestamps are
// the real arrival times.
//
// The corpora: the 7.1.4 oneshot (the five netlink_route_events pcaps, a
// 41-second boot window) and the workbench ev rows at both iproute2
// versions (the churn workloads: carrier flaps, DAD, autoconf routes, the
// canary join, the bucket upkeep). The crafted monitor files carry no
// timestamps (they are byte streams for `ip monitor file`), so they are
// EXP's round-trip inputs, not this measurement's.

// eventsExportStat is one pcap's measured shape.
type eventsExportStat struct {
	path       string
	datagrams  int
	events     int
	maxPerDg   int           // the most events one datagram carried
	minBytes   int           // the smallest event message
	maxBytes   int           // the largest
	medianByte int           // the median event message size
	totalBytes int           // the sum of the event message sizes
	span       time.Duration // first record to last
	maxWin100  int           // the peak events in any 100 ms window
	maxWin1000 int           // the peak events in any 1 s window
	maxGap     time.Duration // the longest inter-record gap
}

// walkEventPcap reads one event pcap and returns its measured shape. The
// message walk is manual rather than WalkNlMsgsHdr because the latter
// filters on the request's seq — the exact filter that silently drops the
// userspace-caused notifications (the IsRtnetlinkNotification comment
// documents the trap).
func walkEventPcap(t *testing.T, path string) eventsExportStat {
	t.Helper()
	bs, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatalf("read %s: %v", path, rerr)
	}
	_, recs, perr := ParseNetlinkPcap(bs)
	if perr != nil {
		t.Fatalf("parse %s: %v", path, perr)
	}
	st := eventsExportStat{path: filepath.ToSlash(path), minBytes: 1 << 30}
	sizes := make([]int, 0, len(recs))
	times := make([]int64, 0, len(recs)) // record arrival, microseconds
	counts := make([]int, 0, len(recs))  // events in that record
	for _, r := range recs {
		family, body, nerr := r.NetlinkPayload()
		if nerr != nil {
			t.Fatalf("%s: %v", path, nerr)
		}
		if family != unix.NETLINK_ROUTE {
			t.Fatalf("%s: family %d, want NETLINK_ROUTE", path, family)
		}
		st.datagrams++
		ts := int64(r.Header.TsSec)*1_000_000 + int64(r.Header.TsXsec)
		if len(times) == 0 {
			st.span = 0
		} else {
			if gap := time.Duration(ts-times[len(times)-1]) * time.Microsecond; gap > st.maxGap {
				st.maxGap = gap
			}
		}
		times = append(times, ts)
		counts = append(counts, 0)
		nDg := 0
		for len(body) >= NlMsgHdrSizeCst {
			var h NlMsgHdr
			if _, derr := DeserializeNlMsgHdr(body, &h); derr != nil {
				t.Fatalf("%s: %v", path, derr)
			}
			if int(h.Len) < NlMsgHdrSizeCst {
				// A zero header is the datagram's padding: the 7.1.4
				// oneshot writes a fixed-size record with the message
				// zero-padded to the end (record 515 of the base pcap:
				// 24 bytes of message, then 128 of zeros).
				break
			}
			if int(h.Len) > len(body) {
				t.Fatalf("%s: message len %d inside a %d-byte datagram", path, h.Len, len(body))
			}
			if IsRtnetlinkEventType(h.Type) && IsRtnetlinkNotification(h) {
				st.events++
				nDg++
				counts[len(counts)-1]++
				sizes = append(sizes, int(h.Len))
				st.totalBytes += int(h.Len)
				if int(h.Len) < st.minBytes {
					st.minBytes = int(h.Len)
				}
				if int(h.Len) > st.maxBytes {
					st.maxBytes = int(h.Len)
				}
			}
			adv := int(h.Len) + FourByteAlignPadding(int(h.Len))
			if adv > len(body) {
				adv = len(body) // last message: padding may legitimately be absent
			}
			body = body[adv:]
		}
		if nDg > st.maxPerDg {
			st.maxPerDg = nDg
		}
	}
	if len(sizes) == 0 {
		t.Fatalf("%s: no events found", path)
	}
	sort.Ints(sizes)
	st.medianByte = sizes[len(sizes)/2]
	if len(times) > 0 {
		st.span = time.Duration(times[len(times)-1]-times[0]) * time.Microsecond
	}
	// The peak windows: for each event arrival, count the events in the
	// following window. The event times are the record times (a datagram's
	// events share one arrival).
	st.maxWin100, st.maxWin1000 = peakWindows(times, counts)
	return st
}

// peakWindows returns the most events in any 100 ms and any 1 s window of
// the arrivals (microseconds, sorted by construction — the records are
// walked in file order, and a pcap is written in arrival order), counting
// each record's events.
func peakWindows(times []int64, counts []int) (max100, max1000 int) {
	for i, ti := range times {
		n100, n1000 := 0, 0
		for j := i; j < len(times); j++ {
			d := times[j] - ti
			if d <= 100_000 {
				n100 += counts[j]
			}
			if d <= 1_000_000 {
				n1000 += counts[j]
			} else {
				break
			}
		}
		if n100 > max100 {
			max100 = n100
		}
		if n1000 > max1000 {
			max1000 = n1000
		}
	}
	return max100, max1000
}

// eventsExportWant is one corpus pcap's pinned shape. Every field asserted
// is a committed byte count — deterministic — so a corpus that changes the
// shape fails here rather than silently stranding the constants that cite
// it (pkg/xtcp/events_export_policy.go).
type eventsExportWant struct {
	events, datagrams     int
	minBytes, median, max int // the event message sizes
	maxWin100, maxWin1000 int // the peak rates
	maxGap                time.Duration
	minGapSeconds         float64 // a floor, not a pin: the quiet must be seconds
}

// The plan's premise correction, measured: the kernel sends one notification
// per datagram — every corpus, both kernel eras, every family — so the export
// producer's flush policy is the only batching. The rows cap, not a recvmsg,
// is what turns a flood into envelopes.
func TestEventsExportPolicyInputs(t *testing.T) {
	// The 7.1.4 oneshot: a 41-second boot window, the only capture that
	// holds a real flood. The base pcap is the union of the four family
	// splits (355 = 66 + 125 + 44 + 120).
	want := map[string]eventsExportWant{
		"testdata/7_1_4/netlink_route_events.pcap": {
			events: 355, datagrams: 607,
			minBytes: 44, median: 116, max: 1548,
			maxWin100: 56, maxWin1000: 60,
			maxGap:        2408056 * time.Microsecond,
			minGapSeconds: 2.4,
		},
		"testdata/7_1_4/netlink_route_events_addr.pcap": {
			events: 66, datagrams: 66,
			minBytes: 72, median: 80, max: 80,
			maxWin100: 12, maxWin1000: 12,
			maxGap:        16694233 * time.Microsecond,
			minGapSeconds: 16, // the steady-state quiet the interval must span
		},
		"testdata/7_1_4/netlink_route_events_link.pcap": {
			events: 125, datagrams: 125,
			minBytes: 676, median: 1496, max: 1548,
			maxWin100: 18, maxWin1000: 34,
			maxGap:        10811918 * time.Microsecond,
			minGapSeconds: 10,
		},
		"testdata/7_1_4/netlink_route_events_neigh.pcap": {
			events: 44, datagrams: 44,
			minBytes: 64, median: 88, max: 88,
			maxWin100: 13, maxWin1000: 13,
			maxGap:        11902556 * time.Microsecond,
			minGapSeconds: 11,
		},
		"testdata/7_1_4/netlink_route_events_route.pcap": {
			events: 120, datagrams: 120,
			minBytes: 44, median: 116, max: 116,
			maxWin100: 18, maxWin1000: 18,
			maxGap:        11737638 * time.Microsecond,
			minGapSeconds: 11,
		},
		// The churn rows: a whole row's window peaks inside 100 ms.
		"testdata/7_3_1/ws/ev/evseq-mixed/ip.pcap": {
			events: 17, datagrams: 46,
			minBytes: 40, median: 60, max: 1484,
			maxWin100: 17, maxWin1000: 17,
			maxGap:        16664 * time.Microsecond,
			minGapSeconds: 0,
		},
		"testdata/7_3_1/ws/ev/monitor-all/ip.pcap": {
			events: 14, datagrams: 48,
			minBytes: 40, median: 76, max: 1484,
			maxWin100: 13, maxWin1000: 14,
			maxGap:        44808 * time.Microsecond,
			minGapSeconds: 0,
		},
	}
	paths := make([]string, 0, len(want))
	for p := range want {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, path := range paths {
		w, ok := want[path]
		if !ok {
			t.Fatalf("%s: no pinned shape", path)
		}
		st := walkEventPcap(t, path)
		t.Logf("%-52s dg=%-4d ev=%-4d ev/dg=%-2d bytes=%d/%d/%d win100=%-3d win1000=%-3d maxGap=%v",
			path, st.datagrams, st.events, st.maxPerDg, st.minBytes, st.medianByte, st.maxBytes, st.maxWin100, st.maxWin1000, st.maxGap)
		if st.events != w.events {
			t.Errorf("%s: %d events, want %d", path, st.events, w.events)
		}
		if st.datagrams != w.datagrams {
			t.Errorf("%s: %d datagrams, want %d", path, st.datagrams, w.datagrams)
		}
		if st.maxPerDg != 1 {
			t.Errorf("%s: %d events in one datagram, want 1 (one notification per datagram)", path, st.maxPerDg)
		}
		if st.minBytes != w.minBytes {
			t.Errorf("%s: min event %d bytes, want %d", path, st.minBytes, w.minBytes)
		}
		if st.medianByte != w.median {
			t.Errorf("%s: median event %d bytes, want %d", path, st.medianByte, w.median)
		}
		if st.maxBytes != w.max {
			t.Errorf("%s: max event %d bytes, want %d", path, st.maxBytes, w.max)
		}
		if st.maxWin100 != w.maxWin100 {
			t.Errorf("%s: peak 100 ms window %d events, want %d", path, st.maxWin100, w.maxWin100)
		}
		if st.maxWin1000 != w.maxWin1000 {
			t.Errorf("%s: peak 1 s window %d events, want %d", path, st.maxWin1000, w.maxWin1000)
		}
		if st.maxGap != w.maxGap {
			t.Errorf("%s: max gap %v, want %v", path, st.maxGap, w.maxGap)
		}
		if st.maxGap < time.Duration(w.minGapSeconds*float64(time.Second)) {
			t.Errorf("%s: max gap %v, want at least %.0f s of quiet", path, st.maxGap, w.minGapSeconds)
		}
	}

	// Every corpus pcap, not just the pinned set: one event per datagram
	// and the body bounds. The constants cite these as the shape of the
	// whole corpora.
	var corpora []string
	for _, pattern := range []string{
		"testdata/7_1_4/netlink_route_events*.pcap",
		"testdata/7_3_1/ws/ev/*/ip.pcap",
		"testdata/7_3_1/ws-ip730/ev/*/ip.pcap",
	} {
		found, gerr := filepath.Glob(pattern)
		if gerr != nil {
			t.Fatal(gerr)
		}
		corpora = append(corpora, found...)
	}
	if got := len(corpora); got != 5+33+33 {
		t.Fatalf("%d event corpora, want 5+33+33", got)
	}
	for _, path := range corpora {
		st := walkEventPcap(t, path)
		if st.maxPerDg != 1 {
			t.Errorf("%s: %d events in one datagram, want 1", path, st.maxPerDg)
		}
		if st.minBytes < 40 {
			t.Errorf("%s: min event %d bytes, below the 40-byte floor", path, st.minBytes)
		}
		if st.maxBytes > 1548 {
			t.Errorf("%s: max event %d bytes, above the 1548-byte ceiling", path, st.maxBytes)
		}
	}
}
