// Package db keeps notes in a SQLite database. It implements core.Store.
package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"

	"github.com/pavel-fokin/witt/internal/core"
)

//go:embed schema.sql
var schema string

// schemaVersion is kept in the database as user_version, which is 0 in a new one.
const schemaVersion = 3

// DB is the database. Its methods that come from store run outside a
// transaction.
type DB struct {
	store
	conn *sql.DB
	path string
}

var _ core.Store = (*DB)(nil)

// Open opens the database file. The file and its folder are made if there are
// none.
func Open(ctx context.Context, path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// A transaction takes the write lock at its start: one that reads first and
	// then writes would fail, not wait, if another process wrote in between.
	options := url.Values{
		"_pragma": {"busy_timeout(10000)", "foreign_keys(1)"},
		"_txlock": {"immediate"},
	}
	conn, err := sql.Open("sqlite", address(path, options))
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)

	d := &DB{store: store{conn}, conn: conn, path: path}
	if err := d.prepare(ctx); err != nil {
		return nil, errors.Join(fmt.Errorf("%s: %w", path, err), conn.Close())
	}
	return d, nil
}

func address(path string, options url.Values) string {
	return "file:" + (&url.URL{Path: path}).EscapedPath() + "?" + options.Encode()
}

// Close closes the database.
func (d *DB) Close() error { return d.conn.Close() }

// prepare makes the tables in a new database, and brings an old one up to date.
func (d *DB) prepare(ctx context.Context) error {
	version, err := d.version(ctx)
	if err != nil {
		return err
	}
	if version == 0 {
		if err := d.inTx(ctx, func(s store) error { return s.createSchema(ctx) }); err != nil {
			return err
		}
		if version, err = d.version(ctx); err != nil {
			return err
		}
	}
	if version == 1 {
		if err := d.inTx(ctx, func(s store) error { return s.addSource(ctx) }); err != nil {
			return err
		}
		if version, err = d.version(ctx); err != nil {
			return err
		}
	}
	if version == 2 {
		if err := d.inTx(ctx, func(s store) error { return s.moveTags(ctx, d.path) }); err != nil {
			return err
		}
		if version, err = d.version(ctx); err != nil {
			return err
		}
	}
	if version != schemaVersion {
		return fmt.Errorf("the database has version %d, this witt needs %d", version, schemaVersion)
	}
	return nil
}

func (s store) createSchema(ctx context.Context) error {
	// Another process may have done it while this one waited for the lock.
	if version, err := s.version(ctx); err != nil || version != 0 {
		return err
	}
	if _, err := s.q.ExecContext(ctx, schema); err != nil {
		return err
	}
	_, err := s.q.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", schemaVersion))
	return err
}

// addSource migrates a database from version 1, where revisions have no source.
func (s store) addSource(ctx context.Context) error {
	// Another process may have done it while this one waited for the lock.
	if version, err := s.version(ctx); err != nil || version != 1 {
		return err
	}
	if _, err := s.q.ExecContext(ctx, "ALTER TABLE revisions ADD COLUMN source TEXT"); err != nil {
		return err
	}
	_, err := s.q.ExecContext(ctx, "PRAGMA user_version = 2")
	return err
}

// moveTags migrates a database from version 2, where tags were kept apart from
// the content: they become its last line. It is the one change that old
// revisions get, or bringing one back would lose its tags. So a copy of the
// database as it was is left next to it.
func (s store) moveTags(ctx context.Context, path string) error {
	// Another process may have done it while this one waited for the lock.
	if version, err := s.version(ctx); err != nil || version != 2 {
		return err
	}
	// The transaction keeps the others from writing until the copy is made.
	if err := copyTo(ctx, path, path+".v2"); err != nil {
		return fmt.Errorf("copy the database before changing it: %w", err)
	}
	for _, table := range []string{"notes", "revisions"} {
		if _, err := s.q.ExecContext(ctx, `
			UPDATE `+table+` SET content = content || char(10, 10) ||
				(SELECT group_concat('#' || value, ' ' ORDER BY key) FROM json_each(tags))
			WHERE tags <> '[]'`); err != nil {
			return err
		}
	}
	_, err := s.q.ExecContext(ctx, "PRAGMA user_version = 3")
	return err
}

// copyTo copies the database in a file to another file, replacing it. The copy
// gets its name only when it is whole.
func copyTo(ctx context.Context, from, to string) (err error) {
	conn, err := sql.Open("sqlite", address(from, url.Values{"mode": {"ro"}, "_pragma": {"busy_timeout(10000)"}}))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()

	unfinished := to + ".new"
	if err := os.RemoveAll(unfinished); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, "VACUUM INTO ?", unfinished); err != nil {
		return err
	}
	return os.Rename(unfinished, to)
}

func (s store) version(ctx context.Context) (int, error) {
	var version int
	err := s.q.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version)
	return version, err
}

// InTx runs fn in a transaction. Other transactions wait until it ends.
func (d *DB) InTx(ctx context.Context, fn func(core.Store) error) error {
	return d.inTx(ctx, func(s store) error { return fn(s) })
}

func (d *DB) inTx(ctx context.Context, fn func(store) error) error {
	tx, err := d.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(store{tx}); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}

// InTx runs fn in the transaction that the store already is.
func (s store) InTx(_ context.Context, fn func(core.Store) error) error { return fn(s) }
