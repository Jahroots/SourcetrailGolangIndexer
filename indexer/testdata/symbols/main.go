package main

import (
	autil "symbols/a/util"
	butil "symbols/b/util"
)

type A struct{}

func (A) Run() {}

type B struct{}

func (*B) Run() {}

// init is a regular method here, not a package initializer.
func (A) init() { A{}.Run() }

type Runner interface{ Run() }

// Embedding makes the compiler synthesize Outer.Run.
type Outer struct{ Runner }

func call(r Runner) { r.Run() }

func main() {
	A{}.Run()
	(&B{}).Run()
	A{}.init()
	autil.Help()
	butil.Help()
	call(Outer{A{}})
	call(&B{})
}
