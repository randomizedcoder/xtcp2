package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// The allowlist's top-level keys (pkg/nlparity/goip-parity-allowlist.json).
const (
	gatedKeyCst   = "gated_commands"
	entriesKeyCst = "entries"
	commandKeyCst = "command"
)

// quietAllowlistKeys are prose the comparator never reads.
var quietAllowlistKeys = []string{"_comment", "_note_version_skew"}

// errAllowlistShape is an allowlist that is not an object of arrays.
var errAllowlistShape = errors.New("allowlist is not an object of arrays")

// allowItem is one array element of the allowlist: its lines, the key it is
// under and the command it is about ("" for prose).
type allowItem struct {
	from, to int
	key      string
	command  string
}

// readAllowlist lists one version's array elements by line.
func readAllowlist(src []byte) ([]allowItem, error) {
	if len(src) == 0 {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(src))
	lineAt := lineIndex(src)
	if err := expectDelim(dec, '{'); err != nil {
		return nil, err
	}
	var out []allowItem
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("allowlist key: %w", err)
		}
		key, ok := kt.(string)
		if !ok {
			return nil, errAllowlistShape
		}
		if err := expectDelim(dec, '['); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		for dec.More() {
			start := skipSpace(src, dec.InputOffset())
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
			end := dec.InputOffset() - 1
			out = append(out, allowItem{from: lineAt(start), to: lineAt(end), key: key, command: itemCommand(raw)})
		}
		if err := expectDelim(dec, ']'); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	return out, nil
}

func expectDelim(dec *json.Decoder, want json.Delim) error {
	t, err := dec.Token()
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("allowlist: %w", err)
	}
	if d, ok := t.(json.Delim); !ok || d != want {
		return errAllowlistShape
	}
	return nil
}

// skipSpace steps past the whitespace, commas and colons the decoder leaves
// before an element.
func skipSpace(src []byte, off int64) int64 {
	for off < int64(len(src)) {
		switch src[off] {
		case ' ', '\t', '\n', '\r', ',', ':':
			off++
		default:
			return off
		}
	}
	return off
}

// lineIndex maps a byte offset to its 1-based line.
func lineIndex(src []byte) func(int64) int {
	var starts []int64
	starts = append(starts, 0)
	for i, b := range src {
		if b == '\n' {
			starts = append(starts, int64(i)+1)
		}
	}
	return func(off int64) int {
		i, found := slices.BinarySearch(starts, off)
		if found {
			return i + 1
		}
		return i
	}
}

// itemCommand is a gated command string itself, or an entry's "command".
func itemCommand(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return ""
	}
	if json.Unmarshal(m[commandKeyCst], &s) == nil {
		return s
	}
	return ""
}

// allowlistEffect is what one side's code spans of the allowlist need: the
// section of each gated command or entry they touch. Prose needs nothing;
// anything else (a new key, the frame) the whole run.
func allowlistEffect(items []allowItem, spans []span, known []string) effect {
	var e effect
	for _, sp := range spans {
		hit := false
		for _, it := range items {
			if !sp.overlaps(it.from, it.to) {
				continue
			}
			hit = true
			if slices.Contains(quietAllowlistKeys, it.key) {
				continue
			}
			if it.key != gatedKeyCst && it.key != entriesKeyCst {
				return allOf("allowlist key " + it.key + " is not one the scope reads")
			}
			s := sectionOf(it.command)
			if !slices.Contains(known, s) {
				return allOf(fmt.Sprintf("allowlist command %q names no section", it.command))
			}
			e.merge(effect{sections: []string{s}})
		}
		if !hit {
			return allOf(fmt.Sprintf("allowlist lines %d-%d are outside every element", sp.from, sp.to))
		}
	}
	return e
}
