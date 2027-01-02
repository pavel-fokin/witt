package main

import (
	"bytes"
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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

// These tests run witt against a real hosted server in this process.

const syncToken = "0123456789abcdef0123456789abcdef0123"

// hosted starts the server and returns its notes and its address.
func hosted(t *testing.T) (*app.App, *httptest.Server) {
	t.Helper()
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "server.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	a, err := app.New(t.Context(), d, core.SourceWeb)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.ReplaceTokens(t.Context(), userOf(t, a).ID, db.ScopeSync, db.HashToken(syncToken), time.Now()); err != nil {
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
	return a, ts
}

// remoteFile writes $WITT_HOME/remote with the mode.
func (c *cli) remoteFile(url string, mode os.FileMode) {
	c.t.Helper()
	if err := os.MkdirAll(c.wittHome, 0o700); err != nil {
		c.t.Fatal(err)
	}
	path := filepath.Join(c.wittHome, "remote")
	if err := os.WriteFile(path, []byte("url = "+url+"\ntoken = "+syncToken+"\n"), mode); err != nil {
		c.t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		c.t.Fatal(err)
	}
}

// deadServer returns the address of a server that is not running.
func deadServer(t *testing.T) string {
	ts := httptest.NewServer(http.NotFoundHandler())
	ts.Close()
	return ts.URL
}

func TestSyncCreateReachesTheServer(t *testing.T) {
	server, ts := hosted(t)
	c := newCLI(t)
	c.remoteFile(ts.URL, 0o600)
	id := c.create("# Made here\n")
	note, err := server.Read(t.Context(), id)
	if err != nil || note.Content != "# Made here" {
		t.Fatalf("server note = %+v, %v", note, err)
	}
	equal(t, "source on the server", firstSource(t, server, id), core.SourceCLI)

	c.setenv("AI_AGENT", "claude-code_2-1-357_agent")
	c.witt("# Made by an agent\n", "write", id)
	revisions, err := server.History(t.Context(), id)
	if err != nil || len(revisions) != 2 {
		t.Fatalf("server history = %+v, %v", revisions, err)
	}
	equal(t, "author on the server", revisions[0].Actor, core.Actor{Type: core.ActorAgent, ID: "claude-code"})
}

func firstSource(t *testing.T, a *app.App, id string) string {
	t.Helper()
	revisions, err := a.History(t.Context(), id)
	if err != nil || len(revisions) == 0 {
		t.Fatalf("history = %v, %v", revisions, err)
	}
	return revisions[0].Source
}

func TestSyncReadSeesTheServer(t *testing.T) {
	server, ts := hosted(t)
	c := newCLI(t)
	c.remoteFile(ts.URL, 0o600)
	id := c.create("one\n")
	if _, err := server.Write(t.Context(), id, app.Base{Revision: 1}, "two", "web edit"); err != nil {
		t.Fatal(err)
	}
	contains(t, c.read(id), "two")
	contains(t, c.witt("", "history", id), "web edit")
}

func TestSyncSearchSeesTheServer(t *testing.T) {
	server, ts := hosted(t)
	c := newCLI(t)
	c.remoteFile(ts.URL, 0o600)
	n, err := server.Create(t.Context(), "from the server", "")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "ids", c.ids(), n.ShortID)
}

func TestSyncWriteReachesTheServer(t *testing.T) {
	server, ts := hosted(t)
	c := newCLI(t)
	c.remoteFile(ts.URL, 0o600)
	id := c.create("one\n")
	c.witt("two\n", "write", "-m", "later", id)
	note, err := server.Read(t.Context(), id)
	if err != nil || note.Content != "two" {
		t.Fatalf("server note = %+v, %v", note, err)
	}
	c.witt(`[{"op":"append","text":"three"}]`, "patch", "-m", "append", id)
	note, err = server.Read(t.Context(), id)
	if err != nil || note.Content != "two\nthree" || note.Revision != 3 {
		t.Fatalf("server note after patch = %+v, %v", note, err)
	}
}

func TestSyncExportAndImport(t *testing.T) {
	server, ts := hosted(t)
	c := newCLI(t)
	c.remoteFile(ts.URL, 0o600)
	n, err := server.Create(t.Context(), "from the server", "")
	if err != nil {
		t.Fatal(err)
	}
	path := c.export() // syncs first, so it has the note

	otherServer, otherTS := hosted(t)
	other := freshCLI(t)
	other.remoteFile(otherTS.URL, 0o600)
	other.witt("", "import", path)
	if _, err := otherServer.Read(t.Context(), n.ShortID); err != nil {
		t.Error(err)
	}
}

func TestSyncServerDown(t *testing.T) {
	c := newCLI(t)
	c.remoteFile(deadServer(t), 0o600)

	stdout, stderr, err := c.run("saved anyway\n", "create")
	if err != nil {
		t.Fatalf("create: %v: %s", err, stderr)
	}
	id := strings.TrimSpace(stdout)
	contains(t, stderr, "witt: warning: ")
	equal(t, "ids", c.ids(), id)

	stdout, stderr, err = c.run("", "search")
	if err != nil {
		t.Fatalf("search: %v: %s", err, stderr)
	}
	contains(t, stdout, id)
	contains(t, stderr, "witt: warning: ")
}

func TestSyncHangingServerEndsAtTheDeadline(t *testing.T) {
	release := make(chan struct{})
	hang := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(hang.Close)
	t.Cleanup(func() { close(release) })

	c := newCLI(t)
	c.setenv("WITT_TEST_SYNC_TIMEOUT", "300ms")
	c.remoteFile(hang.URL, 0o600)

	start := time.Now()
	stdout, stderr, err := c.run("text\n", "create")
	if err != nil {
		t.Fatalf("create: %v: %s", err, stderr)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("create took %v", took)
	}
	contains(t, stderr, "witt: warning: ")
	equal(t, "ids", c.ids(), strings.TrimSpace(stdout))
}

func TestSyncRefusesAWorldReadableFile(t *testing.T) {
	server, ts := hosted(t)
	c := newCLI(t)
	c.remoteFile(ts.URL, 0o644)
	id := c.create("text\n")
	_, stderr, err := c.run("", "read", id)
	if err != nil {
		t.Fatalf("read: %v: %s", err, stderr)
	}
	contains(t, stderr, "witt: warning: ")
	contains(t, stderr, "remote")
	if notes, _ := server.Search(t.Context(), "", nil); len(notes) != 0 {
		t.Errorf("the server has %d notes, want none", len(notes))
	}
}

func TestNoRemoteNoWarning(t *testing.T) {
	c := newCLI(t)
	for _, args := range [][]string{{"create"}, {"search"}, {"help"}} {
		_, stderr, err := c.run("text\n", args...)
		if err != nil {
			t.Fatalf("%v: %v: %s", args, err, stderr)
		}
		equal(t, "stderr", stderr, "")
	}
}

func TestHelpAndServeDoNotSync(t *testing.T) {
	c := newCLI(t)
	c.remoteFile(deadServer(t), 0o600)
	_, stderr, err := c.run("", "help")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "stderr", stderr, "")
	s := c.serve("--addr", "127.0.0.1:0")
	s.stop(t, os.Interrupt)
	equal(t, "serve stderr", s.stderr.String(), "")
}

func TestSyncWithANewerServerSaysToUpdate(t *testing.T) {
	server, ts := hosted(t)
	if _, err := server.Create(t.Context(), "from the server", ""); err != nil {
		t.Fatal(err)
	}
	newer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer, err := http.DefaultClient.Do(as(r, ts.URL))
		if err != nil {
			t.Error(err)
			return
		}
		defer answer.Body.Close()
		page, _ := io.ReadAll(answer.Body)
		w.WriteHeader(answer.StatusCode)
		w.Write(bytes.Replace(page, []byte(`"note.created"`), []byte(`"note.pinned"`), 1))
	}))
	t.Cleanup(newer.Close)
	c := newCLI(t)
	id := c.create("made here\n")
	c.remoteFile(newer.URL, 0o600)

	stdout, stderr, err := c.run("", "search")
	if err != nil {
		t.Fatalf("search: %v: %s", err, stderr)
	}
	contains(t, stdout, id)
	contains(t, stderr, "witt: warning: ")
	contains(t, stderr, "update witt")
}

// as returns the request to send to another address.
func as(r *http.Request, url string) *http.Request {
	out, _ := http.NewRequestWithContext(r.Context(), r.Method, url+r.URL.String(), r.Body)
	out.Header = r.Header.Clone()
	return out
}

func TestSyncLeavesAnOldDatabase(t *testing.T) {
	requests := 0
	counting := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	t.Cleanup(counting.Close)
	c := newCLI(t)
	c.create("from before\n")
	// As the migration marks a database that had notes.
	conn, err := sql.Open("sqlite", filepath.Join(c.wittHome, "witt.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(t.Context(), "UPDATE installation SET sync = 'old'"); err != nil {
		t.Fatal(err)
	}
	c.remoteFile(counting.URL, 0o600)

	id := strings.TrimSpace(c.witt("one more\n", "create"))
	stdout, stderr, err := c.run("", "read", id)
	if err != nil {
		t.Fatalf("read: %v: %s", err, stderr)
	}
	contains(t, stdout, "one more")
	contains(t, stderr, "docs/cli.md#a-database-from-before-the-exchange-of-events")
	equal(t, "requests", requests, 0)
}

func TestNoteThatAnotherPersonShares(t *testing.T) {
	a, ts := hosted(t)
	c := newCLI(t)
	c.remoteFile(ts.URL, 0o600)
	ctx := t.Context()
	password := "a password for the test"
	ben, err := a.SignUp(ctx, "ben", password, true) // whose token the command has
	if err != nil {
		t.Fatal(err)
	}
	user, err := a.SignUp(ctx, "anna", password, false)
	if err != nil {
		t.Fatal(err)
	}
	anna := a.ForUser(user)
	note, err := anna.Create(ctx, "Shopping", "by hand")
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := anna.Invite(ctx, note.ShortID, "ben")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.ForUser(ben).AcceptInvitation(ctx, invitation.ID); err != nil {
		t.Fatal(err)
	}

	equal(t, "note", c.witt("", "read", note.ShortID), "---\nid: "+note.ShortID+"\nshared_by: anna\n---\n\nShopping\n")
	// What read prints can be written back.
	c.witt(c.witt("", "read", note.ShortID)+"- bread\n", "write", note.ShortID, "-m", "more")
	got, err := anna.Read(ctx, note.ShortID)
	if err != nil || got.Content != "Shopping\n- bread" {
		t.Errorf("note of anna = %q, %v", got.Content, err)
	}
	lines := strings.Split(strings.TrimSpace(c.witt("", "history", note.ShortID)), "\n")
	if len(lines) != 2 || !strings.HasSuffix(lines[0], "\tmore") || !strings.HasSuffix(lines[1], "\tby hand\tanna") {
		t.Errorf("history = %q, want who made the first revision", lines)
	}
	contains(t, c.witt("", "search", "shopping"), note.ShortID)
}
