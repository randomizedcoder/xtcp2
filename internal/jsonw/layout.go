package jsonw

// ArrayLines is whether -p puts every array element on a line of its own, as
// iproute2 7.4.0 (3047edd3) does. cmd/goip sets it; the tc, bridge, tipc,
// rdma, vdpa and devlink clones follow older releases.
var ArrayLines = false

// Layout is json_writer.c's punctuation and, under -p, its whitespace. 7.3.0
// and older write `[ {`, `},{` and `[ "UP","LOWER_UP" ]`; see ArrayLines.
// Each method appends to b; the zero value writes the compact document.
type Layout struct {
	Pretty bool
	depth  int
	// sep is whether the next value in the open container follows another.
	sep bool
	// named is whether the next value is a member's, on its name's line.
	named bool
}

// indentCst is jsonw_indent's step.
const indentCst = "    "

// eor is jsonw_eor: the separator a value starts with.
func (l *Layout) eor(b []byte) []byte {
	if l.sep {
		b = append(b, ',')
	}
	if ArrayLines && !l.named && (l.sep || l.depth > 0) {
		b = l.eol(b)
	}
	l.sep, l.named = true, false
	return b
}

// eol is jsonw_eol.
func (l *Layout) eol(b []byte) []byte {
	if !l.Pretty {
		return b
	}
	b = append(b, '\n')
	for range l.depth {
		b = append(b, indentCst...)
	}
	return b
}

// Name is jsonw_name.
func (l *Layout) Name(b []byte, key string) []byte {
	return l.afterName(Append(l.beforeName(b), key))
}

func (l *Layout) beforeName(b []byte) []byte {
	b = l.eor(b)
	if !ArrayLines {
		b = l.eol(b)
	}
	l.sep = false
	return b
}

func (l *Layout) afterName(b []byte) []byte {
	l.named = true
	b = append(b, ':')
	if l.Pretty {
		b = append(b, ' ')
	}
	return b
}

// Value writes one scalar, already in JSON.
func (l *Layout) Value(b []byte, token string) []byte { return append(l.eor(b), token...) }

func (l *Layout) begin(b []byte, c byte) []byte {
	b = append(l.eor(b), c)
	l.depth++
	l.sep = false
	return b
}

func (l *Layout) end(b []byte, c byte) []byte {
	l.depth = max(l.depth-1, 0)
	if l.sep {
		b = l.eol(b)
	}
	l.sep = true
	return append(b, c)
}

// StartObject is jsonw_start_object.
func (l *Layout) StartObject(b []byte) []byte { return l.begin(b, '{') }

// EndObject is jsonw_end_object.
func (l *Layout) EndObject(b []byte) []byte { return l.end(b, '}') }

// StartArray is jsonw_start_array.
func (l *Layout) StartArray(b []byte) []byte {
	b = l.begin(b, '[')
	if l.Pretty && !ArrayLines {
		b = append(b, ' ')
	}
	return b
}

// EndArray is jsonw_end_array, which ends on the last element's line unless
// ArrayLines.
func (l *Layout) EndArray(b []byte) []byte {
	if ArrayLines {
		return l.end(b, ']')
	}
	if l.Pretty && l.sep {
		b = append(b, ' ')
	}
	l.sep = false
	return l.end(b, ']')
}

// Format is the JSON document doc as json_writer writes it: laid out by
// Layout, with only the escapes jsonw_puts makes, where encoding/json also
// escapes <, > and &. doc's own whitespace is dropped; doc must be valid.
func Format(doc []byte, pretty bool) []byte {
	if !pretty {
		return compact(make([]byte, 0, len(doc)+1), doc)
	}
	l := Layout{Pretty: true}
	return l.Document(make([]byte, 0, 2*len(doc)), doc)
}

// compact is Format without -p: it drops whitespace, rewrites the strings
// whose escapes differ, and copies the rest of doc in runs.
func compact(out, doc []byte) []byte {
	start := 0
	for i := 0; i < len(doc); {
		switch doc[i] {
		case ' ', '\t', '\n', '\r':
			out = append(out, doc[start:i]...)
			i++
			start = i
		case '"':
			end := stringEnd(doc, i)
			if !plain(doc[i:end]) {
				out = appendString(append(out, doc[start:i]...), doc[i:end])
				start = end
			}
			i = end
		default:
			i++
		}
	}
	return append(out, doc[start:]...)
}

// plain reports whether the quoted string tok is already as Append writes it.
func plain(tok []byte) bool {
	if len(tok) < 2 || tok[len(tok)-1] != '"' {
		return false
	}
	for _, c := range tok {
		if c < 0x20 || c == '\\' || c == 0x7f {
			return false
		}
	}
	return true
}

// appendString appends the quoted string tok with only jsonw_puts' escapes.
func appendString(out, tok []byte) []byte {
	if plain(tok) {
		return append(out, tok...)
	}
	return Append(out, unquote(tok[1:max(len(tok)-1, 1)]))
}

// Document is Format for a document that is the next value of an open one.
func (l *Layout) Document(out, doc []byte) []byte {
	for i := 0; i < len(doc); {
		switch c := doc[i]; c {
		case ' ', '\t', '\n', '\r', ',', ':':
			i++
		case '{':
			out = l.StartObject(out)
			i++
		case '}':
			out = l.EndObject(out)
			i++
		case '[':
			out = l.StartArray(out)
			i++
		case ']':
			out = l.EndArray(out)
			i++
		case '"':
			end := stringEnd(doc, i)
			if isName(doc, end) {
				out = l.afterName(appendString(l.beforeName(out), doc[i:end]))
			} else {
				out = appendString(l.eor(out), doc[i:end])
			}
			i = end
		default:
			end := i + 1
			for end < len(doc) && !isDelim(doc[end]) {
				end++
			}
			out = append(l.eor(out), doc[i:end]...)
			i = end
		}
	}
	return out
}

func isDelim(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', ',', ':', '{', '}', '[', ']', '"':
		return true
	}
	return false
}

// isName reports whether a colon is the next token at i.
func isName(doc []byte, i int) bool {
	for ; i < len(doc); i++ {
		switch doc[i] {
		case ' ', '\t', '\n', '\r':
		default:
			return doc[i] == ':'
		}
	}
	return false
}

// stringEnd is the index past the closing quote of the string at i.
func stringEnd(doc []byte, i int) int {
	for i++; i < len(doc); i++ {
		switch doc[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(doc)
}
