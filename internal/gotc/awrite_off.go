//go:build !gotc_write

package gotc

import "fmt"

// Without gotc_write gotc cannot lay out a write: every `tc actions` write
// verb is refused, as before increment 22 (awrite.go is the tagged
// build's).

// actionModify refuses add, change and replace.
func (r *runner) actionModify(_ int, args []string) ([]string, error) {
	return nil, fmt.Errorf("%w: tc actions %s", errNotImplemented, args[0])
}

// actionDelete refuses delete.
func (r *runner) actionDelete(args []string) ([]string, error) {
	return nil, fmt.Errorf("%w: tc actions %s", errNotImplemented, args[0])
}

// actionFlush refuses flush.
func (r *runner) actionFlush(args []string) error {
	return fmt.Errorf("%w: tc actions %s", errNotImplemented, args[0])
}
