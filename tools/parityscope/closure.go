package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

// guestRoots are the commands whose Go closure the parity guest runs: goip,
// the comparator and the row loop. The capture helper, xtcp2-nlcap, is a nix
// script (nix/microvms/netlink-capture.nix).
var guestRoots = []string{"cmd/goip", "cmd/goip-parity", "cmd/goip-parity-run"}

// errNoModule is a go.mod with no module line.
var errNoModule = errors.New("go.mod has no module line")

const embedDirectiveCst = "//go:embed "

// readGuest walks the closure of guestRoots in tree, by each package's
// non-test imports, and collects the go:embed patterns of the packages in
// it. Build constraints are not read: a file another tag builds counts too.
func readGuest(tree fs.FS) (guest, error) {
	mod, err := modulePath(tree)
	if err != nil {
		return guest{}, err
	}
	closure := map[string]bool{}
	embeds := map[string][]string{}
	queue := append([]string(nil), guestRoots...)
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		if closure[dir] {
			continue
		}
		closure[dir] = true
		imports, pats, err := readPackage(tree, dir)
		if err != nil {
			return guest{}, err
		}
		embeds[dir] = pats
		for _, imp := range imports {
			if rel, ok := strings.CutPrefix(imp, mod+"/"); ok && !closure[rel] {
				queue = append(queue, rel)
			}
		}
	}
	return guest{closure: closure, embedded: embeddedBy(embeds)}, nil
}

func modulePath(tree fs.FS) (string, error) {
	b, err := fs.ReadFile(tree, "go.mod")
	if err != nil {
		return "", fmt.Errorf("read go.mod: %w", err)
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		if m, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "module "); ok {
			return strings.Trim(strings.TrimSpace(m), `"`), nil
		}
	}
	return "", errNoModule
}

// readPackage lists dir's non-test imports and go:embed patterns.
func readPackage(tree fs.FS, dir string) (imports, embeds []string, err error) {
	ents, err := fs.ReadDir(tree, dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", dir, err)
	}
	fset := token.NewFileSet()
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, testSuffixCst) {
			continue
		}
		p := path.Join(dir, n)
		src, err := fs.ReadFile(tree, p)
		if err != nil {
			return nil, nil, fmt.Errorf("read %s: %w", p, err)
		}
		f, err := parser.ParseFile(fset, p, src, parser.ImportsOnly)
		if err != nil {
			return nil, nil, fmt.Errorf("parse %s: %w", p, err)
		}
		for _, im := range f.Imports {
			if v, err := strconv.Unquote(im.Path.Value); err == nil {
				imports = append(imports, v)
			}
		}
		embeds = append(embeds, embedPatterns(src)...)
	}
	return imports, embeds, nil
}

// embedPatterns are the patterns of src's //go:embed lines.
func embedPatterns(src []byte) []string {
	var out []string
	sc := bufio.NewScanner(bytes.NewReader(src))
	for sc.Scan() {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), embedDirectiveCst); ok {
			out = append(out, strings.Fields(rest)...)
		}
	}
	return out
}

// embeddedBy reports whether a path matches a pattern its package embeds: a
// glob in the package directory, or a directory it embeds whole.
func embeddedBy(embeds map[string][]string) func(string) bool {
	return func(p string) bool {
		for dir, pats := range embeds {
			rel, ok := strings.CutPrefix(p, dir+"/")
			if !ok {
				continue
			}
			for _, pat := range pats {
				pat = strings.TrimPrefix(pat, "all:")
				if m, err := path.Match(pat, rel); err == nil && m {
					return true
				}
				if strings.HasPrefix(rel, pat+"/") {
					return true
				}
			}
		}
		return false
	}
}
