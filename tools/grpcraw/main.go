// grpcraw sends hostile HTTP/2 transport shapes at a gRPC listener — raw
// frames over TCP, no gRPC client (docs/redteam-plan.md row rt-8-4, task
// 7.4: "bad HTTP/2 frames, oversized headers").
//
// Every shape runs on its OWN connection (the server GOAWAYs or closes on
// the first protocol error, so one connection per shape keeps the battery
// honest), waits -wait for the server's answer, and prints one line:
//
//	GRPCRAW shape=<name> outcome=<class> [detail=...]
//
// outcome classes: GOAWAY(code), RST(code), CLOSED-MID-WRITE (the server
// refused the rest of the bytes), CLOSE (the connection was closed),
// SILENT (nothing before the deadline — a bounded non-answer, recorded,
// not judged here). Exit 0 when every shape got a terminal outcome (any of
// the classes — the daemon's health is the scenario's question, this tool
// measures the transport's answers), 1 when a shape could not even run
// (dial failure).
//
// Shapes:
//
//	preface-garbage  random bytes where the client preface belongs
//	preface-flip     the preface with its last byte flipped
//	preface-partial  the preface minus its terminator, then nothing
//	path-huge        HEADERS whose :path is -size bytes (HEADERS+CONTINUATION)
//	auth-huge        HEADERS with a -size-byte authorization credential
//	headers-many     -count headers of 60 bytes each
//	data-stream0     a DATA frame on stream 0 (the reserved stream)
//	unknown-type     an undefined frame type (0x42)
//	settings-badlen  SETTINGS with a payload no multiple of 6
//	ping-badlen      PING with 9 payload bytes (the spec fixes 8)
//	rst-badlen       RST_STREAM with 8 payload bytes (the spec fixes 4)
//	frame-toobig     a frame header claiming 20 000 bytes (over the 16 384 max)
//	cont-alone       CONTINUATION without a preceding HEADERS
//	hpack-bad        a HEADERS block of an undefined HPACK index
//	headers-stream0  HEADERS on stream 0 (the reserved stream)
package main

import (
	"context"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/net/http2/hpack"
)

// prefaceCst is the HTTP/2 client connection preface.
const prefaceCst = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"

// http2Error names an HTTP/2 error code (RFC 7540 §7).
func http2Error(code uint32) string {
	names := map[uint32]string{
		0: "NO_ERROR", 1: "PROTOCOL_ERROR", 2: "INTERNAL_ERROR", 3: "FLOW_CONTROL_ERROR",
		4: "SETTINGS_TIMEOUT", 5: "STREAM_CLOSED", 6: "FRAME_SIZE_ERROR", 7: "REFUSED_STREAM",
		8: "CANCEL", 9: "COMPRESSION_ERROR", 10: "CONNECT_ERROR", 11: "ENHANCE_YOUR_CALM",
		12: "INADEQUATE_SECURITY", 13: "HTTP_1_1_REQUIRED",
	}
	if n, ok := names[code]; ok {
		return n
	}
	return fmt.Sprintf("code(%d)", code)
}

// frame builds one HTTP/2 frame: header + payload.
func frame(typ byte, flags byte, streamID uint32, payload []byte) []byte {
	out := make([]byte, 9, 9+len(payload))
	out[0] = byte(len(payload) >> 16)
	out[1] = byte(len(payload) >> 8)
	out[2] = byte(len(payload))
	out[3] = typ
	out[4] = flags
	binary.BigEndian.PutUint32(out[5:], streamID)
	return append(out, payload...)
}

// hpackLen is a string literal's length: the Huffman flag (0) and a
// 7-bit-prefix integer (RFC 7541 §5.2).
func hpackLen(n int) []byte {
	if n < 127 {
		return []byte{byte(n)}
	}
	out := []byte{0x7f}
	n -= 127
	for n >= 128 {
		out = append(out, byte(n%128+128))
		n /= 128
	}
	return append(out, byte(n))
}

// hpackLiteral builds one literal-without-indexing header field (0x00, no
// Huffman): a 0x00 marker byte, the name and its length, the value and its
// length — the form that needs no dynamic table state.
func hpackLiteral(name, value string) []byte {
	out := []byte{0x00} // literal without indexing, NEW name (index 0)
	out = append(out, hpackLen(len(name))...)
	out = append(out, name...)
	out = append(out, hpackLen(len(value))...)
	return append(out, value...)
}

// headersBlock builds a valid HEADERS payload for a gRPC request: the
// pseudo-headers the real grpc-go client sends (captured through a logging
// proxy: method, scheme, path, authority, content-type, te) plus whatever
// the shape adds.
func headersBlock(path, authorization, authority string, extraHeaders []byte) []byte {
	block := hpackLiteral(":method", "POST")
	block = append(block, hpackLiteral(":scheme", "http")...)
	block = append(block, hpackLiteral(":path", path)...)
	block = append(block, hpackLiteral(":authority", authority)...)
	block = append(block, hpackLiteral("content-type", "application/grpc")...)
	block = append(block, hpackLiteral("te", "trailers")...)
	if authorization != "" {
		block = append(block, hpackLiteral("authorization", authorization)...)
	}
	return append(block, extraHeaders...)
}

// settingsAck is an empty SETTINGS frame (the preface's required opener).
func settingsEmpty() []byte { return frame(0x04, 0, 0, nil) }

// chunked splits a HEADERS block into a HEADERS frame plus CONTINUATION
// frames at the 16 384-byte frame maximum, END_HEADERS on the last.
func chunked(block []byte, streamID uint32) []byte {
	const maxFrame = 16384
	if len(block) <= maxFrame {
		return frame(0x01, 0x04, streamID, block) // END_HEADERS
	}
	out := frame(0x01, 0, streamID, block[:maxFrame])
	for rest := block[maxFrame:]; len(rest) > 0; {
		n := min(len(rest), maxFrame)
		var flags byte
		if n == len(rest) {
			flags = 0x04 // END_HEADERS on the final CONTINUATION
		}
		out = append(out, frame(0x09, flags, streamID, rest[:n])...)
		rest = rest[n:]
	}
	return out
}

// outcome is what the server answered within the wait.
type outcome struct {
	class  string
	detail string
}

// readOutcome reads frames until one that speaks (GOAWAY, RST_STREAM,
// gRPC trailers, a non-200 :status), the connection closes, or the deadline
// passes. HEADERS and CONTINUATION payloads are accumulated until
// END_HEADERS before decoding — an answer can span frames (grpc-go echoes
// an unknown :path back in grpc-message, which can dwarf one frame).
func readOutcome(conn net.Conn, wait time.Duration) outcome {
	dec := hpack.NewDecoder(4096, func(f hpack.HeaderField) {})
	buf := make([]byte, 9)
	if err := conn.SetReadDeadline(time.Now().Add(wait)); err != nil {
		return outcome{class: "ERR", detail: err.Error()}
	}
	var block []byte // HEADERS + CONTINUATION payload, decoded on END_HEADERS
	for {
		if _, err := io.ReadFull(conn, buf); err != nil {
			var nerr net.Error
			if errors.As(err, &nerr) && nerr.Timeout() {
				return outcome{class: "SILENT"}
			}
			return outcome{class: "CLOSE", detail: err.Error()}
		}
		length := int(buf[0])<<16 | int(buf[1])<<8 | int(buf[2])
		typ := buf[3]
		flags := buf[4]
		streamID := binary.BigEndian.Uint32(buf[5:]) & 0x7fffffff
		payload := make([]byte, length)
		if length > 0 {
			if _, err := io.ReadFull(conn, payload); err != nil {
				return outcome{class: "CLOSE", detail: err.Error()}
			}
		}
		switch typ {
		case 0x07: // GOAWAY
			if len(payload) >= 8 {
				code := binary.BigEndian.Uint32(payload[4:8])
				return outcome{class: "GOAWAY", detail: http2Error(code)}
			}
			return outcome{class: "GOAWAY", detail: "short"}
		case 0x03: // RST_STREAM
			if len(payload) >= 4 {
				return outcome{class: "RST", detail: http2Error(binary.BigEndian.Uint32(payload))}
			}
			return outcome{class: "RST", detail: "short"}
		case 0x01, 0x09: // HEADERS / CONTINUATION
			block = append(block, payload...)
			if flags&0x04 == 0 { // not END_HEADERS: the block continues
				continue
			}
			// The answer may be gRPC trailers (grpc-status on END_STREAM) or
			// the response headers; only a status speaks.
			fields, err := dec.DecodeFull(block)
			block = block[:0]
			if err != nil {
				return outcome{class: "HPACK-ERR", detail: err.Error()}
			}
			if flags&0x01 != 0 { // END_STREAM: trailers
				status, message := "", ""
				for _, f := range fields {
					switch f.Name {
					case "grpc-status":
						status = f.Value
					case "grpc-message":
						message = f.Value
					}
				}
				if status != "" {
					return outcome{class: "STATUS", detail: status + " " + message}
				}
				return outcome{class: "TRAILERS", detail: fmt.Sprintf("stream=%d", streamID)}
			}
			// Response headers: a non-200 :status is an HTTP-level refusal
			// (e.g. 431 oversized); 200 means keep reading for trailers.
			for _, f := range fields {
				if f.Name == ":status" && f.Value != "200" {
					return outcome{class: "HTTP", detail: f.Value}
				}
			}
		}
		// SETTINGS (the opening dance, with or without the ACK flag),
		// WINDOW_UPDATE and PING are the connection's routine traffic, never
		// the answer to a protocol violation: keep reading under the same
		// deadline until the server speaks (GOAWAY, RST_STREAM) or the
		// connection ends.
	}
}

// shape is one hostile transport shape: bytes to send after connecting.
type shape struct {
	name string
	send func(cfg runCfg) []byte
}

// runCfg carries the -size/-count/-token knobs to the shapes that use
// them.
type runCfg struct {
	size, count int
	auth        string
	authority   string
}

// grpcMessage frames payload as one gRPC message (the 5-byte prefix: the
// compressed flag and the big-endian length).
func grpcMessage(payload []byte) []byte {
	out := make([]byte, 5, 5+len(payload))
	binary.BigEndian.PutUint32(out[1:], uint32(len(payload)))
	return append(out, payload...)
}

// dataFrames carries one gRPC message in DATA frames of at most 16 384
// bytes, END_STREAM on the last — the frame budget a real client honors
// (a whole-message DATA frame would itself be a frame-size violation,
// which frame-toobig covers on purpose).
func dataFrames(msg []byte, streamID uint32) []byte {
	const maxFrame = 16384
	var out []byte
	for len(msg) > 0 {
		n := min(len(msg), maxFrame)
		var flags byte
		if n == len(msg) {
			flags = 0x01 // END_STREAM on the final DATA frame
		}
		out = append(out, frame(0x00, flags, streamID, msg[:n])...)
		msg = msg[n:]
	}
	return out
}

// shapes is the battery. size/count come from -size/-count; authorization
// rides the proto shapes (the transport shapes never reach auth).
func shapes() []shape {
	return []shape{
		{"preface-garbage", func(_ runCfg) []byte {
			b := make([]byte, 64)
			rand.New(rand.NewSource(1)).Read(b) //nolint:gosec // deterministic hostile bytes
			return b
		}},
		{"preface-flip", func(_ runCfg) []byte {
			b := []byte(prefaceCst)
			b[len(b)-1] ^= 0x01
			return b
		}},
		{"preface-partial", func(_ runCfg) []byte {
			return []byte(prefaceCst[:len(prefaceCst)-4])
		}},
		{"path-huge", func(c runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			path := "/" + strings.Repeat("p", max(c.size-1, 0))
			return append(out, chunked(headersBlock(path, "", c.authority, nil), 1)...)
		}},
		{"auth-huge", func(c runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			auth := hpackLiteral("authorization", "Bearer "+strings.Repeat("t", max(c.size-7, 0)))
			return append(out, chunked(headersBlock("/xtcp_flat_record.v1.XTCPFlatRecordService/PollFlatRecords", "", c.authority, auth), 1)...)
		}},
		{"headers-many", func(c runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			var extra []byte
			for i := 0; i < c.count; i++ {
				extra = append(extra, hpackLiteral(fmt.Sprintf("x-flood-%d", i), strings.Repeat("v", 50))...)
			}
			return append(out, chunked(headersBlock("/xtcp_flat_record.v1.XTCPFlatRecordService/PollFlatRecords", "", c.authority, extra), 1)...)
		}},
		{"data-stream0", func(_ runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			return append(out, frame(0x00, 0, 0, []byte("reserved"))...)
		}},
		{"unknown-type", func(_ runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			return append(out, frame(0x42, 0, 0, []byte("undefined"))...)
		}},
		{"settings-badlen", func(_ runCfg) []byte {
			out := []byte(prefaceCst)
			return append(out, frame(0x04, 0, 0, []byte("1234"))...)
		}},
		{"ping-badlen", func(_ runCfg) []byte {
			out := []byte(prefaceCst)
			return append(out, frame(0x06, 0, 0, []byte("123456789"))...)
		}},
		{"rst-badlen", func(_ runCfg) []byte {
			out := []byte(prefaceCst)
			return append(out, frame(0x03, 0, 1, []byte("12345678"))...)
		}},
		{"frame-toobig", func(_ runCfg) []byte {
			out := []byte(prefaceCst)
			return append(out, frame(0x00, 0, 1, make([]byte, 20000))...)
		}},
		{"cont-alone", func(_ runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			return append(out, frame(0x09, 0x04, 1, hpackLiteral(":method", "GET"))...)
		}},
		{"hpack-bad", func(_ runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			return append(out, frame(0x01, 0x04, 1, bytes(0xff, 16))...)
		}},
		{"headers-stream0", func(_ runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			return append(out, frame(0x01, 0x04, 0, hpackLiteral(":method", "GET"))...)
		}},
		// The malformed-proto shapes: a REAL gRPC request (valid HEADERS,
		// valid framing) whose message bytes are not protobuf.
		{"proto-garbage", func(c runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			out = append(out, chunked(headersBlock("/xtcp_flat_record.v1.XTCPFlatRecordService/PollFlatRecords", c.auth, c.authority, nil), 1)...)
			payload := make([]byte, c.size)
			rand.New(rand.NewSource(2)).Read(payload) //nolint:gosec // deterministic hostile bytes
			return append(out, dataFrames(grpcMessage(payload), 1)...)
		}},
		{"proto-ff", func(c runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			out = append(out, chunked(headersBlock("/xtcp_flat_record.v1.XTCPFlatRecordService/PollFlatRecords", c.auth, c.authority, nil), 1)...)
			return append(out, dataFrames(grpcMessage(bytes(0xff, c.size)), 1)...)
		}},
		{"proto-truncated", func(c runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			out = append(out, chunked(headersBlock("/xtcp_flat_record.v1.XTCPFlatRecordService/PollFlatRecords", c.auth, c.authority, nil), 1)...)
			// The prefix claims -size bytes; the DATA frame carries 10 and
			// ends the stream — the server reads a message that never
			// completes.
			msg := make([]byte, 5, 15)
			binary.BigEndian.PutUint32(msg[1:], uint32(c.size))
			msg = append(msg, bytes(0x61, 10)...)
			return append(out, frame(0x00, 0x01, 1, msg)...)
		}},
		// The control: a real, valid RPC (an empty health check) — the
		// transport must still answer it with grpc-status 0.
		{"proto-health", func(c runCfg) []byte {
			out := []byte(prefaceCst)
			out = append(out, settingsEmpty()...)
			out = append(out, chunked(headersBlock("/grpc.health.v1.Health/Check", c.auth, c.authority, nil), 1)...)
			return append(out, frame(0x00, 0x01, 1, grpcMessage(nil))...)
		}},
	}
}

// bytes builds n copies of b (a tiny helper the shapes read with.
func bytes(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}

// run performs one shape against one address, printing its line. Returns
// false only when the shape could not run at all.
func run(address, name string, cfg runCfg, wait time.Duration) bool {
	var send []byte
	found := false
	for _, s := range shapes() {
		if s.name == name {
			send = s.send(cfg)
			found = true
			break
		}
	}
	if !found {
		fmt.Printf("GRPCRAW shape=%s outcome=UNKNOWN-NAME\n", name)
		return false
	}
	// noctx: a Dialer with Timeout, not net.DialTimeout.
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(context.Background(), "tcp", address)
	if err != nil {
		fmt.Printf("GRPCRAW shape=%s outcome=DIAL-ERR detail=%v\n", name, err)
		return false
	}
	defer conn.Close() //nolint:errcheck // probe teardown
	if err := conn.SetDeadline(time.Now().Add(wait)); err != nil {
		fmt.Printf("GRPCRAW shape=%s outcome=DEADLINE-ERR detail=%v\n", name, err)
		return false
	}
	if _, err := conn.Write(send); err != nil {
		// A write error is the server refusing the rest of the bytes (the
		// oversized-header shapes: the connection dies mid-write). Capture
		// what it sent before closing — the GOAWAY is the answer.
		o := readOutcome(conn, wait)
		if o.class == "SILENT" || o.class == "CLOSE" {
			fmt.Printf("GRPCRAW shape=%s outcome=CLOSED-MID-WRITE detail=%v\n", name, err)
			return true
		}
		fmt.Printf("GRPCRAW shape=%s outcome=%s detail=%s (mid-write: %v)\n", name, o.class, o.detail, err)
		return true
	}
	o := readOutcome(conn, wait)
	if o.detail == "" {
		fmt.Printf("GRPCRAW shape=%s outcome=%s\n", name, o.class)
	} else {
		fmt.Printf("GRPCRAW shape=%s outcome=%s detail=%s\n", name, o.class, o.detail)
	}
	return true
}

func main() {
	target := flag.String("target", "", "host:port to dial (required)")
	mode := flag.String("mode", "all", "one shape name, or all")
	size := flag.Int("size", 1<<20, "the huge-header byte count (path-huge, auth-huge) and the garbage-message size (proto-*)")
	count := flag.Int("count", 1000, "the many-headers count (headers-many)")
	wait := flag.Duration("wait", 5*time.Second, "per-shape answer window")
	token := flag.String("token", "", "the raw listener token (the proto shapes authenticate; the transport shapes never reach auth)")
	flag.Parse()
	if *target == "" {
		fmt.Fprintln(os.Stderr, "grpcraw: -target is required")
		os.Exit(2)
	}
	cfg := runCfg{size: *size, count: *count, auth: "Bearer " + *token, authority: *target}
	names := strings.Split(*mode, ",")
	if *mode == "all" {
		names = names[:0]
		for _, s := range shapes() {
			names = append(names, s.name)
		}
	}
	exit := 0
	for _, name := range names {
		if !run(*target, name, cfg, *wait) {
			exit = 1
		}
	}
	os.Exit(exit)
}
