package db

import (
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

var now = time.Date(2026, 12, 16, 10, 15, 30, 120_000_000, time.UTC)

func open(t *testing.T, path string) *DB {
	t.Helper()
	d, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func addUser(t *testing.T, d *DB, username string) core.User {
	t.Helper()
	user := core.NewUser(username, now)
	if err := d.CreateUser(t.Context(), user); err != nil {
		t.Fatal(err)
	}
	return user
}

func addNote(t *testing.T, d *DB, user core.User, slug string) core.Note {
	t.Helper()
	note, err := core.NewNote(user.ID, "text", slug, []string{"a", "b"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.CreateNote(t.Context(), note); err != nil {
		t.Fatal(err)
	}
	return note
}

func TestWhatIsStoredIsReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "folder", "test.db")
	d := open(t, path)
	user := addUser(t, d, "one")
	note := addNote(t, d, user, "slug")
	d.Close()

	d = open(t, path)
	if got, err := d.User(t.Context(), "one"); err != nil || got != user {
		t.Errorf("user = %v, %v, want %v", got, err, user)
	}
	if got, err := d.Note(t.Context(), user.ID, note.ShortID); err != nil || !reflect.DeepEqual(got, note) {
		t.Errorf("note = %v, %v, want %v", got, err, note)
	}
	if got, err := d.NoteBySlug(t.Context(), user.ID, "slug"); err != nil || !reflect.DeepEqual(got, note) {
		t.Errorf("note = %v, %v, want %v", got, err, note)
	}
}

func TestNotesOfAnotherUserAreNotFound(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	note := addNote(t, d, addUser(t, d, "one"), "slug")
	other := addUser(t, d, "two")

	if _, err := d.Note(t.Context(), other.ID, note.ShortID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("note: %v, want %v", err, core.ErrNotFound)
	}
	if _, err := d.NoteBySlug(t.Context(), other.ID, "slug"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("note by slug: %v, want %v", err, core.ErrNotFound)
	}
	if notes, err := d.Notes(t.Context(), other.ID); err != nil || len(notes) != 0 {
		t.Errorf("notes = %v, %v, want none", notes, err)
	}
	addNote(t, d, other, "slug") // slugs of different users do not clash
}

func TestShortIDTaken(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	note := addNote(t, d, addUser(t, d, "one"), "")
	note.ID, note.UserID = uuid.New(), addUser(t, d, "two").ID
	if err := d.CreateNote(t.Context(), note); !errors.Is(err, core.ErrShortIDTaken) {
		t.Errorf("got %v, want %v", err, core.ErrShortIDTaken)
	}
}

func TestRevisionConflict(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	note := addNote(t, d, addUser(t, d, "one"), "")
	note.Revision = 2
	if err := d.UpdateNote(t.Context(), note); err != nil {
		t.Fatal(err)
	}
	if err := d.UpdateNote(t.Context(), note); !errors.Is(err, core.ErrRevisionConflict) {
		t.Errorf("got %v, want %v", err, core.ErrRevisionConflict)
	}
}

func TestFailedTransactionIsUndone(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	failure := errors.New("failure")
	err := d.InTx(t.Context(), func(s core.Store) error {
		return errors.Join(s.CreateUser(t.Context(), core.NewUser("one", now)), failure)
	})
	if !errors.Is(err, failure) {
		t.Errorf("got %v, want %v", err, failure)
	}
	if _, err := d.User(t.Context(), "one"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("user: %v, want %v", err, core.ErrNotFound)
	}
}

func TestDatabaseOfAnotherVersionIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d := open(t, path)
	if _, err := d.conn.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	d.Close()
	if _, err := Open(t.Context(), path); err == nil || !strings.Contains(err.Error(), "99") {
		t.Errorf("error = %v, want one about version 99", err)
	}
}

// schemaV1 is the schema before revisions had a source.
const schemaV1 = `
CREATE TABLE users (id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE, created_at TEXT NOT NULL) STRICT;
CREATE TABLE notes (
    id TEXT PRIMARY KEY, short_id TEXT NOT NULL UNIQUE, user_id TEXT NOT NULL REFERENCES users (id),
    revision INTEGER NOT NULL, slug TEXT, tags TEXT NOT NULL DEFAULT '[]', content TEXT NOT NULL,
    updated_at TEXT NOT NULL, UNIQUE (user_id, slug)
) STRICT;
CREATE TABLE revisions (
    note_id TEXT NOT NULL REFERENCES notes (id), revision INTEGER NOT NULL, slug TEXT,
    tags TEXT NOT NULL, content TEXT NOT NULL, reason TEXT, created_at TEXT NOT NULL,
    PRIMARY KEY (note_id, revision)
) STRICT;
PRAGMA user_version = 1;
`

// makeV1 makes a database of version 1 with a user, a note and its revision.
func makeV1(t *testing.T) (path string, user core.User, note core.Note) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "old.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	user = core.NewUser("one", now)
	note, err = core.NewNote(user.ID, "text", "slug", []string{"a"}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []struct {
		sql  string
		args []any
	}{
		{schemaV1, nil},
		{`INSERT INTO users VALUES (?, ?, ?)`, []any{user.ID, user.Username, formatTime(now)}},
		{`INSERT INTO notes VALUES (?, ?, ?, 1, 'slug', '["a"]', 'text', ?)`, []any{note.ID, note.ShortID, user.ID, formatTime(now)}},
		{`INSERT INTO revisions VALUES (?, 1, 'slug', '["a"]', 'text', 'first', ?)`, []any{note.ID, formatTime(now)}},
	} {
		if _, err := conn.Exec(query.sql, query.args...); err != nil {
			t.Fatal(err)
		}
	}
	return path, user, note
}

func TestOldDatabaseIsMigrated(t *testing.T) {
	path, user, note := makeV1(t)
	d := open(t, path)

	if got, err := d.Note(t.Context(), user.ID, note.ShortID); err != nil || !reflect.DeepEqual(got, note) {
		t.Errorf("note = %v, %v, want %v", got, err, note)
	}
	old, err := d.Revision(t.Context(), note.ID, 1)
	if err != nil || old.Content != "text" || old.Reason != "first" || old.Source != "" {
		t.Errorf("old revision = %+v, %v, want the first one without a source", old, err)
	}
	note.Revision = 2
	if err := d.UpdateNote(t.Context(), note); err != nil {
		t.Fatal(err)
	}
	if err := d.CreateRevision(t.Context(), note.Snapshot("", core.SourceWeb, now)); err != nil {
		t.Fatal(err)
	}
	revisions, err := d.Revisions(t.Context(), note.ID)
	if err != nil || len(revisions) != 2 || revisions[0].Source != core.SourceWeb || revisions[1].Source != "" {
		t.Errorf("revisions = %+v, %v, want the new one from the web and the old one from nowhere", revisions, err)
	}
	if version, err := d.version(t.Context()); err != nil || version != schemaVersion {
		t.Errorf("version = %d, %v, want %d", version, err, schemaVersion)
	}
}

func TestOldDatabaseIsMigratedByProcessesAtOnce(t *testing.T) {
	path, user, note := makeV1(t)
	const opens = 8
	errs := make(chan error, opens)
	for range opens {
		go func() {
			d, err := Open(t.Context(), path)
			if err == nil {
				_, err = d.Note(t.Context(), user.ID, note.ShortID)
				err = errors.Join(err, d.Close())
			}
			errs <- err
		}()
	}
	for range opens {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}
