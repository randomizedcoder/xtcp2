package gotc

import (
	"bufio"
	"bytes"
	"strings"
	"testing"
)

// TestArgMem is the argv memory simple's 32-byte copy reads (W189): the
// command line's words, and getline's buffer across batch lines.
//
// go test ./internal/gotc/ -run TestArgMem
func TestArgMem(t *testing.T) {
	tests := []struct {
		description string
		lines       []string // batch lines; one entry with no newline is a command line
		word        int      // the word of the last line read from
		expected    struct {
			b     string // the 12 bytes from it
			known int
		}
	}{
		{"positive: a command line's words, each with its NUL", []string{"actions add action simple sdata hi index 7"}, 5,
			argExp("hi\x00index\x007\x00", 11)},
		{"positive: a batch line, makeargs' NULs at each separator", []string{"a sdata hi index 2\n"}, 2,
			argExp("hi\x00index\x002\x00\x00", 12)},
		{"negative: a word not in argv is itself and its NUL", nil, -1, argExp("zz\x00", 3)},
		{"boundary: the last word on a command line, then nothing known", []string{"sdata hello"}, 1,
			argExp("hello\x00", 6)},
		{"boundary: a longer earlier line's leftover follows the line's NUL",
			[]string{"x sdata LLLLLLLLLLLL index 1\n", "x sdata hi\n"}, 2, argExp("hi\x00\x00LLLLLLLL", 12)},
		{"corner: a comment's # is a NUL; what follows it stays",
			[]string{"x sdata hi #note\n"}, 2, argExp("hi\x00\x00note\n\x00", 10)},
		{"corner: a continuation leaves nothing known past the joined line",
			[]string{"x sdata LLLLLLLLLLLLLLLLLLLLLL\n", "x sdata hi \\\n", "y\n"}, 2, argExp("hi\x00y\x00\x00", 6)},
		{"corner: several spaces: only the first after a word is a NUL", []string{"x sdata hi  index\n"}, 2,
			argExp("hi\x00 index\x00\x00", 11)},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			r := &runner{stderr: &bytes.Buffer{}}
			var argv []string
			switch {
			case len(tc.lines) == 1 && !strings.HasSuffix(tc.lines[0], "\n"):
				argv = strings.Fields(tc.lines[0])
				r.mem = cmdlineMem(argv)
			case len(tc.lines) > 0:
				br := bufio.NewReader(strings.NewReader(strings.Join(tc.lines, "")))
				lineno := 0
				for {
					line, ok := r.getcmdline(br, &lineno)
					if !ok {
						break
					}
					var offs, nuls []int
					var err error
					if argv, offs, nuls, err = r.makeargs(line); err != nil {
						t.Fatal(err)
					}
					r.mem = r.lineMem.args(argv, offs, nuls)
				}
			}
			words := []string{"zz"}
			if tc.word >= 0 {
				words = argv[tc.word:]
			}
			out, known := r.mem.bytesAt(words, 12)
			want := append([]byte(tc.expected.b), make([]byte, 12-len(tc.expected.b))...)
			if !bytes.Equal(out, want) || known != tc.expected.known {
				t.Errorf("got %q (%d known), want %q (%d)", out, known, want, tc.expected.known)
			}
		})
	}
}

func argExp(b string, known int) struct {
	b     string
	known int
} {
	return struct {
		b     string
		known int
	}{b, known}
}

// TestArgMemNul is a parser's NUL written into argv's memory: at the word's
// offset when the word is argv's, nothing otherwise.
func TestArgMemNul(t *testing.T) {
	tests := []struct {
		description string
		word        int    // the argv word written into; -1 is a word not argv's
		k           int    // the byte, or for nulEach the count
		each        byte   // nulEach's byte; 0 is nul
		expected    string // the memory after
	}{
		{"positive: a byte inside the word", 1, 1, 0, "ab\x00a\x00f\x00c:d:e\x00"},
		{"positive: nulEach cuts the first n colons", 2, 1, ':', "ab\x00a/f\x00c\x00d:e\x00"},
		{"negative: a word that is not argv's changes nothing", -1, 0, 0, "ab\x00a/f\x00c:d:e\x00"},
		{"negative: a negative byte changes nothing", 1, -1, 0, "ab\x00a/f\x00c:d:e\x00"},
		{"boundary: the word's last byte", 1, 2, 0, "ab\x00a/\x00\x00c:d:e\x00"},
		{"boundary: k at the word's length (its own NUL) changes nothing", 0, 2, 0, "ab\x00a/f\x00c:d:e\x00"},
		{"corner: nulEach with more than there are cuts them all", 2, 9, ':', "ab\x00a/f\x00c\x00d\x00e\x00"},
		{"corner: nulEach with none asked changes nothing", 2, 0, ':', "ab\x00a/f\x00c:d:e\x00"},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			argv := []string{"ab", "a/f", "c:d:e"}
			m := cmdlineMem(argv)
			words := []string{"zz"}
			if tc.word >= 0 {
				words = argv[tc.word:]
			}
			if tc.each != 0 {
				m.nulEach(words, tc.each, tc.k)
			} else {
				m.nul(words, tc.k)
			}
			if string(m.b) != tc.expected {
				t.Errorf("memory %q, want %q", m.b, tc.expected)
			}
		})
	}
}
