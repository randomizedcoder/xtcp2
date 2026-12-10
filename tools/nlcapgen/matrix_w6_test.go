package main

import (
	"fmt"
	"strings"
	"testing"
)

// TestW6Families holds the sr and ioam rows to what each pins.
func TestW6Families(t *testing.T) {
	fams := map[string]func() []row{"sr": srFamily, "ioam": ioamFamily}
	byID := map[string]row{}
	for name, fn := range fams {
		rows := fn()
		if err := checkRows(rows); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		classes := map[string]int{}
		for _, r := range rows {
			classes[strings.SplitN(r.Desc, ":", 2)[0]]++
			byID[r.ID] = r
		}
		for _, c := range []string{"positive", "negative", "boundary", "corner"} {
			if classes[c] == 0 {
				t.Errorf("%s has no %s row", name, c)
			}
		}
	}
	rc := func(r row) string {
		if r.Expect.RC == nil {
			return "-"
		}
		return fmt.Sprint(*r.Expect.RC)
	}
	cases := []struct {
		description string
		id          string
		expected    string // cmd|rc|refuser
	}{
		{"positive: hmac set reads its secret from the row's file", "sr/hmac-set", "ip sr hmac set 1 sha1 < /tmp/nlcap-sr-hmac-set.txt|0|none"},
		{"positive: a namespace with data and wide", "ioam/ns-add", "ip ioam namespace add 1 data 0xdeadbeef wide 0x1122334455667788|0|none"},
		{"negative: an unknown algorithm", "sr/err-alg", "ip sr hmac set 5 md5 < /tmp/nlcap-sr-err-alg.txt|255|"},
		{"negative: ioam's kernel refusals exit 1", "ioam/err-ns-dup", "ip ioam namespace add 1 data 0xdeadbeef wide 0x1122334455667788|1|kernel"},
		{"boundary: namespace 65535", "ioam/ns-max", "ip ioam namespace add 65535|0|none"},
		{"boundary: key id 4294967295", "sr/key-max", "ip sr hmac set 4294967295 sha1 < /tmp/nlcap-sr-key-max.txt|0|none"},
		{"corner: a 256-byte secret deletes key 3 (SR1)", "sr/secret-256", "ip sr hmac set 3 sha1 < /tmp/nlcap-sr-secret-256.txt|0|none"},
		{"corner: wide 10 is hex (IO2)", "ioam/wide-hex", "ip ioam namespace add 5 wide 10|0|none"},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			r, ok := byID[tc.id]
			if !ok {
				t.Fatalf("no row %s", tc.id)
			}
			if got := strings.Join([]string{r.Cmd, rc(r), string(r.Expect.RefusedBy)}, "|"); got != tc.expected {
				t.Errorf("got %q, want %q", got, tc.expected)
			}
		})
	}
	t.Run("corner: each secret file is named by its own row", func(t *testing.T) {
		for id, r := range byID {
			if strings.Contains(r.Cmd, " < ") && !strings.Contains(r.Cmd, srSecretFile(strings.TrimPrefix(id, "sr/"))) {
				t.Errorf("%s reads %s", id, r.Cmd)
			}
		}
	})
	if n := len(byID); n != 48 {
		t.Errorf("%d rows, want 48", n)
	}
}
