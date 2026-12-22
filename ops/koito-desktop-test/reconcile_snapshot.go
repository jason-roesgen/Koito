//go:build ignore

// Build against the pinned embedded migrations and portable_export.go only.
// Neither mode initializes the application, clients, jobs or restore machinery.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"io"
	"os"

	migrations "github.com/gabehf/koito/db/migrations_sqlite"
	"github.com/gabehf/koito/internal/portable"
	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite"
)

type Sqlite struct{ db *sql.DB }

func migrate() bool {
	// cwd is a fresh, private transaction directory, never the source.
	db, err := sql.Open("sqlite", "file:koito.db?mode=rw&_pragma=foreign_keys(ON)")
	if err != nil {
		return false
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	goose.SetBaseFS(migrations.Files)
	if goose.SetDialect("sqlite3") != nil || goose.UpTo(db, ".", 20) != nil {
		return false
	}
	var mode string
	return db.QueryRow("PRAGMA journal_mode=DELETE").Scan(&mode) == nil && mode == "delete"
}

func verify() bool {
	db, err := sql.Open("sqlite", "file:committed/data/koito.db?mode=ro&immutable=1&_pragma=query_only(1)")
	if err != nil {
		return false
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var owner int32
	if db.QueryRow("SELECT id FROM users WHERE username='phase64' AND (SELECT count(*) FROM users)=1").Scan(&owner) != nil {
		return false
	}
	f, err := os.Open("history-v4.ndjson")
	if err != nil {
		return false
	}
	defer f.Close()
	actual, expected := sha256.New(), sha256.New()
	err = portable.ReadVersion(io.TeeReader(f, actual), portable.Version4,
		func(portable.Catalog, []byte) error { return nil },
		func(portable.Event, []byte) error { return nil })
	if err != nil {
		return false
	}
	err = (&Sqlite{db: db}).ExportPortableHistoryVersion(context.Background(), owner, expected, portable.Version4)
	return err == nil && bytes.Equal(actual.Sum(nil), expected.Sum(nil))
}

func main() {
	if len(os.Args) == 2 && ((os.Args[1] == "verify" && verify()) || (os.Args[1] == "migrate" && migrate())) {
		return
	}
	os.Exit(1)
}
