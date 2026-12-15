// The package db manages the creation and configuration of the SQLite database
// it uses Bun ORM with the driver go-sqlite3.
package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "github.com/mattn/go-sqlite3"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
)

// InitDB opens (or creates) the SQLite database at dbPath and activates the
// WAL mode. It is not encrypted: what is private is encrypted in each row.
//
// Input:  dbPath string — file of the user's database
// Output: *bun.DB ready to use, or error.
func InitDB(dbPath string) (*bun.DB, error) {
	// Make sure the dir exists
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("creating directory: %w", err)
	}

	values := url.Values{}
	values.Add("_journal_mode", "WAL")
	values.Add("_busy_timeout", "5000")
	// The server and `add` can write at the same time.
	values.Add("_txlock", "immediate")

	dsn := fmt.Sprintf("%s?%s", dbPath, values.Encode())

	// Open standard sql connection
	sqldb, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("opening database: %w", err)
	}

	var success bool
	defer func() {
		if !success {
			sqldb.Close()
		}
	}()

	sqldb.SetMaxOpenConns(1)

	if err := sqldb.Ping(); err != nil {
		return nil, fmt.Errorf("verifying connection: %w", err)
	}

	// Connection with bun
	db := bun.NewDB(sqldb, sqlitedialect.New())

	if err := runMigrations(db); err != nil {
		return nil, fmt.Errorf("error en migraciones: %w", err)
	}

	success = true

	return db, nil
}

// Close flushes the WAL into the main database file and closes the connection.
// After a clean close SQLite removes the -wal and -shm files. It is safe to
// call with a nil db.
//
// The caller must make sure no query is still running; Close does not wait for them.
func Close(db *bun.DB) error {
	if db == nil {
		return nil
	}

	_, ckptErr := db.ExecContext(context.Background(), "PRAGMA wal_checkpoint(TRUNCATE)")
	closeErr := db.Close()

	if ckptErr != nil {
		ckptErr = fmt.Errorf("checkpointing wal: %w", ckptErr)
	}
	if closeErr != nil {
		closeErr = fmt.Errorf("closing database: %w", closeErr)
	}
	return errors.Join(ckptErr, closeErr)
}

// runMigrations creates the tables.
//
// Input:  *bun.DB
// Output: error if there is a error creating the table
func runMigrations(db *bun.DB) error {
	// Written by hand for AUTOINCREMENT: a seq is never given twice.
	_, err := db.ExecContext(context.Background(), `
		CREATE TABLE IF NOT EXISTS items (
			seq       INTEGER PRIMARY KEY AUTOINCREMENT,
			id        TEXT NOT NULL UNIQUE,
			deleted   INTEGER NOT NULL DEFAULT 0,
			data      BLOB,
			ai_faces  INTEGER,
			ai_search INTEGER,
			ai_labels INTEGER
		)`)
	if err != nil {
		return fmt.Errorf("creating items: %w", err)
	}
	return nil
}
