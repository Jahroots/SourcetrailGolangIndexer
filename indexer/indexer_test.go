package main

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	srctrl "SourcetrailGolangIndexer/bindings_golang"
)

// spyStore records the calls made to a real database, and can fail on demand.
type spyStore struct {
	store
	transactions []string
	symbols      map[string]int
	failCall     error
	failCommit   error
}

func (s *spyStore) Begin() error {
	s.transactions = append(s.transactions, "begin")
	return s.store.Begin()
}

func (s *spyStore) Commit() error {
	s.transactions = append(s.transactions, "commit")
	if s.failCommit != nil {
		return s.failCommit
	}
	return s.store.Commit()
}

func (s *spyStore) Rollback() error {
	s.transactions = append(s.transactions, "rollback")
	return s.store.Rollback()
}

func (s *spyStore) Symbol(name string, kind srctrl.SymbolKind) (int, error) {
	s.symbols[name]++
	return s.store.Symbol(name, kind)
}

func (s *spyStore) Call(callerID, calleeID int) (int, error) {
	if s.failCall != nil {
		return 0, s.failCall
	}
	return s.store.Call(callerID, calleeID)
}

// indexWithSpy indexes the package in dir after letting setup alter the store.
func indexWithSpy(t *testing.T, dir string, setup func(*spyStore)) (*spyStore, error) {
	t.Helper()
	graph, own, err := loadCallGraph(dir)
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDatabase(filepath.Join(dir, "cg.srctrldb"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()
	spy := &spyStore{store: db, symbols: map[string]int{}}
	setup(spy)
	return spy, index(spy, graph, own)
}

func TestIndexUsesOneTransaction(t *testing.T) {
	spy, err := indexWithSpy(t, copyFixture(t, "symbols"), func(*spyStore) {})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"begin", "commit"}; !slices.Equal(spy.transactions, want) {
		t.Errorf("got transactions %v, want %v", spy.transactions, want)
	}
	for name, n := range spy.symbols {
		if n != 1 {
			t.Errorf("%s recorded %d times", name, n)
		}
	}
}

func TestFailureRestoresPreviousIndex(t *testing.T) {
	failure := errors.New("disk full")
	for name, setup := range map[string]func(*spyStore){
		"while recording": func(s *spyStore) { s.failCall = failure },
		"on commit":       func(s *spyStore) { s.failCommit = failure },
	} {
		t.Run(name, func(t *testing.T) {
			dir := copyFixture(t, "symbols")
			if _, err := indexWithSpy(t, dir, func(*spyStore) {}); err != nil {
				t.Fatal(err)
			}
			const all = `SELECT id FROM node UNION ALL SELECT id FROM edge UNION ALL SELECT id FROM source_location`
			before := query(t, dir, all)

			spy, err := indexWithSpy(t, dir, setup)
			if !errors.Is(err, failure) {
				t.Errorf("got error %v, want %v", err, failure)
			}
			if spy.transactions[len(spy.transactions)-1] != "rollback" {
				t.Errorf("got transactions %v, want a final rollback", spy.transactions)
			}
			if after := query(t, dir, all); len(before) == 0 || !slices.Equal(before, after) {
				t.Errorf("previous index not restored: %d rows before, %d after", len(before), len(after))
			}
		})
	}
}
