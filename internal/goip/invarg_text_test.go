//go:build goip_write

package goip

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// TestInvargTextEndsLikeIp pins the whole tail of each invarg message
// ip route and ip address print, newline included (AW8): iproute2 7.2.0's
// ip/iproute.c iproute_modify and ip/ipaddress.c ipaddr_modify end these
// texts in "\n", so stderr carries a blank line, and goip's must too. The
// other write tests match a fragment, which cannot see the newline.
//
// go test ./internal/goip/ -run TestInvargTextEndsLikeIp
func TestInvargTextEndsLikeIp(t *testing.T) {
	const p24 = "198.51.100.0/24"
	tests := []struct {
		description string
		object      string // "route" or "addr"
		args        string
		expected    string // the error's suffix
	}{
		{"negative: route scope (iproute.c:1279)", "route", p24 + " scope bogus", "invalid \"scope\" value\n"},
		{"negative: route protocol (1471)", "route", p24 + " proto 256", "\"protocol\" value is invalid\n"},
		{"negative: route nhid (1464)", "route", p24 + " nhid x", "\"id\" value is invalid\n"},
		{"negative: route pref (1515)", "route", p24 + " pref bogus", "\"pref\" value is invalid\n"},
		{"negative: route tos (1256)", "route", p24 + " tos bogus", "\"tos\" value is invalid\n"},
		{"negative: route realm (1454)", "route", p24 + " realm bogus", "\"realm\" value is invalid\n"},
		{"negative: route expires (1263)", "route", p24 + " expires x", "\"expires\" value is invalid\n"},
		{"negative: route metric (1272)", "route", p24 + " metric x", "\"metric\" value is invalid\n"},
		{"negative: a metrics keyword, mtu (1291)", "route", p24 + " mtu x", "\"mtu\" value is invalid\n"},
		{"negative: a time metric, rto_min (1344)", "route", p24 + " rto_min 500us", "\"rto_min\" value is invalid\n"},
		{"boundary: quickack 2 (1415)", "route", p24 + " quickack 2", "\"quickack\" value should be 0 or 1\n"},
		{"negative: quickack x (1413)", "route", p24 + " quickack x", "\"quickack\" value is invalid\n"},
		{"negative: features (1399)", "route", p24 + " features bogus", "\"features\" value not valid\n"},
		{"corner: a second via (1221)", "route", p24 + " via 192.0.2.1 via 192.0.2.2", "use nexthop syntax to specify multiple via\n"},
		{"negative: table (1478)", "route", p24 + " table mgmt", "\"table\" value is invalid\n"},
		{"negative: ttl-propagate (1539)", "route", p24 + " ttl-propagate x", "\"ttl-propagate\" value is invalid\n"},
		{"negative: a nexthop realm (1070)", "route", p24 + " nexthop via 192.0.2.1 realm bogus", "\"realm\" value is invalid\n"},
		{"boundary: a nexthop weight 0 (1061)", "route", p24 + " nexthop via 192.0.2.1 weight 0", "\"weight\" is invalid\n"},
		{"negative: a nexthop weight x (1061)", "route", p24 + " nexthop via 192.0.2.1 weight x", "\"weight\" is invalid\n"},
		{"negative: vrf not a VRF (1492)", "route", p24 + " vrf nosuch", "Invalid VRF\n"},
		{"negative: addr proto (ipaddress.c:2558)", "addr", "192.0.2.1/24 proto 300 dev d0", "\"proto\" value is invalid\n"},
		{"negative: addr metric (2528)", "addr", "192.0.2.1/24 metric x dev d0", "\"metric\" value is invalid\n"},
		{"corner: addr scope has no newline in ip either (2511)", "addr", "192.0.2.1/24 scope bogus dev d0", "invalid scope value."},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			var err error
			args := strings.Fields(tc.args)
			if tc.object == "route" {
				links := newFakeLinks()
				_, err = parseRouteWriteArgs(lookupRouteWriteVerb("add"), unix.AF_UNSPEC, args, links.resolve, links.vrfTable)
			} else {
				links := &fakeLinks{idx: map[string]int32{"d0": 3}}
				var warn bytes.Buffer
				_, err = parseAddrWriteArgs(lookupAddrWriteVerb("add"), unix.AF_UNSPEC, args, links.resolve, &warn)
			}
			if err == nil || !strings.HasSuffix(err.Error(), tc.expected) {
				t.Fatalf("err = %v, want one ending in %q", err, tc.expected)
			}
		})
	}
}
