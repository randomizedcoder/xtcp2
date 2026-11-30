package gotc

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGotcEmatchReadbacks replays each tcematch row's readback (`tc -d
// filter show`, captured after the write) through gotc's read side and
// holds its stdout to tc's: every tree tc wrote and the kernel kept prints
// as tc prints it (21W).
//
// go test ./internal/gotc/ -run TestGotcEmatchReadbacks
func TestGotcEmatchReadbacks(t *testing.T) {
	dirs, err := filepath.Glob("../../pkg/xtcpnl/testdata/*/ws/tcematch/*")
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) == 0 {
		t.Fatal("no tcematch corpus")
	}
	pschedContent = readFile(t, pschedRow)
	n := 0
	for _, dir := range dirs {
		dir, err := filepath.Abs(dir)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(dir, "cmd.json"))
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			ID       string `json:"id"`
			Readback []struct {
				Cmd  string `json:"cmd"`
				Name string `json:"name"`
			} `json:"readback"`
		}
		if err := json.Unmarshal(b, &c); err != nil {
			t.Fatal(err)
		}
		if len(c.Readback) != 1 {
			continue
		}
		pcap := filepath.Join(dir, "netlink_route_"+c.Readback[0].Name+".pcap")
		if _, err := os.Stat(pcap); err != nil {
			continue
		}
		n++
		t.Run(c.ID, func(t *testing.T) {
			src, err := NewReplaySource(pcap)
			if err != nil {
				t.Fatal(err)
			}
			args := shellWords(c.Readback[0].Cmd)[1:]
			var out, errb bytes.Buffer
			t.Chdir(dir)
			rc := run(config{src: src, sys: testSys(t, dir)}, args, &out, &errb)
			want := readFile(t, filepath.Join(dir, c.Readback[0].Name+".out"))
			// stdout only: dump.out holds no stderr or rc. ec-137's dump
			// ends in the kernel's "Buffer too small for object" (EMSGSIZE),
			// rc 1, for tc and gotc alike.
			if out.String() != want {
				t.Fatalf("%s: rc %d stderr %q\n got  %q\n want %q", c.Readback[0].Cmd, rc, errb.String(), out.String(), want)
			}
			if strings.Contains(errb.String(), "not implemented") {
				t.Fatalf("refused: %s", errb.String())
			}
		})
	}
	if n == 0 {
		t.Fatal("no readbacks")
	}
	t.Logf("replayed %d readbacks", n)
}
