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
const schemaVersion = 13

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

	d := &DB{store: store{q: conn}, conn: conn}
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
		{from: 0, to: schemaVersion, change: func(s store) error { return s.exec(ctx, schema) }},
		{from: 1, to: 2, change: func(s store) error { return s.exec(ctx, "ALTER TABLE revisions ADD COLUMN source TEXT") }},
		{from: 2, to: 3, change: func(s store) error { return s.moveTags(ctx, path) }},
		{from: 3, to: 4, change: func(s store) error { return s.exec(ctx, sessionsSchema) }},
		{from: 4, to: 5, change: func(s store) error { return s.exec(ctx, "ALTER TABLE notes ADD COLUMN deleted_at TEXT") }},
		{from: 5, to: 6, change: func(s store) error { return s.addLinks(ctx) }},
		{from: 6, to: 7, foreignKeysOff: true, change: func(s store) error { return s.addAccounts(ctx, path) }},
		{from: 7, to: 8, change: func(s store) error { return s.moveToEvents(ctx, path) }},
		{from: 8, to: 9, change: func(s store) error { return s.addOrder(ctx, path) }},
		{from: 9, to: 10, change: func(s store) error { return s.addArchive(ctx, path) }},
		{from: 10, to: 11, change: func(s store) error { return s.addTokenNames(ctx, path) }},
		{from: 11, to: 12, change: func(s store) error { return s.dropArchive(ctx, path) }},
		{from: 12, to: 13, change: func(s store) error { return s.addSharing(ctx, path) }},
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
	// foreignKeysOff runs the change with foreign keys off, which a change that
	// drops a table that others refer to needs. The references are checked
	// before the change is kept.
	foreignKeysOff bool
	change         func(store) error
}

// migrate does nothing to a database of another version than the migration is from.
func (d *DB) migrate(ctx context.Context, m migration) (err error) {
	if version, err := d.version(ctx); err != nil || version != m.from {
		return err
	}
	if m.foreignKeysOff {
		// The pragma has no effect inside a transaction, and the one connection
		// of the database is the one that the transaction will use.
		if err := d.exec(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
			return err
		}
		defer func() {
			// Also when the context is done, or the next query would run with
			// foreign keys off.
			err = errors.Join(err, d.exec(context.WithoutCancel(ctx), "PRAGMA foreign_keys = ON"))
		}()
	}
	return d.inTx(ctx, func(s store) error {
		// Another process may have done it while this one waited for the lock.
		if version, err := s.version(ctx); err != nil || version != m.from {
			return err
		}
		if err := m.change(s); err != nil {
			return err
		}
		if m.foreignKeysOff {
			if err := s.checkForeignKeys(ctx); err != nil {
				return err
			}
		}
		return s.exec(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.to))
	})
}

// checkForeignKeys fails if a row refers to a row that is not there.
func (s store) checkForeignKeys(ctx context.Context) error {
	rows, err := s.q.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		var table, parent string
		var rowid, id any
		if err := rows.Scan(&table, &rowid, &parent, &id); err != nil {
			return err
		}
		return fmt.Errorf("a row of %s refers to a missing row of %s", table, parent)
	}
	return rows.Err()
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

// addAccounts is for version 7, where notes have a short id of their own per
// user, sessions have a user, and users have passwords. The tables are rebuilt,
// as SQLite cannot drop a constraint; the old sessions are dropped, as they
// have no user. The installation is the user "local", which every older
// database has. A copy of the database as it was is left next to it.
func (s store) addAccounts(ctx context.Context, path string) error {
	// The transaction keeps the others from writing until the copy is made.
	if err := copyTo(ctx, path, path+".v6"); err != nil {
		return fmt.Errorf("copy the database before changing it: %w", err)
	}
	return s.exec(ctx, accountsChange)
}

// accountsChange is the change to version 7, with the notes as they were in 6.
const accountsChange = `
CREATE TABLE notes_new (
    id          TEXT    PRIMARY KEY,
    short_id    TEXT    NOT NULL,
    user_id     TEXT    NOT NULL REFERENCES users (id),
    revision    INTEGER NOT NULL,
    slug        TEXT,
    tags        TEXT    NOT NULL DEFAULT '[]',
    links       TEXT    NOT NULL DEFAULT '[]',
    content     TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    deleted_at  TEXT,
    UNIQUE (user_id, slug),
    UNIQUE (user_id, short_id)
) STRICT;
INSERT INTO notes_new (id, short_id, user_id, revision, slug, tags, links, content, updated_at, deleted_at)
    SELECT id, short_id, user_id, revision, slug, tags, links, content, updated_at, deleted_at FROM notes;
DROP TABLE notes;
ALTER TABLE notes_new RENAME TO notes;

DROP TABLE sessions;
CREATE TABLE sessions (
    token_hash  BLOB    PRIMARY KEY,
    user_id     TEXT    NOT NULL REFERENCES users (id),
    expires_at  TEXT    NOT NULL
) STRICT;

ALTER TABLE users ADD COLUMN password_hash TEXT;
CREATE TABLE installation (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    user_id     TEXT    NOT NULL REFERENCES users (id)
) STRICT;
CREATE TABLE tokens (
    token_hash  BLOB    PRIMARY KEY,
    user_id     TEXT    NOT NULL REFERENCES users (id),
    created_at  TEXT    NOT NULL
) STRICT;
INSERT INTO installation (id, user_id) SELECT 1, id FROM users WHERE username = 'local';
`

// moveToEvents is for version 8, where the history is a log of events: every
// revision becomes one, and the notes are written from them. Nothing may be
// lost, so what the events give is compared with what there was, and a
// difference fails the migration. A copy of the database as it was is left next
// to it.
func (s store) moveToEvents(ctx context.Context, path string) error {
	// The transaction keeps the others from writing until the copy is made.
	if err := copyTo(ctx, path, path+".v7"); err != nil {
		return fmt.Errorf("copy the database before changing it: %w", err)
	}
	// What refers to a missing row would be dropped without a word.
	if err := s.checkForeignKeys(ctx); err != nil {
		return err
	}
	notes, err := s.notesV7(ctx)
	if err != nil {
		return err
	}
	if err := s.exec(ctx, "DROP TABLE revisions; DROP TABLE notes;"+eventsChange); err != nil {
		return err
	}
	for _, old := range notes {
		if err := s.moveNote(ctx, old); err != nil {
			// Another user may have a note with the same short id.
			return fmt.Errorf("note %s (%s): %w", old.ShortID, old.ID, err)
		}
	}
	return nil
}

// eventsChange has the tables of version 8, as schema.sql had them then. The
// time of deletion has a new name, so that the queries of a witt that was
// running before the change fail: they would pass by the log.
const eventsChange = `
CREATE TABLE events (
    id           TEXT    PRIMARY KEY,
    user_id      TEXT    NOT NULL REFERENCES users (id),
    parent_id    TEXT    UNIQUE,
    actor        TEXT    NOT NULL,
    kind         TEXT    NOT NULL,
    source       TEXT,
    subject_type TEXT    NOT NULL,
    subject_id   TEXT    NOT NULL,
    payload      TEXT    NOT NULL,
    created_at   TEXT    NOT NULL
) STRICT;
CREATE INDEX events_subject ON events (user_id, subject_type, subject_id);
CREATE TABLE notes (
    id             TEXT    PRIMARY KEY,
    short_id       TEXT    NOT NULL,
    user_id        TEXT    NOT NULL REFERENCES users (id),
    revision       INTEGER NOT NULL,
    tags           TEXT    NOT NULL DEFAULT '[]',
    links          TEXT    NOT NULL DEFAULT '[]',
    content        TEXT    NOT NULL,
    updated_at     TEXT    NOT NULL,
    trashed_at     TEXT,
    text_event_id  TEXT    NOT NULL,
    trash_event_id TEXT,
    UNIQUE (user_id, short_id)
) STRICT;
`

// noteV7 is a note of version 7 with its revisions, the oldest first.
type noteV7 struct {
	core.Note
	revisions []core.Revision
}

// notesV7 reads all the notes of version 7, of every user, the deleted too.
func (s store) notesV7(ctx context.Context) ([]noteV7, error) {
	rows, err := s.q.QueryContext(ctx, `SELECT id, short_id, user_id, revision, content, updated_at, deleted_at FROM notes ORDER BY id`)
	notes, err := scanAll(rows, err, func(r row) (n noteV7, err error) {
		err = r.Scan(&n.ID, &n.ShortID, &n.UserID, &n.Revision, &n.Content, timeColumn{&n.UpdatedAt}, optionalTimeColumn{&n.DeletedAt})
		return n, err
	})
	if err != nil {
		return nil, err
	}
	for i, n := range notes {
		rows, err := s.q.QueryContext(ctx, `SELECT revision, content, reason, source, created_at FROM revisions WHERE note_id = ? ORDER BY revision`, n.ID)
		notes[i].revisions, err = scanAll(rows, err, func(r row) (revision core.Revision, err error) {
			err = r.Scan(&revision.Number, &revision.Content, textColumn{&revision.Reason}, textColumn{&revision.Source}, timeColumn{&revision.CreatedAt})
			return revision, err
		})
		if err != nil {
			return nil, err
		}
	}
	return notes, nil
}

// moveNote records the events of a note of version 7, and compares what they
// give with what it was. Only the time of its last change may differ, which
// becomes that of the last revision. Its tags and links are not compared: they
// are found in the text anew, as with every edit.
func (s store) moveNote(ctx context.Context, old noteV7) error {
	if len(old.revisions) == 0 {
		return errors.New("the note has no revisions")
	}
	note := core.EmptyNote(old.UserID, old.ShortID)
	note.ID = old.ID
	var err error
	for _, revision := range old.revisions {
		revision.Actor = core.ActorOfSource(revision.Source, old.UserID)
		if note, err = s.recordAlone(ctx, note.TextEvent(revision)); err != nil {
			return fmt.Errorf("revision %d: %w", revision.Number, err)
		}
	}
	if old.Deleted() {
		// Only the person deletes, and only on the page.
		actor := core.ActorOfSource(core.SourceWeb, old.UserID)
		if _, err := s.recordAlone(ctx, note.TrashEvent(core.NoteDeleted, actor, core.SourceWeb, old.DeletedAt)); err != nil {
			return err
		}
	}

	got, err := scanNote(s.q.QueryRowContext(ctx, selectNotes+`WHERE id = ?`, old.ID))
	if err != nil {
		return err
	}
	if !sameAsV7(got, old.Note) {
		return errors.New("the note would change")
	}
	rows, err := s.q.QueryContext(ctx, selectEvents+ofText+`ORDER BY json_extract(payload, '$.revision')`, old.UserID, old.ID)
	revisions, err := scanAll(rows, err, func(r row) (core.Revision, error) {
		event, err := scanEvent(r)
		return event.Revision(), err
	})
	if err != nil {
		return err
	}
	if !slices.EqualFunc(revisions, old.revisions, sameRevision) {
		return errors.New("the revisions of the note would change")
	}
	return nil
}

// sameAsV7 reports whether a note is as it was, but for the time of its last
// change and what is found in its text.
func sameAsV7(note, old core.Note) bool {
	return note.ShortID == old.ShortID && note.UserID == old.UserID && note.Revision == old.Revision &&
		note.Content == old.Content && note.DeletedAt.Equal(old.DeletedAt)
}

// sameRevision compares what a revision of version 7 keeps in version 8.
func sameRevision(a, b core.Revision) bool {
	return a.Number == b.Number && a.Content == b.Content && a.Reason == b.Reason && a.Source == b.Source && a.CreatedAt.Equal(b.CreatedAt)
}

// addOrder is for version 9, where events have the order that the hosted witt
// gives, tokens have a scope, and the installation says where it stands with
// the exchange of events. A copy of the database as it was is left next to it.
func (s store) addOrder(ctx context.Context, path string) error {
	// The transaction keeps the others from writing until the copy is made.
	if err := copyTo(ctx, path, path+".v8"); err != nil {
		return fmt.Errorf("copy the database before changing it: %w", err)
	}
	return s.exec(ctx, orderChange)
}

// orderChange is the change to version 9. A database with notes, in the trash
// too, is marked as old: the server has its history under other ids.
const orderChange = `
ALTER TABLE events ADD COLUMN seq INTEGER;
ALTER TABLE events ADD COLUMN receipt TEXT;
CREATE UNIQUE INDEX events_seq ON events (user_id, seq);
ALTER TABLE tokens ADD COLUMN scope TEXT NOT NULL DEFAULT 'api';
ALTER TABLE installation ADD COLUMN sync TEXT NOT NULL DEFAULT 'new';
ALTER TABLE installation ADD COLUMN resets INTEGER NOT NULL DEFAULT 0;
UPDATE installation SET sync = 'old' WHERE EXISTS (SELECT 1 FROM notes);
`

// addArchive is for version 10, where a note could be archived. A copy of the
// database as it was is left next to it.
func (s store) addArchive(ctx context.Context, path string) error {
	// The transaction keeps the others from writing until the copy is made.
	if err := copyTo(ctx, path, path+".v9"); err != nil {
		return fmt.Errorf("copy the database before changing it: %w", err)
	}
	return s.exec(ctx, archiveChange)
}

// archiveChange is the change to version 10.
const archiveChange = `
ALTER TABLE notes ADD COLUMN archived_at TEXT;
ALTER TABLE notes ADD COLUMN archive_event_id TEXT;
`

// addTokenNames is for version 11, where a person makes tokens with names. A
// copy of the database as it was is left next to it.
func (s store) addTokenNames(ctx context.Context, path string) error {
	// The transaction keeps the others from writing until the copy is made.
	if err := copyTo(ctx, path, path+".v10"); err != nil {
		return fmt.Errorf("copy the database before changing it: %w", err)
	}
	return s.exec(ctx, tokenNamesChange)
}

// tokenNamesChange is the change to version 11.
const tokenNamesChange = `
ALTER TABLE tokens ADD COLUMN id TEXT;
ALTER TABLE tokens ADD COLUMN name TEXT;
ALTER TABLE tokens ADD COLUMN hint TEXT;
ALTER TABLE tokens ADD COLUMN used_at TEXT;
`

// dropArchive is for version 12, where a note cannot be archived: those that
// were are among the others again. A copy of the database as it was is left
// next to it.
func (s store) dropArchive(ctx context.Context, path string) error {
	// The transaction keeps the others from writing until the copy is made.
	if err := copyTo(ctx, path, path+".v11"); err != nil {
		return fmt.Errorf("copy the database before changing it: %w", err)
	}
	return s.exec(ctx, "ALTER TABLE notes DROP COLUMN archived_at; ALTER TABLE notes DROP COLUMN archive_event_id")
}

// addSharing is for version 13, where a note can be shared. A copy of the
// database as it was is left next to it.
func (s store) addSharing(ctx context.Context, path string) error {
	// The transaction keeps the others from writing until the copy is made.
	if err := copyTo(ctx, path, path+".v12"); err != nil {
		return fmt.Errorf("copy the database before changing it: %w", err)
	}
	return s.exec(ctx, sharingChange)
}

// sharingChange is the change to version 13.
const sharingChange = `
ALTER TABLE installation ADD COLUMN restored TEXT;
ALTER TABLE events ADD COLUMN account_id TEXT;
ALTER TABLE events ADD COLUMN merged INTEGER NOT NULL DEFAULT 0;
CREATE TABLE members (
    note_id     TEXT    NOT NULL,
    user_id     TEXT    NOT NULL REFERENCES users (id),
    short_id    TEXT    NOT NULL,
    joined_at   TEXT    NOT NULL,
    ended_at    TEXT,
    PRIMARY KEY (note_id, user_id)
) STRICT;
CREATE INDEX members_user ON members (user_id);
CREATE TABLE invitations (
    id          TEXT    PRIMARY KEY,
    note_id     TEXT    NOT NULL REFERENCES notes (id),
    user_id     TEXT    REFERENCES users (id),
    token_hash  BLOB    UNIQUE,
    created_at  TEXT    NOT NULL,
    expires_at  TEXT,
    UNIQUE (note_id, user_id)
) STRICT;
CREATE TABLE edits (
    id          TEXT    PRIMARY KEY,
    note_id     TEXT    NOT NULL
) STRICT;
`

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
	if err := fn(store{q: tx, orders: d.orders}); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}

// InTx runs fn in the transaction that the store already is.
func (s store) InTx(_ context.Context, fn func(core.Store) error) error { return fn(s) }

// View runs fn in a transaction that does not take the write lock.
func (d *DB) View(ctx context.Context, fn func(core.Store) error) error {
	// ReadOnly is what makes the driver leave the lock, unlike InTx.
	tx, err := d.conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	return errors.Join(fn(store{q: tx}), tx.Rollback())
}

// View runs fn in the transaction that the store already is.
func (s store) View(_ context.Context, fn func(core.Store) error) error { return fn(s) }
