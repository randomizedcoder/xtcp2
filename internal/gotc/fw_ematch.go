//go:build gotc_write

package gotc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"

	"github.com/randomizedcoder/xtcp2/pkg/xtcpnl"
)

// tc's ematch tree at iproute2 v7.2.0: the flex lexer (tc/emp_ematch.l),
// the bison grammar (tc/emp_ematch.y) and m_ematch.c's parse side
// (parse_ematch, flatten_tree, parse_tree, em_parse_error). The kinds'
// parse_eopt are fw_emkinds.go.
//
// tc keeps the lexer's and the parser's state in statics that nothing
// resets: flex's buffer and start condition, the strbuf every quoted
// string points into, and ematch_root. gotc keeps them on the runner
// (r.em), so a later `match` on the line, or a later batch line, sees what
// tc's does (W124, W128, W129). Where tc writes or reads memory it does
// not own, or loops forever, gotc refuses instead.

// emState is tc's ematch statics.
type emState struct {
	buf        []byte  // flex's buffer: what YY_INPUT read that no token has taken
	bufSize    int     // yy_buf_size, 0 before the first read (YY_BUF_SIZE)
	eofPending bool    // YY_BUFFER_EOF_PENDING
	lexstr     bool    // the start condition is lexstr, inside a quoted string
	strbuf     []byte  // strbuf, len(strbuf) its size; nil before the first '"'
	strIdx     int     // strbuf_index
	strKnown   int     // strbuf's bytes calloc set or a string wrote; past them is realloc's garbage
	quoted     bool    // a quoted token points into strbuf
	root       *emNode // ematch_root
}

// The flex buffer's sizes (flex 2.6.4's skeleton): YY_BUF_SIZE and
// YY_READ_BUF_SIZE, the most one YY_INPUT call may return.
const (
	emYYBufSize     = 16384
	emYYReadBufSize = 8192
	emStrbufStep    = 512 // strbuf_enlarge's step, and calloc's first size
	emYYMaxDepth    = 10000
	emKindBufSize   = 64 // parse_tree's char buf[64]
)

// emArg is struct bstr. An unquoted word owns its bytes (bstr_alloc); a
// quoted string is a length into the shared strbuf (bstr_new does not
// copy), so it reads whatever strbuf holds when it is used (W124).
type emArg struct {
	data   []byte
	n      int
	quoted bool
	next   *emArg
}

// emNode is struct ematch.
type emNode struct {
	args      *emArg
	index     int
	inverted  bool
	relation  uint16
	childRef  int
	child     *emNode
	next      *emNode
	flattened bool // flatten_tree has linked this root's children already
}

// errEmatch is parse_ematch's nonzero return: the kind prints
// `Illegal "ematch"` and fails.
var errEmatch = errors.New("gotc: ematch parse failed")

// emRefuse is a refusal of what tc does with memory it does not own.
func emRefuse(what string) error {
	return fmt.Errorf("%w: tc ematch %s", errNotImplemented, what)
}

// The tokens (emp_ematch.y's %token, then the two literal characters).
const (
	emTokEOF = iota
	emTokError
	emTokAttr
	emTokAnd
	emTokOr
	emTokNot
	emTokLParen
	emTokRParen
)

// emLexer is one parse_ematch's ematch_argc and ematch_argv: words[i] is
// the next word YY_INPUT reads.
type emLexer struct {
	words []string
	i     int
}

// emBytes is b's data as tc reads it: a quoted string's strbuf prefix.
func (r *runner) emBytes(b *emArg) []byte {
	if b.quoted {
		return r.em.strbuf[:b.n]
	}
	return b.data
}

// emCString is b->data as a C string function reads it: an unquoted word
// to its end; a quoted string to strbuf's first NUL, which may lie past
// its length (W124). With no NUL in what strbuf holds, tc reads past it.
func (r *runner) emCString(b *emArg) (string, error) {
	if !b.quoted {
		return string(b.data), nil
	}
	for i, c := range r.em.strbuf[:r.em.strKnown] {
		if c == 0 {
			return string(r.em.strbuf[:i]), nil
		}
	}
	return "", emRefuse("string read past strbuf (W124)")
}

// emRefill is yy_get_next_buffer and YY_INPUT: the next non-empty word and
// a space appended to the buffer, pending the length of the token being
// matched. false is end of input: with nothing pending flex restarts (the
// buffer emptied, the start condition kept); with a token pending it is
// matched first and the next read is the end.
func (r *runner) emRefill(l *emLexer, pending int) bool {
	st := &r.em
	if st.bufSize == 0 {
		st.bufSize = emYYBufSize
	}
	got := false
	if !st.eofPending {
		maxSize := st.bufSize - pending - 1
		for maxSize <= 0 {
			st.bufSize *= 2
			maxSize = st.bufSize - pending - 1
		}
		maxSize = min(maxSize, emYYReadBufSize)
		for l.i < len(l.words) && l.words[l.i] == "" {
			l.i++ // NEXT_EM_ARG past an empty word
		}
		if l.i < len(l.words) {
			w := l.words[l.i]
			if maxSize <= len(w)+1 {
				r.errf("match argument too long.\n") // W127: the word is not taken
			} else {
				st.buf = append(append(st.buf, w...), ' ')
				l.i++
				got = true
			}
		}
	}
	if got {
		return true
	}
	if pending == 0 {
		st.buf, st.eofPending = st.buf[:0], false // yyrestart
		return false
	}
	st.eofPending = true
	return false
}

// emEnlarge is strbuf_enlarge: realloc by 512. Any quoted token already
// returned points into the old block (W124).
func (r *runner) emEnlarge() error {
	st := &r.em
	if st.quoted {
		return emRefuse("strbuf realloc under a quoted token (W124)")
	}
	st.strbuf = append(st.strbuf, make([]byte, emStrbufStep)...)
	return nil
}

// emAppendChar is strbuf_append_char.
func (r *runner) emAppendChar(c byte) error {
	st := &r.em
	for st.strIdx >= len(st.strbuf) {
		if err := r.emEnlarge(); err != nil {
			return err
		}
	}
	st.strbuf[st.strIdx] = c
	st.strIdx++
	st.strKnown = max(st.strKnown, st.strIdx)
	return nil
}

// emAppendRun is strbuf_append_charp: one size test before a memcpy of the
// whole run, so a run past strbuf's end writes past the block (W123).
func (r *runner) emAppendRun(s []byte) error {
	st := &r.em
	for st.strIdx >= len(st.strbuf) {
		if err := r.emEnlarge(); err != nil {
			return err
		}
	}
	if st.strIdx+len(s) > len(st.strbuf) {
		return emRefuse("quoted run past strbuf (W123)")
	}
	copy(st.strbuf[st.strIdx:], s)
	st.strIdx += len(s)
	st.strKnown = max(st.strKnown, st.strIdx)
	return nil
}

// emSpace is the lexer's [ \t\r\n].
func emSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

// emLex is ematch_lex: the next token, and an ATTRIBUTE's bstr.
func (r *runner) emLex(l *emLexer) (int, *emArg, error) {
	st := &r.em
	for {
		if len(st.buf) == 0 {
			if !r.emRefill(l, 0) {
				return emTokEOF, nil, nil
			}
			continue
		}
		if st.lexstr {
			tok, a, done, err := r.emLexStr(l)
			if err != nil || done {
				return tok, a, err
			}
			continue
		}
		c := st.buf[0]
		switch {
		case emSpace(c):
			r.emSkipSpace(l)
		case c == '"':
			if st.strbuf == nil {
				st.strbuf = make([]byte, emStrbufStep)
				st.strKnown = emStrbufStep
			}
			st.strIdx = 0
			st.lexstr = true
			st.buf = st.buf[1:]
		case c == '(':
			st.buf = st.buf[1:]
			return emTokLParen, nil, nil
		case c == ')':
			st.buf = st.buf[1:]
			return emTokRParen, nil, nil
		default:
			// [^" \t\r\n()][^ \t\r\n()]*: every chunk ends in a space, so
			// a word never runs to the buffer's end.
			n := 1
			for n < len(st.buf) && !emSpace(st.buf[n]) && st.buf[n] != '(' && st.buf[n] != ')' {
				n++
			}
			w := st.buf[:n]
			st.buf = st.buf[n:]
			switch {
			case emFold(w, "and"):
				return emTokAnd, nil, nil
			case emFold(w, "or"):
				return emTokOr, nil, nil
			case emFold(w, "not"):
				return emTokNot, nil, nil
			}
			return emTokAttr, &emArg{data: append([]byte(nil), w...), n: n}, nil
		}
	}
}

// emSkipSpace is [ \t\r\n]+, reading on while the run reaches the
// buffer's end.
func (r *runner) emSkipSpace(l *emLexer) {
	st := &r.em
	pending := 0
	for {
		n := 0
		for n < len(st.buf) && emSpace(st.buf[n]) {
			n++
		}
		pending += n
		if n < len(st.buf) {
			st.buf = st.buf[n:]
			return
		}
		st.buf = st.buf[:0]
		if !r.emRefill(l, pending) {
			return
		}
	}
}

// emFold is [aA][nN][dD] and the like: w is word in any case.
func emFold(w []byte, word string) bool {
	if len(w) != len(word) {
		return false
	}
	for i := range w {
		if w[i]|0x20 != word[i] {
			return false
		}
	}
	return true
}

// emLexStr is one <lexstr> rule. done is a token returned: the closing
// quote's ATTRIBUTE, or ERROR.
func (r *runner) emLexStr(l *emLexer) (tok int, a *emArg, done bool, err error) {
	st := &r.em
	c := st.buf[0]
	switch c {
	case '"':
		st.buf = st.buf[1:]
		st.lexstr = false
		st.quoted = true
		return emTokAttr, &emArg{n: st.strIdx, quoted: true}, true, nil
	case '\\':
		return r.emEscape()
	case '\n':
		// No rule takes a raw newline: flex's default ECHOes it to
		// stdout and the string goes on without it (W142).
		st.buf = st.buf[1:]
		r.o.raw("\n")
		return 0, nil, false, nil
	}
	// [^\\\n\"]+, read on across words while it reaches the buffer's end.
	var run []byte
	for {
		n := 0
		for n < len(st.buf) && st.buf[n] != '\\' && st.buf[n] != '\n' && st.buf[n] != '"' {
			n++
		}
		run = append(run, st.buf[:n]...)
		if n < len(st.buf) {
			st.buf = st.buf[n:]
			break
		}
		st.buf = st.buf[:0]
		if !r.emRefill(l, len(run)) {
			break
		}
	}
	return 0, nil, false, r.emAppendRun(run)
}

// emEscape is the backslash rules, longest match first and the earlier
// rule on a tie: \[0-7]{1,3}, \[0-9]+ (refused), \x[0-9a-fA-F]{1,2}, the
// seven letters, then \(.|\n). A chunk ends in a space, so the backslash
// always has a character after it in the buffer.
func (r *runner) emEscape() (int, *emArg, bool, error) {
	st := &r.em
	rest := st.buf[1:]
	dec, oct := 0, 0
	for dec < len(rest) && rest[dec] >= '0' && rest[dec] <= '9' {
		dec++
	}
	for oct < len(rest) && oct < 3 && rest[oct] >= '0' && rest[oct] <= '7' {
		oct++
	}
	switch {
	case dec > 0 && oct == dec:
		v := 0
		for _, d := range rest[:oct] {
			v = v*8 + int(d-'0')
		}
		st.buf = st.buf[1+oct:]
		if v > 0xFF {
			r.errf("error: octal escape sequence out of range\n")
			return emTokError, nil, true, nil
		}
		return 0, nil, false, r.emAppendChar(byte(v))
	case dec > 0:
		st.buf = st.buf[1+dec:] // "\0123" too: [0-9]+ is the longer (W141)
		r.errf("error: invalid octale escape sequence\n")
		return emTokError, nil, true, nil
	case rest[0] == 'x' && len(rest) > 1 && hexVal(rest[1]) >= 0:
		h, v := 1, hexVal(rest[1])
		if len(rest) > 2 && hexVal(rest[2]) >= 0 {
			h, v = 2, v*16+hexVal(rest[2])
		}
		st.buf = st.buf[2+h:]
		return 0, nil, false, r.emAppendChar(byte(v))
	}
	c := rest[0]
	switch c {
	case 'n':
		c = '\n'
	case 'r':
		c = '\r'
	case 't':
		c = '\t'
	case 'v':
		c = '\v'
	case 'b':
		c = '\b'
	case 'f':
		c = '\f'
	case 'a':
		c = '\a'
	}
	st.buf = st.buf[2:]
	return 0, nil, false, r.emAppendChar(c)
}

// emVal is a bison semantic value.
type emVal struct {
	e *emNode
	b *emArg
	i uint16
}

// The parser's actions, from bison 3.8.2's tables for emp_ematch.y
// (bison -v's states 0-20).
const (
	emActErr = iota
	emActShift
	emActReduce
	emActAccept
)

// emNeedsLookahead are the states with a shift: bison reads a token
// there; the others take their default reduction without one.
var emNeedsLookahead = [21]bool{0: true, 2: true, 3: true, 4: true, 5: true, 10: true,
	11: true, 12: true, 14: true, 15: true, 16: true, 17: true}

// emLookahead are the actions bison takes on a particular token: its
// shifts, and state 0's empty input and state 3's end of input.
var emLookahead = []struct{ state, tok, act, n int }{
	{0, emTokNot, emActShift, 1}, {10, emTokNot, emActShift, 1}, {12, emTokNot, emActShift, 1},
	{0, emTokEOF, emActReduce, 1},
	{2, emTokEOF, emActShift, 6},
	{3, emTokEOF, emActReduce, 2},
	{4, emTokAnd, emActShift, 8}, {4, emTokOr, emActShift, 9},
	{5, emTokAttr, emActShift, 11}, {5, emTokLParen, emActShift, 12},
	{11, emTokLParen, emActShift, 14},
	{14, emTokAttr, emActShift, 16}, {16, emTokAttr, emActShift, 16},
	{15, emTokRParen, emActShift, 18},
	{17, emTokRParen, emActShift, 20},
}

// emDefault is each state's default action (yydefact): a reduction, the
// accept, or (the zero value) an error.
var emDefault = [21]struct{ act, n int }{
	0: {emActReduce, 12}, 10: {emActReduce, 12}, 12: {emActReduce, 12},
	1: {emActReduce, 13}, 4: {emActReduce, 4}, 6: {emActAccept, 0},
	7: {emActReduce, 3}, 8: {emActReduce, 10}, 9: {emActReduce, 11},
	13: {emActReduce, 5}, 16: {emActReduce, 8},
	18: {emActReduce, 7}, 19: {emActReduce, 9}, 20: {emActReduce, 6},
}

// emAction is the action in state for tok: a shift to n, a reduction by
// rule n, an error or accept.
func emAction(state, tok int) (int, int) {
	for _, a := range emLookahead {
		if a.state == state && a.tok == tok {
			return a.act, a.n
		}
	}
	d := emDefault[state]
	return d.act, d.n
}

// The nonterminals, and each rule's left side and length.
const (
	emNtInput = iota
	emNtExpr
	emNtMatch
	emNtArgs
	emNtRelation
	emNtInvert
)

var emRules = [14]struct{ lhs, n int }{
	1: {emNtInput, 0}, 2: {emNtInput, 1}, 3: {emNtInput, 2},
	4: {emNtExpr, 1}, 5: {emNtExpr, 3},
	6: {emNtMatch, 5}, 7: {emNtMatch, 4},
	8: {emNtArgs, 1}, 9: {emNtArgs, 2},
	10: {emNtRelation, 1}, 11: {emNtRelation, 1},
	12: {emNtInvert, 0}, 13: {emNtInvert, 1},
}

// emGoto is the goto table.
func emGoto(state, nt int) int {
	switch nt {
	case emNtInput:
		return 2
	case emNtExpr:
		switch state {
		case 10:
			return 13
		case 12:
			return 15
		}
		return 3
	case emNtMatch:
		return 4
	case emNtInvert:
		return 5
	case emNtRelation:
		return 10
	}
	if state == 16 {
		return 19
	}
	return 17 // args from 14
}

// emParse is ematch_parse, yacc.c's driver: 0 accepted, 1 aborted on a
// syntax error, 2 its stack past YYMAXDEPTH. msg is what yyerror kept.
// The one recovery the grammar has is `input: expr error`: an error with
// a whole tree read shifts error and accepts, the bad token read and
// dropped.
func (r *runner) emParse(l *emLexer) (rc int, msg string, err error) {
	states := []int{0}
	vals := []emVal{{}}
	tok, haveTok := 0, false
	var tokVal *emArg
	push := func(s int, v emVal) bool {
		states, vals = append(states, s), append(vals, v)
		return len(states) < emYYMaxDepth
	}
	for {
		st := states[len(states)-1]
		if emNeedsLookahead[st] && !haveTok {
			if tok, tokVal, err = r.emLex(l); err != nil {
				return 0, "", err
			}
			haveTok = true
		}
		act, n := emAction(st, tok)
		switch act {
		case emActAccept:
			return 0, "", nil
		case emActShift:
			v := emVal{b: tokVal}
			if n == 6 {
				return 0, "", nil // $end shifted: YYFINAL's accept
			}
			haveTok = false
			if !push(n, v) {
				return 2, "memory exhausted", nil
			}
		case emActReduce:
			rule := emRules[n]
			top := vals[len(vals)-rule.n:]
			var v emVal
			switch n {
			case 2:
				r.em.root = top[0].e
			case 3:
				r.em.root = top[0].e
				return 0, "", nil // YYACCEPT in the action
			case 4, 8:
				v = top[0]
			case 5:
				top[0].e.relation, top[0].e.next = top[1].i, top[2].e
				v = top[0]
			case 6:
				top[1].b.next = top[3].b
				v.e = &emNode{args: top[1].b, inverted: top[0].i != 0}
			case 7:
				v.e = &emNode{inverted: top[0].i != 0, child: top[2].e}
			case 9:
				top[0].b.next = top[1].b
				v = top[0]
			case 10:
				v.i = xtcpnl.TcfEmRelAnd
			case 11:
				v.i = xtcpnl.TcfEmRelOr
			case 13:
				v.i = 1
			}
			states, vals = states[:len(states)-rule.n], vals[:len(vals)-rule.n]
			if !push(emGoto(states[len(states)-1], rule.lhs), v) {
				return 2, "memory exhausted", nil
			}
		default:
			// yyerrlab: only state 3 shifts error, and nothing is ever
			// above it, so the pops reach it or empty the stack.
			if st != 3 {
				return 1, "syntax error", nil
			}
			r.em.root = vals[len(vals)-1].e
			return 0, "", nil
		}
	}
}

// emCtx is one parse_ematch's view for em_parse_error: the words from
// begin_argv to ematch_argv.
type emCtx struct {
	words []string
	at    int // ematch_argv's index into words
}

// emParseError is em_parse_error: the message, the words read with the
// last marked, the kind's arguments with carg marked, then the usage.
func (r *runner) emParseError(c *emCtx, msg string, args, carg *emArg, e *emUtil, format string, a ...any) error {
	r.errf(format, a...)
	if msg != "" {
		r.errf(": %s\n... ", msg)
	} else {
		r.errf("\n... ")
	}
	for i, w := range c.words[:max(c.at, 0)] {
		if i == c.at-1 {
			r.errf(">>%s<< ", w)
		} else {
			r.errf("%s ", w)
		}
	}
	r.errf("...\n")
	if args != nil {
		r.errf("... %s(", e.kind)
		for b := args; b != nil; b = b.next {
			if b == carg {
				r.errf(">>")
			}
			for _, ch := range r.emBytes(b) {
				if ch < 0x20 || ch > 0x7e {
					ch = '.'
				}
				r.errf("%c", ch)
			}
			if b == carg {
				r.errf("<<")
			}
			if b.next != nil {
				r.errf(" ")
			}
		}
		r.errf(")...\n")
	}
	if e == nil {
		r.errf("%s", "Usage: EXPR\n"+
			"where: EXPR  := TERM [ { and | or } EXPR ]\n"+
			"       TERM  := [ not ] { MATCH | '(' EXPR ')' }\n"+
			"       MATCH := module '(' ARGS ')'\n"+
			"       ARGS := ARG1 ARG2 ...\n"+
			"\n"+
			"Example: a(x y) and not (b(x) or c(x y z))\n")
	} else {
		e.usage(r)
	}
	return errEmatch
}

// parseEmatch is parse_ematch(&argc, &argv, tcaID, n): args[0] is the
// "match" NEXT_ARG stepped past. It returns where argv is left, after the
// look-ahead's undo: the word after the tree, or the tree's last word
// when the tree ends the line (F25). errEmatch is its nonzero return.
func (r *runner) parseEmatch(m *fmod, args []string, tcaID uint16) ([]string, error) {
	l := &emLexer{words: args[1:]}
	rc, msg, err := r.emParse(l)
	if err != nil {
		return nil, err
	}
	c := &emCtx{words: l.words, at: l.i}
	if rc != 0 {
		return nil, r.emParseError(c, msg, nil, nil, nil, "Parse error")
	}
	l.i-- // undo look ahead by parser
	c.at = l.i
	if l.i < 0 {
		// argv is back on "match": the kind calls parse_ematch again on
		// the same words, for ever when the first is too long (W127).
		return nil, emRefuse("parse that ends back on match (W127)")
	}
	if root := r.em.root; root != nil {
		if root.flattened && emHasContainer(root) {
			// An empty tree resends the last root (W128); flattening it
			// again links a child list into itself.
			return nil, emRefuse("stale root with a container (W128)")
		}
		root.flattened = true
		hdr := xtcpnl.TcfEmatchTreeHdr{
			NMatches: uint16(emFlatten(root, root) & 0xFFFF),
			ProgID:   xtcpnl.TcfEmProgTc,
		}
		tail := m.ops.begin(maxMsg, tcaID)
		m.ops.put(maxMsg, xtcpnl.TcaEmatchTreeHdr, hdr.Append(nil))
		list := m.ops.begin(maxMsg, xtcpnl.TcaEmatchTreeList)
		if err := r.emParseTree(m, c, root); err != nil {
			return nil, err
		}
		m.ops.end(list)
		m.ops.end(tail)
	}
	return args[1+l.i:], nil
}

// emHasContainer is whether any match on root's chain is a container.
func emHasContainer(root *emNode) bool {
	for t := root; t != nil; t = t.next {
		if t.child != nil {
			return true
		}
	}
	return false
}

// emFlatten is flatten_tree: each container's child list joins the tail
// of the whole chain, then every match is numbered along it and each
// container takes its child's number.
func emFlatten(head, tree *emNode) int {
	count := 0
	for {
		count++
		if tree.child != nil {
			t := head
			for t.next != nil {
				t = t.next
			}
			t.next = tree.child
			count += emFlatten(head, tree.child)
		}
		if tree.relation == 0 {
			break
		}
		tree = tree.next
	}
	i := 0
	for t := head; t != nil; t = t.next {
		t.index = i
		i++
	}
	for t := head; t != nil; t = t.next {
		if t.child != nil {
			t.childRef = t.child.index
		}
	}
	return count
}

// emParseTree is parse_tree: match nests 1..N along the chain, each a
// container's header and child number, or the kind's header and payload.
func (r *runner) emParseTree(m *fmod, c *emCtx, tree *emNode) error {
	index := 1
	for t := tree; t != nil; t = t.next {
		hdr := xtcpnl.TcfEmatchHdr{Flags: t.relation}
		if t.inverted {
			hdr.Flags |= xtcpnl.TcfEmInvert
		}
		nest := m.ops.begin(maxMsg, uint16(index&0xFFFF))
		index++
		if t.child != nil {
			m.ops.raw(maxMsg, hdr.Append(nil))
			m.ops.raw(maxMsg, binary.LittleEndian.AppendUint32(nil, uint32(t.childRef)&0xFFFFFFFF))
			m.ops.end(nest)
			continue
		}
		kind, err := r.emKindWord(t.args)
		if err != nil {
			return err
		}
		e := emUtils[kind]
		if e == nil {
			r.errf("Unknown ematch \"%s\"\n", kind)
			return errEmatch
		}
		num, err := r.emLookupID(kind)
		if err != nil {
			if errors.Is(err, errMapNoent) {
				r.errf("Error: Unable to find ematch \"%s\" in %s or %s\n"+
					"Please assign a unique ID to the ematch kind the suggested entry is:\n"+
					"\t%d\t%s\n", kind, confEtcDirCst+"/"+ematchMapName, r.sys.usrDir+"/"+ematchMapName, e.num, kind)
			}
			return errEmatch
		}
		hdr.Kind = uint16(num & 0xFFFF)
		if err := e.parse(r, m, c, e, hdr, t.args.next); err != nil {
			return err
		}
		m.ops.end(nest)
	}
	return nil
}

// emKindWord is parse_tree's strncpy(buf, args->data, 63) into an
// uninitialised char buf[64]: up to the first NUL (an unquoted word's is
// at its end; a quoted one reads strbuf, W124), and a kind of 63 bytes or
// more is left unterminated and read past (W126).
func (r *runner) emKindWord(b *emArg) (string, error) {
	s := b.data
	if b.quoted {
		s = r.em.strbuf // at least 512 bytes, all set
	}
	for i := 0; i < emKindBufSize-1; i++ {
		if i == len(s) || s[i] == 0 {
			return string(s[:i]), nil
		}
	}
	return "", emRefuse("kind of 63 bytes or more (W126)")
}

// emLookupID is lookup_map_id against CONF_ETC_DIR's ematch_map, then
// CONF_USR_DIR's when the first is missing or has no line for kind.
func (r *runner) emLookupID(kind string) (int32, error) {
	id, err := r.emLookupIDIn(kind, confEtcDirCst+"/"+ematchMapName)
	if errors.Is(err, errMapNoent) {
		id, err = r.emLookupIDIn(kind, r.sys.usrDir+"/"+ematchMapName)
	}
	return id, err
}

// errMapOpen is lookup_map_id's -errno for an fopen failure other than
// ENOENT: no fallback, and no message.
var errMapOpen = errors.New("ematch map: cannot open")

// emLookupIDIn is lookup_map_id on one file: fgets lines, blanks and
// comments skipped, each "%d %s"; the first whose name is kind in any
// case gives its id.
func (r *runner) emLookupIDIn(kind, path string) (int32, error) {
	content, err := r.sys.readFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, errMapNoent
		}
		return 0, errMapOpen
	}
	for _, line := range fgets(content) {
		p := trimBlank(cstr(line))
		if p == "" || p[0] == '#' || p[0] == '\n' {
			continue
		}
		id, rest, ok := scanDec(p)
		var name string
		if ok {
			name, _, ok = scanStr(rest)
		}
		if !ok {
			r.errf("ematch map %s corrupted at %s\n", path, p)
			return 0, errMapCorrupt
		}
		if strcaseEqual(name, kind) {
			return id, nil
		}
	}
	return 0, errMapNoent
}

// trimBlank is lookup_map_id's skip of leading spaces and tabs.
func trimBlank(s string) string {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return s[i:]
}

// strcaseEqual is strcasecmp(a, b) == 0 in the C locale.
func strcaseEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if x >= 'A' && x <= 'Z' {
			x += 'a' - 'A'
		}
		if y >= 'A' && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}
