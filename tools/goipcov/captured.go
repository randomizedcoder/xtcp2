//go:build goip_write

package main

import (
	"errors"
	"sort"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/goip"
	"github.com/randomizedcoder/xtcp2/internal/goipparity"
)

// valueCst is what every value word normalises to in a signature.
const valueCst = "#"

// rowDevCst is the device a NeedsDev matrix row is signed with; it is a
// value word, so it matches whatever device a capture names.
const rowDevCst = "dev0"

// objectWordIndex is the index of the word in an `ip` argv (without the
// program name) that names its object, or -1.
//
// It is the first word w at which goip resolves args up to and including w
// to an object, while the args before w name none: so an option's value
// (`-n NAME`, `-rc FILE`) is never taken for the object. When goip refuses
// the options (`-netns NAME`), it is the first non-option word that is an
// object on its own, as rowObject resolves it.
func objectWordIndex(args []string) int {
	for i, a := range args {
		if a == "" || a[0] == '-' {
			continue
		}
		if _, err := goip.ObjectOf(args[:i+1]); err != nil {
			continue
		}
		if _, err := goip.ObjectOf(args[:i]); errors.Is(err, goip.ErrNoObject) {
			return i
		}
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "" || a[0] == '-' {
			if ipValueOptions[strings.TrimPrefix(a, "-")] {
				i++
			}
			continue
		}
		if _, err := goip.ObjectOf([]string{a}); err == nil {
			return i
		}
	}
	return -1
}

// ipValueOptions are ip's global options that take the next word as their
// value (written without the leading -; --opt is -opt).
var ipValueOptions = map[string]bool{
	"n": true, "netns": true, "-n": true, "-netns": true,
	"rc": true, "rcvbuf": true, "-rc": true, "-rcvbuf": true,
	"l": true, "loops": true, "-l": true, "-loops": true,
}

// normWord is a word as a signature holds it: a word with a digit in it is
// a value (an id, an address, a prefix, a device such as d0), so every such
// word is the same.
func normWord(w string) string {
	if strings.ContainsAny(w, "0123456789") {
		return valueCst
	}
	return w
}

// normVerb is the word after the object: ip matches show, list and lst by
// prefix, so all of them (and ls) are "show".
func normVerb(w string) string {
	if w != "" && (isPrefixOf(w, "show") || isPrefixOf(w, "list") || isPrefixOf(w, "lst")) {
		return "show"
	}
	return normWord(w)
}

// signature is what a matrix row and a workbench capture must share for the
// capture to cover the row: ip's global options (as a set, without their
// values), the object as goip resolves it, and the words after it with
// every value normalised. A -batch run has none: its commands are in its
// file.
func signature(args []string) (string, bool) {
	if isBatch(args) {
		return "", false
	}
	i := objectWordIndex(args)
	if i < 0 {
		return "", false
	}
	var opts []string
	for _, a := range args[:i] {
		if a != "" && a[0] == '-' {
			if strings.HasPrefix(a, "--") {
				a = a[1:]
			}
			opts = append(opts, a)
		}
	}
	sort.Strings(opts)
	obj, err := goip.ObjectOf([]string{args[i]})
	if err != nil {
		return "", false
	}
	words := []string{obj}
	for j, w := range args[i+1:] {
		if j == 0 {
			words = append(words, normVerb(w))
			continue
		}
		words = append(words, normWord(w))
	}
	return strings.Join(opts, " ") + " | " + strings.Join(words, " "), true
}

// rowCaptured is whether some workbench capture's signature (sigs) covers a
// matrix row.
func rowCaptured(c goipparity.Command, sigs map[string]bool) bool {
	s, ok := signature(c.Argv(rowDevCst))
	return ok && sigs[s]
}

// captureRows counts, by object, the matrix rows a workbench capture covers,
// and names the rows none covers.
func captureRows(cmds []goipparity.Command, sigs map[string]bool) (captured map[string]int, uncaptured map[string][]string) {
	captured = map[string]int{}
	uncaptured = map[string][]string{}
	for i := range cmds {
		obj := rowObject(cmds[i].Args)
		if rowCaptured(cmds[i], sigs) {
			captured[obj]++
			continue
		}
		uncaptured[obj] = append(uncaptured[obj], cmds[i].Name)
	}
	return captured, uncaptured
}
