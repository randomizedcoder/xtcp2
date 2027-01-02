package xtcp

import (
	"errors"
	"testing"
)

// TestInitKernelVersion covers the three outcomes of the uname read that
// fills kernel_version: a release, an empty release, and a failed call (which
// leaves the field empty rather than stopping the collector).
func TestInitKernelVersion(t *testing.T) {
	tests := []struct {
		description string
		release     string
		err         error
		expected    string
	}{
		{description: "uname release is kept", release: "6.12.41", expected: "6.12.41"},
		{description: "empty release stays empty", release: "", expected: ""},
		{description: "uname error leaves the field empty", err: errors.New("uname: operation not permitted"), expected: ""},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			prev := unameRelease
			t.Cleanup(func() { unameRelease = prev })
			unameRelease = func() (string, error) { return tc.release, tc.err }

			x := &XTCP{}
			x.initKernelVersion()
			if x.kernelVersion != tc.expected {
				t.Errorf("kernelVersion = %q, want %q", x.kernelVersion, tc.expected)
			}
		})
	}
}

// TestPlatformName pins the value stamped as platform: the collectors that
// share the xtcp_flat_records tables are told apart by it, so a rename is a
// data-format change and not a refactor.
func TestPlatformName(t *testing.T) {
	if platformName != "linux" {
		t.Errorf("platformName = %q, want %q", platformName, "linux")
	}
}
