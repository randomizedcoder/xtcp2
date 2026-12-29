//go:build goip_write

package goip

import (
	"errors"
	"fmt"
	"os"
)

// canWriteRequests lets flush and restore check the destination before
// collecting requests. An empty batch must leave the capture untouched.
func (c *runCtx) canWriteRequests() bool {
	return c.capture != nil || os.Getenv(writeOutEnvCst) != ""
}

// writeRequests receives one command's messages; a batch's lines go into the
// one file, in order. Only CLI invocations use the capture file. Probe
// supplies io.Discard.
func (c *runCtx) writeRequests(b []byte) error {
	if c.capture != nil {
		_, err := c.capture.Write(b)
		return err
	}
	path, ok := os.LookupEnv(writeOutEnvCst)
	if !ok || path == "" {
		return ErrWriteNotApplied
	}
	mode := os.O_TRUNC
	if c.wrote {
		mode = os.O_APPEND
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|mode, 0o600)
	if err != nil {
		return fmt.Errorf("goip: %s: %w", writeOutEnvCst, err)
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("goip: %s: %w", writeOutEnvCst, err)
	}
	c.wrote = true
	return nil
}
