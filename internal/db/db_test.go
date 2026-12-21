package db

import (
	"database/sql"
	"errors"
	"os"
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

func addNote(t *testing.T, d *DB, user core.User) core.Note {
	t.Helper()
	note, err := core.NewNote(user.ID, "text #a #b", now)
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
	note := addNote(t, d, user)
	d.Close()

	d = open(t, path)
	if got, err := d.User(t.Context(), "one"); err != nil || got != user {
		t.Errorf("user = %v, %v, want %v", got, err, user)
	}
	if got, err := d.Note(t.Context(), user.ID, note.ShortID); err != nil || !reflect.DeepEqual(got, note) {
		t.Errorf("note = %v, %v, want %v", got, err, note)
	}
}

func TestNotesOfAnotherUserAreNotFound(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	note := addNote(t, d, addUser(t, d, "one"))
	other := addUser(t, d, "two")

	if _, err := d.Note(t.Context(), other.ID, note.ShortID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("note: %v, want %v", err, core.ErrNotFound)
	}
	if notes, err := d.Notes(t.Context(), other.ID); err != nil || len(notes) != 0 {
		t.Errorf("notes = %v, %v, want none", notes, err)
	}
}

func TestShortIDTaken(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	note := addNote(t, d, addUser(t, d, "one"))
	note.ID, note.UserID = uuid.New(), addUser(t, d, "two").ID
	if err := d.CreateNote(t.Context(), note); !errors.Is(err, core.ErrShortIDTaken) {
		t.Errorf("got %v, want %v", err, core.ErrShortIDTaken)
	}
}

func TestRevisionConflict(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	note := addNote(t, d, addUser(t, d, "one"))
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

// makeV1 makes a database of version 1 with a user, a note and its two
// revisions. The note is returned as it has to be after the migration.
func makeV1(t *testing.T) (path string, user core.User, note core.Note) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "old.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	user = core.NewUser("one", now)
	note, err = core.NewNote(user.ID, "text\n\n#go #a", now)
	if err != nil {
		t.Fatal(err)
	}
	note.Revision = 2
	for _, query := range []struct {
		sql  string
		args []any
	}{
		{schemaV1, nil},
		{`INSERT INTO users VALUES (?, ?, ?)`, []any{user.ID, user.Username, formatTime(now)}},
		{`INSERT INTO notes VALUES (?, ?, ?, 2, 'slug', '["go","a"]', 'text', ?)`, []any{note.ID, note.ShortID, user.ID, formatTime(now)}},
		{`INSERT INTO revisions VALUES (?, 1, 'slug', '[]', 'text', 'first', ?)`, []any{note.ID, formatTime(now)}},
		{`INSERT INTO revisions VALUES (?, 2, 'slug', '["go","a"]', 'text', 'tagged', ?)`, []any{note.ID, formatTime(now)}},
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
	if err != nil || old.Content != "text" || len(old.Tags) != 0 || old.Reason != "first" || old.Source != "" {
		t.Errorf("old revision = %+v, %v, want the first one without a source", old, err)
	}
	tagged, err := d.Revision(t.Context(), note.ID, 2)
	if err != nil || tagged.Content != note.Content || !reflect.DeepEqual(tagged.Tags, note.Tags) {
		t.Errorf("tagged revision = %+v, %v, want the tags in its content", tagged, err)
	}
	note.Revision = 3
	if err := d.UpdateNote(t.Context(), note); err != nil {
		t.Fatal(err)
	}
	if err := d.CreateRevision(t.Context(), note.Snapshot("", core.SourceWeb, now)); err != nil {
		t.Fatal(err)
	}
	revisions, err := d.Revisions(t.Context(), note.ID)
	if err != nil || len(revisions) != 3 || revisions[0].Source != core.SourceWeb || revisions[1].Source != "" {
		t.Errorf("revisions = %+v, %v, want the new one from the web and the old ones from nowhere", revisions, err)
	}
	if version, err := d.version(t.Context()); err != nil || version != schemaVersion {
		t.Errorf("version = %d, %v, want %d", version, err, schemaVersion)
	}
}

// contentOf reads the version of a database file and the content of its only
// note, without opening it as a DB, which would migrate it.
func contentOf(t *testing.T, path string) (version int, content string) {
	t.Helper()
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := errors.Join(conn.QueryRow("PRAGMA user_version").Scan(&version), conn.QueryRow("SELECT content FROM notes").Scan(&content)); err != nil {
		t.Fatal(err)
	}
	return version, content
}

func TestMigrationLeavesACopy(t *testing.T) {
	path, _, note := makeV1(t)
	open(t, path).Close()
	if version, content := contentOf(t, path+".v2"); version != 2 || content != "text" {
		t.Errorf("the copy has version %d and %q, want 2 and the old text", version, content)
	}

	if err := os.Remove(path + ".v2"); err != nil {
		t.Fatal(err)
	}
	open(t, path).Close()
	if _, content := contentOf(t, path); content != note.Content {
		t.Errorf("content = %q after another start, want %q", content, note.Content)
	}
	if files, _ := filepath.Glob(path + ".v2*"); len(files) != 0 {
		t.Errorf("another start made %q", files)
	}
}

func TestTheCopyIsAsPrivateAsTheDatabase(t *testing.T) {
	path, _, _ := makeV1(t)
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	open(t, path)
	if info, err := os.Stat(path + ".v2"); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the copy = %v, %v, want the mode 0600", info, err)
	}
}

func TestMigrationFindsTagsThatTheTextHad(t *testing.T) {
	path, user, note := makeV1(t)
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = conn.Exec(`UPDATE notes SET content = 'on #sql and #go'`)
	if err := errors.Join(err, conn.Close()); err != nil {
		t.Fatal(err)
	}
	got, err := open(t, path).Note(t.Context(), user.ID, note.ShortID)
	if err != nil || got.Content != "on #sql and #go\n\n#go #a" || !reflect.DeepEqual(got.Tags, []string{"go", "a", "sql"}) {
		t.Errorf("note = %+v, %v, want the tags of the text too", got, err)
	}
}

func TestNothingIsMigratedWithoutACopy(t *testing.T) {
	path, _, _ := makeV1(t)
	// A folder in the place of the copy cannot be replaced by it.
	if err := os.MkdirAll(filepath.Join(path+".v2", "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	if d, err := Open(t.Context(), path); err == nil {
		d.Close()
		t.Fatal("the database is opened")
	}
	if version, content := contentOf(t, path); version != 2 || content != "text" {
		t.Errorf("the database has version %d and %q, want 2 and the old text", version, content)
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
	// Whoever came late must not have copied the database after its change.
	if version, content := contentOf(t, path+".v2"); version != 2 || content != "text" {
		t.Errorf("the copy has version %d and %q, want 2 and the old text", version, content)
	}
}

func TestSetNoteSkipsTheRevisionCheck(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	note := addNote(t, d, user)
	note.Revision, note.Content, note.Tags = 5, "other #c", []string{"c"}
	note.UpdatedAt = now.Add(time.Hour)
	if err := d.SetNote(t.Context(), note); err != nil {
		t.Fatal(err)
	}
	if got, err := d.Note(t.Context(), user.ID, note.ShortID); err != nil || !reflect.DeepEqual(got, note) {
		t.Errorf("note = %v, %v, want %v", got, err, note)
	}
	note.Revision = 2 // going back is fine too
	if err := d.SetNote(t.Context(), note); err != nil {
		t.Errorf("going back: %v", err)
	}
}

func TestSetNoteOfMissingNote(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	note, err := core.NewNote(addUser(t, d, "one").ID, "text", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SetNote(t.Context(), note); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("got %v, want %v", err, core.ErrNotFound)
	}
}

func TestDeleteRevisionsAfter(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	note := addNote(t, d, user)
	other := addNote(t, d, user)
	for _, n := range []core.Note{note, other} {
		for i := 1; i <= 4; i++ {
			rev := core.Revision{NoteID: n.ID, Number: i, Content: "text", CreatedAt: now}
			if err := d.CreateRevision(t.Context(), rev); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := d.DeleteRevisionsAfter(t.Context(), note.ID, 2); err != nil {
		t.Fatal(err)
	}
	numbers := func(n core.Note) []int {
		revisions, err := d.Revisions(t.Context(), n.ID)
		if err != nil {
			t.Fatal(err)
		}
		var got []int
		for _, r := range revisions {
			got = append(got, r.Number)
		}
		return got
	}
	if got := numbers(note); !reflect.DeepEqual(got, []int{2, 1}) {
		t.Errorf("revisions = %v, want [2 1]", got)
	}
	if got := numbers(other); !reflect.DeepEqual(got, []int{4, 3, 2, 1}) {
		t.Errorf("revisions of the other note = %v, want all four", got)
	}
}

func TestVersion4DatabaseIsMigratedAndKeepsItsNotes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v4.db")
	d := open(t, path)
	user := addUser(t, d, "one")
	note := addNote(t, d, user)
	for _, query := range []string{"ALTER TABLE notes DROP COLUMN deleted_at", "ALTER TABLE notes DROP COLUMN links", "PRAGMA user_version = 4"} {
		if _, err := d.conn.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	d.Close()

	d = open(t, path)
	if got, err := d.Note(t.Context(), user.ID, note.ShortID); err != nil || !reflect.DeepEqual(got, note) {
		t.Errorf("note = %v, %v, want %v", got, err, note)
	}
	if version, err := d.version(t.Context()); err != nil || version != schemaVersion {
		t.Errorf("version = %d, %v, want %d", version, err, schemaVersion)
	}
}

func TestVersion5DatabaseGetsTheLinksOfItsNotes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v5.db")
	d := open(t, path)
	user := addUser(t, d, "one")
	target := addNote(t, d, user)
	note, err := core.NewNote(user.ID, "see [the target](witt://notes/"+target.ShortID+")", now)
	if err != nil {
		t.Fatal(err)
	}
	trashed := note
	trashed.ID, trashed.ShortID = uuid.Must(uuid.NewV7()), core.NewShortID()
	for _, n := range []core.Note{note, trashed} {
		if err := d.CreateNote(t.Context(), n); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.SetDeletedAt(t.Context(), user.ID, trashed.ShortID, now); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"ALTER TABLE notes DROP COLUMN links", "PRAGMA user_version = 5"} {
		if _, err := d.conn.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	d.Close()

	d = open(t, path)
	all, err := d.AllNotes(t.Context(), user.ID)
	if err != nil {
		t.Fatal(err)
	}
	links := map[string][]string{}
	for _, n := range all {
		links[n.ShortID] = n.Links
	}
	want := map[string][]string{target.ShortID: nil, note.ShortID: {target.ShortID}, trashed.ShortID: {target.ShortID}}
	if !reflect.DeepEqual(links, want) {
		t.Errorf("links = %v, want %v", links, want)
	}
}

func TestDeletedNoteIsLeftOutOfNotesAndNote(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	gone, kept := addNote(t, d, user), addNote(t, d, user)
	if err := d.SetDeletedAt(t.Context(), user.ID, gone.ShortID, now); err != nil {
		t.Fatal(err)
	}

	if _, err := d.Note(t.Context(), user.ID, gone.ShortID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Note of a deleted note: error = %v, want ErrNotFound", err)
	}
	if got, err := d.Notes(t.Context(), user.ID); err != nil || len(got) != 1 || got[0].ShortID != kept.ShortID {
		t.Errorf("Notes = %v, %v, want only the live note", got, err)
	}
	all, err := d.AllNotes(t.Context(), user.ID)
	if err != nil || len(all) != 2 {
		t.Fatalf("AllNotes = %v, %v, want both notes", all, err)
	}
	for _, n := range all {
		if n.Deleted() != (n.ShortID == gone.ShortID) || n.Deleted() && !n.DeletedAt.Equal(now) {
			t.Errorf("note %s: DeletedAt = %v", n.ShortID, n.DeletedAt)
		}
	}
	// The short id stays taken.
	if err := d.CreateNote(t.Context(), gone); !errors.Is(err, core.ErrShortIDTaken) {
		t.Errorf("CreateNote with the id of a deleted note: error = %v, want ErrShortIDTaken", err)
	}
}

func TestSetAndClearDeletedAt(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	note := addNote(t, d, user)
	ctx := t.Context()

	if err := d.ClearDeletedAt(ctx, user.ID, note.ShortID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("clear of a live note: error = %v, want ErrNotFound", err)
	}
	if err := d.SetDeletedAt(ctx, user.ID, note.ShortID, now); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDeletedAt(ctx, user.ID, note.ShortID, now.Add(time.Hour)); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("second delete: error = %v, want ErrNotFound", err)
	}
	if err := d.SetDeletedAt(ctx, user.ID, "zzzzzz", now); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("delete of a missing note: error = %v, want ErrNotFound", err)
	}
	if err := d.ClearDeletedAt(ctx, user.ID, note.ShortID); err != nil {
		t.Fatal(err)
	}
	if got, err := d.Note(ctx, user.ID, note.ShortID); err != nil || !reflect.DeepEqual(got, note) {
		t.Errorf("restored note = %v, %v, want %v", got, err, note)
	}
}

func TestDeletedNotesSince(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	other := addUser(t, d, "two")
	old, recent, newest, foreign := addNote(t, d, user), addNote(t, d, user), addNote(t, d, user), addNote(t, d, other)
	addNote(t, d, user) // a live one
	times := []time.Time{now.Add(-48 * time.Hour), now.Add(-time.Hour), now}
	for i, note := range []core.Note{old, recent, newest} {
		if err := d.SetDeletedAt(t.Context(), user.ID, note.ShortID, times[i]); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.SetDeletedAt(t.Context(), other.ID, foreign.ShortID, now); err != nil {
		t.Fatal(err)
	}

	got, err := d.DeletedNotes(t.Context(), user.ID, now.Add(-24*time.Hour))
	if err != nil || len(got) != 2 || got[0].ShortID != newest.ShortID || got[1].ShortID != recent.ShortID {
		t.Errorf("DeletedNotes = %v, %v, want the newest and then the recent note", got, err)
	}
}

func TestDeletingKeepsTextAndRevisions(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	note := addNote(t, d, user)
	if err := d.CreateRevision(t.Context(), note.Snapshot("", "", now)); err != nil {
		t.Fatal(err)
	}
	if err := d.SetDeletedAt(t.Context(), user.ID, note.ShortID, now); err != nil {
		t.Fatal(err)
	}
	if revisions, err := d.Revisions(t.Context(), note.ID); err != nil || len(revisions) != 1 {
		t.Errorf("revisions = %v, %v, want the one it had", revisions, err)
	}
	all, _ := d.AllNotes(t.Context(), user.ID)
	if len(all) != 1 || all[0].Content != note.Content || all[0].Revision != note.Revision {
		t.Errorf("deleted note = %+v, want its text and revision unchanged", all)
	}
}
