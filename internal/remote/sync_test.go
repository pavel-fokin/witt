package remote

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
	"github.com/pavel-fokin/witt/internal/server"
)

// openApp returns an App on a new store.
func openApp(t *testing.T, source string) *app.App {
	t.Helper()
	a, _ := openStore(t, source)
	return a
}

// openStore returns an App and the store it is on.
func openStore(t *testing.T, source string) (*app.App, *db.DB) {
	t.Helper()
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	a, err := app.New(t.Context(), d, source)
	if err != nil {
		t.Fatal(err)
	}
	return a, d
}

// hosted serves the real handler as a hosted witt. Its App makes revisions
// with source api, as the ChatGPT adapter does. Each request goes through
// wrap first, if it is not nil.
func hosted(t *testing.T, wrap func(http.Handler) http.Handler) (*app.App, *Client) {
	t.Helper()
	a, d := openStore(t, core.SourceAPI)
	if err := d.ReplaceTokens(t.Context(), a.User().ID, db.HashToken(testToken), time.Now()); err != nil {
		t.Fatal(err)
	}
	h, err := server.New(a, fstest.MapFS{"index.html": {Data: []byte("x")}}, server.Config{Mode: server.Hosted, Host: "witt.example.com", Store: d})
	if err != nil {
		t.Fatal(err)
	}
	if wrap != nil {
		h = wrap(h)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "witt.example.com"
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	return a, NewClient(Remote{ts.URL, testToken}, nil)
}

// notes returns every note of an App with its revisions, oldest first,
// without the store's own ids.
func notes(t *testing.T, a *app.App) map[string][]core.Revision {
	t.Helper()
	list, err := a.Search(t.Context(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	all := map[string][]core.Revision{}
	for _, n := range list {
		revisions, err := a.History(t.Context(), n.ShortID)
		if err != nil {
			t.Fatal(err)
		}
		slices.Reverse(revisions)
		for i := range revisions {
			revisions[i].NoteID = [16]byte{}
		}
		all[n.ShortID] = revisions
	}
	return all
}

// syncTwice runs Sync, wants no error, and returns its warnings. A second sync
// must then change nothing and warn about the same.
func syncTwice(t *testing.T, local *app.App, server *app.App, c *Client) []string {
	t.Helper()
	warnings, err := Sync(t.Context(), local, c)
	if err != nil {
		t.Fatalf("sync: %v (warnings %q)", err, warnings)
	}
	beforeLocal, beforeServer := notes(t, local), notes(t, server)
	again, err := Sync(t.Context(), local, c)
	if err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if !reflect.DeepEqual(notes(t, local), beforeLocal) || !reflect.DeepEqual(notes(t, server), beforeServer) {
		t.Fatal("a second sync changed the notes")
	}
	if len(again) != len(slices.DeleteFunc(slices.Clone(warnings), func(w string) bool {
		return strings.Contains(w, "changed here and on the server")
	})) {
		t.Fatalf("second sync warned %q after %q", again, warnings)
	}
	return warnings
}

// same fails if the two do not have the same notes. The person has another id
// in each.
func same(t *testing.T, local, server *app.App) {
	t.Helper()
	l, s := notes(t, local), notes(t, server)
	for _, all := range []map[string][]core.Revision{l, s} {
		for _, revisions := range all {
			for i := range revisions {
				if revisions[i].Actor.Type == core.ActorUser {
					revisions[i].Actor.ID = ""
				}
			}
		}
	}
	if !reflect.DeepEqual(l, s) {
		t.Fatalf("local %+v\nserver %+v", l, s)
	}
}

func create(t *testing.T, a *app.App, contents ...string) core.Note {
	t.Helper()
	n, err := a.Create(t.Context(), contents[0], "start")
	if err != nil {
		t.Fatal(err)
	}
	return update(t, a, n.ShortID, contents[1:]...)
}

func update(t *testing.T, a *app.App, id string, contents ...string) core.Note {
	t.Helper()
	n, err := a.Read(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	for i, content := range contents {
		if n, err = a.Write(t.Context(), id, app.Base{Revision: n.Revision}, content, "edit "+string(rune('a'+i))); err != nil {
			t.Fatal(err)
		}
	}
	return n
}

func TestSyncMergesDifferentNotes(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, nil)
	a1 := create(t, local, "a1")
	b2 := create(t, local, "b2")
	x7 := create(t, srv, "x7")
	if w := syncTwice(t, local, srv, c); len(w) != 0 {
		t.Fatalf("warnings %q", w)
	}
	same(t, local, srv)
	if got := notes(t, local); len(got) != 3 || got[a1.ShortID] == nil || got[b2.ShortID] == nil || got[x7.ShortID] == nil {
		t.Fatalf("notes %v", got)
	}
}

func TestSyncPushKeepsHistory(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, nil)
	n := create(t, local, "one", "two", "three")
	syncTwice(t, local, srv, c)
	same(t, local, srv)
	history := notes(t, srv)[n.ShortID]
	if len(history) != 3 || history[2].Source != core.SourceCLI || history[2].Reason != "edit b" ||
		history[0].Reason != "start" || history[2].CreatedAt.IsZero() {
		t.Fatalf("history %+v", history)
	}
}

func TestSyncPullsServerNote(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, nil)
	n := create(t, srv, "from chatgpt #idea", "changed")
	syncTwice(t, local, srv, c)
	same(t, local, srv)
	got, err := local.Read(t.Context(), n.ShortID)
	if err != nil || got.Revision != 2 || got.Content != "changed" {
		t.Fatalf("note %+v, %v", got, err)
	}
	if history := notes(t, local)[n.ShortID]; history[0].Source != core.SourceAPI || !slices.Contains(core.FindTags(history[0].Content), "idea") {
		t.Fatalf("history %+v", history)
	}
}

func TestSyncLocalAhead(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, nil)
	n := create(t, local, "1", "2", "3")
	syncTwice(t, local, srv, c)
	update(t, local, n.ShortID, "4", "5")
	if w := syncTwice(t, local, srv, c); len(w) != 0 {
		t.Fatalf("warnings %q", w)
	}
	same(t, local, srv)
}

func TestSyncServerAhead(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, nil)
	n := create(t, local, "1", "2")
	syncTwice(t, local, srv, c)
	update(t, srv, n.ShortID, "3", "4")
	if w := syncTwice(t, local, srv, c); len(w) != 0 {
		t.Fatalf("warnings %q", w)
	}
	same(t, local, srv)
}

func TestSyncEditedOnBothSides(t *testing.T) {
	for name, tt := range map[string]struct{ local, server []string }{
		"same revision":       {[]string{"local 4"}, []string{"server 4"}},
		"local further ahead": {[]string{"local 4", "local 5"}, []string{"server 4"}},
		"server further":      {[]string{"local 4"}, []string{"server 4", "server 5"}},
	} {
		t.Run(name, func(t *testing.T) {
			local := openApp(t, core.SourceCLI)
			srv, c := hosted(t, nil)
			n := create(t, local, "1", "2", "3")
			syncTwice(t, local, srv, c)
			update(t, local, n.ShortID, tt.local...)
			update(t, srv, n.ShortID, tt.server...)
			serverHistory := notes(t, srv)[n.ShortID]

			w := syncTwice(t, local, srv, c)
			same(t, local, srv)
			if got := notes(t, local)[n.ShortID]; !reflect.DeepEqual(got, serverHistory) {
				t.Fatalf("local history %+v, want the server's", got)
			}
			all := notes(t, local)
			if len(all) != 2 {
				t.Fatalf("notes %v", all)
			}
			var copyID string
			for id := range all {
				if id != n.ShortID {
					copyID = id
				}
			}
			copied, _ := local.Read(t.Context(), copyID)
			if !strings.HasPrefix(copied.Content, tt.local[len(tt.local)-1]) ||
				!strings.Contains(copied.Content, n.ShortID) || !copied.HasTags([]string{"conflict"}) {
				t.Fatalf("copy %+v", copied)
			}
			if len(w) != 1 || !strings.Contains(w[0], n.ShortID) || !strings.Contains(w[0], copyID) {
				t.Fatalf("warnings %q", w)
			}
		})
	}
}

// The app and the CLI may sync the same notes at once.
func TestSyncsAtOnceMakeOneConflictCopy(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	// Both syncs have read both sides before either resolves the conflict.
	var read sync.WaitGroup
	read.Add(2)
	srv, c := hosted(t, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h.ServeHTTP(w, r)
			if strings.HasSuffix(r.URL.Path, "/history") {
				read.Done()
				read.Wait()
			}
		})
	})
	n := create(t, local, "1")
	syncTwice(t, local, srv, c)
	update(t, local, n.ShortID, "local 2")
	update(t, srv, n.ShortID, "server 2")

	var syncs sync.WaitGroup
	for range 2 {
		syncs.Go(func() {
			if _, err := Sync(t.Context(), local, c); err != nil {
				t.Error(err)
			}
		})
	}
	syncs.Wait()
	syncTwice(t, local, srv, c)
	same(t, local, srv)
	if all := notes(t, local); len(all) != 2 {
		t.Errorf("notes %v, want the note and one copy", all)
	}
}

func TestSyncSkipsIDCollision(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, nil)
	n := create(t, local, "mine", "mine 2")
	at := time.Now().UTC().Truncate(time.Millisecond)
	if _, err := srv.Append(t.Context(), n.ShortID, 0, []core.Revision{{Number: 1, Content: "theirs", CreatedAt: at}}); err != nil {
		t.Fatal(err)
	}
	beforeLocal, beforeServer := notes(t, local), notes(t, srv)
	w := syncTwice(t, local, srv, c)
	if !reflect.DeepEqual(notes(t, local), beforeLocal) || !reflect.DeepEqual(notes(t, srv), beforeServer) {
		t.Fatal("a note changed")
	}
	if len(w) != 1 || !strings.Contains(w[0], n.ShortID) || !strings.Contains(w[0], "different note") {
		t.Fatalf("warnings %q", w)
	}
}

func TestSyncSkipsNoteThatMoved(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				http.Error(w, `{"error":"moved"}`, http.StatusConflict)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	create(t, local, "new")
	w, err := Sync(t.Context(), local, c)
	if err != nil || len(w) != 0 || len(notes(t, srv)) != 0 {
		t.Fatalf("warnings %q, err %v", w, err)
	}
}

func TestSyncWarnsAboutAFailedNote(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/history") {
				http.Error(w, `{"error":"broken"}`, http.StatusInternalServerError)
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	bad := create(t, srv, "on the server")
	good := create(t, local, "here")
	w, err := Sync(t.Context(), local, c)
	if err != nil || len(w) != 1 || !strings.Contains(w[0], bad.ShortID) {
		t.Fatalf("warnings %q, err %v", w, err)
	}
	if _, err := srv.Read(t.Context(), good.ShortID); err != nil {
		t.Fatalf("the other note was not pushed: %v", err)
	}
}

func TestSyncServerUnreachable(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	ts := httptest.NewServer(http.NotFoundHandler())
	ts.Close()
	if _, err := Sync(t.Context(), local, NewClient(Remote{ts.URL, testToken}, nil)); err == nil {
		t.Fatal("no error")
	}
}

func TestSyncStopsAtDeadline(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	var hang atomic.Value // the id whose push hangs
	srv, c := hosted(t, func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if id, _ := hang.Load().(string); id != "" && strings.Contains(r.URL.Path, id) {
				// The server notices the client is gone only once the body is read.
				io.Copy(io.Discard, r.Body)
				select {
				case <-r.Context().Done():
				case <-time.After(5 * time.Second):
				}
				return
			}
			h.ServeHTTP(w, r)
		})
	})
	oldest := create(t, local, "oldest")
	time.Sleep(2 * time.Millisecond)
	middle := create(t, local, "middle")
	time.Sleep(2 * time.Millisecond)
	newest := create(t, local, "newest")
	hang.Store(middle.ShortID)

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := Sync(ctx, local, c)
	if err == nil || time.Since(start) > time.Second {
		t.Fatalf("err %v after %v", err, time.Since(start))
	}
	got := notes(t, srv)
	if got[newest.ShortID] == nil || got[middle.ShortID] != nil || got[oldest.ShortID] != nil {
		t.Fatalf("server notes %v", got)
	}

	hang.Store("")
	syncTwice(t, local, srv, c)
	same(t, local, srv)
}

// deletedIDs returns the ids of the notes an App has in the trash.
func deletedIDs(t *testing.T, a *app.App) []string {
	t.Helper()
	all, err := a.SearchAll(t.Context(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, n := range all {
		if n.Deleted() {
			ids = append(ids, n.ShortID)
		}
	}
	return ids
}

func TestSyncCarriesDeletionAndRestoreFromTheServer(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, nil)
	n := create(t, local, "Проверка sync", "second")
	syncTwice(t, local, srv, c)

	if err := srv.Delete(t.Context(), n.ShortID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if w := syncTwice(t, local, srv, c); len(w) != 0 {
		t.Fatalf("warnings %q", w)
	}
	if _, err := local.Read(t.Context(), n.ShortID); !isKind(err, core.NotFound) {
		t.Errorf("local read after the deletion = %v, want not found", err)
	}
	if found, _ := local.Search(t.Context(), "", nil); len(found) != 0 {
		t.Errorf("local search = %v, want nothing", found)
	}
	// Still deleted on the server, not created again, with its history.
	if got := deletedIDs(t, srv); !slices.Equal(got, []string{n.ShortID}) {
		t.Errorf("deleted on the server = %v", got)
	}
	if got := deletedIDs(t, local); !slices.Equal(got, []string{n.ShortID}) {
		t.Errorf("deleted locally = %v", got)
	}

	if _, err := srv.Restore(t.Context(), n.ShortID); err != nil {
		t.Fatal(err)
	}
	syncTwice(t, local, srv, c)
	same(t, local, srv)
	if got, err := local.Read(t.Context(), n.ShortID); err != nil || got.Content != "second" {
		t.Errorf("local read after the restore = %+v, %v", got, err)
	}
}

func TestSyncDoesNotPullOrPushDeletedNotes(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, nil)
	onServer := create(t, srv, "deleted on the server")
	if err := srv.Delete(t.Context(), onServer.ShortID, time.Now()); err != nil {
		t.Fatal(err)
	}
	onlyLocal := create(t, local, "deleted here")
	if err := local.Delete(t.Context(), onlyLocal.ShortID, time.Now()); err != nil {
		t.Fatal(err)
	}
	syncTwice(t, local, srv, c)

	if got := deletedIDs(t, local); !slices.Equal(got, []string{onlyLocal.ShortID}) {
		t.Errorf("local trash = %v, want only the note deleted here", got)
	}
	if got := deletedIDs(t, srv); !slices.Equal(got, []string{onServer.ShortID}) {
		t.Errorf("server trash = %v, want only its own", got)
	}
	if _, err := srv.Read(t.Context(), onlyLocal.ShortID); !isKind(err, core.NotFound) {
		t.Errorf("a locally deleted note reached the server: %v", err)
	}
}

func TestSyncKeepsALocalEditThatTheDeletionOvertook(t *testing.T) {
	local := openApp(t, core.SourceCLI)
	srv, c := hosted(t, nil)
	n := create(t, local, "one", "two")
	syncTwice(t, local, srv, c)

	update(t, local, n.ShortID, "three, local")
	if err := srv.Delete(t.Context(), n.ShortID, time.Now()); err != nil {
		t.Fatal(err)
	}
	syncTwice(t, local, srv, c)
	if h := notes(t, srv)[n.ShortID]; len(h) != 0 {
		t.Fatalf("server history %+v, want the deleted note out of the list", h)
	}
	// The local revision is kept, not pushed, until the note is restored.
	if _, err := srv.Restore(t.Context(), n.ShortID); err != nil {
		t.Fatal(err)
	}
	if h := notes(t, srv)[n.ShortID]; len(h) != 2 {
		t.Fatalf("server history %+v, want 2 revisions while the local one waits", h)
	}

	syncTwice(t, local, srv, c)
	same(t, local, srv)
	if h := notes(t, srv)[n.ShortID]; len(h) != 3 || h[2].Content != "three, local" {
		t.Fatalf("server history %+v, want the local revision pushed", h)
	}
}
