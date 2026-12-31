package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/randomizedcoder/xtcp2/pkg/bsdtcp/daemon"
)

func TestParseArgs(t *testing.T) {
	cases := []struct {
		description string
		args        []string
		wantSocket  string
		wantGroups  string
		wantUIDs    string
		wantHelp    bool
		wantErr     string
	}{
		{"defaults", nil, daemon.DefaultSocket, "admin", "", false, ""},
		{"a socket of its own", []string{"-socket", "/tmp/x.sock"}, "/tmp/x.sock", "admin", "", false, ""},
		{"one group replaces the default", []string{"-allow-group", "wheel"}, daemon.DefaultSocket, "wheel", "", false, ""},
		{"two groups", []string{"-allow-group", "wheel", "-allow-group", "staff"}, daemon.DefaultSocket, "wheel,staff", "", false, ""},
		{"a uid", []string{"-allow-uid", "501"}, daemon.DefaultSocket, "admin", "501", false, ""},
		{"two uids", []string{"-allow-uid", "501", "-allow-uid", "0"}, daemon.DefaultSocket, "admin", "501,0", false, ""},
		{"-help is not an error", []string{"-help"}, "", "", "", true, ""},
		{"--help too", []string{"--help"}, "", "", "", true, ""},
		{"a positional argument", []string{"extra"}, "", "", "", false, `unexpected argument "extra"`},
		{"an empty socket", []string{"-socket", ""}, "", "", "", false, "-socket must not be empty"},
		{"a uid that is not a number", []string{"-allow-uid", "david"}, "", "", "", false, `uid "david" is not a non-negative integer`},
		{"a negative uid", []string{"-allow-uid", "-1"}, "", "", "", false, "is not a non-negative integer"},
		{"an empty group", []string{"-allow-group", ""}, "", "", "", false, "group name is empty"},
		{"an unknown flag", []string{"-nope"}, "", "", "", false, "flag provided but not defined"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			var stderr bytes.Buffer
			o, err := parseArgs(tc.args, &stderr)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want one containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseArgs: %v", err)
			}
			if o.help != tc.wantHelp {
				t.Errorf("help = %v, want %v", o.help, tc.wantHelp)
			}
			if tc.wantHelp {
				return
			}
			if o.socket != tc.wantSocket {
				t.Errorf("socket = %q, want %q", o.socket, tc.wantSocket)
			}
			if o.groups.String() != tc.wantGroups {
				t.Errorf("groups = %q, want %q", o.groups.String(), tc.wantGroups)
			}
			if o.uids.String() != tc.wantUIDs {
				t.Errorf("uids = %q, want %q", o.uids.String(), tc.wantUIDs)
			}
		})
	}
}

func TestHelpAndVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"-help"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("-help exit = %d, want %d (stderr: %s)", code, exitOK, stderr.String())
	}
	if !strings.Contains(stdout.String(), "-allow-group") || !strings.Contains(stdout.String(), "xtcp2-macd —") {
		t.Errorf("usage does not describe the flags:\n%s", stdout.String())
	}

	stdout.Reset()
	if code := run(context.Background(), []string{"-version"}, &stdout, &stderr); code != exitOK {
		t.Fatalf("-version exit = %d, want %d", code, exitOK)
	}
	if got := stdout.String(); !strings.HasPrefix(got, "xtcp2-macd dev (commit unknown, built unknown)") {
		t.Errorf("version line = %q", got)
	}
}

func TestRunFailures(t *testing.T) {
	t.Run("an unknown access group", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"-socket", shortSocketPath(t), "-allow-group", "no-such-group-xtcp2"}, &stdout, &stderr)
		if code != exitError || !strings.Contains(stderr.String(), `access group "no-such-group-xtcp2"`) {
			t.Errorf("exit = %d, stderr = %q", code, stderr.String())
		}
	})
	t.Run("a file in the socket's place", func(t *testing.T) {
		path := shortSocketPath(t)
		if err := os.WriteFile(path, []byte("keep me"), 0o600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := run(context.Background(), []string{"-socket", path, "-allow-group", testGroupName(t)}, &stdout, &stderr)
		if code != exitError || !strings.Contains(stderr.String(), "not a socket") {
			t.Errorf("exit = %d, stderr = %q", code, stderr.String())
		}
	})
}

// TestRunServes runs the real daemon as a child goroutine and fetches from
// it. Off macOS the read fails with the plain "macOS only" message, which is
// the plumbing this test is after.
func TestRunServes(t *testing.T) {
	socket := shortSocketPath(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var stdout, stderr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- run(ctx, []string{"-socket", socket, "-allow-group", testGroupName(t), "-allow-uid", "0"}, &stdout, &stderr)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("daemon did not listen; stderr:\n%s", stderr.String())
		}
		time.Sleep(2 * time.Millisecond)
	}

	_, _, err := (&daemon.Client{Socket: socket}).Fetch(context.Background())
	if err == nil {
		// Only a macOS test host with root reaches here.
		cancel()
		<-done
		return
	}
	// Not root here, so the daemon says so rather than read at all.
	if !errors.Is(err, daemon.ErrUnprivileged) || !strings.Contains(err.Error(), "not running as root") {
		t.Fatalf("Fetch error = %v, want the not-root status", err)
	}

	cancel()
	if code := <-done; code != exitOK {
		t.Errorf("exit after cancel = %d, want %d", code, exitOK)
	}
	if !strings.Contains(stderr.String(), "listening") || !strings.Contains(stderr.String(), "not root") {
		t.Errorf("log lacks the start and failure lines:\n%s", stderr.String())
	}
}

// testGroupName is a group that exists on the test host: the test user's own.
func testGroupName(t *testing.T) string {
	t.Helper()
	g, err := user.LookupGroupId(fmt.Sprint(os.Getgid()))
	if err != nil {
		t.Fatalf("lookup group %d: %v", os.Getgid(), err)
	}
	return g.Name
}

// shortSocketPath is a unix socket path for one test: short, because macOS
// caps a unix socket path at 104 bytes and a sandboxed build directory can
// exceed that on its own.
func shortSocketPath(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "xtmd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("remove %s: %v", dir, err)
		}
	})
	return filepath.Join(dir, "s.sock")
}
