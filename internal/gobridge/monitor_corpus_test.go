package gobridge

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/internal/nlmon"
	"golang.org/x/sys/unix"
)

// monitorCorpus is the brmonitor space (gobridge 25C), apart from the
// ws/bridge* glob the shows replay.
const monitorCorpus = "../../pkg/xtcpnl/testdata/7_3_1/ws/brmonitor"

// monitorRows pins the brmonitor corpus: every row, and the live ones.
var monitorRows = struct{ all, live int }{44, 18}

// monitorStampRe matches print_timestamp's line; bridge has no -tshort.
var monitorStampRe = regexp.MustCompile(`(?m)^Timestamp: .* usec$`)

func maskStamps(s string) string { return monitorStampRe.ReplaceAllString(s, "Timestamp: STAMP") }

// checkTriggerAfterDump fails a live row whose trigger ran before bridge's
// ll_init_map dump ended: a notification ahead of the dump's NLMSG_DONE.
// rtnl_dump_filter drops what is not the dump's, so such a capture can lose
// events and still match its ERE; xtcp2-nl-brmon-ws waits for rtnl_listen
// to prevent it.
func checkTriggerAfterDump(t *testing.T, pcap string) {
	t.Helper()
	msgs, err := nlmon.PcapMsgs(pcap)
	if err != nil {
		t.Fatal(err)
	}
	end := nlmon.DumpEnd(msgs, unix.RTM_GETLINK)
	if end == 0 {
		t.Fatalf("%s: no link dump", pcap)
	}
	for _, i := range nlmon.Notifications(msgs) {
		if i < end {
			t.Fatalf("%s: notification %d, type %d, comes before the dump ends at %d", pcap, i, msgs[i].Hdr.Type, end)
		}
	}
}

// shellWords splits a command line the way sh -c reads the rows: words
// apart on spaces, '...' quoting, and "..." quoting with sh's backslash
// escapes of $ ` " \ inside it. A quoted empty string is a word. It is
// gotc's.
func shellWords(s string) []string {
	var out []string
	var w strings.Builder
	in := false
	var quote byte // 0, '\'' or '"'
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case quote == '"' && c == '\\' && i+1 < len(s) && strings.IndexByte("$`\"\\", s[i+1]) >= 0:
			i++
			w.WriteByte(s[i])
		case quote != 0:
			w.WriteByte(c)
		case c == '\'' || c == '"':
			quote, in = c, true
		case c == ' ':
			if in {
				out = append(out, w.String())
				w.Reset()
				in = false
			}
		default:
			w.WriteByte(c)
			in = true
		}
	}
	if in {
		out = append(out, w.String())
	}
	return out
}

// TestGobridgeMonitorCorpus replays every brmonitor row (gobridge 25R):
// the live rows with the monitor's arguments from the helper's first word,
// the rest as they are, each in its own directory (file rows name m.bin,
// batch rows b.txt). stdout, stderr and the exit status are held to
// bridge's once the stamps are masked. An offline row must ask every
// request it recorded; a live row's capture holds the trigger's too.
//
// go test ./internal/gobridge/ -run TestGobridgeMonitorCorpus
func TestGobridgeMonitorCorpus(t *testing.T) {
	t.Setenv("GOBRIDGE_NOW", "2026-12-03T10:00:00Z")
	// print_nlmsg_timestamp is ctime, the local zone, and the guest's is
	// UTC: a file's TSTAMP record reads as the capture printed it. The
	// test is sequential, so no other test reads time.Local meanwhile.
	local := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = local })
	base, err := filepath.Abs(monitorCorpus)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	rows, live := 0, 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(base, e.Name())
		c := readCmdJSON(t, dir)
		rows++
		words := shellWords(c.Cmd)
		isLive := len(words) > 0 && words[0] == "xtcp2-nl-brmon-ws"
		if isLive {
			live++
		}
		t.Run(e.Name(), func(t *testing.T) {
			if c.Result.Status != "OK" {
				t.Fatalf("row status %s", c.Result.Status)
			}
			var args []string
			switch {
			case isLive && len(words) >= 3:
				args = strings.Fields(words[1])
			case len(words) > 0 && words[0] == "bridge":
				args = words[1:]
			default:
				t.Fatalf("cmd %q is neither bridge nor the helper", c.Cmd)
			}
			if isLive {
				checkTriggerAfterDump(t, filepath.Join(dir, "ip.pcap"))
			}
			t.Chdir(dir)
			got := replayIn(t, dir, strings.NewReader(""), args...)
			wantRC, err := strconv.Atoi(strings.TrimSpace(readFile(t, filepath.Join(dir, "ip.rc"))))
			if err != nil {
				t.Fatal(err)
			}
			want := result{
				stdout: maskStamps(readFile(t, filepath.Join(dir, "ip.out"))),
				stderr: maskStamps(readFile(t, filepath.Join(dir, "ip.err"))),
				rc:     wantRC,
			}
			got.stdout, got.stderr = maskStamps(got.stdout), maskStamps(got.stderr)
			if isLive {
				got.pending = 0
			}
			if got != want {
				t.Fatalf("%s\n got  %#v\n want %#v", c.Cmd, got, want)
			}
		})
	}
	if rows != monitorRows.all || live != monitorRows.live {
		t.Errorf("%d rows, %d live; want %d, %d", rows, live, monitorRows.all, monitorRows.live)
	}
}
