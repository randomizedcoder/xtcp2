//go:build goip_write

package goip

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
	"golang.org/x/sys/unix"
)

// The W17 rows (tools/nlcapgen matrix_selx.go), the show and flush
// selectors, each run through goip over its own capture. Only ip's exact
// requests are answered, so a filter that is missing from a dump, or a name
// looked up another way, fails.

// selxReplay answers a request with the replies that follow the same bytes
// in a capture, seq and pid aside. Each recorded request answers once.
type selxReplay struct {
	capt nlparity.Capture
	used map[int]bool // by index into capt.Msgs
	sent [][]byte
}

func newSelxReplay(t *testing.T, pcap string) *selxReplay {
	t.Helper()
	capt, err := nlparity.ParseRouteCaptureFile(pcap)
	if err != nil {
		t.Fatal(err)
	}
	return &selxReplay{capt: capt, used: map[int]bool{}}
}

func (r *selxReplay) answer(request []byte, msgType uint16, whole bool) ([][]byte, error) {
	want := zeroSeqPidCopy(request)
	r.sent = append(r.sent, want)
	msgs := r.capt.Msgs()
	for i, m := range msgs {
		if r.used[i] || !m.IsRequest() || !bytes.Equal(capturedRequest(m), want) {
			continue
		}
		r.used[i] = true
		var out [][]byte
		for _, rep := range msgs[i+1:] {
			// Each of ip's sockets counts from the clock, so a seq repeats.
			if rep.Hdr.Seq != m.Hdr.Seq {
				continue
			}
			if rep.IsRequest() {
				break
			}
			switch rep.Hdr.Type {
			case msgType:
				if whole {
					out = append(out, wholeMsg(rep.Hdr, rep.Body))
				} else {
					out = append(out, bytes.Clone(rep.Body))
				}
			case unix.NLMSG_ERROR:
				if errno := -int32(binary.LittleEndian.Uint32(rep.Body[:4])); errno != 0 {
					return nil, fmt.Errorf("talk: %w", syscall.Errno(errno))
				}
			case unix.NLMSG_DONE:
				if err := xtcpnl.DoneErr(rep.Body); err != nil {
					return nil, fmt.Errorf("goip: dump: %w", err)
				}
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("%w: ip did not send %x", ErrNoReplay, want)
}

func (r *selxReplay) Dump(request []byte, msgType uint16) ([][]byte, error) {
	return r.answer(request, msgType, false)
}

func (r *selxReplay) DumpMsgs(request []byte, msgType uint16) ([][]byte, error) {
	return r.answer(request, msgType, true)
}

func (r *selxReplay) Talk(request []byte, msgType uint16) ([]byte, error) {
	out, err := r.answer(request, msgType, false)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, ErrNoReplay
	}
	return out[0], nil
}

// selxLines is s's lines, sorted for `ip neigh`, which prints the kernel's
// hash order where goip sorts.
func selxLines(cmd, s string) []string {
	lines := strings.Split(s, "\n")
	if strings.Contains(cmd, " neigh ") {
		slices.Sort(lines)
	}
	return lines
}

// TestWsSelx runs every selx row through goip: ip's requests in ip's order,
// then ip's stdout and ip's words on stderr. A flush's deletes are what goip
// writes, compared after its dumps.
//
// go test -tags goip_write ./internal/goip/ -run TestWsSelx
func TestWsSelx(t *testing.T) {
	useLLMap720(t)
	useQlen720(t)
	root := filepath.Join(wsCorpusDir731, "selx")
	ents, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != 63 {
		t.Errorf("%d rows, want 63", len(ents))
	}
	for _, e := range ents {
		t.Run(e.Name(), func(t *testing.T) {
			dir := filepath.Join(root, e.Name())
			var row struct {
				wsRowFile
				Desc string `json:"desc"`
			}
			if err := json.Unmarshal([]byte(mustReadFile(t, filepath.Join(dir, "cmd.json"))), &row); err != nil {
				t.Fatal(err)
			}
			t.Logf("%s; expected: ip's requests and output, rc %d", row.Desc, row.Result.RC)
			out := filepath.Join(t.TempDir(), "write.bin")
			t.Setenv(writeOutEnvCst, out)

			src := newSelxReplay(t, filepath.Join(dir, "ip.pcap"))
			rc, stdout, stderr := selxRun(t, src, row.Cmd)

			if (rc == ExitOK) != (row.Result.RC == 0) {
				t.Errorf("rc %d, ip's %d; stderr %q", rc, row.Result.RC, stderr)
			}
			if got, want := selxLines(row.Cmd, stdout), selxLines(row.Cmd, mustReadFile(t, filepath.Join(dir, "ip.out"))); !slices.Equal(got, want) {
				t.Errorf("stdout\n got %q\nwant %q", got, want)
			}
			if want := strings.TrimSpace(mustReadFile(t, filepath.Join(dir, "ip.err"))); !strings.Contains(stderr, want) {
				t.Errorf("stderr = %q, want ip's %q in it", stderr, want)
			}

			sent := src.sent
			if b, err := os.ReadFile(out); err == nil {
				msgs, err := nlparity.ParseWriteRequests(b)
				if err != nil {
					t.Fatal(err)
				}
				for _, m := range msgs {
					sent = append(sent, capturedRequest(m))
				}
			}
			selxCompareRequests(t, src.capt, sent, strings.Contains(row.Cmd, " flush "))
		})
	}
}

// selxRun is run's tail over src.
func selxRun(t *testing.T, src Source, cmd string) (rc int, stdout, stderr string) {
	t.Helper()
	o, args, err := parseOptions(wsObjArgv(cmd)[1:])
	if err != nil {
		t.Fatal(err)
	}
	var outBuf, errBuf bytes.Buffer
	c := newRunCtx(nil, &outBuf, &errBuf)
	c.src = src
	c.apply(&o)
	obj, err := resolveInvocation(c, args)
	if err != nil {
		t.Fatal(err)
	}
	if err := obj.run(c, args[1:]); err != nil {
		fmt.Fprintf(&errBuf, "goip: %v\n", err)
		return exitCodeOf(err), outBuf.String(), errBuf.String()
	}
	return ExitOK, outBuf.String(), errBuf.String()
}

// selxCompareRequests holds sent to ip's requests. A flush in ip deletes as
// it dumps, and dumps again until nothing is left; goip dumps once and writes
// the deletes after, so there the two are compared as sets.
func selxCompareRequests(t *testing.T, capt nlparity.Capture, sent [][]byte, flush bool) {
	t.Helper()
	text := func(reqs [][]byte) []string {
		out := make([]string, 0, len(reqs))
		for _, r := range reqs {
			out = append(out, hex.EncodeToString(r))
		}
		if flush {
			slices.Sort(out)
			out = slices.Compact(out)
		}
		return out
	}
	requests := capt.Requests()
	ip := make([][]byte, 0, len(requests))
	for _, m := range requests {
		ip = append(ip, capturedRequest(m))
	}
	if got, want := text(sent), text(ip); !slices.Equal(got, want) {
		t.Errorf("requests\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
}
