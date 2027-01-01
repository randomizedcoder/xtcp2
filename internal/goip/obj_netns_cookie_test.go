package goip

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// fakeNsCookies answers NS_GET_ID from the file's text, ENOTTY when it has
// none.
func fakeNsCookies(t *testing.T) {
	t.Helper()
	prev := nsGetID
	t.Cleanup(func() { nsGetID = prev })
	nsGetID = func(fd int) (uint64, error) {
		buf := make([]byte, 32)
		n, err := unix.Read(fd, buf)
		if err != nil {
			return 0, err
		}
		v, perr := strconv.ParseUint(string(buf[:n]), 10, 64)
		if perr != nil {
			return 0, unix.ENOTTY
		}
		return v, nil
	}
}

// TestNetnsCookie is netns_cookie (ip/ipnetns.c, 7.4.0) over a fake /proc
// and namespace directory: 7 is this process's, 11 blue's, 12 pid 77's.
func TestNetnsCookie(t *testing.T) {
	const (
		noFile   = ": No such file or directory"
		cantOpen = `Cannot open network namespace "`
		cantGet  = `Cannot get cookie of network namespace "`
	)
	type result struct{ out, err string }
	pastMax := "0b1" + strings.Repeat("0", 63)
	belowMin := "-0B1" + strings.Repeat("0", 62) + "1z"
	tests := []struct {
		description string
		json        bool
		args        string
		expected    result
	}{
		{description: "positive: this process's", args: "cookie", expected: result{out: "7\n"}},
		{description: "positive: a name's", args: "cookie blue", expected: result{out: "11\n"}},
		{description: "positive: a pid's", args: "cookie 77", expected: result{out: "12\n"}},
		{description: "positive: -j is an array of one object", json: true, args: "cookie blue", expected: result{out: `[{"cookie":11}]` + "\n"}},
		{description: "negative: neither a name nor a pid", args: "cookie nosuch", expected: result{err: cantOpen + `nosuch"` + noFile}},
		{description: "negative: -j prints nothing when it fails", json: true, args: "cookie nosuch", expected: result{err: cantOpen + `nosuch"` + noFile}},
		{description: "negative: a pid that is gone", args: "cookie 99", expected: result{err: cantOpen + `99"` + noFile}},
		{description: "negative: a file that is no namespace, or an old kernel", args: "cookie junk",
			expected: result{err: cantGet + `junk": Inappropriate ioctl for device`}},
		{description: "negative: two words", args: "cookie blue 77", expected: result{err: "extra arguments specified"}},
		{description: "negative: strcmp, so no abbreviation", args: "cooki", expected: result{err: `Command "cooki" is unknown, try "ip netns help"`}},
		{description: "boundary: the largest cookie", args: "cookie max", expected: result{out: "18446744073709551615\n"}},
		{description: "boundary: cookie 0", args: "cookie zero", expected: result{out: "0\n"}},
		{description: "boundary: past int is no pid, and open's errno stays", args: "cookie 2147483648",
			expected: result{err: cantOpen + `2147483648"` + noFile}},
		{description: "boundary: past long, strtol's errno is the one shown", args: "cookie 9223372036854775808",
			expected: result{err: cantOpen + `9223372036854775808": Numerical result out of range`}},
		{description: "boundary: binary LONG_MAX plus one", args: "cookie " + pastMax,
			expected: result{err: cantOpen + pastMax + `": Numerical result out of range`}},
		{description: "boundary: binary LONG_MIN preserves the open error", args: "cookie -" + pastMax,
			expected: result{err: cantOpen + "-" + pastMax + `"` + noFile}},
		{description: "corner: binary underflow before trailing text", args: "cookie " + belowMin,
			expected: result{err: cantOpen + belowMin + `": Numerical result out of range`}},
		{description: "corner: so it is for an ID of digits then letters", args: "cookie 99999999999999999999ab",
			expected: result{err: cantOpen + `99999999999999999999ab": Numerical result out of range`}},
		{description: "corner: a name of digits is the name", args: "cookie 88", expected: result{out: "13\n"}},
		{description: "corner: a path is an invalid name, before the verb is read", args: "cookie /proc/77/ns/net",
			expected: result{err: `Invalid netns name "/proc/77/ns/net"`}},
	}
	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			fakeNsCookies(t)
			run := netnsDir(t)
			for name, text := range map[string]string{"blue": "11", "88": "13", "junk": "", "zero": "0", "max": "18446744073709551615"} {
				writeFile(t, filepath.Join(run, name), text)
			}
			fakeProc(t, map[string]string{"self/ns/net": "7", "77/ns/net": "12", "88/ns/net": "14"})
			out, err := runNetnsCtx(&nsidFake{}, tc.json, tc.args)
			if (tc.expected.err == "") != (err == nil) || (err != nil && !strings.HasSuffix(err.Error(), tc.expected.err)) {
				t.Errorf("err = %v, want %q", err, tc.expected.err)
			}
			if out != tc.expected.out {
				t.Errorf("out = %q, want %q", out, tc.expected.out)
			}
		})
	}
}
