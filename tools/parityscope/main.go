// Command goip-parity-scope says which goip-parity sections a change since a
// base ref can affect, so a run can cover those and not all 3400 rows.
//
//	goip-parity-scope -base origin/main [-C repo]
//
// It prints one line on stdout: "all", "none" or the sections, comma
// separated (`--section`'s form), and on stderr each changed path with
// what it needs and why. The parity runner's --changed-since reads it.
//
// The change is the working tree (tracked files, staged or not, which is
// what nix builds) against the merge base of the ref and HEAD. Each path is
// read by what it is:
//
//   - internal/goipparity/commands.go: the sections of the rows a hunk
//     touches; a setup var, by the rows that name it; anything else there
//     (a func, a type, the table's frame), everything.
//   - pkg/nlparity/goip-parity-allowlist.json: the section of each gated
//     command or divergence entry touched; the prose keys, nothing.
//   - internal/goip: each changed declaration, by the sections whose
//     object's run func reaches it (an over-wide reference graph: a name
//     reaches every declaration of that name, a selector every method of
//     that name, a type its methods), or everything when goip.Run reaches it
//     without going through an object.
//   - any other Go file in cmd/goip's or cmd/goip-parity's closure, a file
//     those packages embed, nix outside nix/tests and the workbench,
//     go.mod, go.sum, the flake and the repo paths the guest's nix reads:
//     everything.
//   - tests, docs and the rest: nothing.
//
// Over-wide is the rule throughout: a doubt adds sections, never drops one.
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
	fl := flag.NewFlagSet("goip-parity-scope", flag.ContinueOnError)
	fl.SetOutput(stderr)
	base := fl.String("base", "", "the ref the change is measured from (its merge base with HEAD)")
	dir := fl.String("C", ".", "the repository")
	if err := fl.Parse(args); err != nil {
		return 2
	}
	if *base == "" || fl.NArg() != 0 {
		fl.Usage()
		return 2
	}
	repo, err := openRepo(*dir, *base)
	if err != nil {
		fmt.Fprintf(stderr, "goip-parity-scope: %v\n", err)
		return 1
	}
	in, err := repo.inputs()
	if err != nil {
		fmt.Fprintf(stderr, "goip-parity-scope: %v\n", err)
		return 1
	}
	total, reports, err := computeScope(in)
	if err != nil {
		fmt.Fprintf(stderr, "goip-parity-scope: %v\n", err)
		return 1
	}
	fmt.Fprintf(stderr, "goip-parity-scope: %d paths changed since %s (merge base %.12s)\n", len(reports), *base, repo.mergeBase)
	for _, r := range reports {
		fmt.Fprintf(stderr, "  %s\n", reportLine(r))
	}
	fmt.Fprintln(stdout, scopeLine(total))
	return 0
}
