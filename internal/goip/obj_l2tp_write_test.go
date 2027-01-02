//go:build goip_write

package goip

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// wsRowCmd is a W4 row's command line, its words after `ip OBJECT`.
func wsRowCmd(t *testing.T, space, row, object string) string {
	t.Helper()
	var r struct {
		Cmd string `json:"cmd"`
	}
	if err := json.Unmarshal([]byte(mustReadFile(t, filepath.Join(wsCorpusDir731, space, row, "cmd.json"))), &r); err != nil {
		t.Fatal(err)
	}
	_, args, ok := strings.Cut(r.Cmd, " "+object+" ")
	if !ok {
		t.Fatalf("%s/%s: %q is not ip %s", space, row, r.Cmd, object)
	}
	return args
}

// wsWriteOutcome is one write row's result: the exit status, a fragment
// of the error ("" for none), stderr in full for a run with no error, the
// generic netlink commands written, "-" for none, and, when given, the
// last write's attributes in hex.
type wsWriteOutcome struct {
	exit   int
	err    string
	stderr string
	cmds   string
	attrs  string
	// refused740 is a command 7.4.0 refuses and the capture's older ip sent.
	refused740 bool
}

// wsWriteCheck compares a run's outcome with expected and, when ipPcap is
// given, every write, seq and pid aside, with ip's in that capture, byte
// for byte.
func wsWriteCheck(t *testing.T, r genlRun, ipPcap string, expected wsWriteOutcome) {
	t.Helper()
	if code := ioamExit(r.err); code != expected.exit {
		t.Fatalf("exit %d (%v), want %d", code, r.err, expected.exit)
	}
	switch {
	case expected.err == "" && r.err != nil:
		t.Errorf("error %v, want none", r.err)
	case expected.err != "" && (r.err == nil || !strings.Contains(r.err.Error(), expected.err)):
		t.Errorf("error %v, want %q in it", r.err, expected.err)
	}
	if r.err == nil && r.stderr != expected.stderr {
		t.Errorf("stderr %q, want %q", r.stderr, expected.stderr)
	}
	cmds := make([]string, 0, len(r.writes))
	got := make([][]byte, 0, len(r.writes))
	for _, w := range r.writes {
		cmds = append(cmds, fmt.Sprint(w.Body[0]))
		got = append(got, canonMsg(w))
	}
	gotCmds := strings.Join(cmds, " ")
	if gotCmds == "" {
		gotCmds = "-"
	}
	if gotCmds != expected.cmds {
		t.Errorf("commands %q, want %q", gotCmds, expected.cmds)
	}
	if expected.attrs != "" && len(r.writes) != 0 {
		if a := hexOf(r.writes[len(r.writes)-1].Body[4:]); a != expected.attrs {
			t.Errorf("attrs\n got %s\nwant %s", a, expected.attrs)
		}
	}
	if ipPcap == "" || expected.refused740 {
		return
	}
	ip, _ := wsObjIPGenlWrites(t, ipPcap)
	if len(got) != len(ip) {
		t.Fatalf("%d writes, ip's capture %d", len(got), len(ip))
	}
	for i := range ip {
		if !bytes.Equal(got[i], ip[i]) {
			t.Errorf("write %d\n got %s\n ip  %s", i, hexOf(got[i]), hexOf(ip[i]))
		}
	}
}

// wsIPPcap is the capture whose writes a row's must equal: the row's
// ip.pcap, or none when args replaces its command.
func wsIPPcap(space, row, args string) string {
	if args != "" {
		return ""
	}
	return filepath.Join(wsCorpusDir731, space, row, "ip.pcap")
}

// TestL2tpWrite replays W4 l2tp rows (tools/nlcapgen matrix_w4.go): each
// add and del request equals ip's in the row's capture, byte for byte, and
// a refusal exits as ip did with its message and nothing sent. args, when
// given, replaces the row's command (its capture, then, has no write). The
// commands are L2TP_CMD_*: 1 TUNNEL_CREATE, 2 TUNNEL_DELETE, 5
// SESSION_CREATE, 6 SESSION_DELETE.
//
// go test -tags goip_write ./internal/goip/ -run TestL2tpWrite
func TestL2tpWrite(t *testing.T) {
	tests := []struct {
		description string
		row         string
		args        string
		expected    wsWriteOutcome
	}{
		{description: "positive: add a UDP tunnel, ip's TUNNEL_CREATE", row: "add-tunnel",
			expected: wsWriteOutcome{cmds: "1"}},
		{description: "positive: add an IPv6 UDP tunnel, the IP6 address attributes and the zero checksums",
			row: "add-tunnel-6", expected: wsWriteOutcome{cmds: "1"}},
		{description: "positive: add an IP-encap tunnel, no ports", row: "add-tunnel-ip",
			expected: wsWriteOutcome{cmds: "1"}},
		{description: "positive: add a session, ip's SESSION_CREATE", row: "add-session-plain",
			expected: wsWriteOutcome{cmds: "5"}},
		{description: "positive: a 4-byte cookie", row: "cookie-4", expected: wsWriteOutcome{cmds: "5"}},
		{description: "positive: del a session", row: "del-session", expected: wsWriteOutcome{cmds: "6"}},
		{description: "negative: a tunnel id in use, the same request the kernel refuses", row: "err-dup-tunnel",
			expected: wsWriteOutcome{cmds: "1"}},
		{description: "negative: del of a missing tunnel, the same TUNNEL_DELETE", row: "err-del-missing",
			expected: wsWriteOutcome{cmds: "2"}},
		{description: "negative: a 5-byte cookie is invarg as usage, exit 255, ip's message, nothing sent",
			row: "err-cookie-len", expected: wsWriteOutcome{exit: ExitMinusOne,
				err:  `Error: argument "0102030405" is wrong: cookie must be either 8 or 16 hex digits`,
				cmds: "-"}},
		{description: "negative: no tunnel_id is missarg, exit 255, nothing sent", row: "err-no-tunnel-id",
			expected: wsWriteOutcome{exit: ExitMinusOne, err: `Error: argument "tunnel_id" is required`, cmds: "-"}},
		{description: "negative: an encapsulation it does not know, exit 255", row: "err-encap",
			expected: wsWriteOutcome{exit: ExitMinusOne, err: `Unknown tunnel encapsulation "frob"`, cmds: "-"}},
		{description: "boundary: tunnel_id 4294967295, CONN_ID the u32 ffffffff", row: "tunnel-id-max",
			expected: wsWriteOutcome{cmds: "1"}},
		{description: "boundary: session_id 4294967295, SESSION_ID the u32 ffffffff", row: "session-id-max",
			expected: wsWriteOutcome{cmds: "5"}},
		{description: "boundary: tunnel_id 4294967296, get_u32's refusal, exit 255, nothing sent",
			row: "err-cookie-len", args: "add tunnel tunnel_id 4294967296 peer_tunnel_id 1 encap ip " +
				"local 127.0.0.1 remote 127.0.0.1",
			expected: wsWriteOutcome{exit: ExitMinusOne, err: `"4294967296" is wrong: invalid ID`, cmds: "-"}},
		{description: "boundary: tunnel_id 0 is unset, missarg", row: "err-cookie-len",
			args:     "add tunnel tunnel_id 0 peer_tunnel_id 1 encap ip local 127.0.0.1 remote 127.0.0.1",
			expected: wsWriteOutcome{exit: ExitMinusOne, err: `"tunnel_id" is required`, cmds: "-"}},
		{description: "negative: L2-3, del tunnel with a session_id is refused since 7.4.0, nothing sent",
			row: "del-tunnel-session", expected: wsWriteOutcome{exit: ExitUsage,
				err: `Error: "del tunnel" does not take a session_id`, cmds: "-", refused740: true}},
		{description: "corner: add a tunnel and its session in one run, both requests", row: "err-cookie-len",
			args: "add tunnel session tunnel_id 1 peer_tunnel_id 1 session_id 2 peer_session_id 2 encap ip " +
				"local 127.0.0.1 remote 127.0.0.1",
			expected: wsWriteOutcome{cmds: "1 5"}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			args, row := tc.args, tc.row
			if args == "" {
				args = wsRowCmd(t, "l2tp", row, "l2tp")
			}
			r := l2tpRunArgs(t, wsGenlReplay(t, "l2tp", row, ""), false, args)
			wsWriteCheck(t, r, wsIPPcap("l2tp", tc.row, tc.args), tc.expected)
		})
	}
}

func TestL2tpDelTunnelSessionID(t *testing.T) {
	const (
		command    = "l2tp del tunnel tunnel_id 1 session_id 10"
		batch      = command + "\nnetns identify 10\n"
		diagnostic = "Error: \"del tunnel\" does not take a session_id\n"
		failed     = diagnostic + "Command failed -:1\n"
	)
	type result struct {
		exit           int
		stdout, stderr string
	}
	for _, tc := range []struct {
		description string
		args, stdin string
		expected    result
	}{
		{"refusal returns 1", command, "", result{ExitUsage, "", diagnostic}},
		{"batch stops at the refusal", "-batch -", batch, result{ExitUsage, "", failed}},
		{"force continues after the refusal", "-force -batch -", batch, result{ExitUsage, "blue\n", failed}},
	} {
		t.Run(tc.description, func(t *testing.T) {
			batchProc(t)
			t.Setenv("GOIP_REPLAY", filepath.Join(tdGenl, "l2tp_session_add_no_peer", "ip.pcap"))
			var stdout, stderr bytes.Buffer
			rc := run(strings.Fields(tc.args), strings.NewReader(tc.stdin), &stdout, &stderr)
			if got := (result{rc, stdout.String(), stderr.String()}); got != tc.expected {
				t.Errorf("got %+v, want %+v", got, tc.expected)
			}
		})
	}
}
