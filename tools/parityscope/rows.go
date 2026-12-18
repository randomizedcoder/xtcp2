package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
)

// The row fields that mark a composite literal as a parity row.
const (
	rowNameFieldCst = "Name"
	rowSlugFieldCst = "Slug"
)

// rowLit is one parity row of commands.go: its lines, its section and the
// identifiers it names (setup vars, mostly).
type rowLit struct {
	from, to int
	section  string
	idents   []string
}

// varSpec is one package-level var or const of commands.go.
type varSpec struct {
	name     string
	from, to int
	idents   []string
	hasRows  bool
}

// rowTable is commands.go read for scoping: its rows, its vars and the
// lines of everything else (funcs, types).
type rowTable struct {
	rows  []rowLit
	vars  []varSpec
	other []span
	// otherIdents are the identifiers the funcs and types name.
	otherIdents []string
	// imports are the import declarations' lines.
	imports []span
	// lines is the source, to tell a comment line from code.
	lines []string
}

// readRowTable parses one version of commands.go.
func readRowTable(src []byte) (rowTable, error) {
	var rt rowTable
	if len(src) == 0 {
		return rt, nil
	}
	rt.lines = strings.Split(string(src), "\n")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, commandsFileCst, src, parser.SkipObjectResolution)
	if err != nil {
		return rt, fmt.Errorf("parse %s: %w", commandsFileCst, err)
	}
	line := func(p token.Pos) int { return fset.Position(p).Line }
	ast.Inspect(f, func(n ast.Node) bool {
		cl, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		name, ok := rowName(cl)
		if !ok {
			return true
		}
		idents, _ := refs(cl)
		rt.rows = append(rt.rows, rowLit{from: line(cl.Pos()), to: line(cl.End()), section: sectionOf(name), idents: idents})
		return false
	})
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok {
			rt.addOther(d, line)
			continue
		}
		if gd.Tok == token.IMPORT {
			rt.imports = append(rt.imports, span{from: line(gd.Pos()), to: line(gd.End())})
			continue
		}
		if gd.Tok == token.TYPE {
			rt.addOther(gd, line)
			continue
		}
		for _, s := range gd.Specs {
			vs, ok := s.(*ast.ValueSpec)
			if !ok {
				continue
			}
			from, to := line(vs.Pos()), line(vs.End())
			if !gd.Lparen.IsValid() {
				from, to = line(gd.Pos()), line(gd.End())
			}
			idents, _ := refs(vs)
			hasRows := rt.rowsIn(from, to)
			for _, n := range vs.Names {
				rt.vars = append(rt.vars, varSpec{name: n.Name, from: from, to: to, idents: idents, hasRows: hasRows})
			}
		}
	}
	return rt, nil
}

func (rt *rowTable) addOther(n ast.Node, line func(token.Pos) int) {
	rt.other = append(rt.other, span{from: line(n.Pos()), to: line(n.End())})
	idents, _ := refs(n)
	rt.otherIdents = append(rt.otherIdents, idents...)
}

// rowName is a row literal's Name: a literal with both a Name and a Slug
// string field.
func rowName(cl *ast.CompositeLit) (string, bool) {
	var name string
	var hasName, hasSlug bool
	for _, e := range cl.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		k, ok := kv.Key.(*ast.Ident)
		if !ok {
			continue
		}
		bl, ok := kv.Value.(*ast.BasicLit)
		if !ok || bl.Kind != token.STRING {
			continue
		}
		switch k.Name {
		case rowNameFieldCst:
			if v, err := strconv.Unquote(bl.Value); err == nil {
				name, hasName = v, true
			}
		case rowSlugFieldCst:
			hasSlug = true
		}
	}
	return name, hasName && hasSlug
}

func (rt rowTable) rowsIn(from, to int) bool {
	for _, r := range rt.rows {
		if from <= r.from && r.to <= to {
			return true
		}
	}
	return false
}

// sections lists every row's section, sorted.
func (rt rowTable) sections() []string {
	var out []string
	for _, r := range rt.rows {
		if !slices.Contains(out, r.section) {
			out = append(out, r.section)
		}
	}
	slices.Sort(out)
	return out
}

// varSections are the sections of the rows that name v, directly or
// through other vars, and whether a func or type names it too.
func (rt rowTable) varSections(v string) (sections []string, fromCode bool) {
	users := map[string]bool{v: true}
	for changed := true; changed; {
		changed = false
		for _, w := range rt.vars {
			if users[w.name] || w.hasRows {
				continue
			}
			for u := range users {
				if slices.Contains(w.idents, u) {
					users[w.name], changed = true, true
					break
				}
			}
		}
	}
	for _, r := range rt.rows {
		for u := range users {
			if slices.Contains(r.idents, u) && !slices.Contains(sections, r.section) {
				sections = append(sections, r.section)
			}
		}
	}
	for u := range users {
		if slices.Contains(rt.otherIdents, u) {
			fromCode = true
		}
	}
	for _, w := range rt.vars {
		if !w.hasRows || w.name == v {
			continue
		}
		// A row table var's own non-row idents (a helper call, say) count
		// as code that names u.
		for u := range users {
			if slices.Contains(w.idents, u) && !rt.namedOnlyInRows(w, u) {
				fromCode = true
			}
		}
	}
	slices.Sort(sections)
	return sections, fromCode
}

// namedOnlyInRows reports whether every use of u inside table var w is in
// one of its rows. The idents of w include its rows', so this counts them.
func (rt rowTable) namedOnlyInRows(w varSpec, u string) bool {
	inRows := 0
	for _, r := range rt.rows {
		if w.from <= r.from && r.to <= w.to {
			for _, id := range r.idents {
				if id == u {
					inRows++
				}
			}
		}
	}
	all := 0
	for _, id := range w.idents {
		if id == u {
			all++
		}
	}
	return all == inRows
}

// rowsEffect is what one side's code spans of commands.go need.
func (rt rowTable) rowsEffect(spans []span) effect {
	var e effect
	for _, sp := range spans {
		if rt.inImports(sp) {
			continue
		}
		e.merge(rt.spanEffect(sp))
		if e.all {
			return e
		}
	}
	return e
}

func (rt rowTable) inImports(sp span) bool {
	for _, im := range rt.imports {
		if im.from <= sp.from && sp.to <= im.to {
			return true
		}
	}
	return false
}

// spanEffect reads one span: the rows it touches; else the vars it touches,
// by the rows that use them; else (a func, a type, a table's own frame) the
// whole run.
func (rt rowTable) spanEffect(sp span) effect {
	var e effect
	covered := map[int]bool{}
	for _, r := range rt.rows {
		if sp.overlaps(r.from, r.to) {
			e.merge(effect{sections: []string{r.section}})
			for l := max(sp.from, r.from); l <= min(sp.to, r.to); l++ {
				covered[l] = true
			}
		}
	}
	for l := sp.from; l <= sp.to; l++ {
		if covered[l] || rt.commentLine(l) {
			continue
		}
		le, ok := rt.lineEffect(l)
		if !ok {
			continue
		}
		e.merge(le)
		if e.all {
			return e
		}
	}
	return e
}

// commentLine reports whether line l is blank or a line comment.
func (rt rowTable) commentLine(l int) bool {
	if l < 1 || l > len(rt.lines) {
		return false
	}
	return isCommentText(rt.lines[l-1])
}

// lineEffect is what a changed line outside every row needs; ok is false
// for a line outside every declaration (a blank between two).
func (rt rowTable) lineEffect(l int) (effect, bool) {
	for _, v := range rt.vars {
		if l < v.from || l > v.to {
			continue
		}
		if v.hasRows {
			return allOf(fmt.Sprintf("line %d is in row table %s outside its rows", l, v.name)), true
		}
		secs, fromCode := rt.varSections(v.name)
		if fromCode {
			return allOf(v.name + " is named outside the rows"), true
		}
		return effect{sections: secs}, true
	}
	for _, o := range rt.other {
		if o.overlaps(l, l) {
			return allOf(fmt.Sprintf("line %d is in a func or type of %s", l, commandsFileCst)), true
		}
	}
	return effect{}, false
}

// rowsWhy summarizes a rows effect.
func rowsWhy(e effect) string {
	if e.all {
		return e.why
	}
	if len(e.sections) == 0 {
		return "no row's section"
	}
	return "rows of " + strings.Join(e.sections, ",")
}
