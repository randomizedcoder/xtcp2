//go:build goip_write

package goip

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/randomizedcoder/xtcp2/internal/cmdbatch"
	"github.com/randomizedcoder/xtcp2/internal/goip/render"
)

// batxRowsCst is how many rows the family has.
const batxRowsCst = 36

// reBatxCmd is a batx row's command: the lines through printf or echo, then
// ip, then a tail.
var reBatxCmd = regexp.MustCompile(`^(?:printf '([^']*)' \| |echo ([^|]*) \| )?ip ([^|]*?)( \| tail -c 4)?$`)

// batxMaddr are the rows that read /proc, which a capture does not hold. The
// parity matrix has them.
var batxMaddr = []string{"maddr-dev", "maddr-dup"}

// TestWsBatx holds goip to ip's requests, stdout, stderr and status on every
// batx row.
//
// go test -tags goip_write ./internal/goip/ -run TestWsBatx
func TestWsBatx(t *testing.T) {
	useLLMap720(t)
	useQlen720(t)
	useIP730(t)
	prev := render.RenderNhDstPort
	render.RenderNhDstPort = true
	t.Cleanup(func() { render.RenderNhDstPort = prev })
	root := filepath.Join(wsCorpusDir731IP730, "batx")
	ents, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(ents) != batxRowsCst {
		t.Errorf("%d rows, want %d", len(ents), batxRowsCst)
	}
	for _, e := range ents {
		t.Run(e.Name(), func(t *testing.T) {
			if slices.Contains(batxMaddr, e.Name()) {
				t.Skip("reads /proc")
			}
			dir := filepath.Join(root, e.Name())
			var row struct {
				wsRowFile
				Desc string `json:"desc"`
			}
			if err := json.Unmarshal([]byte(mustReadFile(t, filepath.Join(dir, "cmd.json"))), &row); err != nil {
				t.Fatal(err)
			}
			t.Logf("%s; expected: ip's requests and output, rc %d", row.Desc, row.Result.RC)
			m := reBatxCmd.FindStringSubmatch(row.Cmd)
			if m == nil {
				t.Fatalf("cannot read the command %q", row.Cmd)
			}
			in := strings.NewReplacer(`\\`, `\`, `\n`, "\n").Replace(m[1])
			if m[2] != "" {
				in = m[2] + "\n"
			}
			o, _, err := parseOptions(strings.Fields(m[3]))
			if err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			var rc int
			src := newSelxReplay(t, filepath.Join(dir, "ip.pcap"))
			if o.batchFile == "-" {
				c := newRunCtx(nil, &stdout, &stderr)
				c.src = &batxReplay{selxReplay: src, linkMap: linkMapCache{on: true}}
				rc = c.batchLines(&o, cmdbatch.NewReader(strings.NewReader(in)))
			} else {
				t.Setenv("GOIP_REPLAY", nexthopDumpPcap)
				rc = run(strings.Fields(m[3]), nil, &stdout, &stderr)
			}
			selxCompareRequests(t, src.capt, src.sent, false)
			got, want := stdout.String(), mustReadFile(t, filepath.Join(dir, "ip.out"))
			if m[4] != "" { // the shell's status is tail's
				got, rc = got[max(0, len(got)-4):], row.Result.RC
			}
			sortBy := strings.ReplaceAll(row.Cmd, "'", " ") // a quote hides the first word
			if got, want := selxLines(sortBy, got), selxLines(sortBy, want); !slices.Equal(got, want) {
				t.Errorf("stdout\n got %q\nwant %q", got, want)
			}
			if rc != row.Result.RC {
				t.Errorf("rc %d, want ip's %d; stderr %q", rc, row.Result.RC, stderr.String())
			}
			failed := func(s string) []string {
				return regexp.MustCompile(`Command failed \S+`).FindAllString(s, -1)
			}
			ipErr := mustReadFile(t, filepath.Join(dir, "ip.err"))
			if got, want := failed(stderr.String()), failed(ipErr); !slices.Equal(got, want) {
				t.Errorf("failed lines %q, want %q", got, want)
			}
			if (stderr.Len() == 0) != (ipErr == "") {
				t.Errorf("stderr %q, ip's %q", stderr.String(), ipErr)
			}
		})
	}
}

// batxReplay is a selxReplay with the batch's one link map dump.
type batxReplay struct {
	*selxReplay
	linkMap linkMapCache
}

func (r *batxReplay) Dump(request []byte, msgType uint16) ([][]byte, error) {
	if kept, ok := r.linkMap.get(request); ok {
		return kept, nil
	}
	out, err := r.selxReplay.Dump(request, msgType)
	if err != nil {
		return nil, err
	}
	r.linkMap.put(request, out)
	return out, nil
}
