//go:build goip_write

package goip

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestProbeDiscardsWrites exercises direct writes and the flush preflight.
func TestProbeDiscardsWrites(t *testing.T) {
	for _, cmd := range []string{"route add blackhole 192.0.2.0/24", "link add d0 type dummy", "rule add pref 100 table 5"} {
		t.Run(cmd, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "capture")
			t.Setenv(writeOutEnvCst, path)
			if err := Probe(strings.Fields(cmd)); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("probe created a file or stat failed: %v", err)
			}
			const original = "previous capture"
			if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Probe(strings.Fields(cmd)); err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != original {
				t.Fatalf("capture after probe = %q, %v", b, err)
			}
		})
	}
	t.Run("flush without output file", func(t *testing.T) {
		t.Setenv(writeOutEnvCst, "")
		if err := Probe([]string{"address", "flush", "scope", "global"}); !errors.Is(err, ErrNoReplay) {
			t.Fatalf("expected a replay stop, got %v", err)
		}
	})
}
