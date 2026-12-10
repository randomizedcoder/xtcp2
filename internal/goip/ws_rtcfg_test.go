//go:build goip_write

package goip

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// The W1 rows (tools/nlcapgen matrix_rtcfg.go): ip addrlabel, ntable,
// netconf, token and netns set/list-id, each command and each readback run
// through goip the way the parity harness runs it, by Run under
// GOIP_REPLAY (the row's own capture) and GOIP_WRITE_OUT. Every capture
// gets one outcome: "same" when goip exits as ip did and prints ip's stdout
// and stderr, and writes ip's requests (seq and pid aside); otherwise what
// differs. A command whose words the shell built (an nsid peer's pid) is
// not replayed. Every outcome is in testdata/ws-rtcfg.txt; a new
// divergence and a fixed one both fail until it is regenerated:
//
//	go test -tags goip_write ./internal/goip/ -run TestWsRtcfgGoip -update-ws-rtcfg

var updateWsRtcfg = flag.Bool("update-ws-rtcfg", false, "rewrite testdata/ws-rtcfg.txt")

const wsRtcfgGolden = "testdata/ws-rtcfg.txt"

// wsRtcfgSpaces are the W1 families, in report order.
var wsRtcfgSpaces = []string{"addrlabel", "ntable", "netconf", "token", "nsid"}

// wsRtcfgWriteTypes are the requests each family writes.
var wsRtcfgWriteTypes = map[uint16]bool{
	unix.RTM_NEWADDRLABEL: true, unix.RTM_DELADDRLABEL: true, unix.RTM_SETNEIGHTBL: true,
	unix.RTM_SETLINK: true, unix.RTM_NEWNSID: true,
}

// wsRtcfgRun is one capture replayed through goip.
type wsRtcfgRun struct {
	rc             int
	stdout, stderr string
	writes         [][]byte // seq and pid zeroed
}

// wsRtcfgMainPortid is the portid of ip's first netlink socket in a
// capture, or 0 when every reply went to one socket. It is used for netns
// rows alone. The kernel autobinds
// a process's first socket to its tgid and later ones from -4096 down, so
// it is the smallest reply portid. ip netns opens a second socket for its
// nsid lookups (one per name under /run/netns), whose replies are not the
// dump's.
func wsRtcfgMainPortid(t *testing.T, pcap string) uint32 {
	t.Helper()
	capt, err := nlparity.ParseRouteCaptureFile(pcap)
	if err != nil {
		t.Fatal(err)
	}
	pids := map[uint32]bool{}
	var low uint32
	for _, m := range capt.Msgs() {
		if m.IsRequest() {
			continue
		}
		if len(pids) == 0 || m.Hdr.Pid < low {
			low = m.Hdr.Pid
		}
		pids[m.Hdr.Pid] = true
	}
	if len(pids) < 2 {
		return 0
	}
	return low
}

// wsRtcfgCaptureNow is the capture's first record's second, in UTC, the
// capture VM's zone: the instant ip's gettimeofday read for ntable -s's
// last_flush and last_rand (ntable_strtime_delta), which the replay's
// GOIP_NOW stands in for.
func wsRtcfgCaptureNow(t *testing.T, pcap string) string {
	t.Helper()
	b, err := os.ReadFile(pcap)
	if err != nil {
		t.Fatal(err)
	}
	_, recs, err := xtcpnl.ParsePcap(b)
	if err != nil {
		t.Fatalf("%s: %v", pcap, err)
	}
	if len(recs) == 0 {
		return ""
	}
	return time.Unix(int64(recs[0].Header.TsSec), 0).UTC().Format(time.RFC3339)
}

// wsRtcfgReplay runs cmd (ip's command line) through Run over pcap.
func wsRtcfgReplay(t *testing.T, pcap, cmd string) wsRtcfgRun {
	t.Helper()
	out := filepath.Join(t.TempDir(), "write.bin")
	t.Setenv("GOIP_REPLAY", pcap)
	// Only netns's second socket answers what goip must not see: a dev
	// lookup (ll_name_to_index) also opens a socket of its own, and goip
	// needs its answer.
	portid := uint32(0)
	if _, object, _ := strings.Cut(cmd, " netns "); object != "" {
		portid = wsRtcfgMainPortid(t, pcap)
	}
	t.Setenv("GOIP_REPLAY_PORTID", fmt.Sprint(portid))
	t.Setenv("GOIP_NOW", wsRtcfgCaptureNow(t, pcap))
	t.Setenv(writeOutEnvCst, out)
	var stdout, stderr bytes.Buffer
	r := wsRtcfgRun{rc: Run(strings.Fields(cmd)[1:], &stdout, &stderr)}
	r.stdout, r.stderr = stdout.String(), stderr.String()
	if b, err := os.ReadFile(out); err == nil && len(b) > 0 {
		msgs, err := nlparity.ParseWriteRequests(b)
		if err != nil {
			t.Fatalf("%s: %v", cmd, err)
		}
		for _, m := range msgs {
			r.writes = append(r.writes, canonMsg(m))
		}
	}
	return r
}

// wsRtcfgIPWrites is ip's write requests in a capture, seq and pid zeroed,
// and whether the kernel refused one of them: goip writes to
// GOIP_WRITE_OUT and never sends, so it cannot see that refusal.
func wsRtcfgIPWrites(t *testing.T, pcap string) (writes [][]byte, refused bool) {
	t.Helper()
	capt, err := nlparity.ParseRouteCaptureFile(pcap)
	if err != nil {
		t.Fatal(err)
	}
	seqs := map[uint32]bool{}
	for _, m := range capt.Requests() {
		if wsRtcfgWriteTypes[m.Hdr.Type] {
			writes = append(writes, canonMsg(m))
			seqs[m.Hdr.Seq] = true
		}
	}
	for _, m := range capt.Msgs() {
		if m.Hdr.Type != unix.NLMSG_ERROR || !seqs[m.Hdr.Seq] || len(m.Body) < 4 {
			continue
		}
		if int32(binary.LittleEndian.Uint32(m.Body[:4])) < 0 {
			refused = true
		}
	}
	return writes, refused
}

// wsRtcfgOutcome names how goip's run differs from ip's, "same" if not. A
// write the kernel refused is "refused-write" when goip wrote ip's bytes
// and exited 0: the refusal, its exit and its message are the kernel's
// answer to a request goip never sends.
func wsRtcfgOutcome(r wsRtcfgRun, rc int, stdout, stderr string, ipWrites [][]byte, refused bool) string {
	if refused && r.rc == ExitOK && r.stdout == stdout && slices.EqualFunc(r.writes, ipWrites, bytes.Equal) {
		return "refused-write"
	}
	var diffs []string
	if r.rc != rc {
		diffs = append(diffs, fmt.Sprintf("rc %d/%d", r.rc, rc))
	}
	if r.stdout != stdout {
		gap := wsReadbackFirstGap(wsReadback{stdout: r.stdout, want: stdout, sameReqs: true})
		diffs = append(diffs, "stdout "+gap)
	}
	if r.stderr != stderr {
		diffs = append(diffs, "stderr")
	}
	if !slices.EqualFunc(r.writes, ipWrites, bytes.Equal) {
		diffs = append(diffs, fmt.Sprintf("writes %d/%d", len(r.writes), len(ipWrites)))
	}
	if len(diffs) == 0 {
		return "same"
	}
	return strings.Join(diffs, ", ")
}

func TestWsRtcfgOutcome(t *testing.T) {
	w := []byte{1, 2}
	tests := []struct {
		description string
		r           wsRtcfgRun
		rc          int
		stdout      string
		stderr      string
		ipWrites    [][]byte
		refused     bool
		expected    string
	}{
		{"positive: the same run", wsRtcfgRun{stdout: "a\n", writes: [][]byte{w}}, 0, "a\n", "", [][]byte{w}, false, "same"},
		{"negative: a different exit", wsRtcfgRun{rc: 1}, 2, "", "", nil, false, "rc 1/2"},
		{"negative: a word ip prints and goip lacks", wsRtcfgRun{stdout: "x y\n"}, 0, "x y z\n", "", nil, false, `stdout lacks "z"`},
		{"negative: a write goip lacks", wsRtcfgRun{}, 0, "", "", [][]byte{w}, false, "writes 0/1"},
		{"boundary: nothing printed and nothing written", wsRtcfgRun{}, 0, "", "", nil, false, "same"},
		{"corner: stderr alone", wsRtcfgRun{rc: 1, stderr: "goip: x\n"}, 1, "", "x\n", nil, false, "stderr"},
		{"corner: a write the kernel refused, goip wrote ip's bytes", wsRtcfgRun{writes: [][]byte{w}}, 2, "", "RTNETLINK answers\n",
			[][]byte{w}, true, "refused-write"},
		{"negative: a refused write goip wrote differently", wsRtcfgRun{writes: [][]byte{{9}}}, 2, "", "", [][]byte{w}, true,
			"rc 0/2, writes 1/1"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := wsRtcfgOutcome(tc.r, tc.rc, tc.stdout, tc.stderr, tc.ipWrites, tc.refused); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestWsRtcfgGoip(t *testing.T) {
	useLLMap720(t)
	useQlen720(t)
	head := make([]string, 0, len(wsRtcfgSpaces))
	var report []string
	for _, sp := range wsRtcfgSpaces {
		dirSp := filepath.Join(wsCorpusDir731, sp)
		ents, err := os.ReadDir(dirSp)
		if err != nil {
			t.Fatal(err)
		}
		same, differ, skipped := 0, 0, 0
		for _, e := range ents {
			dir := filepath.Join(dirSp, e.Name())
			var row struct {
				Cmd      string `json:"cmd"`
				Readback []struct{ Name, Cmd string }
				Result   struct {
					RC int `json:"rc"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(mustReadFile(t, filepath.Join(dir, "cmd.json"))), &row); err != nil {
				t.Fatal(err)
			}
			type capture struct{ name, cmd, pcap, out, err string }
			caps := make([]capture, 0, 1+len(row.Readback))
			caps = append(caps, capture{"ip", row.Cmd, "ip.pcap", "ip.out", "ip.err"})
			for _, rb := range row.Readback {
				caps = append(caps, capture{rb.Name, rb.Cmd, "netlink_route_" + rb.Name + ".pcap", rb.Name + ".out", rb.Name + ".err"})
			}
			for _, c := range caps {
				outcome := "shell"
				if !strings.Contains(c.cmd, "$(") {
					rc := ExitOK
					if c.name == "ip" {
						rc = row.Result.RC
					}
					pcap := filepath.Join(dir, c.pcap)
					errText := ""
					if b, err := os.ReadFile(filepath.Join(dir, c.err)); err == nil {
						errText = string(b)
					}
					r := wsRtcfgReplay(t, pcap, c.cmd)
					ipWrites, refused := wsRtcfgIPWrites(t, pcap)
					outcome = wsRtcfgOutcome(r, rc, mustReadFile(t, filepath.Join(dir, c.out)), errText, ipWrites, refused)
				}
				switch outcome {
				case "same", "refused-write":
					same++
					continue
				case "shell":
					skipped++
				default:
					differ++
				}
				report = append(report, fmt.Sprintf("%s/%s/%s %s | %s", sp, e.Name(), c.name, outcome, c.cmd))
			}
		}
		head = append(head, fmt.Sprintf("# %s: %d same, %d differ, %d not replayed", sp, same, differ, skipped))
	}
	lines := make([]string, 0, len(head)+len(report))
	lines = append(append(lines, head...), report...)
	got := strings.Join(lines, "\n") + "\n"
	if *updateWsRtcfg {
		if err := os.WriteFile(wsRtcfgGolden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(wsRtcfgGolden)
	if err != nil {
		t.Fatalf("%v (run with -update-ws-rtcfg to write it)", err)
	}
	for _, l := range wsO5GoldenDiff(string(want), got) {
		t.Error(l)
	}
}
