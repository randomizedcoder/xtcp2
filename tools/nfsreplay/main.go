// tools/nfsreplay/main.go
//
// nfsreplay indexes the captured NFS traffic of pkg/nfswire/testdata and
// replays a capture to a kernel NFS client.
//
//	nfsreplay index -dir pkg/nfswire/testdata/<kernel> [-kernel K -source-commit C] [-check]
//	nfsreplay serve -pcap FILE [-snapshot NAME[#n]] [-stats FILE]
//
// index writes the manifest and a JSON-lines index per capture, or with
// -check fails if the committed ones are stale. Both modes default to the
// existing manifest's kernel and commit. serve binds the ports the capture's server
// used and answers the client's calls from the capture; the mount then
// needs nothing but this process. It ends on SIGINT or SIGTERM.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "nfsreplay: "+err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: nfsreplay index -dir DIR [-check] | serve -pcap FILE [-snapshot NAME] | seeds -dir DIR -out DIR")
	}
	switch args[0] {
	case "index":
		return cmdIndex(args[1:])
	case "serve":
		return cmdServe(args[1:])
	case "seeds":
		return cmdSeeds(args[1:])
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func cmdIndex(args []string) error {
	fs := flag.NewFlagSet("index", flag.ContinueOnError)
	dir := fs.String("dir", "", "corpus directory, with captures/ and mounts/ under it")
	kernel := fs.String("kernel", "", "kernel release the captures were taken on")
	commit := fs.String("source-commit", "", "kernel source commit the captures were taken on")
	check := fs.Bool("check", false, "fail if the committed index or manifest is stale")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" {
		return fmt.Errorf("index: -dir is required")
	}
	if *kernel == "" || *commit == "" {
		// Preserve provenance on regeneration. An explicit override of
		// either field must still be used when checking a manifest.
		var m manifest
		committed, err := os.ReadFile(filepath.Join(*dir, "manifest.json"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err == nil {
			if err := json.Unmarshal(committed, &m); err != nil {
				return err
			}
		}
		if *kernel == "" {
			*kernel = m.Kernel
		}
		if *commit == "" {
			*commit = m.SourceCommit
		}
		if *kernel == "" || *commit == "" {
			return fmt.Errorf("index: supply -kernel and -source-commit when the manifest lacks provenance")
		}
	}
	g, err := generate(*dir, *kernel, *commit)
	if err != nil {
		return err
	}
	for _, name := range g.names {
		if err := writeOrCheck(*dir, name, g.files[name], *check); err != nil {
			return err
		}
	}
	return nil
}

// generated is what the indexer writes for a corpus directory: the manifest
// and an index per capture, as bytes.
type generated struct {
	files map[string][]byte
	names []string // the file names, in the order they are written
}

// generate builds the manifest and the indexes of a corpus directory.
func generate(dir, kernel, commit string) (*generated, error) {
	m, captures, err := buildManifest(dir, kernel, commit)
	if err != nil {
		return nil, err
	}
	manifest, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	g := &generated{files: map[string][]byte{"manifest.json": append(manifest, '\n')}, names: []string{"manifest.json"}}
	for _, c := range captures {
		var index bytes.Buffer
		if err := writeIndex(&index, c); err != nil {
			return nil, err
		}
		name := "index/" + c.name + ".jsonl"
		g.files[name] = index.Bytes()
		g.names = append(g.names, name)
	}
	return g, nil
}

// writeOrCheck writes a generated file, or in check mode compares it with
// the committed one.
func writeOrCheck(dir, name string, content []byte, check bool) error {
	path := filepath.Join(dir, name)
	if check {
		committed, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if !bytes.Equal(committed, content) {
			return fmt.Errorf("%s is stale: run nfsreplay index -dir %s", path, dir)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o600)
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	pcap := fs.String("pcap", "", "capture to serve")
	snapshot := fs.String("snapshot", "", "serve the state at the end of this phase, not the end of the capture")
	statsFile := fs.String("stats", "", "write the counts of replies served to this file every 5 seconds")
	shape := fs.String("mutate", "", "change replies on their way to the client by this shape: one of "+strings.Join(shapes, ", "))
	mutSeed := fs.Uint64("mutate-seed", 0, "the seed of the seeded reply changes; 0: the default")
	mutRate := fs.Uint64("mutate-rate", 0, "change one reply in this many by the seeded generator; 0 for none")
	mutArm := fs.String("mutate-arm", "", "change nothing until a request's arguments hold this token; empty: from the first reply")
	quiet := fs.Bool("q", false, "log neither misses nor errors")
	traceFile := fs.String("trace", "", "write each call and the reply it got to this file, for triage")
	verbose := fs.Bool("v", false, "log the answers that come from another request")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *pcap == "" {
		return fmt.Errorf("serve: -pcap is required")
	}
	c, err := loadCapture(*pcap, "capture")
	if err != nil {
		return err
	}
	boundary := -1
	if *snapshot != "" {
		if boundary, err = boundaryOf(c, *snapshot); err != nil {
			return err
		}
		fmt.Printf("nfsreplay: serving the state at the end of phase %q\n", *snapshot)
	}
	var tr *trace
	if *traceFile != "" {
		f, err := os.Create(*traceFile)
		if err != nil {
			return err
		}
		defer f.Close()
		tr = newTrace(f)
	}
	s := &server{table: newTable(c, boundary), stats: newStats(), logf: logTo(os.Stderr, *quiet), verbose: *verbose, trace: tr}
	seed := seedFor(*mutSeed, *mutRate)
	s.mutator, err = newMutator(mutationOptions{Shape: *shape, Seed: seed, Rate: *mutRate, Arm: *mutArm}, s.stats.count, s.logf, *verbose)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}
	if err := s.listen(c); err != nil {
		return err
	}
	if tr != nil {
		if err := tr.failed(); err != nil {
			return fmt.Errorf("trace: %w", err)
		}
	}
	for transport, ports := range serverPorts(c) {
		for port := range ports {
			fmt.Printf("nfsreplay: %s on port %d\n", transport, port)
		}
	}
	if *statsFile != "" {
		go writeStatsFile(*statsFile, s.stats, time.NewTicker(time.Second).C)
	}
	// the server ends on SIGINT or SIGTERM, as its caller stops it
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	<-signals
	if *statsFile != "" {
		var buf bytes.Buffer
		s.stats.write(&buf)
		if err := os.WriteFile(*statsFile, buf.Bytes(), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// writeStatsFile rewrites the stats file every 5 seconds, so that it shows
// where a hung or crashed session got to; the final counts are written when
// the server is stopped.
func writeStatsFile(path string, st *stats, ticks <-chan time.Time) {
	for range ticks {
		var buf bytes.Buffer
		st.write(&buf)
		if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "nfsreplay: "+err.Error())
			return
		}
	}
}

func logTo(w *os.File, quiet bool) func(string, ...any) {
	if quiet {
		return func(format string, args ...any) {}
	}
	return func(format string, args ...any) {
		fmt.Fprintf(w, "nfsreplay: "+format+"\n", args...)
	}
}

// cmdSeeds writes the corpus's NFS calls, each to its own file, for the raw
// RPC runner to send to a kernel nfsd (tools/nfsfuzz).
func cmdSeeds(args []string) error {
	fs := flag.NewFlagSet("seeds", flag.ContinueOnError)
	dir := fs.String("dir", "", "corpus directory, with captures/ and mounts/ under it")
	out := fs.String("out", "", "directory to write the seeds to")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" || *out == "" {
		return fmt.Errorf("seeds: -dir and -out are required")
	}
	_, captures, err := buildManifest(*dir, "", "")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o750); err != nil {
		return err
	}
	n, err := writeSeeds(captures, *out)
	if err != nil {
		return err
	}
	fmt.Printf("seeds: %d NFS calls written to %s\n", n, *out)
	return nil
}
