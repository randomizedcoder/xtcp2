//go:build !darwin

package main

// uptimeMS is unknown off macOS: a -daemon client there is a test or a
// relay, and this process's clock is not the Mac's tcp_now. Zero leaves
// inet_diag_msg_expires out of the records rather than filling it wrongly.
func uptimeMS() (uint32, error) {
	return 0, nil
}
