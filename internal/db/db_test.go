package db

import (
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
