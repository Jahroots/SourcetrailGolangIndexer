package main

import (
	"errors"
	"fmt"

	"golang.org/x/tools/go/callgraph"
	"golang.org/x/tools/go/callgraph/cha"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa/ssautil"
)

// loadCallGraph builds the call graph of the packages in dir and its
// subdirectories, and of their dependencies. It fails if any of them does not
// compile: SSA silently skips such packages, which would produce a partial index.
func loadCallGraph(dir string) (*callgraph.Graph, error) {
	initial, err := packages.Load(&packages.Config{
		Mode: packages.LoadAllSyntax,
		Dir:  dir,
	}, "./...")
	if err != nil {
		return nil, fmt.Errorf("loading %s: %w", dir, err)
	}
	if len(initial) == 0 {
		return nil, fmt.Errorf("no Go package in %s or its subdirectories", dir)
	}

	var errs []error
	packages.Visit(initial, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			errs = append(errs, e)
		}
	})
	if len(errs) > 0 {
		return nil, fmt.Errorf("loading %s: %w", dir, errors.Join(errs...))
	}

	prog, _ := ssautil.AllPackages(initial, 0)
	prog.Build()
	return cha.CallGraph(prog), nil
}
