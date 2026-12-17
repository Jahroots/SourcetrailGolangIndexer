package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "indexer")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "indexer")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build failed: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// copyFixture copies a testdata package, since indexing writes next to it.
func copyFixture(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", name))); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runIndexer(dir string, args ...string) (string, error) {
	out, err := exec.Command(binary, append(args, "-pkgPath="+dir)...).CombinedOutput()
	return string(out), err
}

func query(t *testing.T, dir, sql string) []string {
	t.Helper()
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 is not installed")
	}
	out, err := exec.Command("sqlite3", "-readonly", filepath.Join(dir, "cg.srctrldb"), sql).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", sql, err, out)
	}
	return strings.Fields(string(out))
}

// functionsSQL lists functions (4096) and methods (8192) as package|name|type.
// Serialized names look like ".\tm<package>\ts<prefix>\tp<postfix>\tn<name>\ts...".
const functionsSQL = `SELECT replace(replace(serialized_name, char(9), '~'), ' ', '_') || '|' || type
	FROM node WHERE type IN (4096, 8192) ORDER BY 1`

func TestSymbolsAreDistinct(t *testing.T) {
	dir := copyFixture(t, "symbols")
	if out, err := runIndexer(dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got := query(t, dir, functionsSQL)
	for _, want := range []string{
		".~msymbols~s~p~n(A).Run~s~p()|8192",
		".~msymbols~s~p~n(A).init~s~p()|8192",
		".~msymbols~s~p~n(*B).Run~s~p()|8192",
		".~msymbols~s~p~nmain~s~p()|4096",
		".~msymbols/a/util~s~p~nHelp~s~p()|4096",
		".~msymbols/b/util~s~p~nHelp~s~p()|4096",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %s in:\n%s", want, strings.Join(got, "\n"))
		}
	}
}

func TestNoFileWithoutName(t *testing.T) {
	dir := copyFixture(t, "symbols")
	if out, err := runIndexer(dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := query(t, dir, `SELECT count(*) FROM file WHERE path = ''`); got[0] != "0" {
		t.Errorf("%s files have an empty path", got[0])
	}
	if got := query(t, dir, `SELECT count(*) FROM file`); got[0] != "3" {
		t.Errorf("got %s files, want 3", got[0])
	}
}

func TestBrokenPackageKeepsPreviousIndex(t *testing.T) {
	dir := copyFixture(t, "symbols")
	if out, err := runIndexer(dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	db := filepath.Join(dir, "cg.srctrldb")
	before, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}

	src, err := os.ReadFile("testdata/broken/main.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runIndexer(dir)
	if err == nil {
		t.Error("indexing a broken package succeeded")
	}
	if !strings.Contains(out, "undefinedFunction") || strings.Contains(out, "panic") {
		t.Errorf("unhelpful error output:\n%s", out)
	}
	after, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before, after) {
		t.Error("the previous index was modified")
	}
}

func TestUnwritableDatabaseFails(t *testing.T) {
	dir := copyFixture(t, "symbols")
	if err := os.Mkdir(filepath.Join(dir, "cg.srctrldb"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := runIndexer(dir); err == nil {
		t.Errorf("indexing succeeded without a database:\n%s", out)
	}
}

func TestReindexingIsStable(t *testing.T) {
	dir := copyFixture(t, "symbols")
	var runs [2][]string
	for i := range runs {
		if out, err := runIndexer(dir); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		runs[i] = query(t, dir, functionsSQL)
	}
	if !slices.Equal(runs[0], runs[1]) {
		t.Errorf("first run:\n%v\nsecond run:\n%v", runs[0], runs[1])
	}
}

func TestCalls(t *testing.T) {
	dir := copyFixture(t, "symbols")
	if out, err := runIndexer(dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	const calls = `SELECT replace(a.serialized_name, char(9), '~') || '->' || replace(b.serialized_name, char(9), '~')
		FROM edge e JOIN node a ON a.id = e.source_node_id JOIN node b ON b.id = e.target_node_id WHERE e.type = 8`
	got := query(t, dir, calls)
	for _, want := range []string{
		".~msymbols~s~p~nmain~s~p()->.~msymbols~s~p~n(A).Run~s~p()",
		".~msymbols~s~p~nmain~s~p()->.~msymbols~s~p~n(*B).Run~s~p()",
		".~msymbols~s~p~nmain~s~p()->.~msymbols/a/util~s~p~nHelp~s~p()",
		".~msymbols~s~p~nmain~s~p()->.~msymbols/b/util~s~p~nHelp~s~p()",
		".~msymbols~s~p~n(A).init~s~p()->.~msymbols~s~p~n(A).Run~s~p()",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("missing call %s", want)
		}
	}
}

func TestModuleWithoutRootPackage(t *testing.T) {
	dir := copyFixture(t, "module")
	if out, err := runIndexer(dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got := query(t, dir, functionsSQL)
	want := []string{
		".~mmodule/cmd/one~s~p~nmain~s~p()|4096",
		".~mmodule/cmd/two~s~p~nmain~s~p()|4096",
		".~mmodule/internal/shared~s~p~nDo~s~p()|4096",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestDirectoryWithoutGoFiles(t *testing.T) {
	dir := copyFixture(t, "module")
	if err := os.RemoveAll(filepath.Join(dir, "cmd")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "internal")); err != nil {
		t.Fatal(err)
	}
	out, err := runIndexer(dir)
	if err == nil || !strings.Contains(out, "no Go package") {
		t.Errorf("got error %v and output:\n%s", err, out)
	}
}

func TestDependenciesAreFiltered(t *testing.T) {
	const strconvCalls = `SELECT count(*) FROM edge e JOIN node n ON n.id = e.source_node_id
		WHERE e.type = 8 AND n.serialized_name LIKE '%mstrconv%'`
	itoa := ".~mstrconv~s~p~nItoa~s~p(i_int)(string)|4096"

	dir := copyFixture(t, "filter")
	if out, err := runIndexer(dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got := query(t, dir, functionsSQL)
	want := []string{
		".~mfilter/cmd~s~p~nmain~s~p()|4096",
		".~mfilter/lib~s~p~nFormat~s~p()(string)|4096",
		".~mfilter/lib~s~p~nUnused~s~p()|4096",
		itoa,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if n := query(t, dir, strconvCalls); n[0] != "0" {
		t.Errorf("%s calls made by strconv are indexed", n[0])
	}

	if out, err := runIndexer(dir, "-all"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if n := query(t, dir, strconvCalls); n[0] == "0" {
		t.Error("-all does not index the calls made by strconv")
	}
}

// Packages of the same module are kept even outside the target directory.
func TestSubdirectoryKeepsItsModule(t *testing.T) {
	dir := copyFixture(t, "filter")
	cmd := filepath.Join(dir, "cmd")
	if out, err := runIndexer(cmd); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	const calls = `SELECT count(*) FROM edge e JOIN node n ON n.id = e.source_node_id
		WHERE e.type = 8 AND n.serialized_name LIKE '%mfilter/lib%'`
	if n := query(t, cmd, calls); n[0] != "1" {
		t.Errorf("got %s calls from filter/lib, want 1", n[0])
	}
}
