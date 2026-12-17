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
	all := flag.Bool("all", false, "Also index the calls made inside dependencies and the standard library.")
	flag.Parse()

	if err := run(pkgPath, *all); err != nil {
		fmt.Fprintln(os.Stderr, "ERROR:", err)
		os.Exit(1)
	}
}

// run indexes the packages in dir, with the inside of their dependencies if all
// is set. The database is only opened once the package
// is known to be valid, so a broken package leaves the previous index alone.
func run(dir string, all bool) (err error) {
	graph, own, err := loadCallGraph(dir)
	if err != nil {
		return err
	}
	if all {
		own = nil
	}
	db, err := openDatabase(filepath.Join(dir, "cg.srctrldb"))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()

	return index(db, graph, own)
}
