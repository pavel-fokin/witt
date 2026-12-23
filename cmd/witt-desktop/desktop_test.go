//go:build darwin

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
	"github.com/pavel-fokin/witt/internal/local"
	"github.com/pavel-fokin/witt/internal/server"
	"github.com/pavel-fokin/witt/web"
)

func TestTarget(t *testing.T) {
	for _, c := range []struct {
		link, path string
		external   bool
	}{
		{"https://example.com/a?b#c", "", true},
		{"HTTP://example.com", "", true},
		{"mailto:a@example.com", "", true},
		{"wails://localhost/notes/7k3mx9/revisions", "/notes/7k3mx9/revisions", false},
		{"wails://example.com/notes", "", false},
		{"wails:https://example.com/", "", false},
		{"file:///etc/passwd", "", false},
		{"other-app://run", "", false},
		{"javascript:alert(1)", "", false},
		{"%", "", false},
	} {
		if path, external := target(c.link); path != c.path || external != c.external {
			t.Errorf("target(%q) = %q, %v", c.link, path, external)
		}
	}
}

func TestAfterWaitsForTheSave(t *testing.T) {
	var s saves
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	handler := s.track(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(started)
		<-release
	}), func() {})
	go func() {
		s.after(func() {
			go handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("PUT", "/", nil))
		})
		close(done)
	}()
	<-started
	select {
	case <-done:
		t.Fatal("did not wait for the save")
	default:
	}
	close(release)
	<-done
}

// That a note was read is not an edit: it starts no sync and holds no window.
func TestAReadIsNotASave(t *testing.T) {
	notes, _ := open(t)
	note, err := notes.Create(t.Context(), "read me", "")
	if err != nil {
		t.Fatal(err)
	}
	var s saves
	synced := 0
	handler := s.track(desktopServer(t, notes), func() { synced++ })
	for _, c := range []struct {
		method, path, body string
		status, saves      int
	}{
		{"GET", "/api/notes/" + note.ShortID + "/reads", "", 200, 0},
		{"POST", "/api/notes/" + note.ShortID + "/reads", `{"revision":1}`, 204, 0},
		{"DELETE", "/api/notes/" + note.ShortID, "", 204, 1},
		{"POST", "/api/trash/" + note.ShortID + "/restore", "", 200, 2},
	} {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		req.Host = "127.0.0.1"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if started, _, _ := s.state(); rec.Code != c.status || started != c.saves || synced != c.saves {
			t.Errorf("%s %s = %d %s, %d saves and %d syncs, want %d of each", c.method, c.path, rec.Code, rec.Body, started, synced, c.saves)
		}
	}
}

func TestAfterWithNothingToSave(t *testing.T) {
	var s saves
	begin := time.Now()
	s.after(func() {})
	if took := time.Since(begin); took >= saveEnd {
		t.Errorf("waited %v", took)
	}
}

func TestSyncer(t *testing.T) {
	ctx := context.Background()
	hosted, handler := hostedServer(t)
	srv := httptest.NewServer(handler)
	defer srv.Close()
	notes, home := open(t)
	s := newSyncer(notes, home)

	theirs, err := hosted.Create(ctx, "from the server", "")
	if err != nil {
		t.Fatal(err)
	}
	var reported []bool
	s.report = func(ok bool) { reported = append(reported, ok) }
	s.sync(ctx, syncTimeout) // there is no remote yet
	if _, err := notes.Read(ctx, theirs.ShortID); err == nil {
		t.Fatal("synced without a remote")
	}
	for _, url := range []string{"http://127.0.0.1:1", srv.URL} {
		if err := os.WriteFile(filepath.Join(home, "remote"), []byte("url = "+url+"\ntoken = "+syncToken+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		s.sync(ctx, syncTimeout)
	}
	if want := []bool{true, false, true}; !slices.Equal(reported, want) {
		t.Errorf("reported %v, want %v", reported, want)
	}
	if _, err := notes.Read(ctx, theirs.ShortID); err != nil {
		t.Error("the server's note did not arrive:", err)
	}

	mine, err := notes.Create(ctx, "from here", "")
	if err != nil {
		t.Fatal(err)
	}
	s.noteSaved()
	s.finish()
	if _, err := hosted.Read(ctx, mine.ShortID); err != nil {
		t.Error("the last note was not synced on quitting:", err)
	}
	if s.pending.Load() {
		t.Error("still pending after a sync")
	}
}

func TestFinishDuringASync(t *testing.T) {
	ctx := context.Background()
	hosted, handler := hostedServer(t)
	asked := make(chan struct{})
	var first atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if first.CompareAndSwap(false, true) {
			close(asked)
			<-r.Context().Done() // until finish stops this sync
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer srv.Close()
	notes, home := open(t)
	if err := os.WriteFile(filepath.Join(home, "remote"), []byte("url = "+srv.URL+"\ntoken = "+syncToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mine, err := notes.Create(ctx, "from here", "")
	if err != nil {
		t.Fatal(err)
	}
	s := newSyncer(notes, home)
	s.noteSaved()
	go s.run()
	<-asked
	s.finish()
	if _, err := hosted.Read(ctx, mine.ShortID); err != nil {
		t.Error("the note was not synced:", err)
	}
}

func open(t *testing.T) (*app.App, string) {
	t.Helper()
	home := t.TempDir()
	notes, store, err := local.Open(context.Background(), home, core.SourceWeb)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	return notes, home
}

const syncToken = "0123456789abcdef0123456789abcdef0123"

// hostedServer returns the notes of a hosted witt and its handler, which takes
// requests to any address for its own.
func hostedServer(t *testing.T) (*app.App, http.Handler) {
	t.Helper()
	notes, store, err := local.Open(t.Context(), t.TempDir(), core.SourceWeb)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	user, err := notes.User(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ReplaceTokens(t.Context(), user.ID, db.ScopeSync, db.HashToken(syncToken), time.Now()); err != nil {
		t.Fatal(err)
	}
	handler, err := server.New(notes, web.Dist, server.Config{Mode: server.Hosted, Host: "witt.example.com", Store: store})
	if err != nil {
		t.Fatal(err)
	}
	return notes, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "witt.example.com"
		handler.ServeHTTP(w, r)
	})
}

// desktopServer serves the notes as the desktop app does, without sign-in.
func desktopServer(t *testing.T, notes *app.App) http.Handler {
	t.Helper()
	handler, err := server.New(notes, web.Dist, server.Config{Mode: server.Desktop})
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func TestDesktopServerNeedsNoSignIn(t *testing.T) {
	notes, _ := open(t)
	handler := desktopServer(t, notes)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Host = "127.0.0.1"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	if rec := do("GET", "/api/user", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"local"`) || !strings.Contains(rec.Body.String(), `"signOut":false`) {
		t.Errorf("/api/user = %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/notes", `{"content":"# Made here"}`); rec.Code != 201 {
		t.Errorf("create = %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/notes", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Made here") {
		t.Errorf("list = %d %s", rec.Code, rec.Body)
	}
	for _, path := range []string{"/login", "/signup", "/logout"} {
		if rec := do("POST", path, "username=a&password=b"); rec.Code != 405 {
			t.Errorf("POST %s = %d, want it not to be a route", path, rec.Code)
		}
	}
}
