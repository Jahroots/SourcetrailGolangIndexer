package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	path, _ := os.Getwd()
	pkgPath := path + "/../example"
	flag.StringVar(&pkgPath, "pkgPath", pkgPath, "The absolute path for target package. Redirect to the example folder by default.\n")
	flag.Parse()

	if err := run(pkgPath); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

// run indexes the package in dir. The database is only opened once the package
// is known to be valid, so a broken package leaves the previous index alone.
func run(dir string) (err error) {
	graph, err := loadCallGraph(dir)
	if err != nil {
		return err
	}
	db, err := openDatabase(filepath.Join(dir, "cg.srctrldb"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	return index(db, graph)
}
