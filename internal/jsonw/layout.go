package jsonw

// Layout is json_writer.c's punctuation and, under -p, its whitespace, as
// 7.3.0 and older write it: `[ {`, `},{` and `[ "UP","LOWER_UP" ]`. 7.4.0
// (3047edd3) puts every element on a line of its own. Each method appends to
// b; the zero value writes the compact document.
type Layout struct {
	Pretty bool
	depth  int
	// sep is whether the next value in the open container follows another.
	sep bool
}

// indentCst is jsonw_indent's step.
const indentCst = "    "

// eor is jsonw_eor: the separator a value starts with.
func (l *Layout) eor(b []byte) []byte {
	if l.sep {
		b = append(b, ',')
	}
	l.sep = true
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
func (l *Layout) Name(b []byte, key string) []byte { return l.name(b, Append(nil, key)) }

func (l *Layout) name(b, quoted []byte) []byte {
	b = l.eol(l.eor(b))
	l.sep = false
	b = append(append(b, quoted...), ':')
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
	if l.Pretty {
		b = append(b, ' ')
	}
	return b
}

// EndArray is jsonw_end_array, which ends on the last element's line.
func (l *Layout) EndArray(b []byte) []byte {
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
	l := Layout{Pretty: pretty}
	return l.Document(make([]byte, 0, len(doc)), doc)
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
			s := Append(nil, unquote(doc[i+1:max(end-1, i+1)]))
			if isName(doc, end) {
				out = l.name(out, s)
			} else {
				out = l.Value(out, string(s))
			}
			i = end
		default:
			end := i + 1
			for end < len(doc) && !isDelim(doc[end]) {
				end++
			}
			out = l.Value(out, string(doc[i:end]))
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
