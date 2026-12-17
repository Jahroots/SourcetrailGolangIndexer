package main

import (
	"errors"
	"fmt"

	srctrl "SourcetrailGolangIndexer/bindings_golang"
)

// location is a range on a single line. Columns start at 1 and are inclusive.
type location struct {
	fileID, line, startColumn, endColumn int
}

// store is the part of the Sourcetrail database used by the indexer.
type store interface {
	Begin() error
	Commit() error
	Rollback() error
	Clear() error
	File(path string) (int, error)
	Symbol(name string, kind srctrl.SymbolKind) (int, error)
	SymbolLocation(symbolID int, loc location) error
	Call(callerID, calleeID int) (int, error)
	CallLocation(callID int, loc location) error
}

// database is the store backed by SourcetrailDB, which holds a single global
// connection and reports failures through false or 0 and GetLastError.
type database struct{}

func openDatabase(path string) (database, error) {
	return database{}, check(srctrl.Open(path), "opening "+path)
}

func (database) Close() error    { return check(srctrl.Close(), "closing the database") }
func (database) Begin() error    { return check(srctrl.BeginTransaction(), "starting the transaction") }
func (database) Commit() error   { return check(srctrl.CommitTransaction(), "committing") }
func (database) Rollback() error { return check(srctrl.RollbackTransaction(), "rolling back") }
func (database) Clear() error    { return check(srctrl.Clear(), "clearing the database") }

func (database) File(path string) (int, error) {
	id := srctrl.RecordFile(path)
	if err := check(id != 0, "recording file "+path); err != nil {
		return 0, err
	}
	// Sourcetrail has no Go syntax highlighting, C++ is the closest one.
	return id, check(srctrl.RecordFileLanguage(id, "cpp"), "recording the language of "+path)
}

func (database) Symbol(name string, kind srctrl.SymbolKind) (int, error) {
	id := srctrl.RecordSymbol(name)
	ok := id != 0 &&
		srctrl.RecordSymbolDefinitionKind(id, srctrl.DEFINITION_EXPLICIT) &&
		srctrl.RecordSymbolKind(id, kind)
	return id, check(ok, "recording symbol "+name)
}

func (database) SymbolLocation(id int, l location) error {
	return check(srctrl.RecordSymbolLocation(id, l.fileID, l.line, l.startColumn, l.line, l.endColumn), "recording a symbol location")
}

func (database) Call(callerID, calleeID int) (int, error) {
	id := srctrl.RecordReference(callerID, calleeID, srctrl.REFERENCE_CALL)
	return id, check(id != 0, "recording a call")
}

func (database) CallLocation(id int, l location) error {
	return check(srctrl.RecordReferenceLocation(id, l.fileID, l.line, l.startColumn, l.line, l.endColumn), "recording a call location")
}

func check(ok bool, action string) error {
	if ok {
		return nil
	}
	return fmt.Errorf("%s: %w", action, errors.New(srctrl.GetLastError()))
}
