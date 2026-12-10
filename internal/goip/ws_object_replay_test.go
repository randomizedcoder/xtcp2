//go:build goip_write

package goip

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
	"golang.org/x/sys/unix"
)

// The workbench breadth replay (docs/netlink/coverage-status.md,
// "Workbench breadth"): each row of a ws space, its command and each
// readback, run through goip the way the parity harness runs it, by Run
// under GOIP_REPLAY (the row's own capture) and GOIP_WRITE_OUT. Every
// capture gets one outcome: "same" when goip exits as ip did and prints
// ip's stdout and stderr and writes ip's requests (seq and pid aside);
// "refused-write" when the kernel refused ip's write and goip wrote the same
// bytes (goip never sends a write, so it can't see the refusal); "shell"
// when the shell built the command's words; otherwise what differs. A
// space's outcomes are a golden file; a new divergence and a fixed one both
// fail until it is regenerated with the space test's update flag.

// wsObjSpace is one golden's spaces and the requests they write.
type wsObjSpace struct {
	golden     string
	spaces     []string
	writeTypes map[uint16]bool
	// netnsPortid pins the replay to ip's first socket for commands
	// whose object is netns (wsObjMainPortid).
	netnsPortid bool
	// genl compares generic netlink writes too: ip's are its requests
	// that are neither dumps nor to the controller, goip's those in its
	// write file.
	genl bool
	// routeFromReadbacks answers the route side of a capture that holds
	// none from the row's route readbacks (wsObjRouteFill).
	routeFromReadbacks bool
	// proto is the protocol the space's writes and captures use; 0 is
	// NETLINK_ROUTE.
	proto uint16
}

// wsObjRun is one capture replayed through goip.
type wsObjRun struct {
	rc             int
	stdout, stderr string
	writes         [][]byte // seq and pid zeroed
}

// wsObjMainPortid is the portid of ip's first netlink socket in a capture,
// or 0 when every reply went to one socket. The kernel autobinds a
// process's first socket to its tgid and later ones from -4096 down, so it
// is the smallest reply portid.
func wsObjMainPortid(t *testing.T, pcap string) uint32 {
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

// wsObjArgv splits a row's command as the guest's shell did: on spaces,
// with double quotes removed (the rows quote only words without spaces,
// such as "cbc(aes)").
func wsObjArgv(cmd string) []string {
	f := strings.Fields(cmd)
	for i := range f {
		f[i] = strings.ReplaceAll(f[i], `"`, "")
	}
	return f
}

// wsObjPcapTime is the first record's time in a capture, RFC3339 in UTC,
// for GOIP_NOW: ip printed wall-clock times (an SA's add time, ntable's
// last_flush) against the guest's clock, which is UTC.
func wsObjPcapTime(t *testing.T, pcap string) (string, bool) {
	t.Helper()
	b, err := os.ReadFile(pcap)
	if err != nil || len(b) < 24+16 {
		return "", false
	}
	var order binary.ByteOrder = binary.LittleEndian
	if binary.BigEndian.Uint32(b) == 0xa1b2c3d4 {
		order = binary.BigEndian
	}
	sec := int64(order.Uint32(b[24:]))
	return time.Unix(sec, 0).UTC().Format(time.RFC3339), true
}

// wsObjReplay runs cmd (ip's command line) through Run over pcap.
func wsObjReplay(t *testing.T, pcap, cmd string, portid uint32) wsObjRun {
	t.Helper()
	out := filepath.Join(t.TempDir(), "write.bin")
	t.Setenv("GOIP_REPLAY", pcap)
	t.Setenv("GOIP_REPLAY_PORTID", fmt.Sprint(portid))
	t.Setenv(writeOutEnvCst, out)
	var stdout, stderr bytes.Buffer
	if now, ok := wsObjPcapTime(t, pcap); ok {
		t.Setenv("GOIP_NOW", now)
	}
	// ip formatted wall-clock times in the guest's zone, UTC; goip
	// formats in time.Local, the host's.
	prevLocal := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = prevLocal })
	r := wsObjRun{rc: Run(wsObjArgv(cmd)[1:], &stdout, &stderr)}
	r.stdout, r.stderr = stdout.String(), stderr.String()
	if b, err := os.ReadFile(out); err == nil && len(b) > 0 {
		msgs, err := nlparity.ParseWriteRequests(b)
		if err != nil {
			msgs, err = nlparity.ParseWriteRequestsProto(b, unix.NETLINK_XFRM, nil)
		}
		if err != nil {
			// A generic netlink write, labeled with the family ip's
			// capture resolved its id to.
			gcap, gerr := nlparity.ParseCaptureFile(pcap, unix.NETLINK_GENERIC)
			if gerr != nil {
				t.Fatal(gerr)
			}
			msgs, err = nlparity.ParseWriteRequestsProto(b, unix.NETLINK_GENERIC, gcap.GenlFamilies)
		}
		if err != nil {
			t.Fatalf("%s: %v", cmd, err)
		}
		for _, m := range msgs {
			r.writes = append(r.writes, canonMsg(m))
		}
	}
	return r
}

// wsObjIPGenlWrites is ip's generic netlink writes in a capture: acked
// requests that are neither dumps nor to the controller, seq and pid zeroed, and
// whether the kernel refused one.
func wsObjIPGenlWrites(t *testing.T, pcap string) (writes [][]byte, refused bool) {
	t.Helper()
	capt, err := nlparity.ParseCaptureFile(pcap, unix.NETLINK_GENERIC)
	if err != nil {
		t.Fatal(err)
	}
	seqs := map[uint32]bool{}
	for _, m := range capt.Requests() {
		// A write asks for an ack (rtnl_talk with no answer); a get
		// (`ip sr tunsrc show`) does not, and a dump is a dump.
		if m.Hdr.Type == unix.GENL_ID_CTRL || m.Hdr.Flags&unix.NLM_F_DUMP == unix.NLM_F_DUMP || m.Hdr.Flags&unix.NLM_F_ACK == 0 {
			continue
		}
		writes = append(writes, canonMsg(m))
		seqs[m.Hdr.Seq] = true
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

// wsObjIPWrites is ip's write requests in a capture, seq and pid zeroed,
// and whether the kernel refused one of them.
func wsObjIPWrites(t *testing.T, pcap string, types map[uint16]bool, proto uint16) (writes [][]byte, refused bool) {
	t.Helper()
	if proto == 0 {
		proto = unix.NETLINK_ROUTE
	}
	capt, err := nlparity.ParseCaptureFile(pcap, proto)
	if err != nil {
		t.Fatal(err)
	}
	seqs := map[uint32]bool{}
	for _, m := range capt.Requests() {
		if types[m.Hdr.Type] {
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

// wsObjOutcome names how goip's run differs from ip's, "same" if not.
func wsObjOutcome(r wsObjRun, rc int, stdout, stderr string, ipWrites [][]byte, refused bool) string {
	if refused && r.rc == ExitOK && r.stdout == stdout && slices.EqualFunc(r.writes, ipWrites, bytes.Equal) {
		return "refused-write"
	}
	var diffs []string
	if r.rc != rc {
		diffs = append(diffs, fmt.Sprintf("rc %d/%d", r.rc, rc))
	}
	if r.stdout != stdout {
		diffs = append(diffs, "stdout "+wsReadbackFirstGap(wsReadback{stdout: r.stdout, want: stdout, sameReqs: true}))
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

func TestWsObjOutcome(t *testing.T) {
	w := []byte{1, 2}
	tests := []struct {
		description string
		r           wsObjRun
		rc          int
		stdout      string
		stderr      string
		ipWrites    [][]byte
		refused     bool
		expected    string
	}{
		{"positive: the same run", wsObjRun{stdout: "a\n", writes: [][]byte{w}}, 0, "a\n", "", [][]byte{w}, false, "same"},
		{"negative: a different exit", wsObjRun{rc: 1}, 2, "", "", nil, false, "rc 1/2"},
		{"negative: a word ip prints and goip lacks", wsObjRun{stdout: "x y\n"}, 0, "x y z\n", "", nil, false, `stdout lacks "z"`},
		{"negative: a write goip lacks", wsObjRun{}, 0, "", "", [][]byte{w}, false, "writes 0/1"},
		{"negative: a refused write goip wrote differently", wsObjRun{writes: [][]byte{{9}}}, 2, "", "", [][]byte{w}, true,
			"rc 0/2, writes 1/1"},
		{"boundary: nothing printed and nothing written", wsObjRun{}, 0, "", "", nil, false, "same"},
		{"corner: stderr alone", wsObjRun{rc: 1, stderr: "goip: x\n"}, 1, "", "x\n", nil, false, "stderr"},
		{"corner: a write the kernel refused, goip wrote ip's bytes", wsObjRun{writes: [][]byte{w}}, 2, "", "RTNETLINK answers\n",
			[][]byte{w}, true, "refused-write"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := wsObjOutcome(tc.r, tc.rc, tc.stdout, tc.stderr, tc.ipWrites, tc.refused); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}

// wsObjCheck replays every row of sp's spaces and holds the outcomes to
// sp's golden, or rewrites it when update is set.
func wsObjCheck(t *testing.T, sp wsObjSpace, update bool) {
	t.Helper()
	useLLMap720(t)
	useQlen720(t)
	head := make([]string, 0, len(sp.spaces))
	var report []string
	for _, space := range sp.spaces {
		dirSp := filepath.Join(wsCorpusDir731, space)
		ents, err := os.ReadDir(dirSp)
		if err != nil {
			t.Fatal(err)
		}
		same, differ, skipped := 0, 0, 0
		for _, e := range ents {
			dir := filepath.Join(dirSp, e.Name())
			var row struct {
				Cmd      string `json:"cmd"`
				Readback []struct{ Name, Cmd, Proto string }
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
			routePcaps := make([]string, 0, 1+len(row.Readback))
			routePcaps = append(routePcaps, filepath.Join(dir, "ip.pcap"))
			for _, rb := range row.Readback {
				proto := rb.Proto
				if proto == "" {
					proto = "route"
				}
				pcap := "netlink_" + proto + "_" + rb.Name + ".pcap"
				if proto == "route" {
					routePcaps = append(routePcaps, filepath.Join(dir, pcap))
				}
				caps = append(caps, capture{rb.Name, rb.Cmd, pcap, rb.Name + ".out", rb.Name + ".err"})
			}
			for _, c := range caps {
				pcapPath := filepath.Join(dir, c.pcap)
				if sp.routeFromReadbacks {
					pcapPath = wsObjRouteFill(t, pcapPath, routePcaps)
				}
				outcome := wsObjCaptureOutcome(t, sp, dir, c.name, c.cmd, pcapPath, c.out, c.err, row.Result.RC)
				switch outcome {
				case "same", "refused-write":
					same++
					continue
				case "shell":
					skipped++
				default:
					differ++
				}
				report = append(report, fmt.Sprintf("%s/%s/%s %s | %s", space, e.Name(), c.name, outcome, c.cmd))
			}
		}
		head = append(head, fmt.Sprintf("# %s: %d same, %d differ, %d not replayed", space, same, differ, skipped))
	}
	lines := make([]string, 0, len(head)+len(report))
	lines = append(append(lines, head...), report...)
	got := strings.Join(lines, "\n") + "\n"
	if update {
		if err := os.WriteFile(sp.golden, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(sp.golden)
	if err != nil {
		t.Fatalf("%v (run with the update flag to write it)", err)
	}
	for _, l := range wsO5GoldenDiff(string(want), got) {
		t.Error(l)
	}
}

// wsObjRouteFill is pcap, or, when it holds no route socket message, a
// copy of it with the route socket records of the row's other captures
// appended: the command's own and its route readbacks.
//
// The workbench records a generic readback's genl socket alone, so `ip
// macsec show ms0`'s capture lacks ll_name_to_index's RTM_GETLINK, which
// ip sends on its route socket (lib/ll_map.c) before the dump. The row's
// command (`ip macsec add ms0 ...` resolves ms0 the same way) or its `ip
// -d link show ms0` readback, taken in the same namespace, holds that
// get's answer for the same device, so goip's lookup is answered from
// them; nothing they hold is printed but the name and index.
func wsObjRouteFill(t *testing.T, pcap string, routePcaps []string) string {
	t.Helper()
	capt, err := nlparity.ParseRouteCaptureFile(pcap)
	if err != nil {
		t.Fatal(err)
	}
	if len(capt.Msgs()) != 0 {
		return pcap
	}
	merged := []byte(mustReadFile(t, pcap))
	if len(merged) < wsPcapHdrLenCst {
		t.Fatalf("%s: short pcap", pcap)
	}
	for _, p := range routePcaps {
		if p == pcap {
			continue
		}
		b := []byte(mustReadFile(t, p))
		if len(b) < wsPcapHdrLenCst || !bytes.Equal(b[:wsPcapHdrLenCst], merged[:wsPcapHdrLenCst]) {
			t.Fatalf("%s: pcap header differs from %s's", p, pcap)
		}
		merged = append(merged, wsPcapRouteRecords(t, p, b[wsPcapHdrLenCst:])...)
	}
	out := filepath.Join(t.TempDir(), filepath.Base(pcap))
	if err := os.WriteFile(out, merged, 0o600); err != nil {
		t.Fatal(err)
	}
	return out
}

// The little-endian DLT_NETLINK pcap's lengths: struct pcap_file_header,
// a record's header, and the cooked header before each netlink message,
// whose last two bytes are the protocol, big-endian.
const (
	wsPcapHdrLenCst    = 24
	wsPcapRecHdrLenCst = 16
	wsPcapCookedLenCst = 16
)

// wsPcapRouteRecords is recs' NETLINK_ROUTE replies, headers and all: a
// record whose message lacks NLM_F_REQUEST. A request, a write among them,
// is the other capture's and would count as this one's.
func wsPcapRouteRecords(t *testing.T, name string, recs []byte) []byte {
	t.Helper()
	var out []byte
	for len(recs) > 0 {
		if len(recs) < wsPcapRecHdrLenCst {
			t.Fatalf("%s: short record header", name)
		}
		n := wsPcapRecHdrLenCst + int(binary.LittleEndian.Uint32(recs[8:12]))
		if n > len(recs) || n < wsPcapRecHdrLenCst+wsPcapCookedLenCst {
			t.Fatalf("%s: record of %d bytes", name, n)
		}
		proto := binary.BigEndian.Uint16(recs[wsPcapRecHdrLenCst+wsPcapCookedLenCst-2:])
		msg := recs[wsPcapRecHdrLenCst+wsPcapCookedLenCst : n]
		if proto == unix.NETLINK_ROUTE && len(msg) >= unix.NLMSG_HDRLEN &&
			binary.LittleEndian.Uint16(msg[6:8])&unix.NLM_F_REQUEST == 0 {
			out = append(out, recs[:n]...)
		}
		recs = recs[n:]
	}
	return out
}

// wsObjCaptureOutcome replays one capture of the row in dir; pcap is its
// path.
func wsObjCaptureOutcome(t *testing.T, sp wsObjSpace, dir, name, cmd, pcap, outName, errName string, rowRC int) string {
	t.Helper()
	// The shell built the words ($(...)) or fed stdin (< FILE, ip sr's
	// secret): the replay has neither.
	if strings.Contains(cmd, "$(") || strings.Contains(cmd, " < ") {
		return "shell"
	}
	rc := ExitOK
	if name == "ip" {
		rc = rowRC
	}
	errText := ""
	if b, err := os.ReadFile(filepath.Join(dir, errName)); err == nil {
		errText = string(b)
	}
	portid := uint32(0)
	if _, rest, ok := strings.Cut(cmd, " netns "); sp.netnsPortid && ok && rest != "" {
		portid = wsObjMainPortid(t, pcap)
	}
	r := wsObjReplay(t, pcap, cmd, portid)
	ipWrites, refused := wsObjIPWrites(t, pcap, sp.writeTypes, sp.proto)
	if sp.genl {
		g, gRefused := wsObjIPGenlWrites(t, pcap)
		ipWrites, refused = append(ipWrites, g...), refused || gRefused
	}
	return wsObjOutcome(r, rc, mustReadFile(t, filepath.Join(dir, outName)), errText, ipWrites, refused)
}

func TestWsObjArgv(t *testing.T) {
	tests := []struct {
		description string
		cmd         string
		expected    string
	}{
		{"positive: plain words", "ip xfrm state list", "[ip xfrm state list]"},
		{"positive: a quoted algorithm loses its quotes", `ip x enc "cbc(aes)" 0x01`, "[ip x enc cbc(aes) 0x01]"},
		{"boundary: nothing", "", "[]"},
		{"corner: runs of spaces are one separator", "ip  link   show", "[ip link show]"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			if got := fmt.Sprint(wsObjArgv(tc.cmd)); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
}
