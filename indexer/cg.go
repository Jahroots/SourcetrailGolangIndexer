package main

import (
	"errors"
	"fmt"
	"go/types"

	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/callgraph/cha"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa/ssautil"
)

// loadCallGraph builds the call graph of the packages in dir and its
// subdirectories, and of their dependencies. It fails if any of them does not
// compile: SSA silently skips such packages, which would produce a partial index.
//
// The second result is the set of packages that are not dependencies: those in
// dir, and those of the main module or workspace.
func loadCallGraph(dir string) (*callgraph.Graph, map[*types.Package]bool, error) {
	initial, err := packages.Load(&packages.Config{
		Mode: packages.LoadAllSyntax | packages.NeedModule,
		Dir:  dir,
	}, "./...")
	if err != nil {
		return nil, nil, fmt.Errorf("loading %s: %w", dir, err)
	}
	if len(initial) == 0 {
		return nil, nil, fmt.Errorf("no Go package in %s or its subdirectories", dir)
	}

	own := map[*types.Package]bool{}
	for _, p := range initial {
		own[p.Types] = true
	}
	var errs []error
	packages.Visit(initial, nil, func(p *packages.Package) {
		if p.Module != nil && p.Module.Main {
			own[p.Types] = true
		}
		for _, e := range p.Errors {
			errs = append(errs, e)
		}
	})
	if len(errs) > 0 {
		return nil, nil, fmt.Errorf("loading %s: %w", dir, errors.Join(errs...))
	}

	prog, _ := ssautil.AllPackages(initial, 0)
	prog.Build()
	return cha.CallGraph(prog), own, nil
}
