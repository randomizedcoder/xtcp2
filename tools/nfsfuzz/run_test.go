package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/tools/nfsmutate"
	"github.com/randomizedcoder/xtcp2/tools/nfsrpc"
)

const testTimeout = time.Second

func TestClassify(t *testing.T) {
	accepted := func(rest string) nfsrpc.Reply {
		r, err := nfsrpc.ParseReply(hx("0a0b0c0d 00000001 00000000 00000000 00000000 " + rest))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	deniedReply, err := nfsrpc.ParseReply(hx("0a0b0c0d 00000001 00000001 00000001 00000001"))
	if err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		description string
		reply       nfsrpc.Reply
		err         error
		expected    class
		wantStatus  uint32
	}{
		{"the procedure ran", accepted("00000000 00000000"), nil, okNFS, 0},
		{"boundary: NULL's reply, with no results", accepted("00000000"), nil, okNFS, 0},
		{"corner: results shorter than a status", accepted("00000000 000001"), nil, okNFS, 0},
		{"the procedure answered with a status", accepted("00000000 00002711"), nil, errorNFS, 10001},
		{"the arguments were garbage", accepted("00000004"), nil, garbage, 0},
		{"the procedure is not the server's", accepted("00000003"), nil, unavailable, 0},
		{"the credential was refused", deniedReply, nil, denied, 0},
		{"negative: a reply that does not parse", nfsrpc.Reply{}, nfsrpc.ErrMessage, malformed, 0},
		{"negative: a reply to another call", nfsrpc.Reply{}, nfsrpc.ErrMessage, malformed, 0},
		{"negative: silence", nfsrpc.Reply{}, nfsrpc.ErrNoReply, dropped, 0},
		{"negative: the connection closed before a reply", nfsrpc.Reply{}, io.EOF, dropped, 0},
		{"negative: a wrapped connection close", nfsrpc.Reply{}, fmt.Errorf("read: %w", io.EOF), dropped, 0},
		{"negative: the connection was reset", nfsrpc.Reply{}, syscall.ECONNRESET, dropped, 0},
		{"negative: the connection closed during the write", nfsrpc.Reply{}, syscall.EPIPE, dropped, 0},
		{"negative: a reply record was truncated", nfsrpc.Reply{}, io.ErrUnexpectedEOF, malformed, 0},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			gotClass, gotStatus := classify(row.reply, row.err)
			if gotClass != row.expected || gotStatus != row.wantStatus {
				t.Errorf("classify = (%v, %d), want (%v, %d)", gotClass, gotStatus, row.expected, row.wantStatus)
			}
		})
	}
}

func TestStats(t *testing.T) {
	rows := []struct {
		description string
		add         func(st *stats)
		expected    string
	}{
		{
			"counts, statuses, mutations and rows are written as they were added",
			func(st *stats) {
				st.add(okNFS, 0, "one")
				st.add(errorNFS, 10001, "two")
				st.add(errorNFS, 10001, "three")
				st.add(errorNFS, 2, "")
				st.byOp[nfsmutate.OpSwap] = 2
			},
			"class counts: ok=1 error=3 garbage=0 unavailable=0 denied=0 malformed=0 dropped=0\n" +
				"status 2: 1\nstatus 10001: 2\nmutation byte-swap  2\n" +
				"requests:\nok          one\nerror       two\nerror       three\n",
		},
		{
			"boundary: nothing added writes the zero counts",
			func(st *stats) {},
			"class counts: ok=0 error=0 garbage=0 unavailable=0 denied=0 malformed=0 dropped=0\n",
		},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			st := newStats()
			row.add(st)
			file := t.TempDir() + "/stats.txt"
			if err := st.write(file); err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != row.expected {
				t.Errorf("file =\n%s\nwant\n%s", b, row.expected)
			}
		})
	}
	t.Run("corner: a class outside the table prints its number", func(t *testing.T) {
		if class(9).String() != "class(9)" || class(-1).String() != "class(-1)" {
			t.Errorf("class(9) = %s, class(-1) = %s", class(9), class(-1))
		}
	})
}

func TestShapes(t *testing.T) {
	byName := map[string]shape{}
	for _, sh := range shapes {
		byName[sh.name] = sh
		t.Run(sh.name+" survives the wire", func(t *testing.T) {
			xid, back, err := nfsrpc.ParseCall(nfsrpc.MarshalWire(7, sh.call))
			if err != nil {
				t.Fatal(err)
			}
			if xid != 7 || back.Program != progNFS || back.Version != sh.call.Version || back.Proc != sh.call.Proc ||
				back.Flavor != nfsrpc.AuthSys || !bytes.Equal(back.Args, sh.call.Args) {
				t.Errorf("the shape does not survive the wire: %+v", back)
			}
		})
	}
	rows := []struct {
		shape   string
		version uint32
		proc    uint32
		args    string
	}{
		{"v3-null", 3, 0, ""},
		{"v3-getattr-short-handle", 3, 1, "00000004 11111111"},
		{"v3-getattr-no-args", 3, 1, ""},
		{"v3-getattr-handle-past-end", 3, 1, "00000040 1111111111111111"},
		{"v3-lookup-name-past-end", 3, 3,
			"00000040 " + strings.Repeat("11", 64) + " 00000020 2222222222222222"},
		{"v3-proc-unknown", 3, 255, ""},
		{"v3-version-unknown", 99, 0, ""},
		{"v4-null", 4, 0, ""},
		{"v4-compound-empty", 4, 1, "00000000 00000001 00000000"},
		{"v4-compound-op-unknown", 4, 1, "00000000 00000001 00000001 ffffffff"},
		{"v4-compound-ops-past-end", 4, 1,
			"00000000 00000001 00000005 00000016 00000010 " + strings.Repeat("33", 16)},
		{"v4-compound-without-sequence", 4, 1,
			"00000000 00000001 00000002 00000016 00000010 " + strings.Repeat("33", 16) + " 00000009 00000000"},
		{"v4-compound-minor-version-unknown", 4, 1,
			"00000000 00000009 00000001 00000016 00000010 " + strings.Repeat("33", 16)},
	}
	for _, row := range rows {
		t.Run("wire of "+row.shape, func(t *testing.T) {
			s, ok := byName[row.shape]
			if !ok {
				t.Fatalf("no shape named %s", row.shape)
			}
			if s.call.Version != row.version || s.call.Proc != row.proc || !bytes.Equal(s.call.Args, hx(row.args)) {
				t.Errorf("shape = v%d proc %d args %x, want v%d proc %d args %x",
					s.call.Version, s.call.Proc, s.call.Args, row.version, row.proc, hx(row.args))
			}
		})
	}
	// a status belongs to an error alone, and every shape carries the
	// kernel's answer as its reference
	t.Run("each shape asks for the kernel's answer", func(t *testing.T) {
		if byName["v3-null"].want != okNFS || byName["v4-null"].want != okNFS {
			t.Error("a NULL's answer is ok")
		}
		if byName["v3-proc-unknown"].want != unavailable || byName["v3-version-unknown"].want != unavailable {
			t.Error("an unknown procedure or version is answered by the RPC layer")
		}
		for _, sh := range shapes {
			if (sh.want == errorNFS) != (sh.wantStatus != 0) {
				t.Errorf("%s: class %s with status %d", sh.name, sh.want, sh.wantStatus)
			}
		}
	})
}

// TestSendAgainstFakeNfsd runs the sender against a server that answers as
// nfsd does for each class, and checks what the sender reports.
func TestSendAgainstFakeNfsd(t *testing.T) {
	accepted := func(rest string) func([]byte) []byte {
		return func(req []byte) []byte {
			return append(append([]byte{}, req[:4]...), hx("00000001 00000000 00000000 00000000 "+rest)...)
		}
	}
	rows := []struct {
		description string
		reply       func(req []byte) []byte
		silent      bool
		expected    class
		wantStatus  uint32
	}{
		{"the procedure ran", accepted("00000000 00000000"), false, okNFS, 0},
		{"the procedure answered NFS3ERR_BADHANDLE", accepted("00000000 00002711"), false, errorNFS, 10001},
		{"the arguments were garbage", accepted("00000004"), false, garbage, 0},
		{"the procedure is not the server's", accepted("00000003"), false, unavailable, 0},
		{"the credential was refused", func(req []byte) []byte {
			return append(append([]byte{}, req[:4]...), hx("00000001 00000001 00000001 00000001")...)
		}, false, denied, 0},
		{"negative: a reply that does not parse", func(req []byte) []byte {
			return append(append([]byte{}, req[:4]...), hx("00000001 00000007 00000000")...)
		}, false, malformed, 0},
		{"negative: the connection closes without a reply", nil, false, dropped, 0},
		{"negative: the server stays silent", nil, true, dropped, 0},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			s := &sender{client: &nfsrpc.Client{Network: "tcp", Addr: fakeNfsd(t, row.reply, row.silent), Timeout: 200 * time.Millisecond}}
			cl, status := s.send(context.Background(), shapes[0].call)
			if cl != row.expected || status != row.wantStatus {
				t.Errorf("send = (%v, %d), want (%v, %d)", cl, status, row.expected, row.wantStatus)
			}
		})
	}
}

// fakeNfsd answers each connection as nfsd would for one request: it
// reads one record, and answers it as REPLY says, closes without
// answering when REPLY is nil, or holds the connection open silently when
// SILENT.
func fakeNfsd(t *testing.T, reply func(req []byte) []byte, silent bool) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	})
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go serveOne(conn, reply, silent)
		}
	}()
	return l.Addr().String()
}

func serveOne(conn net.Conn, reply func(req []byte) []byte, silent bool) {
	defer func() {
		if cerr := conn.Close(); cerr != nil {
			return
		}
	}()
	var header [4]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return
	}
	req := make([]byte, binary.BigEndian.Uint32(header[:])&^uint32(1<<31))
	if _, err := io.ReadFull(conn, req); err != nil {
		return
	}
	if silent {
		_, _ = io.Copy(io.Discard, conn)
		return
	}
	if reply == nil {
		return
	}
	out := reply(req)
	var h [4]byte
	binary.BigEndian.PutUint32(h[:], uint32(1<<31)|uint32(len(out)))
	if _, err := conn.Write(append(h[:], out...)); err != nil {
		return
	}
}

// TestRunShapes checks the shapes' contract without a kernel: a fake nfsd
// that answers every shape with its wanted class passes, and one that
// answers everything as ok fails, naming the first shape that is not ok.
func TestRunShapes(t *testing.T) {
	ctx := context.Background()
	t.Run("every shape answered as it is known for passes", func(t *testing.T) {
		addr := fakeNfsd(t, func(req []byte) []byte {
			_, c, err := nfsrpc.ParseCall(req)
			if err != nil {
				return nil
			}
			cl, status := wantOf(c)
			return answerAs(cl, status)(req)
		}, false)
		st := newStats()
		if err := runShapes(ctx, &sender{client: client(addr)}, st); err != nil {
			t.Fatal(err)
		}
		if st.counts[okNFS]+st.counts[errorNFS]+st.counts[garbage]+st.counts[unavailable] != len(shapes) {
			t.Errorf("shapes counted %s", st)
		}
	})
	t.Run("negative: a shape answered as ok when it is not fails, naming it and its status", func(t *testing.T) {
		err := runShapes(ctx, &sender{client: client(fakeNfsd(t, answerAs(okNFS, 0), false))}, newStats())
		for _, want := range []string{"v3-getattr-short-handle", "ok status 0", "error status 10001"} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want it to name %s answered ok, not error 10001", err, want)
			}
		}
	})
	t.Run("negative: a shape that gets no reply fails, naming it", func(t *testing.T) {
		err := runShapes(ctx, &sender{client: client(fakeNfsd(t, nil, false))}, newStats())
		if err == nil || !strings.Contains(err.Error(), "v3-null") {
			t.Fatalf("error = %v, want v3-null unanswered", err)
		}
	})
}

func TestRunMutateConnectionClose(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "seed.rpc"), nfsrpc.MarshalWire(7, shapes[0].call), 0o600); err != nil {
		t.Fatal(err)
	}
	type expectation struct {
		class class
		fails bool
	}
	rows := []struct {
		description string
		reply       func(req []byte) []byte
		expected    expectation
	}{
		{"a connection close counts as dropped and passes", nil, expectation{dropped, false}},
		{"a malformed reply still fails", func(req []byte) []byte {
			return append(append([]byte{}, req[:4]...), hx("00000001 00000007 00000000")...)
		}, expectation{malformed, true}},
	}
	for _, row := range rows {
		t.Run(row.description, func(t *testing.T) {
			st := newStats()
			s := &sender{client: client(fakeNfsd(t, row.reply, false))}
			err := runMutate(context.Background(), s, dir, 1, 1, st)
			if (err != nil) != row.expected.fails {
				t.Errorf("runMutate error = %v, want failure %t", err, row.expected.fails)
			}
			if st.counts[row.expected.class] != 1 {
				t.Errorf("counts = %s, want one %s", st, row.expected.class)
			}
		})
	}
}

func client(addr string) *nfsrpc.Client {
	return &nfsrpc.Client{Network: "tcp", Addr: addr, Timeout: testTimeout}
}

// answerAs is an accepted reply of class CL to REQ.
func answerAs(cl class, status uint32) func(req []byte) []byte {
	// an accepted reply: MSG_ACCEPTED, a null verifier, the accept
	// status, and the results, whose first word is the NFS status
	acceptStat := map[class]string{garbage: "00000004", unavailable: "00000003"}[cl]
	if acceptStat == "" {
		acceptStat = "00000000"
	}
	results := ""
	if cl == errorNFS {
		results = fmt.Sprintf("%08x", status)
	}
	return func(req []byte) []byte {
		return append(append([]byte{}, req[:4]...), hx("00000001 00000000 00000000 00000000 "+acceptStat+" "+results)...)
	}
}

// wantOf is the class and status a shape of CALL asks for.
func wantOf(c nfsrpc.WireCall) (class, uint32) {
	for _, sh := range shapes {
		if sh.call.Version == c.Version && sh.call.Proc == c.Proc && bytes.Equal(sh.call.Args, c.Args) {
			return sh.want, sh.wantStatus
		}
	}
	return garbage, 0
}

// hx parses S as hex, spaces ignored.
func hx(s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		panic(err)
	}
	return b
}
