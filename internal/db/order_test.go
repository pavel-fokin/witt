package db

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// makeV8 makes a database of version 8, which has events without an order, with
// the installation's user and what fill adds.
func makeV8(t *testing.T, fill func(conn *sql.DB, user core.User)) (path string, conn *sql.DB, user core.User) {
	t.Helper()
	path, conn = makeV7(t)
	user = addUserV7(t, conn, "local")
	execAll(t, conn, `INSERT INTO installation (id, user_id) SELECT 1, id FROM users`,
		`INSERT INTO tokens (token_hash, user_id, created_at) SELECT x'01', id, '2026-12-16T10:15:30.000Z' FROM users`)
	fill(conn, user)
	d := &DB{store: store{q: conn}, conn: conn}
	change := func(s store) error { return s.moveToEvents(t.Context(), path) }
	if err := d.migrate(t.Context(), migration{from: 7, to: 8, change: change}); err != nil {
		t.Fatal(err)
	}
	return path, conn, user
}

// oneNote fills a database of version 7 with a note, deleted if it has a time.
func oneNote(t *testing.T, deletedAt time.Time) func(*sql.DB, core.User) {
	return func(conn *sql.DB, user core.User) {
		note := noteV7Of(t, user, "text")
		note.DeletedAt = deletedAt
		insertV7(t, conn, note, core.Revision{Content: "text"})
	}
}

// text returns the only text that a query selects.
func text(t *testing.T, d *DB, query string) (s string) {
	t.Helper()
	if err := d.conn.QueryRow(query).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// versionOf reads the version of a database file, without bringing it up to date.
func versionOf(t *testing.T, path string) (version int) {
	t.Helper()
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func TestMigrationToTheOrder(t *testing.T) {
	for name, c := range map[string]struct {
		fill func(*sql.DB, core.User)
		sync string
	}{
		"without notes":            {func(*sql.DB, core.User) {}, "new"},
		"with a note":              {oneNote(t, time.Time{}), "old"},
		"with a note in the trash": {oneNote(t, now), "old"},
	} {
		t.Run(name, func(t *testing.T) {
			path, conn, user := makeV8(t, c.fill)
			events := 0
			if err := conn.QueryRow("SELECT count(*) FROM events").Scan(&events); err != nil {
				t.Fatal(err)
			}

			d := open(t, path)
			if version := count(t, d, "PRAGMA user_version"); version != 13 {
				t.Errorf("version = %d, want 13", version)
			}
			if got := text(t, d, "SELECT sync || ' ' || resets FROM installation"); got != c.sync+" 0" {
				t.Errorf("sync and resets = %q, want %q", got, c.sync+" 0")
			}
			if got, _, err := d.UseToken(t.Context(), []byte{1}, now, ScopeAPI); err != nil || got.ID != user.ID {
				t.Errorf("the token's user = %v, %v, want the one of the API", got, err)
			}
			if n := count(t, d, "SELECT count(*) FROM events WHERE seq IS NULL AND receipt IS NULL"); n != events {
				t.Errorf("%d of %d events are without a number, want all", n, events)
			}
			if version := versionOf(t, path+".v8"); version != 8 {
				t.Errorf("the copy has version %d, want 8", version)
			}
		})
	}
}

func TestNewDatabaseIsNotSyncedYet(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "local")
	if err := d.SetInstallation(t.Context(), user.ID); err != nil {
		t.Fatal(err)
	}
	if got := text(t, d, "SELECT sync || ' ' || resets FROM installation"); got != "new 0" {
		t.Errorf("sync and resets = %q, want new and 0", got)
	}
}

func TestFailedMigrationToTheOrderChangesNothing(t *testing.T) {
	for name, prepare := range map[string]func(t *testing.T, path string, conn *sql.DB){
		// The index is made after the columns, which have to be undone.
		"halfway": func(t *testing.T, _ string, conn *sql.DB) { execAll(t, conn, "CREATE INDEX events_seq ON events (id)") },
		"without a copy": func(t *testing.T, path string, _ *sql.DB) {
			if err := os.MkdirAll(filepath.Join(path+".v8", "folder"), 0o755); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			path, conn, _ := makeV8(t, oneNote(t, time.Time{}))
			prepare(t, path, conn)
			schema := func() (s string) {
				if err := conn.QueryRow("SELECT group_concat(sql, ';') FROM sqlite_schema").Scan(&s); err != nil {
					t.Fatal(err)
				}
				return s
			}
			before := schema()
			if d, err := Open(t.Context(), path); err == nil {
				d.Close()
				t.Fatal("the database is opened")
			}
			if after := schema(); after != before || versionOf(t, path) != 8 {
				t.Errorf("version %d with %s, want 8 with %s", versionOf(t, path), after, before)
			}
		})
	}
}

func TestVersion7DatabaseGoesToTheOrderAtOnce(t *testing.T) {
	h := makeHistoryV7(t)
	execAll(t, h.conn, `INSERT INTO installation (id, user_id) SELECT 1, id FROM users WHERE username = 'local'`)
	d := open(t, h.path)
	if version := count(t, d, "PRAGMA user_version"); version != 13 {
		t.Errorf("version = %d, want 13", version)
	}
	if got := text(t, d, "SELECT sync FROM installation"); got != "old" {
		t.Errorf("sync = %q, want old", got)
	}
	if n := count(t, d, "SELECT count(*) FROM events WHERE seq IS NULL"); n != 4*4+2 {
		t.Errorf("%d events are without a number, want all", n)
	}
	for suffix, want := range map[string]int{".v7": 7, ".v8": 8, ".v9": 9} {
		if version := versionOf(t, h.path+suffix); version != want {
			t.Errorf("the copy %s has version %d, want %d", suffix, version, want)
		}
	}
}

// orderOf returns the user's events in the order of their numbers, each with
// its number and receipt.
func orderOf(t *testing.T, d *DB, user core.User) []core.Event {
	t.Helper()
	events, err := d.EventsAfter(t.Context(), user.ID, 0, 1000)
	if err != nil {
		t.Fatal(err)
	}
	receipts := map[string]bool{}
	for i, e := range events {
		if e.Seq != int64(i+1) || e.Receipt == "" || receipts[e.Receipt] {
			t.Errorf("event %d has number %d and receipt %q", i, e.Seq, e.Receipt)
		}
		receipts[e.Receipt] = true
	}
	return events
}

// numbered lists the numbers and receipts of all the events.
func numbered(t *testing.T, d *DB) string {
	t.Helper()
	return text(t, d, "SELECT coalesce(group_concat(id || ' ' || coalesce(seq, '-') || ' ' || coalesce(receipt, '-'), ';' ORDER BY id), '') FROM events")
}

// historyWithClocksSetBack records a note whose every event is by a clock an
// hour behind that of the one before, and returns the ids as they are recorded.
func historyWithClocksSetBack(t *testing.T, d *DB, user core.User) (ids []uuid.UUID) {
	t.Helper()
	back := func(event core.Event) core.Note {
		t.Helper()
		event.CreatedAt = now.Add(-time.Duration(len(ids)) * time.Hour)
		ids = append(ids, event.ID)
		return record(t, d, event)
	}
	note := back(creation(user.ID, core.NewShortID(), "one"))
	note = back(edit(t, note, "two"))
	note = back(edit(t, note, "three"))
	note = back(note.TrashEvent(core.NoteDeleted, someone, core.SourceWeb, now))
	note = back(note.TrashEvent(core.NoteRestored, someone, core.SourceWeb, now))
	back(note.ReadEvent(note.TextEventID, someone, core.SourceCLI, now))
	return ids
}

// inPlace fails unless a creation comes before all else about its note and each
// parent before its child.
func inPlace(t *testing.T, events []core.Event) {
	t.Helper()
	seen := map[uuid.UUID]bool{}
	created := map[uuid.UUID]bool{}
	for _, e := range events {
		if e.Kind == core.NoteCreated {
			created[e.SubjectID] = true
		}
		if !created[e.SubjectID] {
			t.Errorf("%s comes before the creation of its note", e.Kind)
		}
		if e.ParentID != uuid.Nil && !seen[e.ParentID] {
			t.Errorf("%s comes before its parent", e.Kind)
		}
		seen[e.ID] = true
	}
}

func TestEventsWithoutANumberGetOneInTheirPlace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d := open(t, path)
	one, two := addUser(t, d, "one"), addUser(t, d, "two")
	ids := historyWithClocksSetBack(t, d, one)
	others := historyWithClocksSetBack(t, d, two)
	if n := count(t, d, "SELECT count(*) FROM events WHERE seq IS NOT NULL OR receipt IS NOT NULL"); n != 0 {
		t.Fatalf("a witt that is not the hosted one numbers %d events", n)
	}

	if err := d.NumberEvents(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Two users have orders of their own, both from 1.
	for user, want := range map[core.User]int{one: len(ids), two: len(others)} {
		events := orderOf(t, d, user)
		if len(events) != want {
			t.Fatalf("%s has %d numbered events, want %d", user.Username, len(events), want)
		}
		inPlace(t, events)
	}

	// A second start changes nothing.
	before := numbered(t, d)
	d.Close()
	d = open(t, path)
	if err := d.NumberEvents(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := numbered(t, d); after != before {
		t.Errorf("after another start %s, want %s", after, before)
	}
}

// Without a creation or a parent in the way, the history keeps the order of its
// times.
func TestEventsOfTwoNotesAreNumberedByTime(t *testing.T) {
	d := open(t, filepath.Join(t.TempDir(), "test.db"))
	user := addUser(t, d, "one")
	later := creation(user.ID, "bbbbbb", "later")
	later.CreatedAt = now.Add(time.Hour)
	record(t, d, later)
	record(t, d, creation(user.ID, "aaaaaa", "earlier"))
	if err := d.NumberEvents(t.Context()); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range orderOf(t, d, user) {
		got = append(got, e.Payload.ShortID)
	}
	if want := []string{"aaaaaa", "bbbbbb"}; !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestHostedEventsAreNumberedAsTheyAreRecorded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d := open(t, path)
	user := addUser(t, d, "one")
	if err := d.NumberEvents(t.Context()); err != nil {
		t.Fatal(err)
	}
	note := addNote(t, d, user)
	if events := orderOf(t, d, user); len(events) != 1 {
		t.Fatalf("events = %v, want the creation with a number", events)
	}

	// The number is given in the transaction of the event, and goes with it.
	failure := errors.New("failure")
	_ = d.InTx(t.Context(), func(s core.Store) error {
		if _, err := s.Record(t.Context(), edit(t, note, "undone")); err != nil {
			t.Fatal(err)
		}
		events, err := s.EventsAfter(t.Context(), user.ID, 1, 10)
		if err != nil || len(events) != 1 || events[0].Seq != 2 {
			t.Errorf("in the transaction: %v, %v, want number 2", events, err)
		}
		return failure
	})
	if events := orderOf(t, d, user); len(events) != 1 {
		t.Errorf("events = %v after an undone edit, want one", events)
	}

	// What another process wrote past the hosted witt comes before what follows it.
	other := open(t, path)
	note = record(t, other, edit(t, note, "by a command"))
	if n := count(t, d, "SELECT count(*) FROM events WHERE seq IS NULL"); n != 1 {
		t.Fatalf("%d events without a number, want the one of the command", n)
	}
	record(t, d, edit(t, note, "by the server"))
	events := orderOf(t, d, user)
	if len(events) != 3 {
		t.Fatalf("events = %v, want 3", events)
	}
	inPlace(t, events)

	// A number is given once: the database refuses it again.
	if _, err := d.conn.Exec("UPDATE events SET seq = 1 WHERE seq = 2"); err == nil || !strings.Contains(err.Error(), "UNIQUE") {
		t.Errorf("error = %v, want one about the unique number", err)
	}
}

// makeV10 makes a database of version 10, where notes could be archived, with a note.
func makeV10(t *testing.T) (path string, conn *sql.DB, user core.User) {
	t.Helper()
	path, conn, user = makeV8(t, oneNote(t, time.Time{}))
	d := &DB{store: store{q: conn}, conn: conn}
	for _, m := range []migration{
		{from: 8, to: 9, change: func(s store) error { return s.addOrder(t.Context(), path) }},
		{from: 9, to: 10, change: func(s store) error { return s.addArchive(t.Context(), path) }},
	} {
		if err := d.migrate(t.Context(), m); err != nil {
			t.Fatal(err)
		}
	}
	return path, conn, user
}

func TestMigrationFromTheArchive(t *testing.T) {
	path, conn, user := makeV10(t)
	d := &DB{store: store{q: conn}, conn: conn}
	change := func(s store) error { return s.addTokenNames(t.Context(), path) }
	if err := d.migrate(t.Context(), migration{from: 10, to: 11, change: change}); err != nil {
		t.Fatal(err)
	}
	execAll(t, conn, `UPDATE notes SET archived_at = '2026-12-28T14:54:08.167Z', archive_event_id = '01a2bd24-ff27-7a52-89d1-985fa652f8bc'`,
		`INSERT INTO events (id, user_id, actor, kind, source, subject_type, subject_id, payload, created_at)
			SELECT archive_event_id, user_id, '{"type":"unknown"}', 'note.archived', 'web', 'note', id, '{}', archived_at FROM notes`)

	d = open(t, path)
	notes := allNotes(t, d, user.ID)
	if len(notes) != 1 || notes[0].Content != "text" {
		t.Fatalf("notes = %+v, want the one there was", notes)
	}
	// What was done stays in the log, and the note goes on.
	if n := count(t, d, "SELECT count(*) FROM events WHERE kind = 'note.archived'"); n != 1 {
		t.Errorf("%d events of the archive, want 1", n)
	}
	record(t, d, edit(t, notes[0], "more"))
	for suffix, want := range map[string]int{".v9": 9, ".v11": 11, ".v12": 12} {
		if version := versionOf(t, path+suffix); version != want {
			t.Errorf("the copy %s has version %d, want %d", suffix, version, want)
		}
	}
}

func TestMigrationToTokensWithNames(t *testing.T) {
	path, _, user := makeV10(t)

	// The token of the environment that makeV8 has made.
	d := open(t, path)
	if got, name, err := d.UseToken(t.Context(), []byte{1}, now, ScopeAPI); err != nil || got.ID != user.ID || name != "" {
		t.Errorf("token = %v, %q, %v, want that of the environment, of %v", got, name, err, user.ID)
	}
	if notes := allNotes(t, d, user.ID); len(notes) != 1 {
		t.Errorf("notes = %+v, want the one there was", notes)
	}
	if version := versionOf(t, path+".v10"); version != 10 {
		t.Errorf("the copy has version %d, want 10", version)
	}
}
