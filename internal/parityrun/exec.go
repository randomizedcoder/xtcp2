//go:build goip_write

package parityrun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// NoExit is the exit status of a command that reported none: it was stopped
// at its time limit.
const NoExit = -1

// signalBase is what a shell adds to a signal's number in $?.
const signalBase = 128

// Executor runs one shell command to its end and returns its exit status and
// output. An error means the command could not be run at all.
type Executor interface {
	Run(command string, limit time.Duration) (rc int, out string, err error)
}

// Shell runs commands with bash.
type Shell struct {
	// Scratch is the file each command's output goes to. It is a file and not
	// a pipe because a Setup step's helper may outlive the step, and a pipe it
	// held open would keep the runner waiting.
	Scratch string
}

// Run implements Executor. Output is stdout and stderr together, as a console
// shows them, less trailing blank lines.
func (s Shell) Run(command string, limit time.Duration) (int, string, error) {
	// A new file each time: an earlier command's helper may hold the old one.
	if err := os.Remove(s.Scratch); err != nil && !errors.Is(err, os.ErrNotExist) {
		return NoExit, "", err
	}
	f, err := os.OpenFile(s.Scratch, os.O_CREATE|os.O_EXCL|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return NoExit, "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "bash", "-c", command)
	cmd.Stdout, cmd.Stderr = f, f
	// Its own process group, so a command over its limit goes with its children.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	runErr := cmd.Run()
	if err := f.Close(); err != nil {
		return NoExit, "", err
	}
	b, err := os.ReadFile(s.Scratch)
	if err != nil {
		return NoExit, "", err
	}
	rc, err := exitStatus(ctx, runErr)
	return rc, strings.TrimRight(string(b), "\r\n"), err
}

// exitStatus is $? for a finished command, or NoExit at its time limit.
func exitStatus(ctx context.Context, runErr error) (int, error) {
	if runErr == nil {
		return 0, nil
	}
	if ctx.Err() != nil {
		return NoExit, nil
	}
	exit, ok := errors.AsType[*exec.ExitError](runErr)
	if !ok {
		return NoExit, fmt.Errorf("cannot run bash: %w", runErr)
	}
	if ws, ok := exit.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return signalBase + int(ws.Signal()), nil
	}
	return exit.ExitCode(), nil
}

// DryRun runs nothing: every command succeeds with no output, except the
// lookup of ip's directory, which gives IPDir.
type DryRun struct {
	IPDir string
}

// Run implements Executor.
func (d DryRun) Run(command string, _ time.Duration) (int, string, error) {
	if command == ipDirCommand {
		return 0, d.IPDir, nil
	}
	return 0, "", nil
}
