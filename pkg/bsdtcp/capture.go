package bsdtcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// capture.go: the sidecar that goes beside a captured reply.
//
// A capture is the kernel's raw pcblist_n reply. It holds every timer
// deadline as an absolute tcp_now value but not tcp_now itself, and it
// says nothing about the host it came from. The sidecar, <capture>.meta.json,
// holds what a replay needs to produce the same records a live poll would:
// when the reply was read and against which clock.
//
// Both files name the host and the capture holds its addresses, so neither
// belongs in a repository.

// CaptureMeta is the sidecar's content.
type CaptureMeta struct {
	// ReadTimeNS is when the reply arrived, nanoseconds since the epoch:
	// the timestamp of every record of a replay. Zero uses replay time.
	ReadTimeNS int64 `json:"read_time_ns"`
	// UptimeMS is CLOCK_UPTIME_RAW at the read, in milliseconds truncated to
	// 32 bits: the kernel's tcp_now the deadlines are counted against.
	UptimeMS uint32 `json:"uptime_ms"`
	// Hostname, KernelVersion, OSVersion and BootSession are the host facts
	// a live poll stamps its records with.
	Hostname      string `json:"hostname"`
	KernelVersion string `json:"kernel_version"`
	OSVersion     string `json:"os_version"`
	BootSession   string `json:"boot_session"`
}

// captureMetaSuffix turns a capture's path into its sidecar's.
const captureMetaSuffix = ".meta.json"

// CaptureMetaPath is the sidecar's path for a capture at path.
func CaptureMetaPath(capture string) string { return capture + captureMetaSuffix }

// WriteCaptureMeta writes the sidecar beside the capture at path. It is
// readable by its owner alone, like the capture: it names the host.
func WriteCaptureMeta(path string, m CaptureMeta) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("capture meta: %w", err)
	}
	if err := os.WriteFile(CaptureMetaPath(path), append(b, '\n'), 0o600); err != nil {
		return fmt.Errorf("capture meta: %w", err)
	}
	return nil
}

// ReadCaptureMeta reads the sidecar beside the capture at path. A missing
// sidecar is (nil, nil): the caller decides what an unknown clock means. A
// sidecar that is there and cannot be read is an error, never a silent
// zero: a wrong tcp_now would put a wrong time on every timer deadline.
func ReadCaptureMeta(path string) (*CaptureMeta, error) {
	b, err := os.ReadFile(CaptureMetaPath(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("capture meta: %w", err)
	}
	var m CaptureMeta
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("capture meta %s: %w", CaptureMetaPath(path), err)
	}
	return &m, nil
}
