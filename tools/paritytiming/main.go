// Command goip-parity-timing says where a parity run's time went.
//
//	goip-parity-timing [-slowest N] <timing-log>
//
// The log is what the parity runner's --timing writes: tab-separated lines,
// every time in microseconds.
//
//	cmd  <seq> <host start> <host end> <guest start> <guest end> <rc> <command>
//	mark <host time> <stage> [<slug> <kind> <setup steps>]
//	s    <guest time> <phase>
//
// cmd and mark come from the host driver, s from xtcp2-nlcap in the guest,
// where a stamp marks the end of the phase it names. A command's host time
// less its guest time is the console's share; the time between commands is
// the driver's.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fl := flag.NewFlagSet("goip-parity-timing", flag.ContinueOnError)
	fl.SetOutput(stderr)
	slowest := fl.Int("slowest", 20, "how many of the slowest rows to list")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if fl.NArg() != 1 || *slowest < 0 {
		fl.Usage()
		return 2
	}
	text, err := os.ReadFile(fl.Arg(0))
	if err != nil {
		return fail(stderr, err)
	}
	lg, err := parse(string(text))
	if err != nil {
		return fail(stderr, fmt.Errorf("%s: %w", fl.Arg(0), err))
	}
	if _, err := io.WriteString(stdout, analyze(lg).render(*slowest)); err != nil {
		return fail(stderr, err)
	}
	return 0
}

func fail(stderr io.Writer, err error) int {
	if _, werr := fmt.Fprintf(stderr, "goip-parity-timing: %v\n", err); werr != nil {
		return 3
	}
	return 1
}
