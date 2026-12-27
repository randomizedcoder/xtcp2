package jsonw

import (
	"unicode/utf16"
	"unicode/utf8"
)

// unquote undoes the escapes of a JSON string's body. Unlike strconv's and
// encoding/json's it keeps bytes that are not UTF-8.
func unquote(s []byte) []byte {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			out = append(out, s[i])
			continue
		}
		i++
		switch c := s[i]; c {
		case 't':
			out = append(out, '\t')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 'f':
			out = append(out, '\f')
		case 'b':
			out = append(out, '\b')
		case 'u':
			r, n := hexRune(s[i+1:])
			if utf16.IsSurrogate(r) && len(s) > i+n+2 && s[i+n+1] == '\\' && s[i+n+2] == 'u' {
				if lo, m := hexRune(s[i+n+3:]); utf16.DecodeRune(r, lo) != utf8.RuneError {
					r, n = utf16.DecodeRune(r, lo), n+2+m
				}
			}
			out = utf8.AppendRune(out, r)
			i += n
		default:
			out = append(out, c)
		}
	}
	return out
}

// hexRune reads up to four hex digits, and how many it read.
func hexRune(s []byte) (rune, int) {
	var r rune
	n := 0
	for ; n < 4 && n < len(s); n++ {
		c := s[n]
		switch {
		case '0' <= c && c <= '9':
			r = r<<4 | rune(c-'0')
		case 'a' <= c && c <= 'f':
			r = r<<4 | rune(c-'a'+10)
		case 'A' <= c && c <= 'F':
			r = r<<4 | rune(c-'A'+10)
		default:
			return r, n
		}
	}
	return r, n
}
