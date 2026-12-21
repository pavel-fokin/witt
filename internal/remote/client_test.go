package remote

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
	"github.com/pavel-fokin/witt/internal/server"
)

const testToken = "0123456789abcdef0123456789abcdef0123"

// realServer serves the real handler as a hosted witt with an API token.
func realServer(t *testing.T) (*app.App, *Client) {
	t.Helper()
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	a, err := app.New(t.Context(), d, core.SourceWeb)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.ReplaceTokens(t.Context(), a.User().ID, db.HashToken(testToken), time.Now()); err != nil {
		t.Fatal(err)
	}
	h, err := server.New(a, fstest.MapFS{"index.html": {Data: []byte("x")}}, server.Config{Mode: server.Hosted, Host: "witt.example.com", Store: d})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = "witt.example.com"
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(ts.Close)
	return a, NewClient(Remote{ts.URL + "/", testToken}, nil)
}

func TestNotesAndHistory(t *testing.T) {
	a, c := realServer(t)
	n, err := a.Create(t.Context(), "first #one", "start")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Update(t.Context(), n.ShortID, app.Base{Revision: 1}, "second", "edit"); err != nil {
		t.Fatal(err)
	}
	notes, err := c.Notes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("second"))
	if len(notes) != 1 || notes[0].ID != n.ShortID || notes[0].Revision != 2 ||
		notes[0].Hash != hex.EncodeToString(sum[:]) || notes[0].UpdatedAt.IsZero() {
		t.Fatalf("notes = %+v", notes)
	}
	history, err := c.History(t.Context(), n.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].Number != 1 || history[0].Content != "first #one" ||
		history[0].Reason != "start" || history[0].Source != core.SourceWeb ||
		history[1].Number != 2 || history[1].Content != "second" || history[1].CreatedAt.IsZero() {
		t.Fatalf("history = %+v", history)
	}
	if _, err := c.History(t.Context(), "zzzzzz"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("unknown note: %v", err)
	}
}

func TestWrongToken(t *testing.T) {
	_, c := realServer(t)
	c.token = "wrong"
	if _, err := c.Notes(t.Context()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
}

func stub(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return NewClient(Remote{ts.URL, "tok"}, nil)
}

func TestAppend(t *testing.T) {
	at := time.Date(2026, 12, 16, 10, 15, 30, 123e6, time.UTC)
	var got struct {
		After     int
		Revisions []map[string]any
	}
	c := stub(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/notes/abc234/revisions" ||
			r.Header.Get("Authorization") != "Bearer tok" ||
			r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Origin") != "" {
			t.Errorf("request %s %s %v", r.Method, r.URL.Path, r.Header)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{}`))
	})
	revs := []core.Revision{{Number: 4, Content: "x", Reason: "why", Source: "cli", CreatedAt: at}}
	if err := c.Append(t.Context(), "abc234", 3, revs); err != nil {
		t.Fatal(err)
	}
	r := got.Revisions[0]
	if got.After != 3 || len(got.Revisions) != 1 || r["number"] != 4.0 || r["content"] != "x" ||
		r["reason"] != "why" || r["source"] != "cli" || r["createdAt"] != "2026-12-16T10:15:30.123Z" {
		t.Fatalf("body = %+v", got)
	}
	if _, ok := r["tags"]; ok {
		t.Fatal("tags were sent")
	}
}

func TestErrors(t *testing.T) {
	c := stub(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/revisions") {
			w.WriteHeader(http.StatusConflict)
			w.Write([]byte(`{"error":"note moved"}`))
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error":"bad id"}`))
	})
	err := c.Append(t.Context(), "abc234", 1, nil)
	if !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "note moved") || !strings.Contains(err.Error(), "409") {
		t.Fatalf("conflict err = %v", err)
	}
	_, err = c.History(t.Context(), "x")
	if err == nil || errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "400: bad id") {
		t.Fatalf("err = %v", err)
	}
}

func TestCancel(t *testing.T) {
	release := make(chan struct{})
	c := stub(t, func(w http.ResponseWriter, r *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Notes(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}
