package db

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
	return record(t, d, creation(user.ID, core.NewShortID(), "text #a #b"))
}

// someone is the author of the events whose author does not matter.
var someone = core.Actor{Type: core.ActorUnknown}

// creation is the event that makes a new note.
func creation(userID uuid.UUID, shortID, content string) core.Event {
	return core.EmptyNote(userID, shortID).TextEvent(core.Revision{Number: 1, Content: content, Actor: someone, CreatedAt: now})
}

// edit is the event that gives the note another content.
func edit(t *testing.T, note core.Note, content string) core.Event {
	t.Helper()
	if _, err := note.Edit(content, now); err != nil {
		t.Fatal(err)
	}
	return note.TextEvent(note.Snapshot("why", someone, core.SourceWeb, now))
}

// trashed puts the note in the trash at a time.
func trashed(t *testing.T, d *DB, note core.Note, at time.Time) core.Note {
	t.Helper()
	return record(t, d, note.TrashEvent(core.NoteDeleted, someone, core.SourceWeb, at))
}

// record records an event that has to follow.
func record(t *testing.T, d *DB, event core.Event) core.Note {
	t.Helper()
	note, err := d.Record(t.Context(), event)
	if err != nil {
		t.Fatal(err)
	}
	return note
}

// count returns the only number that a query selects.
func count(t *testing.T, d *DB, query string) (n int) {
	t.Helper()
	if err := d.conn.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// numbers returns the numbers of the revisions of a note, as the store lists
// them.
func numbers(t *testing.T, d *DB, note core.Note) []int {
	t.Helper()
	revisions, err := d.Revisions(t.Context(), note.UserID, note.ID)
	if err != nil {
		t.Fatal(err)
	}
	var all []int
	for _, r := range revisions {
		all = append(all, r.Number)
	}
	return all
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
	if _, err := d.Record(t.Context(), creation(note.UserID, note.ShortID, "other")); !errors.Is(err, core.ErrShortIDTaken) {
		t.Errorf("got %v, want %v", err, core.ErrShortIDTaken)
	}
	if events := count(t, d, "SELECT count(*) FROM events"); events != 1 {
		t.Errorf("events = %d, want the one of the first note", events)
	}
}

func TestTwoUsersCanHaveTheSameShortID(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	one, two := addUser(t, d, "one"), addUser(t, d, "two")
	first := addNote(t, d, one)
	second := record(t, d, creation(two.ID, first.ShortID, "other"))
	for _, want := range []core.Note{first, second} {
		if got, err := d.Note(t.Context(), want.UserID, want.ShortID); err != nil || got.ID != want.ID {
			t.Errorf("note of %v = %v, %v, want %v", want.UserID, got, err, want.ID)
		}
	}
}

func TestTwoWritersOfOneNote(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	note := addNote(t, d, addUser(t, d, "one"))
	// Both start from the same state of the note.
	mine, theirs := edit(t, note, "mine"), edit(t, note, "theirs")
	got := record(t, d, mine)
	if _, err := d.Record(t.Context(), theirs); !errors.Is(err, core.ErrRevisionConflict) {
		t.Errorf("got %v, want %v", err, core.ErrRevisionConflict)
	}
	if stored, err := d.Note(t.Context(), note.UserID, note.ShortID); err != nil || !reflect.DeepEqual(stored, got) {
		t.Errorf("note = %+v, %v, want %+v", stored, err, got)
	}
	if revisions := numbers(t, d, note); !reflect.DeepEqual(revisions, []int{2, 1}) {
		t.Errorf("revisions = %v, want [2 1]", revisions)
	}
}

func TestEventThatFailsHalfwayChangesNothing(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	note := addNote(t, d, user)
	first := addNote(t, d, user)
	// The note is written, then the event is refused: its id is taken.
	changed, made := edit(t, note, "changed"), creation(user.ID, "x7k2m9", "new")
	changed.ID, made.ID = first.TextEventID, first.TextEventID
	for name, event := range map[string]core.Event{"edit": changed, "creation": made} {
		if _, err := d.Record(t.Context(), event); err == nil {
			t.Errorf("%s is recorded", name)
		}
	}
	if got, err := d.Note(t.Context(), user.ID, note.ShortID); err != nil || !reflect.DeepEqual(got, note) {
		t.Errorf("note = %+v, %v, want %+v", got, err, note)
	}
	if notes, events := count(t, d, "SELECT count(*) FROM notes"), count(t, d, "SELECT count(*) FROM events"); notes != 2 || events != 2 {
		t.Errorf("%d notes and %d events, want 2 of each", notes, events)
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

	if got, err := d.Note(t.Context(), user.ID, note.ShortID); err != nil || !sameAsV7(got, note) || !got.UpdatedAt.Equal(note.UpdatedAt) {
		t.Errorf("note = %v, %v, want %v", got, err, note)
	}
	old, err := d.Revision(t.Context(), user.ID, note.ID, 1)
	if err != nil || old.Content != "text" || old.Reason != "first" || old.Source != "" {
		t.Errorf("old revision = %+v, %v, want the first one without a source", old, err)
	}
	tagged, err := d.Revision(t.Context(), user.ID, note.ID, 2)
	if err != nil || tagged.Content != note.Content {
		t.Errorf("tagged revision = %+v, %v, want the tags in its content", tagged, err)
	}
	got, err := d.Note(t.Context(), user.ID, note.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	record(t, d, edit(t, got, "changed"))
	revisions, err := d.Revisions(t.Context(), user.ID, note.ID)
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
	execAll(t, conn, `UPDATE notes SET content = 'on #sql and #go'; UPDATE revisions SET content = 'on #sql and #go' WHERE revision = 2`)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	// Version 3 put the tags that were kept apart first, version 8 has them in the order of the text.
	got, err := open(t, path).Note(t.Context(), user.ID, note.ShortID)
	if err != nil || got.Content != "on #sql and #go\n\n#go #a" || !reflect.DeepEqual(got.Tags, []string{"sql", "go", "a"}) {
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

// allNotes returns the notes of the user, those in the trash too.
func allNotes(t *testing.T, d *DB, userID uuid.UUID) []core.Note {
	t.Helper()
	live, err := d.Notes(t.Context(), userID)
	if err != nil {
		t.Fatal(err)
	}
	gone, err := d.DeletedNotes(t.Context(), userID, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	return append(live, gone...)
}

func TestRemoveEvents(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	note, other := addNote(t, d, user), addNote(t, d, user)
	second := record(t, d, edit(t, note, "two #b"))
	third := record(t, d, edit(t, second, "three"))
	fourth := record(t, d, edit(t, third, "four"))
	moved := trashed(t, d, fourth, now.Add(time.Hour))
	record(t, d, edit(t, other, "two"))

	err := d.RemoveEvents(t.Context(), user.ID, note.ID, []uuid.UUID{third.TextEventID, fourth.TextEventID})
	if err != nil {
		t.Fatal(err)
	}
	// The text goes back, the trash does not.
	want := second
	want.DeletedAt, want.TrashEventID = moved.DeletedAt, moved.TrashEventID
	got, err := d.DeletedNote(t.Context(), user.ID, note.ShortID)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("note = %+v, %v, want %+v", got, err, want)
	}
	if revisions := numbers(t, d, note); !reflect.DeepEqual(revisions, []int{2, 1}) {
		t.Errorf("revisions = %v, want [2 1]", revisions)
	}
	if revisions := numbers(t, d, other); !reflect.DeepEqual(revisions, []int{2, 1}) {
		t.Errorf("revisions of the other note = %v, want both", revisions)
	}
	// The next edit follows what is left.
	record(t, d, edit(t, got, "three again"))

	// An event of another note is not taken out with this one's.
	err = d.RemoveEvents(t.Context(), user.ID, note.ID, []uuid.UUID{second.TextEventID, other.TextEventID})
	if !errors.Is(err, core.ErrNotFound) || len(numbers(t, d, note)) != 3 {
		t.Errorf("an event of another note: %v, revisions %v, want %v and all", err, numbers(t, d, note), core.ErrNotFound)
	}

	// Without its events the note is gone, and its id free.
	events, err := d.NoteEvents(t.Context(), user.ID, note.ID)
	if err != nil {
		t.Fatal(err)
	}
	var ids []uuid.UUID
	for _, event := range events {
		ids = append(ids, event.ID)
	}
	if err := d.RemoveEvents(t.Context(), user.ID, note.ID, ids); err != nil {
		t.Fatal(err)
	}
	if _, err := d.NoteByID(t.Context(), note.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a note without events: %v, want %v", err, core.ErrNotFound)
	}
	record(t, d, creation(user.ID, note.ShortID, "another"))
}

// A witt that was running during the update has only these queries to delete and
// restore with, and they would pass by the log.
func TestOlderWittCannotDeleteOrRestore(t *testing.T) {
	for name, path := range map[string]string{
		"new":      filepath.Join(t.TempDir(), "test.db"),
		"migrated": makeHistoryV7(t).path,
	} {
		t.Run(name, func(t *testing.T) {
			d := open(t, path)
			user := addUser(t, d, "one")
			live := addNote(t, d, user)
			gone := trashed(t, d, addNote(t, d, user), now)
			if _, err := d.conn.Exec(`UPDATE notes SET deleted_at = ? WHERE user_id = ? AND short_id = ? AND deleted_at IS NULL`,
				formatTime(now), user.ID, live.ShortID); err == nil {
				t.Error("the old deletion is taken")
			}
			if _, err := d.conn.Exec(`UPDATE notes SET deleted_at = NULL WHERE user_id = ? AND short_id = ? AND deleted_at IS NOT NULL`,
				user.ID, gone.ShortID); err == nil {
				t.Error("the old restore is taken")
			}
			if got, err := d.Note(t.Context(), user.ID, live.ShortID); err != nil || !reflect.DeepEqual(got, live) {
				t.Errorf("note = %+v, %v, want %+v", got, err, live)
			}
			if got, err := d.DeletedNote(t.Context(), user.ID, gone.ShortID); err != nil || !reflect.DeepEqual(got, gone) {
				t.Errorf("deleted note = %+v, %v, want %+v", got, err, gone)
			}
		})
	}
}

// A log that does not give a note is broken, not a note that moved meanwhile.
func TestBrokenLogIsNotAConflict(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	note := addNote(t, d, user)
	second := record(t, d, edit(t, note, "two"))
	record(t, d, edit(t, second, "three"))
	execAll(t, d.conn, `UPDATE events SET parent_id = '`+uuid.NewString()+`' WHERE id = '`+second.TextEventID.String()+`'`)

	err := d.RemoveEvents(t.Context(), user.ID, note.ID, []uuid.UUID{note.TextEventID})
	if err == nil || errors.Is(err, core.ErrRevisionConflict) || !strings.Contains(err.Error(), note.ID.String()) {
		t.Errorf("err = %v, want one of the log, not %v", err, core.ErrRevisionConflict)
	}
	if revisions := numbers(t, d, note); !reflect.DeepEqual(revisions, []int{3, 2, 1}) {
		t.Errorf("revisions = %v, want all", revisions)
	}
}

func TestVersion4DatabaseIsMigratedAndKeepsItsNotes(t *testing.T) {
	path, conn := makeV7(t)
	user := addUserV7(t, conn, "local")
	note := noteV7Of(t, user, "text #a #b")
	insertV7(t, conn, note, core.Revision{Content: note.Content})
	downgradeToV6(t, conn)
	execAll(t, conn, "ALTER TABLE notes DROP COLUMN deleted_at", "ALTER TABLE notes DROP COLUMN links", "PRAGMA user_version = 4")

	d := open(t, path)
	if got, err := d.Note(t.Context(), user.ID, note.ShortID); err != nil || !sameAsV7(got, note) {
		t.Errorf("note = %v, %v, want %v", got, err, note)
	}
	if version, err := d.version(t.Context()); err != nil || version != schemaVersion {
		t.Errorf("version = %d, %v, want %d", version, err, schemaVersion)
	}
}

func TestVersion5DatabaseGetsTheLinksOfItsNotes(t *testing.T) {
	path, conn := makeV7(t)
	user := addUserV7(t, conn, "local")
	target := noteV7Of(t, user, "text")
	note := noteV7Of(t, user, "see [the target](witt://notes/"+target.ShortID+")")
	gone := noteV7Of(t, user, note.Content)
	gone.DeletedAt = now
	for _, n := range []core.Note{target, note, gone} {
		insertV7(t, conn, n, core.Revision{Content: n.Content})
	}
	downgradeToV6(t, conn)
	execAll(t, conn, "ALTER TABLE notes DROP COLUMN links", "PRAGMA user_version = 5")

	d := open(t, path)
	all := allNotes(t, d, user.ID)
	links := map[string][]string{}
	for _, n := range all {
		links[n.ShortID] = n.Links
	}
	want := map[string][]string{target.ShortID: nil, note.ShortID: {target.ShortID}, gone.ShortID: {target.ShortID}}
	if !reflect.DeepEqual(links, want) {
		t.Errorf("links = %v, want %v", links, want)
	}
}

func TestDeletedNoteIsLeftOutOfNotesAndNote(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	gone, kept := addNote(t, d, user), addNote(t, d, user)
	trashed(t, d, gone, now)

	if _, err := d.Note(t.Context(), user.ID, gone.ShortID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("Note of a deleted note: error = %v, want ErrNotFound", err)
	}
	if got, err := d.Notes(t.Context(), user.ID); err != nil || len(got) != 1 || got[0].ShortID != kept.ShortID {
		t.Errorf("Notes = %v, %v, want only the live note", got, err)
	}
	all := allNotes(t, d, user.ID)
	if len(all) != 2 {
		t.Fatalf("all notes = %v, want both", all)
	}
	for _, n := range all {
		if n.Deleted() != (n.ShortID == gone.ShortID) || n.Deleted() && !n.DeletedAt.Equal(now) {
			t.Errorf("note %s: DeletedAt = %v", n.ShortID, n.DeletedAt)
		}
	}
	// The short id stays taken.
	if _, err := d.Record(t.Context(), creation(user.ID, gone.ShortID, "other")); !errors.Is(err, core.ErrShortIDTaken) {
		t.Errorf("a note with the id of a deleted note: error = %v, want ErrShortIDTaken", err)
	}
}

func TestDeletedAndRestored(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	note := addNote(t, d, user)

	if _, err := d.DeletedNote(t.Context(), user.ID, note.ShortID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a live note: error = %v, want ErrNotFound", err)
	}
	gone := trashed(t, d, note, now)
	if got, err := d.DeletedNote(t.Context(), user.ID, note.ShortID); err != nil || !reflect.DeepEqual(got, gone) {
		t.Errorf("deleted note = %v, %v, want %v", got, err, gone)
	}
	// The text and the revisions stay.
	if gone.Content != note.Content || gone.Revision != 1 || !reflect.DeepEqual(numbers(t, d, note), []int{1}) {
		t.Errorf("deleted note = %+v, want its text and revision unchanged", gone)
	}
	record(t, d, gone.TrashEvent(core.NoteRestored, someone, core.SourceWeb, now))
	got, err := d.Note(t.Context(), user.ID, note.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	want := note
	want.TrashEventID = got.TrashEventID
	if !reflect.DeepEqual(got, want) || got.TrashEventID == uuid.Nil {
		t.Errorf("restored note = %+v, want %+v", got, want)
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
		trashed(t, d, note, times[i])
	}
	trashed(t, d, foreign, now)

	got, err := d.DeletedNotes(t.Context(), user.ID, now.Add(-24*time.Hour))
	if err != nil || len(got) != 2 || got[0].ShortID != newest.ShortID || got[1].ShortID != recent.ShortID {
		t.Errorf("DeletedNotes = %v, %v, want the newest and then the recent note", got, err)
	}
}

// downgradeToV6 changes a database of version 7 to what version 6 had, with the
// data kept.
func downgradeToV6(t *testing.T, conn *sql.DB) {
	t.Helper()
	execAll(t, conn,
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
	)
}

func TestVersion6DatabaseIsMigratedAndKeepsNotesAndRevisions(t *testing.T) {
	path, conn := makeV7(t)
	local := addUserV7(t, conn, "local")
	other := addUserV7(t, conn, "other")
	note := noteV7Of(t, local, "text #a #b")
	gone := noteV7Of(t, other, "text #a #b")
	gone.DeletedAt = now
	for _, n := range []core.Note{note, gone} {
		insertV7(t, conn, n, core.Revision{Content: n.Content, Reason: "first"})
	}
	downgradeToV6(t, conn)

	d := open(t, path)
	if version, err := d.version(t.Context()); err != nil || version != schemaVersion {
		t.Fatalf("version = %d, %v, want %d", version, err, schemaVersion)
	}
	for _, n := range []core.Note{note, gone} {
		all := allNotes(t, d, n.UserID)
		if len(all) != 1 || all[0].ID != n.ID || all[0].ShortID != n.ShortID || all[0].Content != n.Content {
			t.Errorf("notes of %v = %v, want %v", n.UserID, all, n)
		}
		if revisions, err := d.Revisions(t.Context(), n.UserID, n.ID); err != nil || len(revisions) != 1 || revisions[0].Reason != "first" {
			t.Errorf("revisions of %v = %v, %v, want one", n.ID, revisions, err)
		}
	}
	// The installation is the user named local.
	if got, err := d.Installation(t.Context()); err != nil || got.ID != local.ID {
		t.Errorf("installation = %v, %v, want %v", got, err, local.ID)
	}
	if foreignKeys := count(t, d, "PRAGMA foreign_keys"); foreignKeys != 1 {
		t.Errorf("foreign_keys = %d, want 1", foreignKeys)
	}
	// The unique short id is now per user.
	if _, err := d.Record(t.Context(), creation(other.ID, note.ShortID, "twin")); err != nil {
		t.Errorf("same short id for another user: %v", err)
	}

	if version, content := contentOf(t, path+".v6"); version != 6 || content != note.Content {
		t.Errorf("the copy has version %d and %q, want 6 and %q", version, content, note.Content)
	}
}

func TestMigrationWithBrokenReferencesChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d := open(t, path)
	err := d.migrate(t.Context(), migration{from: schemaVersion, to: schemaVersion + 1, foreignKeysOff: true, change: func(s store) error {
		// A token of a user who is not there.
		return s.exec(t.Context(), `INSERT INTO tokens (token_hash, user_id, created_at) VALUES (x'00', 'missing', 'now')`)
	}})
	if err == nil {
		t.Fatal("the migration is kept")
	}
	if version, err := d.version(t.Context()); err != nil || version != schemaVersion {
		t.Errorf("version = %d, %v, want %d", version, err, schemaVersion)
	}
	if tokens, foreignKeys := count(t, d, "SELECT count(*) FROM tokens"), count(t, d, "PRAGMA foreign_keys"); tokens != 0 || foreignKeys != 1 {
		t.Errorf("tokens = %d and foreign_keys = %d, want 0 and 1", tokens, foreignKeys)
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
		if err := d.ReplaceTokens(t.Context(), one.ID, ScopeAPI, token, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.ReplaceTokens(t.Context(), two.ID, ScopeAPI, []byte("third"), now); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.UseToken(t.Context(), []byte("first"), now, ScopeAPI); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("replaced token: %v, want %v", err, core.ErrNotFound)
	}
	if got, _, err := d.UseToken(t.Context(), []byte("second"), now, ScopeAPI); err != nil || got != one {
		t.Errorf("user = %v, %v, want %v", got, err, one)
	}
	if err := d.DeleteTokens(t.Context(), one.ID, ScopeAPI); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.UseToken(t.Context(), []byte("second"), now, ScopeAPI); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("removed token: %v, want %v", err, core.ErrNotFound)
	}
	if got, _, err := d.UseToken(t.Context(), []byte("third"), now, ScopeAPI); err != nil || got != two {
		t.Errorf("user = %v, %v, want %v", got, err, two)
	}
}

func TestNamedTokens(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	one, two := addUser(t, d, "one"), addUser(t, d, "two")
	if err := d.ReplaceTokens(t.Context(), one.ID, ScopeAPI, []byte("server"), now); err != nil {
		t.Fatal(err)
	}
	// Two of a name, for one to take the place of the other.
	old := Token{ID: uuid.New(), Scope: ScopeAPI, Name: "claude", Hint: "AAAA", CreatedAt: now.Add(time.Second)}
	young := Token{ID: uuid.New(), Scope: ScopeAPI, Name: "claude", Hint: "BBBB", CreatedAt: now.Add(2 * time.Second)}
	for hash, token := range map[string]Token{"old": old, "young": young} {
		if err := d.CreateToken(t.Context(), one.ID, []byte(hash), token); err != nil {
			t.Fatal(err)
		}
	}
	tokens := func(user core.User) []Token {
		t.Helper()
		all, err := d.Tokens(t.Context(), user.ID, now)
		if err != nil {
			t.Fatal(err)
		}
		return all
	}
	if got, want := tokens(one), []Token{young, old, {Scope: ScopeAPI, CreatedAt: now}}; !reflect.DeepEqual(got, want) {
		t.Errorf("tokens = %+v, want %+v", got, want)
	}
	if got := tokens(two); len(got) != 0 {
		t.Errorf("tokens of the other user = %+v, want none", got)
	}

	// The time of the last use is written once a minute.
	for _, use := range []struct{ after, want time.Duration }{{0, 0}, {59 * time.Second, 0}, {time.Minute, time.Minute}} {
		got, name, err := d.UseToken(t.Context(), []byte("old"), now.Add(use.after), ScopeAPI)
		if err != nil || got != one || name != "claude" {
			t.Errorf("use = %v, %q, %v, want %v, claude", got, name, err, one)
		}
		if used := tokens(one)[1].UsedAt; !used.Equal(now.Add(use.want)) {
			t.Errorf("used %v after the first use, want it after %v", used.Sub(now), use.want)
		}
	}
	if _, _, err := d.UseToken(t.Context(), []byte("old"), now, ScopeSync); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("named token for the sync: %v, want %v", err, core.ErrNotFound)
	}

	// The token of the environment comes and goes without them.
	if err := d.ReplaceTokens(t.Context(), one.ID, ScopeAPI, []byte("another"), now); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteTokens(t.Context(), one.ID, ScopeAPI); err != nil {
		t.Fatal(err)
	}
	if got := tokens(one); len(got) != 2 {
		t.Errorf("tokens = %+v, want the two with names", got)
	}

	if err := d.DeleteToken(t.Context(), two.ID, old.ID); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("another user removes it: %v, want %v", err, core.ErrNotFound)
	}
	if err := d.DeleteToken(t.Context(), one.ID, old.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := d.UseToken(t.Context(), []byte("old"), now, ScopeAPI); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("removed token: %v, want %v", err, core.ErrNotFound)
	}
	if got := tokens(one); len(got) != 1 || got[0] != young {
		t.Errorf("tokens = %+v, want %+v", got, young)
	}
}

func TestTokenOfAConnectionExpires(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	add := func(hash, scope string, at time.Time) Token {
		t.Helper()
		token := Token{ID: uuid.New(), Scope: scope, Name: hash, CreatedAt: at}
		if err := d.CreateToken(t.Context(), user.ID, []byte(hash), token); err != nil {
			t.Fatal(err)
		}
		return token
	}
	made := add("made", ScopeAPI, now)
	connected := add("connected", ScopeMCP, now)
	later := now.Add(ConnectionAge)
	for _, test := range []struct {
		hash   string
		at     time.Time
		scopes []string
		want   bool
	}{
		{"connected", later.Add(-time.Second), []string{ScopeAPI, ScopeMCP}, true},
		{"connected", later, []string{ScopeAPI, ScopeMCP}, false},
		{"connected", now, []string{ScopeAPI}, false},
		{"connected", now, []string{ScopeSync}, false},
		{"made", later, []string{ScopeAPI, ScopeMCP}, true},
		{"made", now, []string{ScopeMCP}, false},
	} {
		_, _, err := d.UseToken(t.Context(), []byte(test.hash), test.at, test.scopes...)
		if works := err == nil; works != test.want || !works && !errors.Is(err, core.ErrNotFound) {
			t.Errorf("%s after %v for %v: %v, want it to work: %v", test.hash, test.at.Sub(now), test.scopes, err, test.want)
		}
	}

	ids := func(at time.Time) (ids []uuid.UUID) {
		t.Helper()
		all, err := d.Tokens(t.Context(), user.ID, at)
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range all {
			ids = append(ids, token.ID)
		}
		return ids
	}
	if got := ids(later.Add(-time.Second)); len(got) != 2 || !slices.Contains(got, connected.ID) {
		t.Errorf("tokens before the end = %v, want both", got)
	}
	if got := ids(later); !slices.Equal(got, []uuid.UUID{made.ID}) {
		t.Errorf("tokens after the end = %v, want %v", got, made.ID)
	}

	// The next token removes the expired one, and nothing else.
	young := add("young", ScopeMCP, later)
	if got := ids(now); len(got) != 2 || !slices.Contains(got, made.ID) || !slices.Contains(got, young.ID) {
		t.Errorf("tokens that are left = %v, want %v and %v", got, made.ID, young.ID)
	}
}

func TestTokenWorksWhileTheDatabaseIsHeld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d := open(t, path)
	user := addUser(t, d, "one")
	if err := d.CreateToken(t.Context(), user.ID, []byte("token"), Token{ID: uuid.New(), Scope: ScopeAPI, Name: "claude", CreatedAt: now}); err != nil {
		t.Fatal(err)
	}
	// Its transactions take the write lock at their start.
	tx, err := open(t, path).conn.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	start := time.Now()
	if got, _, err := d.UseToken(t.Context(), []byte("token"), now, ScopeAPI); err != nil || got != user {
		t.Errorf("use = %v, %v, want %v", got, err, user)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it took %v, want about %v", took, useWait)
	}
}
