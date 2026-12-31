//go:build goip_write

package parityrun

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/randomizedcoder/xtcp2/internal/goipparity"
)

const usage = `Usage: goip-parity-run SUBCOMMAND [OPTIONS]

  rows -part early|late -state DIR -dir DIR
                      run the part's rows, one at a time: Setup, then the
                      ip, goip, ip captures. Its transcript goes to stdout.
  wait -part PART -state DIR
                      wait until the part ends, or for -for, and print its
                      state: running, done, stopped or dead
  report -state DIR   print what both parts have to say beside the
                      comparator's verdict

  early is the rows before the driver's late setup, late those after it.
  rows and report take -section LIST, as goip-parity does.

goip-parity-run is the row loop of the netlink parity harness. It runs in the
parity guest, as root, and drives xtcp2-nlcap.
`

const pollEvery = 100 * time.Millisecond

// Run is the whole program, minus os.Args and os.Exit. Its exit codes are
// goip-parity's.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return say(stderr, usage, goipparity.ExitUsage)
	}
	switch args[0] {
	case "rows":
		return runRows(args[1:], stdout, stderr)
	case "wait":
		return runWait(args[1:], stdout, stderr)
	case "report":
		return runReport(args[1:], stdout, stderr)
	case "-h", "-help", "--help", "help":
		return say(stdout, usage, goipparity.ExitOK)
	}
	return say(stderr, fmt.Sprintf("Subcommand %q is unknown.\n\n%s", args[0], usage), goipparity.ExitUsage)
}

// say prints text and returns code, or ExitFailure when it can't be printed.
func say(w io.Writer, text string, code int) int {
	if _, err := io.WriteString(w, text); err != nil {
		return goipparity.ExitFailure
	}
	return code
}

func fail(stderr io.Writer, code int, err error) int {
	return say(stderr, fmt.Sprintf("goip-parity-run: %v\n", err), code)
}

// flags is a subcommand's flag set with the options they share.
type flags struct {
	*flag.FlagSet
	state, part, section *string
}

func newFlags(name string, stderr io.Writer) flags {
	fs := flag.NewFlagSet("goip-parity-run "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return flags{
		FlagSet: fs,
		state:   fs.String("state", "", "directory for the parts' pid, progress and result"),
		part:    fs.String("part", "", "early or late"),
		section: fs.String("section", "", "comma-separated ip objects or slug prefixes, as goip-parity's"),
	}
}

var (
	errArguments = errors.New("unexpected arguments")
	errMissing   = errors.New("a needed option is missing")
)

// parse reads args and requires the named options.
func (f flags) parse(args []string, needed ...string) error {
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("%w: %v", errArguments, f.Args())
	}
	for _, name := range needed {
		if f.Lookup(name).Value.String() == "" {
			return fmt.Errorf("%w: -%s", errMissing, name)
		}
	}
	return nil
}

func runRows(args []string, stdout, stderr io.Writer) int {
	f := newFlags("rows", stderr)
	var cfg Config
	f.StringVar(&cfg.CaptureDir, "dir", "", "the capture directory")
	f.StringVar(&cfg.ReadNS, "ns", "goipp", "the shared dump topology's namespace")
	f.StringVar(&cfg.Dev, "dev", "goip0", "the shared dump topology's device")
	f.BoolVar(&cfg.KeepGoing, "keep-going", false, "go on after a missed floor")
	timing := f.String("timing", "", "write the part's timing log here")
	dry := f.Bool("dry-run", false, "run nothing; every command succeeds")
	ipDir := f.String("ip-dir", "/ip", "with -dry-run, the pinned ip's directory")
	if err := f.parse(args, "part", "state", "dir"); err != nil {
		return fail(stderr, goipparity.ExitUsage, err)
	}
	left := 0
	rows, err := goipparity.SelectSections(goipparity.Commands(), *f.section)
	if err == nil {
		rows, left, err = partOf(rows, *f.part)
	}
	if err != nil {
		return fail(stderr, goipparity.ExitUsage, err)
	}
	st := state{*f.state, *f.part}
	if err := st.begin(); err != nil {
		return fail(stderr, goipparity.ExitFailure, err)
	}
	var ex Executor = Shell{Scratch: st.path("out")}
	if *dry {
		ex = DryRun{IPDir: *ipDir}
	}
	if err := runPart(cfg, ex, *timing, rows, left, st, stdout); err != nil {
		return fail(stderr, goipparity.ExitFailure, err)
	}
	return goipparity.ExitOK
}

// runPart runs rows and leaves the part's result, unless something failed.
func runPart(cfg Config, ex Executor, timingPath string, rows []goipparity.Command, left int, st state, log io.Writer) (err error) {
	var timing *Timing
	if timingPath != "" {
		file, err := os.OpenFile(filepath.Clean(timingPath), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		timing = NewTiming(file)
		defer func() { err = errors.Join(err, file.Close()) }()
	}
	res, err := New(cfg, ex, timing, log).Run(rows, func(done int, slug string) error {
		return st.write("progress", fmt.Sprintf("%d of %d rows, at %s", done, len(rows), slug))
	})
	if err != nil {
		return err
	}
	res.Left = left
	return st.finish(res)
}

func runWait(args []string, stdout, stderr io.Writer) int {
	f := newFlags("wait", stderr)
	limit := f.Duration("for", 30*time.Second, "how long to wait")
	if err := f.parse(args, "part", "state"); err != nil {
		return fail(stderr, goipparity.ExitUsage, err)
	}
	what, left, progress := state{*f.state, *f.part}.wait(*limit, pollEvery)
	return say(stdout, fmt.Sprintf("GOIP_PARITY_RUN %s %s left=%d: %s\n", *f.part, what, left, progress), goipparity.ExitOK)
}

func runReport(args []string, stdout, stderr io.Writer) int {
	f := newFlags("report", stderr)
	if err := f.parse(args, "state"); err != nil {
		return fail(stderr, goipparity.ExitUsage, err)
	}
	rows, err := goipparity.SelectSections(goipparity.Commands(), *f.section)
	if err != nil {
		return fail(stderr, goipparity.ExitUsage, err)
	}
	res, err := results(*f.state, len(rows))
	if err != nil {
		return fail(stderr, goipparity.ExitFailure, err)
	}
	ok, err := res.report(stdout)
	if err != nil {
		return fail(stderr, goipparity.ExitFailure, err)
	}
	if !ok {
		return goipparity.ExitFailure
	}
	return goipparity.ExitOK
}
