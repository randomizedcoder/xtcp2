package bsdtcp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCaptureMetaRoundTrip(t *testing.T) {
	capture := filepath.Join(t.TempDir(), "pcb.bin")
	if err := os.WriteFile(capture, []byte("raw"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := CaptureMeta{
		ReadTimeNS:    1_700_000_000_000_000_005,
		UptimeMS:      0xFFFF_FFF0,
		Hostname:      "mac",
		KernelVersion: "27.3.0",
		OSVersion:     "27.3.1",
		BootSession:   "BOOT",
	}
	if err := WriteCaptureMeta(capture, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadCaptureMeta(capture)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || *got != want {
		t.Fatalf("sidecar = %+v, want %+v", got, want)
	}
	fi, err := os.Stat(CaptureMetaPath(capture))
	if err != nil {
		t.Fatal(err)
	}
	if perm := fi.Mode().Perm(); perm != 0o600 {
		t.Errorf("sidecar mode = %o, want 600: it names the host", perm)
	}
}

func TestReadCaptureMeta(t *testing.T) {
	dir := t.TempDir()
	capture := filepath.Join(dir, "pcb.bin")
	if err := os.WriteFile(capture, []byte("raw"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		description string
		write       func() // prepares the sidecar; nil leaves it absent
		expected    *CaptureMeta
		wantErr     string
	}{
		{"no sidecar is not an error", nil, nil, ""},
		{"an empty file is malformed", func() {
			if err := os.WriteFile(CaptureMetaPath(capture), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, nil, "unexpected end of JSON input"},
		{"not JSON is malformed", func() {
			if err := os.WriteFile(CaptureMetaPath(capture), []byte("uptime 5"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, nil, "invalid character"},
		{"a sidecar with only the clock is valid", func() {
			if err := os.WriteFile(CaptureMetaPath(capture), []byte(`{"uptime_ms": 7}`), 0o600); err != nil {
				t.Fatal(err)
			}
		}, &CaptureMeta{UptimeMS: 7}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			if err := os.Remove(CaptureMetaPath(capture)); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if tc.write != nil {
				tc.write()
			}
			got, err := ReadCaptureMeta(capture)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want one containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			switch {
			case tc.expected == nil && got != nil:
				t.Fatalf("sidecar = %+v, want none", got)
			case tc.expected != nil && (got == nil || *got != *tc.expected):
				t.Fatalf("sidecar = %+v, want %+v", got, tc.expected)
			}
		})
	}
}

func TestCaptureMetaPath(t *testing.T) {
	if got, want := CaptureMetaPath("/tmp/pcb.bin"), "/tmp/pcb.bin.meta.json"; got != want {
		t.Fatalf("sidecar path = %q, want %q", got, want)
	}
}
