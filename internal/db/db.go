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
	"slices"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/pavel-fokin/witt/internal/core"
)

//go:embed schema.sql
var schema string

// schemaVersion is kept in the database as user_version, which is 0 in a new one.
const schemaVersion = 6

// DB is the database. Its methods that come from store run outside a
// transaction.
type DB struct {
	store
	conn *sql.DB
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

	d := &DB{store: store{conn}, conn: conn}
	if err := d.prepare(ctx, path); err != nil {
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
func (d *DB) prepare(ctx context.Context, path string) error {
	for _, m := range []migration{
		{0, schemaVersion, func(s store) error { return s.exec(ctx, schema) }},
		{1, 2, func(s store) error { return s.exec(ctx, "ALTER TABLE revisions ADD COLUMN source TEXT") }},
		{2, 3, func(s store) error { return s.moveTags(ctx, path) }},
		{3, 4, func(s store) error { return s.exec(ctx, sessionsSchema) }},
		{4, 5, func(s store) error { return s.exec(ctx, "ALTER TABLE notes ADD COLUMN deleted_at TEXT") }},
		{5, 6, func(s store) error { return s.addLinks(ctx) }},
	} {
		if err := d.migrate(ctx, m); err != nil {
			return err
		}
	}
	version, err := d.version(ctx)
	if err == nil && version != schemaVersion {
		err = fmt.Errorf("the database has version %d, this witt needs %d", version, schemaVersion)
	}
	return err
}

// migration changes a database of one version to another.
type migration struct {
	from, to int
	change   func(store) error
}

// migrate does nothing to a database of another version than the migration is from.
func (d *DB) migrate(ctx context.Context, m migration) error {
	if version, err := d.version(ctx); err != nil || version != m.from {
		return err
	}
	return d.inTx(ctx, func(s store) error {
		// Another process may have done it while this one waited for the lock.
		if version, err := s.version(ctx); err != nil || version != m.from {
			return err
		}
		if err := m.change(s); err != nil {
			return err
		}
		return s.exec(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.to))
	})
}

func (s store) exec(ctx context.Context, query string) error {
	_, err := s.q.ExecContext(ctx, query)
	return err
}

// moveTags is for version 2, where tags were kept apart from the content: they
// become its last line. It is the one change that old revisions get, or bringing
// one back would lose its tags. So a copy of the database as it was is left next
// to it.
func (s store) moveTags(ctx context.Context, path string) error {
	// The transaction keeps the others from writing until the copy is made.
	if err := copyTo(ctx, path, path+".v2"); err != nil {
		return fmt.Errorf("copy the database before changing it: %w", err)
	}
	if err := s.moveTagsOf(ctx, "notes"); err != nil {
		return err
	}
	return s.moveTagsOf(ctx, "revisions")
}

func (s store) moveTagsOf(ctx context.Context, table string) error {
	type tagged struct {
		row     int64
		tags    []string
		content string
	}
	rows, err := s.q.QueryContext(ctx, "SELECT rowid, tags, content FROM "+table)
	all, err := scanAll(rows, err, func(r row) (t tagged, err error) {
		err = r.Scan(&t.row, tagsColumn{&t.tags}, &t.content)
		return t, err
	})
	if err != nil {
		return err
	}
	for _, t := range all {
		if len(t.tags) > 0 {
			t.content += "\n\n#" + strings.Join(t.tags, " #")
		}
		// The text may have had a #word before that counted.
		for _, tag := range core.FindTags(t.content) {
			if !slices.Contains(t.tags, tag) {
				t.tags = append(t.tags, tag)
			}
		}
		if len(t.tags) == 0 {
			continue
		}
		if _, err := s.q.ExecContext(ctx, "UPDATE "+table+" SET tags = ?, content = ? WHERE rowid = ?", encodeTags(t.tags), t.content, t.row); err != nil {
			return err
		}
	}
	return nil
}

// addLinks is for version 5, where the notes had no links: every note, in the
// trash too, gets those that its content has.
func (s store) addLinks(ctx context.Context) error {
	if err := s.exec(ctx, "ALTER TABLE notes ADD COLUMN links TEXT NOT NULL DEFAULT '[]'"); err != nil {
		return err
	}
	type note struct{ id, shortID, content string }
	rows, err := s.q.QueryContext(ctx, "SELECT id, short_id, content FROM notes")
	all, err := scanAll(rows, err, func(r row) (n note, err error) {
		err = r.Scan(&n.id, &n.shortID, &n.content)
		return n, err
	})
	if err != nil {
		return err
	}
	for _, n := range all {
		links := core.FindLinks(n.content, n.shortID)
		if len(links) == 0 {
			continue
		}
		if _, err := s.q.ExecContext(ctx, "UPDATE notes SET links = ? WHERE id = ?", encodeTags(links), n.id); err != nil {
			return err
		}
	}
	return nil
}

// copyTo copies the database in a file to another file, replacing it. The copy
// gets its name only when it is whole.
func copyTo(ctx context.Context, from, to string) (err error) {
	conn, err := sql.Open("sqlite", address(from, url.Values{"mode": {"ro"}, "_pragma": {"busy_timeout(10000)"}}))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, conn.Close()) }()

	// An empty file, for the copy to be as private as the database is.
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	unfinished := to + ".new"
	if err := os.RemoveAll(unfinished); err != nil {
		return err
	}
	if err := os.WriteFile(unfinished, nil, info.Mode().Perm()); err != nil {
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
