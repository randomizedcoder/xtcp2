// tools/nfsreplay/replay_test.go
package main

import (
	"bytes"
	"strings"
	"testing"
)

// rec is one recorded call and its reply, in the phase named.
type rec struct {
	phase string
	call  []byte
	reply []byte
}

// recorded builds a capture of the records in order, as if each call were
// followed at once by its reply.
func recorded(recs ...rec) *capture {
	c := &capture{name: "test"}
	for _, r := range recs {
		callMsg, err := parseRPC(r.call)
		if err != nil {
			panic(err)
		}
		replyMsg, err := parseRPC(r.reply)
		if err != nil {
			panic(err)
		}
		call := &message{Type: "call", Phase: r.phase, rpc: callMsg, raw: r.call}
		reply := &message{Type: "reply", Phase: r.phase, rpc: replyMsg, raw: r.reply}
		call.reply = reply
		c.messages = append(c.messages, call, reply)
	}
	for i, m := range c.messages {
		m.Frame = i + 1
	}
	return c
}

// getattr is an NFSv3 GETATTR of a handle with the given attribute bitmap.
func getattr(handle []byte, bitmap ...uint32) []byte {
	return callHeader(xid(), progNFS, 3, 1, join(opaque(handle), u32(uint32(len(bitmap))), bitmapBytes(bitmap)))
}

func bitmapBytes(bitmap []uint32) []byte {
	b := make([]byte, 0, 4*len(bitmap))
	for _, v := range bitmap {
		b = append(b, u32(v)...)
	}
	return b
}

// nfsReply is an accepted NFS reply whose results begin with a status.
func nfsReply(status uint32, rest ...byte) []byte {
	return replyHeader(0, join(u32(status), rest))
}

func TestAnswer(t *testing.T) {
	handleA, handleB := fh(32, 0xaa), fh(32, 0xbb)
	mountPhase, workPhase := "mount", "step: write"
	// two GETATTRs of handle A with different bitmaps, one of handle B after
	// the snapshot, and one READ
	c := recorded(
		rec{mountPhase, getattr(handleA, 0), nfsReply(0, []byte("first")...)},
		rec{mountPhase, getattr(handleA, 1, 2), nfsReply(0, []byte("second")...)},
		rec{mountPhase, callHeader(xid(), progNFS, 3, 6, join(opaque(handleA), u32(0))), nfsReply(0, []byte("data")...)},
		rec{workPhase, getattr(handleB), nfsReply(0, []byte("later")...)},
		rec{workPhase, callHeader(xid(), progNFS, 3, 7, join(opaque(handleA), u32(0))), nfsReply(0, []byte("access")...)},
	)
	// the snapshot is the end of the mount phase: the last message before
	// the first one of the work phase
	boundary := 5
	if c.messages[boundary].Phase != mountPhase || c.messages[boundary+1].Phase != workPhase {
		t.Fatalf("the boundary is misplaced: %q then %q", c.messages[boundary].Phase, c.messages[boundary+1].Phase)
	}
	tests := []struct {
		name     string
		snapshot bool
		call     []byte
		expected string // the reply's results
		level    matchLevel
		after    bool
	}{
		{"exact", false, getattr(handleA, 0), "first", matchExact, false},
		{"the last of several exact ones", false, getattr(handleA, 1, 2), "second", matchExact, false},
		{"the same file, another bitmap", false, getattr(handleA, 3), "first", matchObject, false},
		{"another file", false, getattr(fh(32, 0xcc)), "first", matchProgram, false},
		{"a procedure with no record", false, callHeader(xid(), progNFS, 3, 19, nil), "", matchNone, false},
		{"snapshot: exact before", true, getattr(handleA, 0), "first", matchExact, false},
		{"snapshot: the same file, another bitmap, before", true, getattr(handleA, 3), "first", matchObject, false},
		{"snapshot: a file only seen after", true, getattr(handleB), "later", matchExact, true},
		{"snapshot: a procedure only seen after", true, callHeader(xid(), progNFS, 3, 7, join(opaque(handleA), u32(0))), "access", matchExact, true},
		{"snapshot: a file never seen, of a procedure seen before", true, getattr(fh(32, 0xcc)), "first", matchProgram, false},
		{"snapshot: a procedure with no record at all", true, callHeader(xid(), progNFS, 3, 19, nil), "", matchNone, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			table := newTable(c, -1)
			if tc.snapshot {
				table = newTable(c, boundary)
			}
			req, err := parseRPC(tc.call)
			if err != nil {
				t.Fatal(err)
			}
			reply, level, after := table.answer(req)
			parsed, err := parseRPC(reply)
			if err != nil {
				t.Fatalf("the reply does not parse: %v", err)
			}
			if parsed.xid != req.xid {
				t.Fatalf("reply xid %08x, want the request's %08x", parsed.xid, req.xid)
			}
			if level != tc.level || after != tc.after {
				t.Fatalf("level %v after %v, want %v %v", levelNames[level], after, levelNames[tc.level], tc.after)
			}
			if tc.level == matchNone {
				if parsed.replyStat != 0 || parsed.acceptStat != 1 {
					t.Fatalf("a miss must be answered with PROG_UNAVAIL: reply stat %d accept stat %d", parsed.replyStat, parsed.acceptStat)
				}
				return
			}
			// the results begin with the status word
			if parsed.acceptStat != 0 || !bytes.HasPrefix(reply[28:], []byte(tc.expected)) {
				t.Fatalf("reply results %x, want status then %q", reply[24:], tc.expected)
			}
		})
	}
}

// results returns the text of a reply the table gives a request: the results
// after their status word.
func results(t *testing.T, table *table, call []byte) string {
	t.Helper()
	req, err := parseRPC(call)
	if err != nil {
		t.Fatal(err)
	}
	reply, level, _ := table.answer(req)
	if level == matchNone {
		return "no record"
	}
	return string(reply[28:])
}

func TestAnswerWalksTheCapture(t *testing.T) {
	handleA := fh(32, 0xaa)
	// a file's GETATTR asked three times over the capture, each time with
	// another bitmap, then once more in a later phase
	c := recorded(
		rec{"mount", getattr(handleA, 0), nfsReply(0, []byte("first")...)},
		rec{"mount", getattr(handleA, 1), nfsReply(0, []byte("second")...)},
		rec{"step: write", getattr(handleA, 2), nfsReply(0, []byte("third")...)},
		rec{"unmount", getattr(fh(32, 0xbb)), nfsReply(0, []byte("another file")...)},
	)
	tests := []struct {
		description string
		call        []byte
		expected    string
	}{
		{"the first ask is answered from the first record", getattr(handleA, 3), "first"},
		{"the second from the record after that", getattr(handleA, 3), "second"},
		{"the third from the next", getattr(handleA, 3), "third"},
		{"with no record left, from the first again", getattr(handleA, 3), "first"},
		{"an exact match walks too", getattr(handleA, 2), "third"},
		{"and the next ask at object level is after it", getattr(handleA, 3), "first"},
		{"a procedure of its own has a timeline of its own", callHeader(xid(), progNFS, 3, 1, opaque(fh(32, 0xbb))), "another file"},
		{"a procedure with no record", callHeader(xid(), progNFS, 3, 19, nil), "no record"},
	}
	table := newTable(c, -1)
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := results(t, table, tc.call); got != tc.expected {
				t.Fatalf("results %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestBoundaryOf(t *testing.T) {
	c := recorded(
		rec{"mount", getattr(fh(8, 1)), nfsReply(0)},
		rec{"a", getattr(fh(8, 2)), nfsReply(0)},
		rec{"b", getattr(fh(8, 3)), nfsReply(0)},
		rec{"a", getattr(fh(8, 4)), nfsReply(0)},
	)
	tests := []struct {
		name        string
		snapshot    string
		expected    int // the ordinal of the last message of the phase
		expectedErr string
	}{
		{"the last of a repeated phase", "a", 7, ""},
		{"the first of a repeated phase", "a#1", 3, ""},
		{"a phase once", "b", 5, ""},
		{"a count past the last", "a#3", 0, "is not a phase"},
		{"a count of zero", "a#0", 0, "not a positive number"},
		{"a name that is a prefix of one", "moun", 0, "its phases are mount, a, b"},
		{"the last phase", "mount", 1, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := boundaryOf(c, tc.snapshot)
			if tc.expectedErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.expectedErr) {
					t.Fatalf("err %v, want one containing %q", err, tc.expectedErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.expected {
				t.Fatalf("boundary %d, want %d", got, tc.expected)
			}
		})
	}
}

func TestServe(t *testing.T) {
	c := recorded(rec{"mount", getattr(fh(8, 1)), nfsReply(0, []byte("ok")...)})
	s := &server{table: newTable(c, -1), stats: newStats(), logf: func(string, ...any) {}}
	var replies []([]byte)
	send := func(reply []byte) error {
		replies = append(replies, reply)
		return nil
	}
	s.handle(getattr(fh(8, 1)), send)
	s.handle(getattr(fh(8, 1)), send)                      // the same again: still served
	s.handle(callHeader(xid(), progNFS, 3, 19, nil), send) // no record of FSSTAT
	s.handle(replyHeader(1, nil), send)                    // the client's answer to a callback
	s.handle([]byte("not an RPC message"), send)           // garbage
	if len(replies) != 3 {
		t.Fatalf("%d replies sent, want 3", len(replies))
	}
	var out strings.Builder
	s.stats.write(&out)
	want := "client_replies=1\nexact=2\nmiss=1\nunparsed=1\ncalls=3\nprogram=100003 version=3 proc=1 exact=2\nprogram=100003 version=3 proc=19 miss=1\n"
	if out.String() != want {
		t.Fatalf("stats:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestStatsAfter(t *testing.T) {
	s := newStats()
	s.add(procID{1, 1, 1}, matchObject, true)
	s.add(procID{1, 1, 1}, matchExact, false)
	s.add(procID{2, 1, 1}, matchNone, true)
	var out strings.Builder
	s.write(&out)
	want := "exact=1\nmiss=1\nobject_after=1\ncalls=3\nprogram=1 version=1 proc=1 exact=1 object=1\nprogram=2 version=1 proc=1 miss=1\n"
	if out.String() != want {
		t.Fatalf("stats:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestRegistration(t *testing.T) {
	// a capture with one lookup in it, GETPORT for mountd, and nothing else
	mapping := join(u32(0), u32(1), u32(3), opaque(fh(4, 0x11)), u32(1), u32(2), u32(58477))
	c := recorded(rec{"mount", callHeader(7, progPortmap, 2, 3, []byte{0, 0, 0, 1}), replyHeader(7, mapping)})
	tests := []struct {
		description string
		vers        uint32
		proc        uint32
		wantBody    string
		wantStats   string
	}{
		{"the NULL procedure", 4, 0, "", "registrations=1\ncalls=0\n"},
		{"SET", 2, 1, "\x00\x00\x00\x01", "registrations=1\ncalls=0\n"},
		{"UNSET", 4, 2, "\x00\x00\x00\x01", "registrations=1\ncalls=0\n"},
		{"a lookup still comes from the capture", 2, 3, string(mapping), "exact=1\ncalls=1\nprogram=100000 version=2 proc=3 exact=1\n"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			s := &server{table: newTable(c, -1), stats: newStats(), logf: func(string, ...any) {}}
			var got []byte
			s.handle(callHeader(9, progPortmap, tc.vers, tc.proc, []byte{0, 0, 0, 1}), func(b []byte) error {
				got = b
				return nil
			})
			want := join(u32(9), u32(1), u32(0), u32(0), u32(0), u32(0), []byte(tc.wantBody))
			if !bytes.Equal(got, want) {
				t.Fatalf("reply %x, want %x", got, want)
			}
			var st bytes.Buffer
			s.stats.write(&st)
			if st.String() != tc.wantStats {
				t.Fatalf("stats:\n%s\nwant:\n%s", st.String(), tc.wantStats)
			}
		})
	}
}

func TestClearReply(t *testing.T) {
	results := join(u32(0), []byte("results"))
	plain := string(join(u32(0), u32(1), u32(0), u32(0), u32(0), u32(0), results))
	tests := []struct {
		description string
		wrapped     string
		reply       func(x uint32) []byte
		expected    string
	}{
		{"an integrity reply", wrappedIntegrity, func(x uint32) []byte { return gssReply(x, gssSvcIntegrity, 7, results) }, plain},
		{"an integrity reply with a long verifier", wrappedIntegrity, func(x uint32) []byte {
			// a verifier of 30 bytes, padded to 32 as XDR pads an opaque
			return join(u32(x), u32(1), u32(0), u32(rpcGSS), u32(30), fh(32, 0x66), u32(0), u32(uint32(4+len(results))), u32(3), results, opaque(fh(20, 0x5c)))
		}, plain},
		{"a sealed reply", wrappedPrivacy, func(x uint32) []byte { return gssReply(x, gssSvcPrivacy, 8, results) }, ""},
		{"an integrity reply refused by the acceptor", wrappedIntegrity, func(x uint32) []byte {
			return join(u32(x), u32(1), u32(0), u32(rpcGSS), u32(4), u32(1), u32(0))
		}, ""},
		{"a truncated integrity reply", wrappedIntegrity, func(x uint32) []byte { return gssReply(x, gssSvcIntegrity, 9, results)[:40] }, ""},
		{"a record of a call made without the service", "", func(x uint32) []byte { return gssReply(x, gssSvcIntegrity, 9, results) }, ""},
	}
	for i, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			got, ok := clearReply(tc.reply(uint32(i)), tc.wrapped)
			if tc.expected == "" {
				if ok {
					t.Fatalf("accepted %x", got)
				}
				return
			}
			want := join(u32(uint32(i)), []byte(tc.expected[4:]))
			if !ok || string(got) != string(want) {
				t.Fatalf("got %x, %v; want %x", got, ok, want)
			}
		})
	}
}

func TestServeIntegrityRecord(t *testing.T) {
	// the capture's client protected its call with the integrity service; the
	// replayed client calls without it, and is served the clear results
	payload := []byte("the arguments")
	results := []byte("the results")
	c := recorded(rec{"mount", gssCall(1, 1, gssSvcIntegrity, 7, payload), gssReply(1, gssSvcIntegrity, 7, results)})
	s := &server{table: newTable(c, -1), stats: newStats(), logf: func(string, ...any) {}}
	var got []byte
	s.handle(callHeader(2, progNFS, 3, 1, payload), func(b []byte) error {
		got = b
		return nil
	})
	want := join(u32(2), u32(1), u32(0), u32(0), u32(0), u32(0), results)
	if !bytes.Equal(got, want) {
		t.Fatalf("reply %x, want %x", got, want)
	}
	var st bytes.Buffer
	s.stats.write(&st)
	if st.String() != "exact=1\ncalls=1\nprogram=100003 version=3 proc=1 exact=1\n" {
		t.Fatalf("stats:\n%s", st.String())
	}
}

func TestServeIntegrityCompoundSequenceNumber(t *testing.T) {
	// the recorded reply carried the recorded request's sequence number; the
	// replayed client's own replaces it, behind the framing too
	handle := fh(32, 0xaa)
	compoundRes := compoundReply("tag", 7, 0)[24:]
	// RPCSEC_GSS integrity framing around the compound's results
	wrapped := join(u32(1), u32(1), u32(0), u32(rpcGSS), u32(28), fh(28, 0x66), u32(0), u32(uint32(4+len(compoundRes))), u32(1), compoundRes, opaque(fh(20, 0x5c)))
	c := recorded(rec{"mount", gssCallVersion(1, 4, 1, gssSvcIntegrity, 1, compound(7, 5, handle)), wrapped})
	s := &server{table: newTable(c, -1), stats: newStats(), logf: func(string, ...any) {}}
	var got []byte
	s.handle(callHeader(9, progNFS, 4, 1, compound(42, 5, handle)), func(b []byte) error {
		got = b
		return nil
	})
	// results: status, tag, number of results, SEQUENCE: opcode, status,
	// session id, sequence number
	off := 24 + 4 + 4 + pad4(4) + 4 + 24
	if len(got) != 24+len(compoundRes) {
		t.Fatalf("reply of %d bytes, want %d: %x", len(got), 24+len(compoundRes), got)
	}
	if !bytes.Equal(got[:4], u32(9)) {
		t.Fatalf("xid %x, want 9", got[:4])
	}
	if !bytes.Equal(got[off:off+4], u32(42)) || !bytes.Equal(got[24:off], compoundRes[:off-24]) || !bytes.Equal(got[off+4:], compoundRes[off-20:]) {
		t.Fatalf("sequence number %x at %d, want 42, or the reply differs elsewhere from the record: %x", got[off:off+4], off, got)
	}
	if bytes.Equal(compoundRes[off-24:off-20], u32(42)) {
		t.Fatalf("the fixture's recorded sequence number is not 7")
	}
}
