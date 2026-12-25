//go:build goip_write

// goipcov
//
// Generates the "goip ↔ ip parity at a glance" tables in
// docs/netlink/coverage-status.md:
//   - by goip object, the parity matrix's rows, gated rows, write rows and
//     allowlist entries, and the corpus's tracked .pcap files and workbench
//     rows;
//   - the other tools' captures;
//   - the forms goip refuses, each run through goip to prove it (surface.go);
//   - and, from a `go test -coverprofile` profile, internal/goip's unit-test
//     statement coverage by object.
//
// Usage:
//
//	goipcov -check                  the generated blocks are fresh (rc 0) or not (rc 1)
//	goipcov -write                  rewrite them
//	goipcov -write -cover FILE      rewrite them and the coverage block from FILE
//
// Every count comes from a file, read at run time (internal/goipparity's
// table, the embedded allowlist and the corpus). The doc's old hand-counted
// table went stale while its prose said "if this table and the file
// disagree, the file is right"; now the check fails instead.
//
// Exit codes: 0 ok, 1 a block is stale or a surface state is wrong, 2 a usage or input error.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/randomizedcoder/xtcp2/internal/goip"
	"github.com/randomizedcoder/xtcp2/internal/goipparity"
	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// Paths under the repo root.
const (
	docPathCst    = "docs/netlink/coverage-status.md"
	corpusPathCst = "pkg/xtcpnl/testdata"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) (rc int) {
	fs := flag.NewFlagSet("goipcov", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "the repository root")
	check := fs.Bool("check", false, "fail when a generated block is stale")
	write := fs.Bool("write", false, "rewrite the doc's generated blocks")
	cover := fs.String("cover", "", "with -write: a coverage profile for the coverage block")
	stamp := fs.String("stamp", "", "with -cover: the revision and date to record (default: git HEAD and today)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *check == *write || (*cover != "" && !*write) {
		fmt.Fprintln(stderr, "goipcov: exactly one of -check and -write; -cover needs -write")
		return 2
	}
	ctx := context.Background()
	repo, err := os.OpenRoot(*root)
	if err != nil {
		fmt.Fprintf(stderr, "goipcov: %v\n", err)
		return 2
	}
	defer func() {
		if cerr := repo.Close(); cerr != nil && rc == 0 {
			fmt.Fprintf(stderr, "goipcov: closing %s: %v\n", *root, cerr)
			rc = 2
		}
	}()
	r, err := buildReport(ctx, repo, *root)
	if err != nil {
		fmt.Fprintf(stderr, "goipcov: %v\n", err)
		return 2
	}
	data, err := repo.ReadFile(docPathCst)
	if err != nil {
		fmt.Fprintf(stderr, "goipcov: %v\n", err)
		return 2
	}
	doc := string(data)
	if bad := verifySurface(surface, goip.Probe); len(bad) > 0 {
		fmt.Fprintf(stderr, "goipcov: tools/goipcov/surface_forms.go is wrong:\n  %s\n", strings.Join(bad, "\n  "))
		return 1
	}
	blocks := []block{
		{beginCst, endCst, renderStatic(r)},
		{surfaceBeginCst, surfaceEndCst, renderSurface(surface)},
	}
	if *check {
		return checkDoc(doc, blocks, stdout, stderr)
	}
	out := doc
	for _, bl := range blocks {
		if out, err = replaceRegion(out, bl.begin, bl.end, bl.want); err != nil {
			break
		}
	}
	if err == nil && *cover != "" {
		out, err = writeCover(ctx, out, *root, *cover, *stamp, r.Objects)
	}
	if err != nil {
		fmt.Fprintf(stderr, "goipcov: %v\n", err)
		return 2
	}
	if err := writeKeepingMode(repo, docPathCst, out); err != nil {
		fmt.Fprintf(stderr, "goipcov: %v\n", err)
		return 2
	}
	fmt.Fprintf(stdout, "goipcov: wrote %s\n", docPathCst)
	return 0
}

// writeKeepingMode rewrites an existing file with the mode it already has.
func writeKeepingMode(root *os.Root, p, data string) error {
	st, err := root.Stat(p)
	if err != nil {
		return fmt.Errorf("stat %s: %w", p, err)
	}
	if err := root.WriteFile(p, []byte(data), st.Mode().Perm()); err != nil {
		return fmt.Errorf("writing %s: %w", p, err)
	}
	return nil
}

// checkDoc compares each of the doc's generated blocks with what it should be.
func checkDoc(doc string, blocks []block, stdout, stderr io.Writer) int {
	rc := 0
	for _, bl := range blocks {
		i, j, err := region(doc, bl.begin, bl.end)
		if err != nil {
			fmt.Fprintf(stderr, "goipcov: %s: %v\n", docPathCst, err)
			return 2
		}
		if got := doc[i:j]; got != bl.want {
			fmt.Fprintf(stderr, "goipcov: %s is stale at %s; run `go run -tags goip_write ./tools/goipcov -write`\n%s",
				docPathCst, bl.begin, diffLines(bl.want, got))
			rc = 1
		}
	}
	if rc == 0 {
		fmt.Fprintf(stdout, "goipcov: %s is fresh\n", docPathCst)
	}
	return rc
}

// buildReport reads every input the static block is rendered from.
func buildReport(ctx context.Context, repo *os.Root, root string) (r report, err error) {
	al, err := nlparity.EmbeddedAllowlist()
	if err != nil {
		return report{}, err
	}
	cmds := goipparity.Commands()
	m, err := countMatrix(cmds, al)
	if err != nil {
		return report{}, err
	}
	corpus := filepath.Join(root, corpusPathCst)
	files, err := listFiles(ctx, corpus)
	if err != nil {
		return report{}, err
	}
	corpusRoot, err := repo.OpenRoot(corpusPathCst)
	if err != nil {
		return report{}, fmt.Errorf("opening %s: %w", corpusPathCst, err)
	}
	defer func() {
		if cerr := corpusRoot.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("closing %s: %w", corpusPathCst, cerr)
		}
	}()
	c, sigs, err := countCorpus(files, readCorpusFile(corpusRoot))
	if err != nil {
		return report{}, err
	}
	captured, uncaptured := captureRows(cmds, sigs)
	kinds := map[string]int{}
	for _, e := range al.Entries {
		kinds[string(e.Kind)]++
	}
	return report{
		Objects: goip.ObjectNames(), Matrix: m, Corpus: c, Kinds: kinds,
		Captured: captured, Uncaptured: uncaptured,
	}, nil
}

// errNoStamp is a -cover run with no -stamp outside a git checkout.
var errNoStamp = errors.New("no -stamp and no git HEAD to stamp with")

// writeCover fills the coverage block from a profile.
func writeCover(ctx context.Context, doc, root, profile, stamp string, objects []string) (string, error) {
	cov, err := readProfileFile(profile)
	if err != nil {
		return "", err
	}
	if stamp == "" {
		out, err := exec.CommandContext(ctx, "git", "-C", root, "rev-parse", "--short", "HEAD").Output()
		if err != nil {
			return "", errNoStamp
		}
		stamp = fmt.Sprintf("`%s` on %s", strings.TrimSpace(string(out)), time.Now().UTC().Format(time.DateOnly))
	}
	return replaceRegion(doc, coverBeginCst, coverEndCst, renderCover(objects, cov, stamp))
}

// readProfileFile reads a coverage profile, opened through an os.Root on its
// directory.
func readProfileFile(profile string) (cov map[string]*coverCounts, err error) {
	dir, err := os.OpenRoot(filepath.Dir(profile))
	if err != nil {
		return nil, fmt.Errorf("opening profile directory: %w", err)
	}
	defer func() {
		if cerr := dir.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("closing profile directory: %w", cerr)
		}
	}()
	f, err := dir.Open(filepath.Base(profile))
	if err != nil {
		return nil, fmt.Errorf("opening profile: %w", err)
	}
	cov, err = readProfile(f)
	if cerr := f.Close(); err == nil && cerr != nil {
		err = fmt.Errorf("closing profile: %w", cerr)
	}
	return cov, err
}
