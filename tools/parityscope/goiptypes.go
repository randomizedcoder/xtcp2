package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strings"
)

// implicitMethodNames are the methods code outside goip calls on goip's
// values without naming them (fmt, errors, encoding/json, sort, io): a type
// that is reached reaches these of its methods too.
var implicitMethodNames = []string{
	"String", "GoString", "Format", "Error", "Unwrap", "Is", "As",
	"MarshalJSON", "UnmarshalJSON", "MarshalText", "UnmarshalText",
	"Len", "Less", "Swap", "Read", "Write", "Close",
}

// stubImporter hands go/types an empty package for every import: goip is
// checked on its own, so its own names resolve and another package's do
// not. An expression of another package's type is left untyped, and a
// selector on it falls back to every goip declaration of that name.
type stubImporter struct{}

func (stubImporter) Import(p string) (*types.Package, error) {
	name := path.Base(p)
	if strings.HasPrefix(name, "v") && strings.Count(p, "/") > 0 && isDigits(name[1:]) {
		name = path.Base(path.Dir(p))
	}
	pkg := types.NewPackage(p, strings.ReplaceAll(name, "-", "_"))
	pkg.MarkComplete()
	return pkg, nil
}

func isDigits(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

// linkEdges type-checks goip with stub imports, then gives each declaration
// an edge to every package-level declaration it names. Type errors (every
// use of another package is one) are expected and ignored.
func (g *goipGraph) linkEdges(fset *token.FileSet, files []*ast.File) {
	// A ValueSpec with several names is one node under several decls;
	// readFieldValues reads each node once.
	seenNodes := map[ast.Node]bool{}
	info := &types.Info{
		Uses:       map[*ast.Ident]types.Object{},
		Defs:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	conf := types.Config{Importer: stubImporter{}, Error: func(error) { g.typeErrors++ }, FakeImportC: true}
	// Check's error is the first of the type errors the stub imports cause,
	// all counted above; info holds everything that did resolve.
	if _, err := conf.Check(goipPkgCst, fset, files, info); err != nil {
		g.typeErrors = max(g.typeErrors, 1)
	}
	g.fieldEdges = map[types.Object][]*decl{}
	for _, d := range g.decls {
		// The objects table's values are every object's run func: the
		// dispatch the sections are, not an edge of the dispatcher's.
		if (d.recvType == "" && d.name == objectsVarCst) || seenNodes[d.node] {
			continue
		}
		seenNodes[d.node] = true
		g.readFieldValues(d.node, info)
	}
	for _, d := range g.decls {
		d.edges = g.edgesOf(d, info)
	}
}

// readFieldValues records, for each struct field, the declarations the
// values it is given name: keyed composite literal elements ({ruleModify:
// ruleModify}, {link: chainOf(lookupLinkWriteVerb, linkWrite)}) and
// assignments (x.f = v). A call through the field reaches them, whatever
// the field is called.
func (g *goipGraph) readFieldValues(node ast.Node, info *types.Info) {
	record := func(field types.Object, value ast.Node) {
		if _, ok := field.(*types.Var); !ok || field == nil {
			return
		}
		g.fieldEdges[field] = append(g.fieldEdges[field], g.exprEdges(value, info)...)
	}
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.KeyValueExpr:
			if k, ok := x.Key.(*ast.Ident); ok {
				if obj, ok := info.Uses[k]; ok {
					record(obj, x.Value)
				}
			}
		case *ast.AssignStmt:
			for i, lhs := range x.Lhs {
				sel, ok := lhs.(*ast.SelectorExpr)
				if !ok || i >= len(x.Rhs) {
					continue
				}
				if s, ok := info.Selections[sel]; ok {
					record(s.Obj(), x.Rhs[i])
				}
			}
		}
		return true
	})
}

func (g *goipGraph) edgesOf(d *decl, info *types.Info) []*decl {
	var out []*decl
	for _, x := range g.exprEdges(d.node, info) {
		if x != d {
			out = append(out, x)
		}
	}
	return out
}

// exprEdges are the package-level declarations the syntax under node names.
func (g *goipGraph) exprEdges(node ast.Node, info *types.Info) []*decl {
	var out []*decl
	add := func(ds ...*decl) {
		for _, x := range ds {
			if x != nil && !slices.Contains(out, x) {
				out = append(out, x)
			}
		}
	}
	// The selectors' Sel idents are read with their selector.
	sels := map[*ast.Ident]bool{}
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			sels[x.Sel] = true
			add(g.selectorEdges(x, info)...)
		case *ast.Ident:
			if !sels[x] {
				add(g.identEdges(x, info)...)
			}
		}
		return true
	})
	return out
}

// identEdges is what a bare name reaches: its package-level declaration, or
// nothing for a local; a name go/types could not resolve, every
// package-level declaration of it.
func (g *goipGraph) identEdges(id *ast.Ident, info *types.Info) []*decl {
	if obj, ok := info.Uses[id]; ok {
		if obj == nil {
			return nil
		}
		if d, ok := g.byPos[obj.Pos()]; ok {
			return []*decl{d}
		}
		return nil
	}
	if _, ok := info.Defs[id]; ok {
		return nil
	}
	return g.byName[id.Name]
}

// selectorEdges is what x.Sel reaches. Another package's name reaches
// nothing in goip. A method go/types resolved reaches its own declaration;
// a method called through an interface, every goip method of its name. A
// field reaches what it is ever given (readFieldValues), and the funcs of
// its name besides. A selector go/types could not resolve reaches every goip
// method and func of its name.
func (g *goipGraph) selectorEdges(x *ast.SelectorExpr, info *types.Info) []*decl {
	if id, ok := x.X.(*ast.Ident); ok {
		if _, ok := info.Uses[id].(*types.PkgName); ok {
			return nil
		}
	}
	name := x.Sel.Name
	sel, ok := info.Selections[x]
	if !ok {
		if obj, ok := info.Uses[x.Sel]; ok && obj != nil {
			if d, ok := g.byPos[obj.Pos()]; ok {
				return []*decl{d}
			}
		}
		return append(slices.Clone(g.methods[name]), g.byName[name]...)
	}
	obj := sel.Obj()
	if d, ok := g.byPos[obj.Pos()]; ok {
		return []*decl{d}
	}
	switch obj.(type) {
	case *types.Func:
		return g.methods[name]
	case *types.Var:
		return append(slices.Clone(g.fieldEdges[obj]), g.byName[name]...)
	}
	return nil
}

// implicitMethods are the implicitMethodNames methods of type t.
func (g *goipGraph) implicitMethods(t string) []*decl {
	var out []*decl
	for _, m := range g.typeMeths[t] {
		if slices.Contains(implicitMethodNames, m.name) {
			out = append(out, m)
		}
	}
	return out
}
