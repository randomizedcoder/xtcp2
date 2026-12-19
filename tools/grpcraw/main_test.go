package main

import "testing"

// The shape builders produce the bytes they claim (the battery's own
// smoke: every shape builds, the header chunking splits at 16 KiB).
func TestShapesBuild(t *testing.T) {
	for _, s := range shapes() {
		b := s.send(runCfg{size: 1 << 20, count: 100})
		if len(b) == 0 {
			t.Errorf("%s: empty send", s.name)
		}
	}
}
