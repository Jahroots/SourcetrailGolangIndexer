package main

import (
	"encoding/json"
	"errors"
	"go/types"

	srctrl "SourcetrailGolangIndexer/bindings_golang"

	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/ssa"
)

// index replaces the content of db with the functions of the own packages, the
// calls they make, and the functions they call. If own is nil, it indexes the
// whole graph. It runs in one transaction: on failure, the previous content is
// restored.
func index(db store, graph *callgraph.Graph, own map[*types.Package]bool) error {
	if err := db.Begin(); err != nil {
		return err
	}
	err := db.Clear()
	if err == nil {
		i := indexer{db: db, files: map[string]int{}, packages: map[string]bool{}, funcs: map[*ssa.Function]int{}}
		err = i.registerGraph(graph, own)
	}
	if err == nil {
		err = db.Commit()
	}
	if err != nil {
		return errors.Join(err, db.Rollback())
	}
	return nil
}

// indexer remembers what is already in db to record everything only once.
type indexer struct {
	db       store
	files    map[string]int
	packages map[string]bool
	funcs    map[*ssa.Function]int
}

func (i *indexer) registerGraph(graph *callgraph.Graph, own map[*types.Package]bool) error {
	for f, node := range graph.Nodes {
		if f == nil || isPackageInitializer(f) {
			continue
		}
		if own != nil && !own[packageOf(f)] {
			continue
		}
		if _, err := i.registerFunc(f); err != nil {
			return err
		}
		for _, e := range node.Out {
			if err := i.registerCall(e); err != nil {
				return err
			}
		}
	}
	return nil
}

func (i *indexer) registerCall(e *callgraph.Edge) error {
	callerID, err := i.registerFunc(e.Caller.Func)
	if err != nil {
		return err
	}
	callee := e.Callee.Func
	calleeID, err := i.registerFunc(callee)
	if err != nil {
		return err
	}
	callID, err := i.db.Call(callerID, calleeID)
	if err != nil {
		return err
	}

	// Calls made by synthetic functions have no position.
	position := callee.Prog.Fset.Position(e.Site.Pos())
	if !position.IsValid() {
		return nil
	}
	fileID, err := i.registerFile(position.Filename)
	if err != nil {
		return err
	}
	return i.db.CallLocation(callID, location{fileID, position.Line, position.Column - len(callee.Name()), position.Column - 1})
}

func (i *indexer) registerFunc(f *ssa.Function) (int, error) {
	if id, ok := i.funcs[f]; ok {
		return id, nil
	}

	pkg := packageOf(f)
	if pkg != nil && !i.packages[pkg.Path()] {
		if _, err := i.db.Symbol(serializeName(NameElement{Name: pkg.Path()}), srctrl.SYMBOL_PACKAGE); err != nil {
			return 0, err
		}
		i.packages[pkg.Path()] = true
	}

	kind := srctrl.SYMBOL_FUNCTION
	if f.Signature.Recv() != nil {
		kind = srctrl.SYMBOL_METHOD
	}
	id, err := i.db.Symbol(funcName(f, pkg), kind)
	if err != nil {
		return 0, err
	}
	i.funcs[f] = id

	// Functions synthesized by the compiler may have no position.
	position := f.Prog.Fset.Position(f.Pos())
	if !position.IsValid() {
		return id, nil
	}
	fileID, err := i.registerFile(position.Filename)
	if err != nil {
		return 0, err
	}
	return id, i.db.SymbolLocation(id, location{fileID, position.Line, position.Column, position.Column + len(f.Name()) - 1})
}

func (i *indexer) registerFile(path string) (int, error) {
	if id, ok := i.files[path]; ok {
		return id, nil
	}
	id, err := i.db.File(path)
	if err != nil {
		return 0, err
	}
	i.files[path] = id
	return id, nil
}

// isPackageInitializer reports whether f is the synthetic function that runs
// the variable initializers and init functions of a package.
func isPackageInitializer(f *ssa.Function) bool {
	return f.Pkg != nil && f.Pkg.Func("init") == f
}

// packageOf returns the package declaring f, or nil if there is none, as for
// error.Error. Wrappers and generic instances only know it through their object.
func packageOf(f *ssa.Function) *types.Package {
	if f.Pkg != nil {
		return f.Pkg.Pkg
	}
	if f.Object() != nil {
		return f.Object().Pkg()
	}
	if f.Parent() != nil {
		return packageOf(f.Parent())
	}
	return nil
}

// funcName returns the serialized name of f: its import path, then its name
// with the receiver if any, such as "(*T).Method".
func funcName(f *ssa.Function, pkg *types.Package) string {
	results := f.Signature.Results().String()
	if results == "()" {
		results = ""
	}
	fn := NameElement{Name: f.RelString(pkg), Postfix: f.Signature.Params().String() + results}
	if pkg == nil {
		return serializeName(fn)
	}
	return serializeName(NameElement{Name: pkg.Path()}, fn)
}

type NameHierarchy struct {
	NameDelimiter string        `json:"name_delimiter"`
	NameElements  []NameElement `json:"name_elements"`
}

type NameElement struct {
	Prefix  string `json:"prefix"`
	Name    string `json:"name"`
	Postfix string `json:"postfix"`
}

func serializeName(elements ...NameElement) string {
	// Marshaling plain strings cannot fail.
	ret, _ := json.Marshal(NameHierarchy{".", elements})
	return string(ret)
}
