//go:build goip_write

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

// goipPkgCst is internal/goip's import path; its top-level files are the ones
// named by object.
const goipPkgCst = "github.com/randomizedcoder/xtcp2/internal/goip/"

// sharedCst is the coverage bucket for goip code that serves every object:
// the dispatcher, the option parser, render/, req/, model/ and the rest.
const sharedCst = "(shared)"

// coverCounts is one object's statements, from a coverage profile.
type coverCounts struct {
	Statements int
	Covered    int
}

// errBadProfile is a profile line that is not `file:l.c,l.c stmts count`.
var errBadProfile = errors.New("bad coverage profile line")

// fileWords are goip file-name words that name an object but are not its
// name or an abbreviation of it.
var fileWords = map[string]string{
	"ipstats": "stats",
	"tunnel6": "tunnel",
}

// fileObject is the object a goip source file serves: obj_<object>[_…].go
// and <object>_….go, by the same matching ip uses for objects; a file in a
// subpackage, or whose first word is no object, is shared.
func fileObject(file string) string {
	rel, ok := strings.CutPrefix(file, goipPkgCst)
	if !ok || strings.Contains(rel, "/") {
		return sharedCst
	}
	stem := strings.TrimSuffix(rel, ".go")
	stem = strings.TrimPrefix(stem, "obj_")
	word, _, _ := strings.Cut(stem, "_")
	if obj, ok := fileWords[word]; ok {
		return obj
	}
	obj := rowObject([]string{word})
	if strings.HasPrefix(obj, "?") || obj == noObjectCst {
		return sharedCst
	}
	return obj
}

// readProfile reads a `go test -coverprofile` profile and sums its
// statements by object. A block that appears more than once (one per test
// binary under -coverpkg) counts once, covered if any copy ran.
func readProfile(r io.Reader) (map[string]*coverCounts, error) {
	type block struct {
		stmts   int
		covered bool
	}
	blocks := map[string]*block{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || (n == 1 && strings.HasPrefix(line, "mode:")) {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 3 || !strings.Contains(f[0], ":") {
			return nil, fmt.Errorf("line %d %q: %w", n, line, errBadProfile)
		}
		stmts, err1 := strconv.Atoi(f[1])
		count, err2 := strconv.Atoi(f[2])
		if err1 != nil || err2 != nil || stmts < 0 || count < 0 {
			return nil, fmt.Errorf("line %d %q: %w", n, line, errBadProfile)
		}
		b := blocks[f[0]]
		if b == nil {
			b = &block{stmts: stmts}
			blocks[f[0]] = b
		}
		b.covered = b.covered || count > 0
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading profile: %w", err)
	}
	out := map[string]*coverCounts{}
	for key, b := range blocks {
		file, _, _ := strings.Cut(key, ":")
		if !strings.HasPrefix(file, goipPkgCst) || path.Ext(file) != ".go" {
			continue
		}
		obj := fileObject(file)
		c := out[obj]
		if c == nil {
			c = &coverCounts{}
			out[obj] = c
		}
		c.Statements += b.stmts
		if b.covered {
			c.Covered += b.stmts
		}
	}
	return out, nil
}
