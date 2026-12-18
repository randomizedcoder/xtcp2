package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The names goip's dispatcher reads (internal/goip/dispatch.go, goip.go).
const (
	objectsVarCst = "objects"
	runFuncCst    = "Run"
	initFuncCst   = "init"
)

// errNoObjects is a goip package with no objects table to read entries from.
var errNoObjects = errors.New("no objects table in " + goipPkgCst)

// decl is one package-level declaration of goip: a func, a method, or one
// name of a type, var or const spec, with the lines it spans.
type decl struct {
	file     string
	name     string
	from, to int
	// recvType is a method's receiver type; "" for everything else.
	recvType string
	isType   bool
	// sentinel marks an error var made by errors.New or fmt.Errorf.
	sentinel bool
	// node is the declaration's syntax; namePos the position of its name,
	// which is where go/types puts its object.
	node    ast.Node
	namePos token.Pos
	// edges are the declarations it names (linkEdges).
	edges []*decl
}

// goipGraph is goip's package-level reference graph. Where go/types
// resolves a name or a selector, the edge is exact; where it cannot (a
// call through an interface, an expression of a type from another package),
// the edge goes to every declaration of that name. Over-wide only ever adds
// sections to a run, never drops one.
type goipGraph struct {
	decls     []*decl
	byName    map[string][]*decl
	methods   map[string][]*decl
	typeMeths map[string][]*decl
	byFile    map[string][]*decl
	byPos     map[token.Pos]*decl
	// fieldEdges are, per struct field, what its values name.
	fieldEdges map[types.Object][]*decl
	// typeErrors counts go/types' complaints, nearly all of them uses of
	// the stubbed imports.
	typeErrors int
	// imports are each file's import declarations: a change only there
	// goes with a code change that is read on its own.
	imports map[string][]span
	// objects is the dispatcher's table: each object's name and run func,
	// in ip's order.
	objects []objectEntry
}

type objectEntry struct {
	name, run string
}

// buildGoipGraph parses goip's non-test files, given as file name to
// source, and indexes their declarations.
func buildGoipGraph(files map[string][]byte) (*goipGraph, error) {
	g := &goipGraph{
		byName:    map[string][]*decl{},
		methods:   map[string][]*decl{},
		typeMeths: map[string][]*decl{},
		byFile:    map[string][]*decl{},
		byPos:     map[token.Pos]*decl{},
		imports:   map[string][]span{},
	}
	fset := token.NewFileSet()
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	consts := map[string]string{}
	var objectsLit *ast.CompositeLit
	parsed := make([]*ast.File, 0, len(names))
	for _, n := range names {
		f, err := parser.ParseFile(fset, n, files[n], parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", n, err)
		}
		parsed = append(parsed, f)
		for _, d := range f.Decls {
			g.addDecl(fset, n, d, consts, &objectsLit)
		}
	}
	if objectsLit == nil {
		return nil, errNoObjects
	}
	g.objects = readObjects(objectsLit, consts)
	g.linkEdges(fset, parsed)
	return g, nil
}

func (g *goipGraph) add(d *decl) {
	g.decls = append(g.decls, d)
	g.byPos[d.namePos] = d
	g.byFile[d.file] = append(g.byFile[d.file], d)
	if d.recvType != "" {
		g.methods[d.name] = append(g.methods[d.name], d)
		g.typeMeths[d.recvType] = append(g.typeMeths[d.recvType], d)
		return
	}
	g.byName[d.name] = append(g.byName[d.name], d)
}

func (g *goipGraph) addDecl(fset *token.FileSet, file string, d ast.Decl, consts map[string]string, objectsLit **ast.CompositeLit) {
	line := func(p token.Pos) int { return fset.Position(p).Line }
	switch d := d.(type) {
	case *ast.FuncDecl:
		nd := &decl{file: file, name: d.Name.Name, from: line(d.Pos()), to: line(d.End()), node: d, namePos: d.Name.Pos()}
		if d.Recv != nil && len(d.Recv.List) > 0 {
			nd.recvType = recvTypeName(d.Recv.List[0].Type)
		}
		g.add(nd)
	case *ast.GenDecl:
		if d.Tok == token.IMPORT {
			g.imports[file] = append(g.imports[file], span{from: line(d.Pos()), to: line(d.End())})
			return
		}
		for _, s := range d.Specs {
			g.addSpec(file, d, s, line, consts, objectsLit)
		}
	}
}

func (g *goipGraph) addSpec(file string, d *ast.GenDecl, s ast.Spec, line func(token.Pos) int,
	consts map[string]string, objectsLit **ast.CompositeLit) {
	// A one-spec declaration spans its keyword too, so a change to it is
	// found.
	from, to := line(s.Pos()), line(s.End())
	if !d.Lparen.IsValid() {
		from, to = line(d.Pos()), line(d.End())
	}
	switch s := s.(type) {
	case *ast.TypeSpec:
		g.add(&decl{file: file, name: s.Name.Name, from: from, to: to, isType: true, node: s, namePos: s.Name.Pos()})
	case *ast.ValueSpec:
		for i, n := range s.Names {
			g.add(&decl{file: file, name: n.Name, from: from, to: to, node: s, namePos: n.Pos(),
				sentinel: d.Tok == token.VAR && i < len(s.Values) && isSentinelInit(s.Values[i])})
			if i >= len(s.Values) {
				continue
			}
			if d.Tok == token.CONST {
				if bl, ok := s.Values[i].(*ast.BasicLit); ok && bl.Kind == token.STRING {
					if v, err := strconv.Unquote(bl.Value); err == nil {
						consts[n.Name] = v
					}
				}
			}
			if n.Name == objectsVarCst {
				if cl, ok := s.Values[i].(*ast.CompositeLit); ok {
					*objectsLit = cl
				}
			}
		}
	}
}

// isSentinelInit reports whether e is errors.New(…) or fmt.Errorf(…).
func isSentinelInit(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && ((pkg.Name == "errors" && sel.Sel.Name == "New") || (pkg.Name == "fmt" && sel.Sel.Name == "Errorf"))
}

// recvTypeName is T for a receiver T, *T, T[X] or *T[X].
func recvTypeName(e ast.Expr) string {
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.Ident:
			return t.Name
		default:
			return ""
		}
	}
}

// refs lists every identifier and every selector name under n.
func refs(n ast.Node) (idents, sels []string) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			idents = append(idents, x.Name)
		case *ast.SelectorExpr:
			sels = append(sels, x.Sel.Name)
		}
		return true
	})
	return idents, sels
}

// readObjects reads `objects`' rows: {name: …, run: …}. A name given by a
// constant is resolved.
func readObjects(cl *ast.CompositeLit, consts map[string]string) []objectEntry {
	out := make([]objectEntry, 0, len(cl.Elts))
	for _, e := range cl.Elts {
		row, ok := e.(*ast.CompositeLit)
		if !ok {
			continue
		}
		var oe objectEntry
		for _, f := range row.Elts {
			kv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			k, ok := kv.Key.(*ast.Ident)
			if !ok {
				continue
			}
			switch k.Name {
			case "name":
				oe.name = stringValue(kv.Value, consts)
			case "run":
				if id, ok := kv.Value.(*ast.Ident); ok {
					oe.run = id.Name
				}
			}
		}
		if oe.name != "" {
			out = append(out, oe)
		}
	}
	return out
}

func stringValue(e ast.Expr, consts map[string]string) string {
	switch v := e.(type) {
	case *ast.BasicLit:
		if s, err := strconv.Unquote(v.Value); err == nil {
			return s
		}
	case *ast.Ident:
		return consts[v.Name]
	}
	return ""
}

// objectFor is the object a section word names, by ip's matches(): the first
// row, in table order, the word is a prefix of.
func (g *goipGraph) objectFor(section string) (objectEntry, bool) {
	for _, o := range g.objects {
		if section != "" && strings.HasPrefix(o.name, section) {
			return o, true
		}
	}
	return objectEntry{}, false
}

// isTable reports whether d is one of goip's registration tables: the
// objects table, which names every object's run func, and the init funcs,
// which fill writeOps with every write func. Walking through either would
// make each section reach all the others, so reach stops at them; a change
// to one is a change to every row (goipReach.effectOf).
func isTable(d *decl) bool {
	return d.recvType == "" && (d.name == objectsVarCst || d.name == initFuncCst)
}

// reach is every declaration reachable from the named roots, never
// expanding a registration table (isTable).
func (g *goipGraph) reach(roots ...string) map[*decl]bool {
	seen := map[*decl]bool{}
	var queue []*decl
	push := func(ds []*decl) {
		for _, d := range ds {
			if !seen[d] {
				seen[d] = true
				queue = append(queue, d)
			}
		}
	}
	for _, r := range roots {
		push(g.byName[r])
	}
	for len(queue) > 0 {
		d := queue[0]
		queue = queue[1:]
		if isTable(d) {
			continue
		}
		push(d.edges)
		if d.isType {
			push(g.implicitMethods(d.name))
		}
		if d.recvType != "" {
			push(g.byName[d.recvType])
		}
	}
	return seen
}

// goipReach is the graph with each section's reach and the shared reach,
// which every row runs through.
type goipReach struct {
	g        *goipGraph
	common   map[*decl]bool
	sections map[string]map[*decl]bool
	// unmapped are the sections no object matches.
	unmapped []string
}

func newGoipReach(g *goipGraph, sections []string) goipReach {
	gr := goipReach{g: g, common: g.reach(runFuncCst), sections: map[string]map[*decl]bool{}}
	for _, s := range sections {
		o, ok := g.objectFor(s)
		if !ok || o.run == "" {
			gr.unmapped = append(gr.unmapped, s)
			continue
		}
		gr.sections[s] = g.reach(o.run)
	}
	return gr
}

// declsIn are file's declarations a hunk span overlaps.
func (g *goipGraph) declsIn(file string, sp span) []*decl {
	var out []*decl
	for _, d := range g.byFile[file] {
		if sp.overlaps(d.from, d.to) {
			out = append(out, d)
		}
	}
	return out
}

// inImports reports whether sp lies inside one of file's import
// declarations.
func (g *goipGraph) inImports(file string, sp span) bool {
	for _, im := range g.imports[file] {
		if im.from <= sp.from && sp.to <= im.to {
			return true
		}
	}
	return false
}

// effectOf is what changing declaration d needs.
func (gr goipReach) effectOf(d *decl) effect {
	name := d.name
	if d.recvType != "" {
		name = d.recvType + "." + d.name
	}
	if isTable(d) {
		return allOf(name + " is a registration table every row goes through")
	}
	var e effect
	for s, r := range gr.sections {
		if r[d] {
			e.sections = append(e.sections, s)
		}
	}
	slices.Sort(e.sections)
	// goip.Run's exitCodeOf compares against every object's sentinel
	// errors, which puts them all on the shared path; a sentinel's text
	// only reaches the rows that return it, so it is read by the sections
	// that reach it, and is shared only when none does.
	if gr.common[d] && (!d.sentinel || len(e.sections) == 0) {
		return allOf(name + " is on every row's path (goip.Run)")
	}
	if len(e.sections) == 0 {
		return noneOf(name + " is reached by no section's object")
	}
	if len(gr.unmapped) > 0 {
		// A section goip has no object for runs whatever ip runs; it has
		// no reach to hold d to, so it is run whenever goip changes.
		e.merge(effect{sections: gr.unmapped})
	}
	e.why = name
	return e
}

// goipEffect is what one side's hunks of a goip file need. A hunk with code
// outside every declaration, the package clause or an import, say, needs
// the whole run.
func (gr goipReach) goipEffect(file string, spans []span) effect {
	var e effect
	var whys []string
	for _, sp := range spans {
		if gr.g.inImports(file, sp) {
			continue
		}
		ds := gr.g.declsIn(file, sp)
		if len(ds) == 0 {
			return allOf(fmt.Sprintf("lines %d-%d are outside any declaration", sp.from, sp.to))
		}
		for _, d := range ds {
			de := gr.effectOf(d)
			if de.all {
				return de
			}
			e.merge(de)
			if de.why != "" && len(de.sections) > 0 && !slices.Contains(whys, de.why) {
				whys = append(whys, de.why)
			}
		}
	}
	e.why = strings.Join(whys, ", ")
	if len(e.sections) == 0 {
		e.why = "reached by no section's object"
	}
	return e
}
