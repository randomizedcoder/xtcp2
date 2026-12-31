//go:build goip_write

package parityrun

import (
	"path/filepath"
	"testing"
	"time"
)

func TestShell(t *testing.T) {
	const long = 20 * time.Second
	type result struct {
		rc  int
		out string
	}
	tests := []struct {
		description string
		command     string
		limit       time.Duration
		expected    result
	}{
		{"positive: stdout and stderr, in order", "echo a; echo b >&2; echo c", long, result{0, "a\nb\nc"}},
		{"positive: the exit status", "echo a; exit 3", long, result{3, "a"}},
		{"boundary: no output", ":", long, result{0, ""}},
		{"boundary: an empty command", "", long, result{0, ""}},
		{"negative: no such program", "no-such-program 2>/dev/null", long, result{127, ""}},
		{"negative: a command over its limit has no exit code", "echo a; sleep 30", 300 * time.Millisecond, result{NoExit, "a"}},
		{"negative: nor does one whose child ignores the shell's end", "(trap '' TERM; sleep 30); :", 300 * time.Millisecond, result{NoExit, ""}},
		{"corner: ended by a signal, as $? gives it", "kill -9 $$", long, result{137, ""}},
		{"corner: stdin is empty", "cat; echo end", long, result{0, "end"}},
		{"corner: a helper left running does not hold the runner up", "sleep 5 & echo a", long, result{0, "a"}},
		{"corner: and its late output is not the next command's", "(sleep 0.2; echo late) & :", long, result{0, ""}},
		{"corner: a command after that one", "sleep 0.5; echo b", long, result{0, "b"}},
	}
	sh := Shell{Scratch: filepath.Join(t.TempDir(), "out")}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			start := time.Now()
			rc, out, err := sh.Run(tt.command, tt.limit)
			if err != nil {
				t.Fatal(err)
			}
			if got := (result{rc, out}); got != tt.expected {
				t.Errorf("got %+v, expected %+v", got, tt.expected)
			}
			if took := time.Since(start); took > 4*time.Second {
				t.Errorf("took %s", took)
			}
		})
	}
	t.Run("negative: nowhere to put the output", func(t *testing.T) {
		if _, _, err := (Shell{Scratch: filepath.Join(t.TempDir(), "no", "out")}).Run(":", long); err == nil {
			t.Error("no error")
		}
	})
}
