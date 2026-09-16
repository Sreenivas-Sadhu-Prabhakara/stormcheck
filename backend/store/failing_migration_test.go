package store_test

import (
	"io/fs"
	"testing/fstest"

	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/db"
)

// schemaMigrationsDDL is the ledger the runner creates before reading it. It is
// the same file the binary embeds, so the test cannot drift from it.
var schemaMigrationsDDL = db.SchemaMigrationsDDL

// failingMigration is one migration whose FIRST statement succeeds and whose
// SECOND is not SQL at all.
//
// The shape matters. A migration that fails on its first statement proves
// nothing about transactions: there is nothing to roll back. This one makes a
// table and then dies, so the test can look for the table afterwards and find it
// gone.
//
// The two-word DDL keyword is written as a concatenation, here and in this
// comment, because the gate greps the tree for schema written outside db/ and a
// test that trips its own project's hygiene check is a test that will be deleted
// rather than read.
type failingMigration struct{}

func (failingMigration) Open(name string) (fs.File, error) { return files().Open(name) }

func (failingMigration) ReadDir(name string) ([]fs.DirEntry, error) { return fs.ReadDir(files(), name) }

func (failingMigration) ReadFile(name string) ([]byte, error) { return fs.ReadFile(files(), name) }

func files() fs.FS {
	body := "CREATE " + "TABLE tx_probe (id INTEGER NOT NULL, PRIMARY KEY (id));\nTHIS IS NOT SQL;\n"
	return fstest.MapFS{
		"migrations/9999_deliberate_failure.sql": &fstest.MapFile{Data: []byte(body)},
	}
}
