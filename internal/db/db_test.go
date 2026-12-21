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
	note.ID = uuid.New()
	if err := d.CreateNote(t.Context(), note); !errors.Is(err, core.ErrShortIDTaken) {
		t.Errorf("got %v, want %v", err, core.ErrShortIDTaken)
	}
}

func TestTwoUsersCanHaveTheSameShortID(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	one, two := addUser(t, d, "one"), addUser(t, d, "two")
	first := addNote(t, d, one)
	second := first
	second.ID, second.UserID, second.Content = uuid.New(), two.ID, "other"
	if err := d.CreateNote(t.Context(), second); err != nil {
		t.Fatal(err)
	}
	for _, want := range []core.Note{first, second} {
		if got, err := d.Note(t.Context(), want.UserID, want.ShortID); err != nil || got.ID != want.ID {
			t.Errorf("note of %v = %v, %v, want %v", want.UserID, got, err, want.ID)
		}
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
	downgradeToV6(t, d)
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
	downgradeToV6(t, d)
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

// downgradeToV6 changes a database of the current version to what version 6
// had, with the data kept.
func downgradeToV6(t *testing.T, d *DB) {
	t.Helper()
	for _, query := range []string{
		"PRAGMA foreign_keys = OFF",
		"DROP TABLE installation",
		"DROP TABLE tokens",
		"DROP TABLE sessions",
		sessionsSchema,
		"ALTER TABLE users DROP COLUMN password_hash",
		`CREATE TABLE notes_old (
			id TEXT PRIMARY KEY, short_id TEXT NOT NULL UNIQUE, user_id TEXT NOT NULL REFERENCES users (id),
			revision INTEGER NOT NULL, slug TEXT, tags TEXT NOT NULL DEFAULT '[]', links TEXT NOT NULL DEFAULT '[]',
			content TEXT NOT NULL, updated_at TEXT NOT NULL, deleted_at TEXT, UNIQUE (user_id, slug)
		) STRICT`,
		"INSERT INTO notes_old SELECT id, short_id, user_id, revision, slug, tags, links, content, updated_at, deleted_at FROM notes",
		"DROP TABLE notes",
		"ALTER TABLE notes_old RENAME TO notes",
		"PRAGMA foreign_keys = ON",
		"PRAGMA user_version = 6",
	} {
		if _, err := d.conn.Exec(query); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
}

func TestVersion6DatabaseIsMigratedAndKeepsNotesAndRevisions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v6.db")
	d := open(t, path)
	local := addUser(t, d, "local")
	other := addUser(t, d, "other")
	note := addNote(t, d, local)
	trashed := addNote(t, d, other)
	for _, n := range []core.Note{note, trashed} {
		if err := d.CreateRevision(t.Context(), core.Revision{NoteID: n.ID, Number: 1, Content: n.Content, Reason: "first", CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.SetDeletedAt(t.Context(), other.ID, trashed.ShortID, now); err != nil {
		t.Fatal(err)
	}
	downgradeToV6(t, d)
	d.Close()

	d = open(t, path)
	if version, err := d.version(t.Context()); err != nil || version != 7 {
		t.Fatalf("version = %d, %v, want 7", version, err)
	}
	for _, n := range []core.Note{note, trashed} {
		all, err := d.AllNotes(t.Context(), n.UserID)
		if err != nil || len(all) != 1 || all[0].ID != n.ID || all[0].ShortID != n.ShortID || all[0].Content != n.Content {
			t.Errorf("notes of %v = %v, %v, want %v", n.UserID, all, err, n)
		}
		if revisions, err := d.Revisions(t.Context(), n.ID); err != nil || len(revisions) != 1 || revisions[0].Reason != "first" {
			t.Errorf("revisions of %v = %v, %v, want one", n.ID, revisions, err)
		}
	}
	if got, err := d.Installation(t.Context()); err != nil || got.ID != local.ID {
		t.Errorf("installation = %v, %v, want %v", got, err, local.ID)
	}
	var foreignKeys int
	if err := d.conn.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil || foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, %v, want 1", foreignKeys, err)
	}
	// The unique short id is now per user.
	twin := note
	twin.ID, twin.UserID = uuid.New(), other.ID
	if err := d.CreateNote(t.Context(), twin); err != nil {
		t.Errorf("same short id for another user: %v", err)
	}

	if version, content := contentOf(t, path+".v6"); version != 6 || content != note.Content {
		t.Errorf("the copy has version %d and %q, want 6 and %q", version, content, note.Content)
	}
}

func TestMigrationWithBrokenReferencesChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d := open(t, path)
	err := d.migrate(t.Context(), migration{from: 7, to: 8, foreignKeysOff: true, change: func(s store) error {
		// A revision of a note that is not there.
		return s.exec(t.Context(), `INSERT INTO revisions (note_id, revision, tags, content, created_at) VALUES ('missing', 1, '[]', 'x', 'now')`)
	}})
	if err == nil {
		t.Fatal("the migration is kept")
	}
	if version, err := d.version(t.Context()); err != nil || version != 7 {
		t.Errorf("version = %d, %v, want 7", version, err)
	}
	var revisions, foreignKeys int
	if err := d.conn.QueryRow("SELECT count(*) FROM revisions").Scan(&revisions); err != nil || revisions != 0 {
		t.Errorf("revisions = %d, %v, want 0", revisions, err)
	}
	if err := d.conn.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil || foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, %v, want 1", foreignKeys, err)
	}
}

func TestUsersAreFoundByUsername(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := core.NewUser("alice", now)
	user.PasswordHash = "hash"
	if err := d.CreateUser(t.Context(), user); err != nil {
		t.Fatal(err)
	}
	if got, err := d.User(t.Context(), "alice"); err != nil || got != user {
		t.Errorf("user = %v, %v, want %v", got, err, user)
	}
	// A user without a password has an empty hash.
	bare := addUser(t, d, "bare")
	if got, err := d.User(t.Context(), "bare"); err != nil || got != bare || got.PasswordHash != "" {
		t.Errorf("user = %v, %v, want %v", got, err, bare)
	}
}

func TestSetCredentials(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "local")
	if err := d.SetCredentials(t.Context(), user.ID, "alice", "hash"); err != nil {
		t.Fatal(err)
	}
	if got, err := d.User(t.Context(), "alice"); err != nil || got.ID != user.ID || got.PasswordHash != "hash" {
		t.Errorf("user = %v, %v, want %v with the hash", got, err, user.ID)
	}
	if _, err := d.User(t.Context(), "local"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("old name: %v, want %v", err, core.ErrNotFound)
	}
	if err := d.SetCredentials(t.Context(), uuid.New(), "bob", "hash"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("missing user: %v, want %v", err, core.ErrNotFound)
	}
}

func TestInstallation(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	if _, err := d.Installation(t.Context()); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("new database: %v, want %v", err, core.ErrNotFound)
	}
	one := core.NewUser("one", now)
	err := d.InTx(t.Context(), func(s core.Store) error {
		return errors.Join(s.CreateUser(t.Context(), one), s.SetInstallation(t.Context(), one.ID))
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := d.Installation(t.Context()); err != nil || got != one {
		t.Errorf("installation = %v, %v, want %v", got, err, one)
	}
	two := addUser(t, d, "two")
	if err := d.SetInstallation(t.Context(), two.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := d.Installation(t.Context()); err != nil || got != two {
		t.Errorf("installation = %v, %v, want %v", got, err, two)
	}
	// A failed transaction leaves no installation behind.
	d2 := open(t, filepath.Join(t.TempDir(), "other.db"))
	failure := errors.New("failure")
	_ = d2.InTx(t.Context(), func(s core.Store) error {
		return errors.Join(s.CreateUser(t.Context(), one), s.SetInstallation(t.Context(), one.ID), failure)
	})
	if _, err := d2.Installation(t.Context()); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("after a failed transaction: %v, want %v", err, core.ErrNotFound)
	}
}

func TestSessions(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	hash := []byte("hash")
	if err := d.CreateSession(t.Context(), hash, user.ID, now, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, err := d.SessionUser(t.Context(), hash, now); err != nil || got != user {
		t.Errorf("user = %v, %v, want %v", got, err, user)
	}
	if _, err := d.SessionUser(t.Context(), hash, now.Add(time.Hour)); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("expired: %v, want %v", err, core.ErrNotFound)
	}
	if _, err := d.SessionUser(t.Context(), []byte("other"), now); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown: %v, want %v", err, core.ErrNotFound)
	}
	if err := d.DeleteSession(t.Context(), hash); err != nil {
		t.Fatal(err)
	}
	if _, err := d.SessionUser(t.Context(), hash, now); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("after sign-out: %v, want %v", err, core.ErrNotFound)
	}
}

func TestTokens(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	one, two := addUser(t, d, "one"), addUser(t, d, "two")
	for _, token := range [][]byte{[]byte("first"), []byte("second")} {
		if err := d.ReplaceTokens(t.Context(), one.ID, token, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.ReplaceTokens(t.Context(), two.ID, []byte("third"), now); err != nil {
		t.Fatal(err)
	}
	if _, err := d.TokenUser(t.Context(), []byte("first")); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("replaced token: %v, want %v", err, core.ErrNotFound)
	}
	if got, err := d.TokenUser(t.Context(), []byte("second")); err != nil || got != one {
		t.Errorf("user = %v, %v, want %v", got, err, one)
	}
	if err := d.DeleteTokens(t.Context(), one.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.TokenUser(t.Context(), []byte("second")); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("removed token: %v, want %v", err, core.ErrNotFound)
	}
	if got, err := d.TokenUser(t.Context(), []byte("third")); err != nil || got != two {
		t.Errorf("user = %v, %v, want %v", got, err, two)
	}
}
