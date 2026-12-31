//go:build goip_write

package goipparity

import "slices"

// setupKeywords are the Setup step forms that are not an ip object: the words
// internal/parityrun runs itself. Its tests hold its step table to this list.
var setupKeywords = []string{"try", "sysctl", "netnsid", "peer", "tcp", "frames", "hmac", "modules", "tunhold",
	"tunhold-stop", "mrt", "smcroute"}

// SetupKeywords lists the Setup step keywords.
func SetupKeywords() []string { return slices.Clone(setupKeywords) }
