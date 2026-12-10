package goip

import (
	"errors"
	"slices"
	"testing"
)

func TestObjectOf(t *testing.T) {
	tests := []struct {
		description string
		args        []string
		expected    string
		err         error
	}{
		// positive
		{"the full name", []string{"address", "show"}, "address", nil},
		{"an abbreviation", []string{"a", "show"}, "address", nil},
		{"global options first", []string{"-6", "-j", "route", "show"}, "route", nil},
		{"an option with a value", []string{"-f", "inet6", "link", "show"}, "link", nil},
		// negative
		{"an unknown object", []string{"frob"}, "", ErrUnknownObject},
		{"no object", []string{"-j"}, "", ErrNoObject},
		// boundary
		{"an empty argv", nil, "", ErrNoObject},
		{"a word longer than the object", []string{"addressx"}, "", ErrUnknownObject},
		// corner
		{"an alias names what it aliases", []string{"tcpmetrics", "show"}, "tcp_metrics", nil},
		{"first match in ip's order", []string{"r"}, "route", nil},
		{"an object goip does not implement still resolves", []string{"tunl", "show"}, "tunnel", nil},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			got, err := ObjectOf(tt.args)
			if got != tt.expected || (tt.err == nil) != (err == nil) || (tt.err != nil && !errors.Is(err, tt.err)) {
				t.Errorf("ObjectOf(%q) = %q, %v; expected %q, %v", tt.args, got, err, tt.expected, tt.err)
			}
		})
	}
}

func TestObjectNames(t *testing.T) {
	names := ObjectNames()
	tests := []struct {
		description string
		name        string
		expected    bool
	}{
		{"positive: an object", "address", true},
		{"positive: the last object", "xfrm", true},
		{"negative: an alias is folded", "tcpmetrics", false},
		{"negative: another alias", "tap", false},
	}
	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			if got := slices.Contains(names, tt.name); got != tt.expected {
				t.Errorf("contains %q = %v, expected %v", tt.name, got, tt.expected)
			}
		})
	}
	if names[0] != "address" {
		t.Errorf("first = %q, expected ip's order (address first)", names[0])
	}
}
