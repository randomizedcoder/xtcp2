//go:build goip_write

package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/randomizedcoder/xtcp2/internal/goip"
	"github.com/randomizedcoder/xtcp2/internal/goipparity"
	"github.com/randomizedcoder/xtcp2/pkg/nlparity"
)

// noObjectCst is the bucket for an argv whose options leave no object word
// (`ip -batch FILE`).
const noObjectCst = "(no object)"

// matrixCounts is one object's share of the parity matrix.
type matrixCounts struct {
	Rows        int // rows in internal/goipparity's command table
	Gated       int // of those, in the allowlist's gated_commands
	Writes      int // of those, Write rows
	Allowlisted int // allowlist entries naming one of its rows
}

// errStaleEntry is an allowlist entry whose command is not a matrix row: it
// suppresses nothing, and counting it would hide that.
var errStaleEntry = errors.New("allowlist entry names no matrix row")

// rowObject is the object a matrix row runs, as goip resolves it.
//
// A -batch run's objects are in its file, so it is the batch bucket. An
// argv whose options goip refuses (a negative row such as `ip -0 tunnel
// show`) still names the object its first word resolves to; a word that
// resolves to none is kept, marked with "?".
func rowObject(args []string) string {
	if isBatch(args) {
		return batchCst
	}
	obj, err := goip.ObjectOf(args)
	if err == nil {
		return obj
	}
	if errors.Is(err, goip.ErrNoObject) {
		return noObjectCst
	}
	// goip refuses some options ip takes (-netns NAME), so the first word
	// may be an option's value: the first word that resolves is the object.
	words := nonOptions(args)
	if len(words) == 0 {
		return noObjectCst
	}
	for _, w := range words {
		if obj, err := goip.ObjectOf([]string{w}); err == nil {
			return obj
		}
	}
	return "?" + words[0]
}

// nonOptions is every argument that is not an option.
func nonOptions(args []string) []string {
	var out []string
	for _, a := range args {
		if a != "" && a[0] != '-' {
			out = append(out, a)
		}
	}
	return out
}

// batchCst is the bucket for a -batch run.
const batchCst = "batch"

// isPrefixOf is whether a is a leading part of word, ip's matches().
func isPrefixOf(a, word string) bool {
	return len(a) <= len(word) && word[:len(a)] == a
}

// isBatch is whether ip's options include -batch, which ip matches by
// unanchored prefix down to `-b`.
func isBatch(args []string) bool {
	for _, a := range args {
		if a == "" || a[0] != '-' {
			return false
		}
		a = strings.TrimPrefix(a, "-")
		if len(a) > 1 && a[0] == '-' {
			a = a[1:]
		}
		if a != "" && isPrefixOf(a, batchCst) {
			return true
		}
	}
	return false
}

// countMatrix counts the command table and the allowlist by object.
func countMatrix(cmds []goipparity.Command, al *nlparity.Allowlist) (map[string]*matrixCounts, error) {
	out := map[string]*matrixCounts{}
	get := func(obj string) *matrixCounts {
		c := out[obj]
		if c == nil {
			c = &matrixCounts{}
			out[obj] = c
		}
		return c
	}
	byName := make(map[string]string, len(cmds))
	for i := range cmds {
		obj := rowObject(cmds[i].Args)
		byName[cmds[i].Name] = obj
		c := get(obj)
		c.Rows++
		if al.IsGated(cmds[i].Name) {
			c.Gated++
		}
		if cmds[i].Write {
			c.Writes++
		}
	}
	for _, e := range al.Entries {
		obj, ok := byName[e.Command]
		if !ok {
			return nil, fmt.Errorf("%q: %w", e.Command, errStaleEntry)
		}
		get(obj).Allowlisted++
	}
	return out, nil
}
