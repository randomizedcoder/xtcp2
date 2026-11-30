//go:build !gotc_write

package gotc

import "fmt"

// Without gotc_write gotc cannot lay out a write: every filter and chain
// write verb is refused, as before increment 20 (fwrite.go is the tagged
// build's).

// filterWrite refuses do_filter's write verbs.
func (r *runner) filterWrite(verb string, _ []string) error {
	return fmt.Errorf("%w: tc filter %s", errNotImplemented, verb)
}

// chainWrite refuses do_chain's write verbs.
func (r *runner) chainWrite(verb string, _ []string) error {
	return fmt.Errorf("%w: tc chain %s", errNotImplemented, verb)
}

// emState is fw_ematch.go's ematch parser statics, which only a write
// keeps.
type emState struct{}
