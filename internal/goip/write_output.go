//go:build goip_write

package goip

import (
	"fmt"
	"os"
)

// canWriteRequests lets flush and restore check the destination before
// collecting requests. An empty batch must leave the capture untouched.
func (c *runCtx) canWriteRequests() bool {
	return c.capture != nil || os.Getenv(writeOutEnvCst) != ""
}

// writeRequests receives the complete batch for one command. Only CLI
// invocations use the capture file. Probe supplies io.Discard.
func (c *runCtx) writeRequests(b []byte) error {
	if c.capture != nil {
		_, err := c.capture.Write(b)
		return err
	}
	path, ok := os.LookupEnv(writeOutEnvCst)
	if !ok || path == "" {
		return ErrWriteNotApplied
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return fmt.Errorf("goip: %s: %w", writeOutEnvCst, err)
	}
	return nil
}
