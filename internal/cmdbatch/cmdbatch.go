// Package cmdbatch reads iproute2 batch files: lib/utils.c's getcmdline and
// makeargs, with their quirks.
package cmdbatch

import (
	"bufio"
	"errors"
	"io"
	"strings"
)

// MaxArgs is MAX_ARGS: makeargs refuses a line's 512th word.
const MaxArgs = 512

var (
	// ErrMissingContinuation is a last line ending in a backslash. getcmdline
	// reports it as the end of input, so do_batch ends with what it has.
	ErrMissingContinuation = errors.New("missing continuation line")
	// ErrTooManyArgs and ErrUnterminated end the process with status 1.
	ErrTooManyArgs  = errors.New("too many arguments to command")
	ErrUnterminated = errors.New("unterminated quoted string")
)

// Reader splits a batch file into commands.
type Reader struct {
	br *bufio.Reader
	// line is cmdlineno, the last line read.
	line int
}

// NewReader reads commands from r.
func NewReader(r io.Reader) *Reader {
	return &Reader{br: bufio.NewReader(r)}
}

// Line is the number of the last line read, counted from 1.
func (r *Reader) Line() int { return r.line }

// Rest is the unread input, which a command that reads stdin shares with
// the batch: `route restore` in a batch reads the lines after it.
func (r *Reader) Rest() io.Reader { return r.br }

// Next is the next command's words, blank lines skipped, or io.EOF.
func (r *Reader) Next() ([]string, error) {
	for {
		line, err := r.command()
		if err != nil {
			return nil, err
		}
		words, err := Split(line)
		if err != nil || len(words) > 0 {
			return words, err
		}
	}
}

// getline is glibc's: the next line with its newline, or a last one
// without. A read error ends the input, as EOF does.
func (r *Reader) getline() (string, bool) {
	s, err := r.br.ReadString('\n')
	if s == "" && err != nil {
		return "", false
	}
	r.line++
	// The C string functions see a line up to its first NUL.
	s, _, _ = strings.Cut(s, "\x00")
	s, _, _ = strings.Cut(s, "#")
	return s, true
}

// command is getcmdline: a line cut at its first '#', quoted or not, and
// joined to the next one while it holds a backslash and newline.
func (r *Reader) command() (string, error) {
	line, ok := r.getline()
	if !ok {
		return "", io.EOF
	}
	for {
		i := strings.Index(line, "\\\n")
		if i < 0 {
			return line, nil
		}
		next, ok := r.getline()
		if !ok {
			return "", ErrMissingContinuation
		}
		line = line[:i] + next
	}
}

// Split is makeargs: words end at a space, tab, CR or newline. A word that
// starts with a quote runs to the next same quote, which ends it even when
// more text follows.
func Split(line string) ([]string, error) {
	const space = " \t\r\n"
	var words []string
	for {
		line = strings.TrimLeft(line, space)
		if line == "" {
			return words, nil
		}
		if len(words) >= MaxArgs-1 {
			return nil, ErrTooManyArgs
		}
		end := strings.IndexAny(line, space)
		if q := line[0]; q == '\'' || q == '"' {
			line = line[1:]
			if end = strings.IndexByte(line, q); end < 0 {
				return nil, ErrUnterminated
			}
		}
		if end < 0 {
			return append(words, line), nil
		}
		words = append(words, line[:end])
		line = line[end+1:]
	}
}
