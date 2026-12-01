package gotc

import "strings"

// argMem is the memory tc's argv words sit in, as far as gotc can know it,
// for a parser that reads past a word's NUL (m_simple.c's 32-byte copy,
// W189). On the command line the words are contiguous, each with its NUL,
// and what follows the last is the environment, which gotc does not know.
// In a batch they are getline's buffer as makeargs left it: the line with a
// NUL after each word, then whatever earlier, longer lines left there.
type argMem struct {
	b    []byte   // the bytes gotc knows, from the start of the buffer
	off  []int    // each word's offset in b
	argv []string // the words, as the command got them
}

// cmdlineMem is the command line's argv: the words and a NUL after each.
func cmdlineMem(argv []string) argMem {
	m := argMem{argv: argv, off: make([]int, len(argv))}
	for i, w := range argv {
		m.off[i] = len(m.b)
		m.b = append(m.b, w...)
		m.b = append(m.b, 0)
	}
	return m
}

// bytesAt is the n bytes from word words[0] on, words being a tail of the
// command's argv: what gotc knows of them, then zeros. known is how many
// of the n it knew.
func (m *argMem) bytesAt(words []string, n int) (out []byte, known int) {
	out = make([]byte, n)
	for i := range m.argv {
		if &m.argv[i] == &words[0] {
			known = copy(out, m.b[m.off[i]:])
			return out, known
		}
	}
	return out, copy(out, words[0]+"\x00")
}

// nul is a parser's write of a NUL at byte k of word words[0], words being
// a tail of the command's argv, which tc does not undo: ll_addr_a2n's
// colons, skbedit's mark slash, get_size64_and_cell's slash on a failure,
// flow_parse_keys' commas and fw's handle slash. In a batch the byte stays
// in getline's buffer, where a later, shorter line's sdata copy reads it
// (W189). A word that is not argv's, or a k past the bytes gotc knows,
// changes nothing.
func (m *argMem) nul(words []string, k int) {
	if len(words) == 0 || k < 0 {
		return
	}
	for i := range m.argv {
		if &m.argv[i] == &words[0] {
			if j := m.off[i] + k; k < len(words[0]) && j < len(m.b) {
				m.b[j] = 0
			}
			return
		}
	}
}

// nulEach is nul at each of the first n bytes c in words[0].
func (m *argMem) nulEach(words []string, c byte, n int) {
	if len(words) == 0 {
		return
	}
	w := words[0]
	for k := 0; k < len(w) && n > 0; k++ {
		if w[k] == c {
			m.nul(words, k)
			n--
		}
	}
}

// batchMem is getline's buffer across a batch's lines.
type batchMem struct {
	b []byte
}

// load is a getline into the buffer: the line and its NUL over what was
// there, the rest left as it was.
func (m *batchMem) load(line string) {
	n := len(line) + 1
	if n > len(m.b) {
		m.b = append(m.b, make([]byte, n-len(m.b))...)
	}
	copy(m.b, line)
	m.b[len(line)] = 0
}

// cut is getcmdline's *cp = '\0' at i.
func (m *batchMem) cut(i int) {
	if i < len(m.b) {
		m.b[i] = 0
	}
}

// joined is a continuation's realloc and strcat: the joined line, and
// nothing gotc knows after it.
func (m *batchMem) joined(line string) {
	m.b = append([]byte(line), 0)
}

// args is makeargs's NULs written into the buffer, and the argMem of the
// words at offs.
func (m *batchMem) args(argv []string, offs, nuls []int) argMem {
	for _, i := range nuls {
		m.cut(i)
	}
	return argMem{b: m.b, off: offs, argv: argv}
}

// commentAt is getcmdline's strchr(line, '#'), in the string up to its
// first NUL.
func commentAt(line string) int {
	return strings.IndexByte(cstr(line), '#')
}
