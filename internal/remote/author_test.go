package remote

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/local"
)

var claudeCode = core.Actor{Type: core.ActorAgent, ID: "claude-code"}

func userActor(a *app.App) core.Actor {
	return core.Actor{Type: core.ActorUser, ID: a.User().ID.String()}
}

// authors returns the authors of the revisions of a note, the oldest first.
func authors(t *testing.T, a *app.App, id string) []core.Actor {
	t.Helper()
	var all []core.Actor
	for _, r := range notes(t, a)[id] {
		all = append(all, r.Actor)
	}
	return all
}

func TestSyncCarriesTheAuthor(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, nil)
	n := create(t, local.WithActor(claudeCode), "one", "two")
	syncTwice(t, local, srv, c)
	if got := authors(t, srv, n.ShortID); !slices.Equal(got, []core.Actor{claudeCode, claudeCode}) {
		t.Errorf("authors on the server = %+v", got)
	}

	// The person is, on each side, its own user.
	update(t, srv.WithSource(core.SourceWeb), n.ShortID, "three")
	syncTwice(t, local, srv, c)
	if got := authors(t, local, n.ShortID); !slices.Equal(got, []core.Actor{claudeCode, claudeCode, userActor(local)}) {
		t.Errorf("authors here = %+v", got)
	}
	update(t, local.WithSource(core.SourceWeb), n.ShortID, "four")
	syncTwice(t, local, srv, c)
	same(t, local, srv)
	want := []core.Actor{claudeCode, claudeCode, userActor(srv), userActor(srv)}
	if got := authors(t, srv, n.ShortID); !slices.Equal(got, want) {
		t.Errorf("authors on the server = %+v, want %+v", got, want)
	}
}

// withoutAuthors serves as a witt that does not know of authors: it does not
// give them and does not get them.
func withoutAuthors(h http.Handler) http.Handler {
	strip := func(revision any) { delete(revision.(map[string]any), "actor") }
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				panic(err)
			}
			for _, revision := range body["revisions"].([]any) {
				strip(revision)
			}
			data, _ := json.Marshal(body)
			r.Body = io.NopCloser(bytes.NewReader(data))
		}
		if !strings.HasSuffix(r.URL.Path, "/history") {
			h.ServeHTTP(w, r)
			return
		}
		answer := httptest.NewRecorder()
		h.ServeHTTP(answer, r)
		var revisions []any
		if err := json.Unmarshal(answer.Body.Bytes(), &revisions); err != nil {
			panic(err)
		}
		for _, revision := range revisions {
			strip(revision)
		}
		json.NewEncoder(w).Encode(revisions)
	})
}

func TestSyncWithoutAuthorsTakesThemFromTheSource(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, withoutAuthors)
	pushed := create(t, local.WithActor(claudeCode), "pushed")
	pulled := create(t, srv.WithSource(core.SourceWeb), "pulled")
	if w, err := Sync(t.Context(), local, c); err != nil || len(w) != 0 {
		t.Fatalf("warnings %q, err %v", w, err)
	}
	if got := authors(t, srv, pushed.ShortID); !slices.Equal(got, []core.Actor{{Type: core.ActorUnknown}}) {
		t.Errorf("author on the server = %+v", got)
	}
	// The person of an old revision is the one of the witt that gets it.
	if got := authors(t, local, pulled.ShortID); !slices.Equal(got, []core.Actor{userActor(local)}) {
		t.Errorf("author here = %+v", got)
	}
}

func TestSyncConflictKeepsEveryLocalEdit(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, nil)
	n := create(t, local, "1")
	syncTwice(t, local, srv, c)
	update(t, local.WithActor(claudeCode), n.ShortID, "local 2")
	update(t, local, n.ShortID, "local 3")
	update(t, local.WithSource(core.SourceWeb), n.ShortID, "local 4")
	update(t, srv, n.ShortID, "server 2")
	mine := notes(t, local)[n.ShortID][1:]

	if w := syncTwice(t, local, srv, c); len(w) != 1 {
		t.Fatalf("warnings %q", w)
	}
	same(t, local, srv)
	var copied []core.Revision
	for id, revisions := range notes(t, srv) {
		if id != n.ShortID {
			copied = revisions
		}
	}
	if len(copied) != 4 {
		t.Fatalf("copy = %+v, want the three local edits and the mark", copied)
	}
	for i, want := range mine {
		want.Number = i + 1
		if want.Actor.Type == core.ActorUser {
			want.Actor = userActor(srv)
		}
		if !reflect.DeepEqual(copied[i], want) {
			t.Errorf("revision %d of the copy = %+v, want %+v", i+1, copied[i], want)
		}
	}
	if mark := copied[3]; mark.Actor != (core.Actor{Type: core.ActorWitt}) || !strings.HasPrefix(mark.Content, "local 4\n\n") {
		t.Errorf("last revision of the copy = %+v, want witt's", mark)
	}
}

// The person must hear of a note that a broken log keeps from syncing.
func TestSyncWarnsOfABrokenLog(t *testing.T) {
	home := t.TempDir()
	a, d, err := local.Open(t.Context(), home, core.SourceCLI)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	srv, c := hosted(t, nil)
	n := create(t, a, "1")
	syncTwice(t, a, srv, c)
	update(t, a, n.ShortID, "local 2")
	update(t, srv, n.ShortID, "server 2")

	conn, err := sql.Open("sqlite", filepath.Join(home, "witt.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Exec(`UPDATE events SET parent_id = 'ffffffff-ffff-7fff-bfff-ffffffffffff' WHERE kind = 'note.created'`); err != nil {
		t.Fatal(err)
	}
	warnings, err := Sync(t.Context(), a, c)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "note "+n.ShortID+" was not synced") {
		t.Errorf("warnings = %q, %v, want one that the note was not synced", warnings, err)
	}
}

func TestSyncRecordsDeletionAndRestoreAsThePersons(t *testing.T) {
	home := t.TempDir()
	a, d, err := local.Open(t.Context(), home, core.SourceCLI)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	local := a.WithActor(claudeCode)
	srv, c := hosted(t, nil)
	n := create(t, local, "one")
	syncTwice(t, local, srv, c)
	if err := srv.Delete(t.Context(), n.ShortID, time.Now()); err != nil {
		t.Fatal(err)
	}
	syncTwice(t, local, srv, c)
	if _, err := srv.Restore(t.Context(), n.ShortID); err != nil {
		t.Fatal(err)
	}
	syncTwice(t, local, srv, c)

	conn, err := sql.Open("sqlite", filepath.Join(home, "witt.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var got string
	err = conn.QueryRow(`SELECT group_concat(kind || ' ' || source || ' ' || actor, ';' ORDER BY rowid)
		FROM events WHERE kind IN ('note.deleted', 'note.restored')`).Scan(&got)
	person := `{"type":"user","id":"` + local.User().ID.String() + `"}`
	if want := "note.deleted web " + person + ";note.restored web " + person; err != nil || got != want {
		t.Errorf("events = %q, %v, want %q", got, err, want)
	}
}
