// tools/nfsreplay/capture_test.go
package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestIndexCapture(t *testing.T) {
	mountd := endpoint{ip: loop, port: 3000}
	kerberos := endpoint{ip: loop, port: 88}
	nullCall := callHeader(0x11111111, progNFS, 3, 0, nil)
	nullReply := replyHeader(0x11111111, nil)
	mntCall := callHeader(0x22222222, progMountd, 3, 1, opaque([]byte("/export")))
	mntReply := replyHeader(0x22222222, join(u32(0), opaque(fh(32, 1))))
	first, second := callHeader(0x33333333, progNFS, 3, 1, opaque(fh(32, 1))), callHeader(0x55555555, progNFS, 3, 1, opaque(fh(32, 2)))
	enoent := replyHeader(0x33333333, u32(2))
	callback := callHeader(0x44444444, 0x40000000, 1, 1, compound(1, 1, fh(8, 0)))
	afterNull := uint32(1001 + len(nullCall) + 4)
	data := [][]byte{
		sll(udp(markerS, markerD, []byte("mount"))),                                                            // 1
		sll(tcp(client, nfsd, 1000, flagSYN, nil)),                                                             // 2
		sll(tcp(client, nfsd, 1001, flagACK, framed(nullCall))),                                                // 3
		sll(tcp(nfsd, client, 5001, flagACK, framed(nullReply))),                                               // 4
		sll(udp(markerS, markerD, []byte("workload"))),                                                         // 5
		sll(udp(client, mountd, mntCall)),                                                                      // 6
		sll(udp(mountd, client, mntReply)),                                                                     // 7
		sll(tcp(client, nfsd, afterNull, flagACK, join(framed(first), framed(second)))),                        // 8: two calls in one segment
		sll(tcp(nfsd, client, 5001+uint32(len(nullReply))+4, flagACK, framed(enoent))),                         // 9
		sll(tcp(nfsd, client, 5001+uint32(len(nullReply))+4+uint32(len(enoent))+4, flagACK, framed(callback))), // 10: the server calls back
		sll(udp(client, kerberos, []byte{0, 0, 0, 0xbe, 0x0a, 1})),                                             // 11: not RPC
		sll(udp(markerS, markerD, []byte("unmount"))),                                                          // 12
	}
	packets := make([]packet, len(data))
	for i, d := range data {
		packets[i] = packet{frame: i + 1, data: d}
	}
	linkType, packets, err := readPcap(bytes.NewReader(pcap(packets...)))
	if err != nil || linkType != linkLinuxSLL {
		t.Fatalf("link type %d, err %v", linkType, err)
	}
	c, err := indexCapture("synthetic", packets, linkType)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	type row struct {
		frame           int
		dir, typ, phase string
		program         uint32
		status          *int32
	}
	zero := int32(0)
	two := int32(2)
	want := []row{
		{3, "c2s", "call", "mount", progNFS, nil},
		{4, "s2c", "reply", "mount", 0, nil}, // NULL has no status
		{6, "c2s", "call", "workload", progMountd, nil},
		{7, "s2c", "reply", "workload", 0, &zero},
		{8, "c2s", "call", "workload", progNFS, nil},
		{8, "c2s", "call", "workload", progNFS, nil},
		{9, "s2c", "reply", "workload", 0, &two},
		{10, "s2c", "call", "workload", 0x40000000, nil},
	}
	if len(c.messages) != len(want) {
		t.Fatalf("%d messages, want %d", len(c.messages), len(want))
	}
	for i, m := range c.messages {
		w := want[i]
		program := uint32(0)
		if m.Call != nil {
			program = m.Call.Program
		}
		if m.Frame != w.frame || m.Dir != w.dir || m.Type != w.typ || m.Phase != w.phase || program != w.program ||
			(m.Status == nil) != (w.status == nil) || (m.Status != nil && *m.Status != *w.status) {
			t.Fatalf("message %d is %s frame %d %s %s %s program %d status %v; want frame %d %s %s %s program %d status %v",
				i, m.XID, m.Frame, m.Dir, m.Type, m.Phase, program, m.Status, w.frame, w.dir, w.typ, w.phase, w.program, w.status)
		}
		if m.Transport == "tcp" && m.Offset < 4 {
			t.Fatalf("message %d: offset %d leaves no room for a record header", i, m.Offset)
		}
	}
	// each call is paired with its reply: the second GETATTR was never answered
	answered := map[string]bool{}
	for _, m := range c.messages {
		if m.rpc.call {
			answered[m.XID] = m.reply != nil
		}
	}
	if !answered["33333333"] || answered["55555555"] || answered["44444444"] {
		t.Fatalf("calls answered: %v", answered)
	}
	// the NFS connection, the mountd conversation and the Kerberos exchange
	if len(c.streams) != 3 || c.other != 1 || len(c.markers) != 3 {
		t.Fatalf("%d streams, %d other, %d markers", len(c.streams), c.other, len(c.markers))
	}
	if s := c.streams[0]; s.udp || s.initiator != client || s.responder != nfsd || s.id != 0 {
		t.Fatalf("the NFS connection is stream %+v", s)
	}
	if s := c.streams[1]; !s.udp || s.responder != mountd {
		t.Fatalf("the mountd conversation is stream %+v", s)
	}
}

func TestIndexCaptureErrors(t *testing.T) {
	call := callHeader(1, progNFS, 3, 0, nil)
	tests := []struct {
		name    string
		frames  [][]byte
		wantErr string
	}{
		{"a reply to no call", [][]byte{sll(tcp(nfsd, client, 1, flagACK, framed(replyHeader(7, nil))))}, "reply to no call"},
		{"not RPC on a connection", [][]byte{
			sll(tcp(client, nfsd, 1, flagACK, framed(call))),
			sll(tcp(client, nfsd, uint32(1+len(call)+4), flagACK, framed([]byte("this is not an RPC message at all")))),
		}, "message type"},
		{"a record of two fragments", [][]byte{
			sll(tcp(client, nfsd, 1, flagACK, join(u32(4), call[:4], u32(0x80000000|uint32(len(call)-4)), call[4:]))),
		}, "2 fragments"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			packets := make([]packet, len(tc.frames))
			for i, d := range tc.frames {
				packets[i] = packet{frame: i + 1, data: d}
			}
			path := filepath.Join(t.TempDir(), "bad.pcap")
			if err := os.WriteFile(path, pcap(packets...), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := loadCapture(path, "bad")
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err %v, want one containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestReadMountInfo(t *testing.T) {
	tests := []struct {
		name     string
		text     string
		expected mount
		wantErr  bool
	}{
		{"nfs v3", "/mnt from 127.0.0.1:/export\n Flags:\trw,relatime,vers=3,rsize=262144,hard,proto=tcp,timeo=600,sec=sys,mountaddr=127.0.0.1,mountproto=tcp\n",
			mount{"127.0.0.1", "/export", "vers=3,proto=tcp,sec=sys"}, false},
		{"nfs v4.1 by name, RPCSEC_GSS", "/mnt from cap:/\n Flags:\trw,relatime,vers=4.1,rsize=262144,hard,proto=tcp,sec=krb5i\n",
			mount{"cap", "/", "vers=4.1,proto=tcp,sec=krb5i"}, false},
		{"v3 without READDIRPLUS", "/mnt from h:/export\n Flags:rw,vers=3,nordirplus,proto=tcp,sec=sys\n",
			mount{"h", "/export", "vers=3,proto=tcp,sec=sys,nordirplus"}, false},
		{"no sec flag is AUTH_SYS", "/m from 10.0.0.2:/a/b\n Flags:rw,vers=3,proto=udp\n",
			mount{"10.0.0.2", "/a/b", "vers=3,proto=udp,sec=sys"}, false},
		{"spaces between flags", "/m from h:/p\n Flags: rw vers=3 proto=tcp\n",
			mount{"h", "/p", "vers=3,proto=tcp,sec=sys"}, false},
		{"no flags", "/mnt from 127.0.0.1:/export\n", mount{}, true},
		{"no server", "Flags:rw,vers=3\n", mount{}, true},
		{"empty", "", mount{}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readMountInfo(strings.NewReader(tc.text))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("no error, got %+v", got)
				}
				return
			}
			if err != nil || got != tc.expected {
				t.Fatalf("got %+v, %v; want %+v", got, err, tc.expected)
			}
		})
	}
}

func TestManifestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "captures"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "mounts"), 0o755); err != nil {
		t.Fatal(err)
	}
	call := callHeader(1, progNFS, 3, 1, opaque(fh(8, 1)))
	frames := []packet{
		{1, sll(udp(markerS, markerD, []byte("mount")))},
		{2, sll(udp(client, nfsd, call))},
		{3, sll(udp(nfsd, client, replyHeader(1, u32(0))))},
		{4, sll(udp(markerS, markerD, []byte("workload")))},
		{5, sll(udp(client, nfsd, callHeader(2, progNFS, 3, 2, opaque(fh(8, 1)))))},
		{6, sll(udp(nfsd, client, replyHeader(2, u32(5))))},
	}
	pcapPath := filepath.Join(dir, "captures", "one.pcap")
	if err := os.WriteFile(pcapPath, pcap(frames...), 0o600); err != nil {
		t.Fatal(err)
	}
	mountText := "/mnt from 127.0.0.1:/export\n Flags:rw,vers=3,proto=udp\n"
	if err := os.WriteFile(filepath.Join(dir, "mounts", "one.txt"), []byte(mountText), 0o600); err != nil {
		t.Fatal(err)
	}

	m, captures, err := buildManifest(dir, "7.4.0-rc4", "b6a9fa34ce41")
	if err != nil || len(m.Captures) != 1 || len(captures) != 1 {
		t.Fatalf("manifest %+v, err %v", m, err)
	}
	got := m.Captures[0]
	expected := manifestCapture{
		Name: "one", File: "captures/one.pcap", Bytes: len(pcap(frames...)), Frames: 6, LinkType: linkLinuxSLL,
		Mount: mount{"127.0.0.1", "/export", "vers=3,proto=udp,sec=sys"}, Messages: "index/one.jsonl",
		Calls: 2, Replies: 2, OtherStreams: 0,
		Programs: map[string]programStat{"100003": {Version: 3, Calls: 2, Procs: map[string]int{"1": 1, "2": 1}}},
		Phases:   []string{"mount", "workload"},
	}
	if got.SHA256 == "" {
		t.Fatal("no digest")
	}
	got.SHA256 = ""
	if !reflect.DeepEqual(got, expected) {
		t.Fatalf("capture\n got %+v\nwant %+v", got, expected)
	}
	if m.Schema != 1 || m.Kernel != "7.4.0-rc4" || m.SourceCommit != "b6a9fa34ce41" || m.MarkerPort != markerPort {
		t.Fatalf("manifest header %+v", m)
	}

	// the files are written once, then pass the check until they are edited
	run := func(check bool) error {
		m, captures, err := buildManifest(dir, "7.4.0-rc4", "b6a9fa34ce41")
		if err != nil {
			return err
		}
		manifest, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return err
		}
		if err := writeOrCheck(dir, "manifest.json", append(manifest, '\n'), check); err != nil {
			return err
		}
		for _, c := range captures {
			var index bytes.Buffer
			if err := writeIndex(&index, c); err != nil {
				return err
			}
			if err := writeOrCheck(dir, "index/"+c.name+".jsonl", index.Bytes(), check); err != nil {
				return err
			}
		}
		return nil
	}
	if err := run(false); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := run(true); err != nil {
		t.Fatalf("check of what was just written: %v", err)
	}
	index, err := os.ReadFile(filepath.Join(dir, "index", "one.jsonl"))
	if err != nil || !bytes.Contains(index, []byte(`"phase":"workload"`)) || !bytes.HasPrefix(index, []byte("{\"transport\":\"udp\"")) {
		t.Fatalf("index %s, err %v", index, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(true); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("a stale manifest passed the check: %v", err)
	}
}

func TestRPCSEC_GSS(t *testing.T) {
	results := join(u32(2), []byte("results"))
	tests := []struct {
		name        string
		call        []byte
		reply       []byte
		wantWrapped string
		wantArgs    string // of the call, after any unwrapping
		wantStatus  *int32
	}{
		{"none", gssCall(1, 1, gssSvcNone, 7, []byte("plain")), gssReply(1, gssSvcNone, 7, results), "", "plain", intp(2)},
		{"integrity", gssCall(2, 1, gssSvcIntegrity, 8, []byte("clear")), gssReply(2, gssSvcIntegrity, 8, results), "integrity", "clear", intp(2)},
		// an encrypted payload and a control procedure are left as received
		{"privacy", gssCall(3, 1, gssSvcPrivacy, 9, []byte("secret")), gssReply(3, gssSvcPrivacy, 9, results), "privacy", "\x00\x00\x00\x06\xee\xee\xee\xee\xee\xee\x00\x00", nil},
		{"a control procedure", gssControlCall(4, 1), gssReply(4, gssSvcNone, 0, nil), "", "333333333333", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			frames := []packet{
				{1, sll(udp(markerS, markerD, []byte("mount")))},
				{2, sll(udp(client, nfsd, tc.call))},
				{3, sll(udp(nfsd, client, tc.reply))},
			}
			c, err := indexCapture("gss", frames, linkLinuxSLL)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(c.messages) != 2 {
				t.Fatalf("%d messages", len(c.messages))
			}
			call, reply := c.messages[0], c.messages[1]
			if call.Type != "call" || reply.Type != "reply" {
				t.Fatalf("message types %s, %s", call.Type, reply.Type)
			}
			if call.Wrapped != tc.wantWrapped || reply.Wrapped != tc.wantWrapped {
				t.Fatalf("wrapped %q and %q, want %q", call.Wrapped, reply.Wrapped, tc.wantWrapped)
			}
			if string(call.rpc.args) != tc.wantArgs {
				t.Fatalf("call args %q, want %q", call.rpc.args, tc.wantArgs)
			}
			if (reply.Status == nil) != (tc.wantStatus == nil) || (reply.Status != nil && *reply.Status != *tc.wantStatus) {
				t.Fatalf("reply status %v, want %v", reply.Status, tc.wantStatus)
			}
		})
	}
}

func intp(v int32) *int32 { return &v }

func TestIndexProvenance(t *testing.T) {
	for _, tc := range []struct {
		description string
		existing    string
		args        []string
		expected    string
	}{
		{"new corpus needs metadata", "", nil, "supply -kernel"},
		{"both fields supplied", "", []string{"-kernel", "release", "-source-commit", "commit"}, ""},
		{"regeneration preserves both fields", `{"kernel":"release","source_commit":"commit"}`, nil, ""},
		{"override only kernel", `{"kernel":"old","source_commit":"commit"}`, []string{"-kernel", "release"}, ""},
		{"override only source commit", `{"kernel":"release","source_commit":"old"}`, []string{"-source-commit", "commit"}, ""},
		{"empty metadata fails check", "{}", []string{"-check"}, "supply -kernel"},
	} {
		t.Run(tc.description, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "manifest.json")
			if tc.existing != "" {
				if err := os.WriteFile(path, []byte(tc.existing), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			err := cmdIndex(append([]string{"-dir", dir}, tc.args...))
			if tc.expected != "" {
				if err == nil || !strings.Contains(err.Error(), tc.expected) {
					t.Fatalf("got %v, expected %s", err, tc.expected)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := cmdIndex([]string{"-dir", dir, "-check", "-kernel", "release", "-source-commit", "commit"}); err != nil {
				t.Fatal(err)
			}
			if err := cmdIndex([]string{"-dir", dir, "-check", "-kernel", "wrong"}); err == nil {
				t.Fatal("ignored explicit kernel")
			}
		})
	}
}
