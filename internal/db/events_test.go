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

// schemaV7 is the schema before the events: notes had a slug, and the revisions
// were a table.
const schemaV7 = `
CREATE TABLE users (
    id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE, password_hash TEXT, created_at TEXT NOT NULL
) STRICT;
CREATE TABLE notes (
    id TEXT PRIMARY KEY, short_id TEXT NOT NULL, user_id TEXT NOT NULL REFERENCES users (id),
    revision INTEGER NOT NULL, slug TEXT, tags TEXT NOT NULL DEFAULT '[]', links TEXT NOT NULL DEFAULT '[]',
    content TEXT NOT NULL, updated_at TEXT NOT NULL, deleted_at TEXT,
    UNIQUE (user_id, slug), UNIQUE (user_id, short_id)
) STRICT;
CREATE TABLE revisions (
    note_id TEXT NOT NULL REFERENCES notes (id), revision INTEGER NOT NULL, slug TEXT,
    tags TEXT NOT NULL, content TEXT NOT NULL, reason TEXT, source TEXT, created_at TEXT NOT NULL,
    PRIMARY KEY (note_id, revision)
) STRICT;
CREATE TABLE installation (id INTEGER PRIMARY KEY CHECK (id = 1), user_id TEXT NOT NULL REFERENCES users (id)) STRICT;
CREATE TABLE sessions (token_hash BLOB PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users (id), expires_at TEXT NOT NULL) STRICT;
CREATE TABLE tokens (token_hash BLOB PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users (id), created_at TEXT NOT NULL) STRICT;
PRAGMA user_version = 7;
`

// makeV7 makes an empty database of version 7, with a connection to fill it.
func makeV7(t *testing.T) (path string, conn *sql.DB) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "v7.db")
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	execAll(t, conn, schemaV7)
	return path, conn
}

func execAll(t *testing.T, conn *sql.DB, queries ...string) {
	t.Helper()
	for _, query := range queries {
		if _, err := conn.Exec(query); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
}

func addUserV7(t *testing.T, conn *sql.DB, username string) core.User {
	t.Helper()
	user := core.NewUser(username, now)
	if _, err := conn.Exec(`INSERT INTO users (id, username, created_at) VALUES (?, ?, ?)`, user.ID, user.Username, formatTime(now)); err != nil {
		t.Fatal(err)
	}
	return user
}

// noteV7Of returns a note at revision 1, as version 7 would keep it.
func noteV7Of(t *testing.T, user core.User, content string) core.Note {
	t.Helper()
	note, err := core.NewNote(user.ID, content, now)
	if err != nil {
		t.Fatal(err)
	}
	return note
}

// insertV7 writes a note with its revisions, numbered from 1, into a database
// of version 7.
func insertV7(t *testing.T, conn *sql.DB, note core.Note, revisions ...core.Revision) {
	t.Helper()
	if _, err := conn.Exec(`INSERT INTO notes (id, short_id, user_id, revision, tags, links, content, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, note.ID, note.ShortID, note.UserID, note.Revision, encodeTags(note.Tags),
		encodeTags(note.Links), note.Content, formatTime(note.UpdatedAt), optionalTime(note.DeletedAt)); err != nil {
		t.Fatal(err)
	}
	for i, r := range revisions {
		if r.CreatedAt.IsZero() {
			r.CreatedAt = now
		}
		if _, err := conn.Exec(`INSERT INTO revisions (note_id, revision, tags, content, reason, source, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, note.ID, i+1, encodeTags(core.FindTags(r.Content)), r.Content,
			nullable(r.Reason), nullable(r.Source), formatTime(r.CreatedAt)); err != nil {
			t.Fatal(err)
		}
	}
}

// historyV7 is a database of version 7 with several users, notes in the trash
// and revisions from every source.
type historyV7 struct {
	path      string
	conn      *sql.DB
	notes     []core.Note
	revisions map[uuid.UUID][]core.Revision
}

func makeHistoryV7(t *testing.T) historyV7 {
	t.Helper()
	path, conn := makeV7(t)
	h := historyV7{path: path, conn: conn, revisions: map[uuid.UUID][]core.Revision{}}
	text := "# \"Title\" <a & b> 🌍\x00\x01\t\r\n  #идея see [it](witt://notes/abc234)"
	at := func(minute int) time.Time { return now.Add(time.Duration(minute) * time.Minute) }
	for _, username := range []string{"local", "other"} {
		user := addUserV7(t, conn, username)
		for _, deleted := range []bool{false, true} {
			revisions := []core.Revision{
				{Content: "one", Reason: "first", Source: core.SourceCLI, CreatedAt: at(1)},
				{Content: "two #a", Source: core.SourceWeb, CreatedAt: at(2)},
				{Content: "three", Reason: "by ChatGPT", Source: core.SourceAPI, CreatedAt: at(3)},
				{Content: text, Reason: "<why> \"&\"", CreatedAt: at(4)},
			}
			note := noteV7Of(t, user, text)
			note.Revision, note.UpdatedAt = len(revisions), at(4)
			if deleted {
				note.DeletedAt = at(6)
			}
			if username == "other" && !deleted {
				// As one real note, which has another time than its last revision.
				note.UpdatedAt = at(60)
			}
			insertV7(t, conn, note, revisions...)
			h.notes = append(h.notes, note)
			h.revisions[note.ID] = revisions
		}
	}
	return h
}

func TestVersion7DatabaseMovesItsHistoryIntoTheLog(t *testing.T) {
	h := makeHistoryV7(t)
	d := open(t, h.path)

	for _, note := range h.notes {
		all, err := d.AllNotes(t.Context(), note.UserID)
		if err != nil || len(all) != 2 {
			t.Fatalf("notes = %v, %v, want 2", all, err)
		}
		var got core.Note
		for _, n := range all {
			if n.ID == note.ID {
				got = n
			}
		}
		last := h.revisions[note.ID][len(h.revisions[note.ID])-1]
		if !sameAsV7(got, note) || !got.UpdatedAt.Equal(last.CreatedAt) {
			t.Errorf("note = %+v, want %+v at the time of its last revision", got, note)
		}

		revisions, err := d.Revisions(t.Context(), note.UserID, note.ID)
		if err != nil || len(revisions) != len(h.revisions[note.ID]) {
			t.Fatalf("revisions = %+v, %v", revisions, err)
		}
		authors := map[string]core.Actor{
			core.SourceCLI: {Type: core.ActorUnknown},
			core.SourceWeb: {Type: core.ActorUser, ID: note.UserID.String()},
			core.SourceAPI: {Type: core.ActorAgent},
			"":             {Type: core.ActorUnknown},
		}
		for i, want := range h.revisions[note.ID] {
			r := revisions[len(revisions)-1-i]
			want.NoteID, want.Number, want.Actor = note.ID, i+1, authors[want.Source]
			if !reflect.DeepEqual(r, want) {
				t.Errorf("revision = %+v, want %+v", r, want)
			}
		}

		var actor, source, at string
		err = d.conn.QueryRow(`SELECT actor, source, created_at FROM events WHERE subject_id = ? AND kind = 'note.deleted' AND parent_id IS NULL`, note.ID).
			Scan(&actor, &source, &at)
		switch {
		case !note.Deleted() && !errors.Is(err, sql.ErrNoRows):
			t.Errorf("a live note has a deletion: %v", err)
		case note.Deleted() && (err != nil || source != core.SourceWeb || at != formatTime(note.DeletedAt) ||
			actor != `{"type":"user","id":"`+note.UserID.String()+`"}`):
			t.Errorf("deletion = %s from %q at %s, %v, want the person's from the web at %v", actor, source, at, err, note.DeletedAt)
		}
	}
	if events := count(t, d, "SELECT count(*) FROM events"); events != 4*4+2 {
		t.Errorf("events = %d, want one for each revision and deletion", events)
	}
	if tables := count(t, d, "SELECT count(*) FROM sqlite_schema WHERE name IN ('revisions', 'notes_v7')"); tables != 0 {
		t.Errorf("%d old tables are left", tables)
	}
	if columns := count(t, d, "SELECT count(*) FROM pragma_table_info('notes') WHERE name = 'slug'"); columns != 0 {
		t.Error("notes still have a slug")
	}

	copied, err := sql.Open("sqlite", h.path+".v7")
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	var version, revisions int
	err = errors.Join(copied.QueryRow("PRAGMA user_version").Scan(&version), copied.QueryRow("SELECT count(*) FROM revisions").Scan(&revisions))
	if err != nil || version != 7 || revisions != 4*4 {
		t.Errorf("the copy has version %d and %d revisions, %v, want 7 and all", version, revisions, err)
	}
}

func TestFailedMigrationToTheLogChangesNothing(t *testing.T) {
	for name, c := range map[string]struct {
		query, message string
	}{
		"a note that differs from its last revision": {`UPDATE notes SET content = 'other'`, "would change"},
		"a note without revisions":                   {`DELETE FROM revisions`, "no revisions"},
		"a revision without its note": {`INSERT INTO revisions (note_id, revision, tags, content, created_at)
			VALUES ('gone', 1, '[]', 'lost', '2026-12-16T10:15:30.000Z')`, "a row of revisions refers to a missing row of notes"},
		"a skipped number":           {`UPDATE revisions SET revision = 9 WHERE revision = 3`, "revision 4"},
		"text that is not UTF-8":     {`UPDATE revisions SET content = CAST(x'61ff62' AS TEXT) WHERE revision = 2`, "not UTF-8"},
		"a reason that is not UTF-8": {`UPDATE revisions SET reason = CAST(x'61ff62' AS TEXT) WHERE revision = 2`, "not UTF-8"},
		"a time that cannot be read": {`UPDATE revisions SET created_at = 'today' WHERE revision = 2`, "today"},
	} {
		t.Run(name, func(t *testing.T) {
			h := makeHistoryV7(t)
			execAll(t, h.conn, c.query)
			before := dump(t, h.conn)

			d, err := Open(t.Context(), h.path)
			if err == nil {
				d.Close()
				t.Fatal("the database is opened")
			}
			if !strings.Contains(err.Error(), c.message) {
				t.Errorf("error = %v, want one with %q", err, c.message)
			}
			if after := dump(t, h.conn); after != before {
				t.Errorf("database = %s, want %s", after, before)
			}
		})
	}
}

// An old version took for a tag what is none today, such as a year.
func TestMigrationTakesTagsAndLinksFromTheText(t *testing.T) {
	path, conn := makeV7(t)
	user := addUserV7(t, conn, "local")
	note := noteV7Of(t, user, "the plan for #2026")
	insertV7(t, conn, note, core.Revision{Content: note.Content})
	execAll(t, conn, `UPDATE notes SET tags = '["2026"]', links = '["abc234"]'`, `UPDATE revisions SET tags = '["2026"]'`)

	got, err := open(t, path).Note(t.Context(), user.ID, note.ShortID)
	if err != nil || got.Content != note.Content || got.Tags != nil || got.Links != nil {
		t.Errorf("note = %+v, %v, want the text %q without tags and links", got, err, note.Content)
	}
}

// An older witt took spaces such as U+00A0 alone for a text.
func TestMigrationKeepsATextOfOtherSpacesAlone(t *testing.T) {
	path, conn := makeV7(t)
	user := addUserV7(t, conn, "local")
	note := noteV7Of(t, user, "text")
	note.Revision, note.Content = 2, "\u00a0"
	insertV7(t, conn, note, core.Revision{Content: "text"}, core.Revision{Content: note.Content})

	got, err := open(t, path).Note(t.Context(), user.ID, note.ShortID)
	if err != nil || got.Revision != 2 || got.Content != note.Content {
		t.Errorf("note = %+v, %v, want %q at revision 2", got, err, note.Content)
	}
}

// The person needs the full id and the number to repair the text, as docs/cli.md says.
func TestMigrationNamesTheRevisionThatIsNotUTF8(t *testing.T) {
	path, conn := makeV7(t)
	user := addUserV7(t, conn, "local")
	note := noteV7Of(t, user, "two")
	note.Revision = 2
	insertV7(t, conn, note, core.Revision{Content: "one"}, core.Revision{Content: "two"})
	execAll(t, conn, `UPDATE revisions SET content = CAST(x'61ff62' AS TEXT) WHERE revision = 2`,
		`UPDATE notes SET content = CAST(x'61ff62' AS TEXT)`)

	d, err := Open(t.Context(), path)
	if err == nil {
		d.Close()
		t.Fatal("the database is opened")
	}
	if want := "note " + note.ShortID + " (" + note.ID.String() + "): revision 2: the text is not UTF-8"; !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want one with %q", err, want)
	}
}

// dump returns the version, the tables and the rows of a database of version 7.
func dump(t *testing.T, conn *sql.DB) string {
	t.Helper()
	var all []string
	for _, query := range []string{
		"SELECT CAST(user_version AS TEXT) FROM pragma_user_version",
		"SELECT coalesce(group_concat(sql, ';'), '') FROM sqlite_schema",
		"SELECT coalesce(group_concat(json_array(id, content, tags, updated_at, deleted_at), ';'), '') FROM notes",
		"SELECT coalesce(group_concat(hex(content) || hex(coalesce(reason, '')) || revision || created_at, ';'), '') FROM revisions",
	} {
		var text string
		if err := conn.QueryRow(query).Scan(&text); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		all = append(all, text)
	}
	return strings.Join(all, "\n")
}
