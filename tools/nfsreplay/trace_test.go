package main

import (
	"strings"
	"testing"
)

// TestTrace: the server's record of each call (-trace) holds the call and
// the reply it got -- the arguments in full, and the reply's length and
// first words -- for triage; a client's reply and an unparsable message
// are not calls and leave no line.
func TestTrace(t *testing.T) {
	c := recorded(rec{"mount", getattr(fh(8, 1)), nfsReply(0, []byte("ok")...)})
	var out strings.Builder
	s := &server{table: newTable(c, -1), stats: newStats(), logf: func(string, ...any) {}, trace: newTrace(&out)}
	send := func([]byte) error { return nil }
	rows := []struct {
		description string
		msg         []byte
		// want: the line's level and arguments, empty for no line
		want string
	}{
		{"an answered call", getattr(fh(8, 1)), "level=exact args=0000000801010101"},
		{"a call without a record", callHeader(0x1234, progNFS, 3, 19, nil), "level=miss args= "},
		{"the client's reply to a callback", replyHeader(1, nil), ""},
		{"not an RPC message", []byte("not an RPC message"), ""},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			out.Reset()
			s.handle(row.msg, send)
			line := strings.TrimSuffix(out.String(), "\n")
			if row.want == "" {
				if line != "" {
					t.Fatalf("a line was written: %s", line)
				}
				return
			}
			if line == "" {
				t.Fatal("no line was written")
			}
			for _, field := range []string{"prog=", "vers=", "proc=", row.want, " reply=", " bytes, head="} {
				if !strings.Contains(line, field) {
					t.Fatalf("line lacks %q: %s", field, line)
				}
			}
		})
	}
}

// TestTraceHoldsTheReplyHead: a reply longer than the trace's head is
// recorded by its length and its head, never by all of its data.
func TestTraceHoldsTheReplyHead(t *testing.T) {
	req, err := parseRPC(callHeader(0x5678, progNFS, 3, 6, opaque(fh(8, 1))))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	newTrace(&out).write(req, make([]byte, traceHead+4096), matchContent)
	line := strings.TrimSuffix(out.String(), "\n")
	if want := "reply=4232 bytes, head="; !strings.Contains(line, want) {
		t.Fatalf("line lacks %q: %s", want, line)
	}
	if n := len(line) - strings.Index(line, "head=") - len("head="); n != 2*traceHead {
		t.Fatalf("the head holds %d bytes, want %d: %s", n/2, traceHead, line[:60])
	}
}
