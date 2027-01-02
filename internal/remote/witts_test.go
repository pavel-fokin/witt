package remote

// Witts to test the exchange of events with: local ones, and a hosted one that
// they reach through its real HTTP handler.

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
	"github.com/pavel-fokin/witt/internal/server"
)

const testToken = "0123456789abcdef0123456789abcdef0123"

// witt is a witt with a database of its own.
type witt struct {
	t    testing.TB
	path string
	db   *db.DB
	app  *app.App
	// token is for the sync of an account that is not the server's installation.
	token string
}

func newWitt(t testing.TB, source string) *witt {
	t.Helper()
	return openWitt(t, filepath.Join(t.TempDir(), "test.db"), source)
}

// openWitt opens a database, which another witt may have open too.
func openWitt(t testing.TB, path, source string) *witt {
	t.Helper()
	d, err := db.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	a, err := app.New(t.Context(), d, source)
	if err != nil {
		t.Fatal(err)
	}
	return &witt{t: t, path: path, db: d, app: a}
}

func (w *witt) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *witt) user() uuid.UUID {
	w.t.Helper()
	user, err := w.app.User(w.t.Context())
	w.must(err)
	return user.ID
}

func (w *witt) create(content string) string {
	w.t.Helper()
	note, err := w.app.Create(w.t.Context(), content, "made")
	w.must(err)
	return note.ShortID
}

func (w *witt) write(id, content string) {
	w.t.Helper()
	_, err := w.app.Write(w.t.Context(), id, app.Base{}, content, "why "+content)
	w.must(err)
}

func (w *witt) delete(id string) {
	w.t.Helper()
	w.must(w.app.WithSource(core.SourceWeb).Delete(w.t.Context(), id, time.Now()))
}

func (w *witt) restore(id string) {
	w.t.Helper()
	_, err := w.app.WithSource(core.SourceWeb).Restore(w.t.Context(), id)
	w.must(err)
}

// note returns a note, deleted or not.
func (w *witt) note(id string) core.Note {
	w.t.Helper()
	for _, note := range w.notes() {
		if note.ShortID == id {
			return note
		}
	}
	w.t.Fatalf("no note %s", id)
	return core.Note{}
}

// createWithID makes a note with a short id, which another may have.
func (w *witt) createWithID(id, content string) error {
	note := core.EmptyNote(w.user(), id)
	_, err := w.db.Record(w.t.Context(), note.TextEvent(core.Revision{
		Number: 1, Content: content, Source: core.SourceCLI, Actor: core.Actor{Type: core.ActorUnknown},
		CreatedAt: time.Now().UTC().Truncate(time.Millisecond),
	}))
	return err
}

// read records that an agent read a text of a note, at a time.
func (w *witt) read(id string, textEventID uuid.UUID, at time.Time) {
	w.t.Helper()
	agent := core.Actor{Type: core.ActorAgent, ID: "codex"}
	_, err := w.db.Record(w.t.Context(), w.note(id).ReadEvent(textEventID, agent, core.SourceCLI, at.UTC().Truncate(time.Millisecond)))
	w.must(err)
}

// notes returns all the notes, those in the trash too, by their id.
func (w *witt) notes() []core.Note {
	w.t.Helper()
	live, err := w.db.Notes(w.t.Context(), w.user())
	w.must(err)
	gone, err := w.db.DeletedNotes(w.t.Context(), w.user(), time.Time{})
	w.must(err)
	all := append(live, gone...)
	slices.SortFunc(all, func(x, y core.Note) int { return strings.Compare(x.ID.String(), y.ID.String()) })
	return all
}

// events returns all the events, the numbered ones first, in their order.
func (w *witt) events() []core.Event {
	w.t.Helper()
	all, err := w.db.EventsAfter(w.t.Context(), w.user(), 0, 1<<30)
	w.must(err)
	rest, err := w.db.Unnumbered(w.t.Context(), w.user())
	w.must(err)
	return append(all, rest...)
}

// contents returns the texts that the note has had, the oldest first.
func (w *witt) contents(id string) []string {
	w.t.Helper()
	revisions, err := w.db.Revisions(w.t.Context(), w.user(), w.note(id).ID)
	w.must(err)
	var all []string
	for _, r := range slices.Backward(revisions) {
		all = append(all, r.Content)
	}
	return all
}

// state is the events, the notes and the views, to compare one witt with another.
func (w *witt) state() string {
	w.t.Helper()
	events := w.events()
	slices.SortFunc(events, func(x, y core.Event) int { return strings.Compare(x.ID.String(), y.ID.String()) })
	var out strings.Builder
	for _, event := range events {
		fmt.Fprintf(&out, "%+v\n", event)
	}
	for _, note := range w.notes() {
		fmt.Fprintf(&out, "%+v\n", note)
	}
	views, err := w.db.SavedViews(w.t.Context(), w.user())
	w.must(err)
	for _, view := range views {
		fmt.Fprintf(&out, "%+v\n", view)
	}
	return out.String()
}

// sameAsBuilt fails if the notes are not the ones that the events give.
func (w *witt) sameAsBuilt() error {
	w.t.Helper()
	built := map[uuid.UUID]core.Note{}
	for _, event := range w.events() {
		if event.SubjectType == core.SubjectView {
			continue
		}
		note, err := core.Apply(built[event.SubjectID], event)
		if err != nil {
			return err
		}
		built[event.SubjectID] = note
	}
	notes := w.notes()
	if len(built) != len(notes) {
		return fmt.Errorf("the events give %d notes, there are %d", len(built), len(notes))
	}
	for _, note := range notes {
		if fmt.Sprintf("%+v", built[note.ID]) != fmt.Sprintf("%+v", note) {
			return fmt.Errorf("built %+v, stored %+v", built[note.ID], note)
		}
	}
	return nil
}

// same fails if any of the witts does not have what the first has.
func same(t *testing.T, first *witt, others ...*witt) {
	t.Helper()
	want := first.state()
	for _, other := range others {
		if got := other.state(); got != want {
			t.Fatalf("the witts differ:\n%s\nand\n%s", want, got)
		}
		other.must(other.sameAsBuilt())
	}
	first.must(first.sameAsBuilt())
}

// hosted is the hosted witt. Its App makes changes with the source api, as the
// ChatGPT adapter does.
type hosted struct {
	*witt
	mu      sync.Mutex
	handler http.Handler
}

func newHosted(t testing.TB) *hosted {
	t.Helper()
	h := &hosted{}
	h.serve(newWitt(t, core.SourceAPI))
	h.must(h.db.ReplaceTokens(t.Context(), h.user(), db.ScopeSync, db.HashToken(testToken), time.Now()))
	return h
}

func (h *hosted) serve(w *witt) {
	w.t.Helper()
	handler, err := server.New(w.app, fstest.MapFS{"index.html": {Data: []byte("x")}},
		server.Config{Mode: server.Hosted, Host: "witt.example.com", Store: w.db})
	w.must(err)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.witt, h.handler = w, handler
}

func (h *hosted) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	handler := h.handler
	h.mu.Unlock()
	r.Host = "witt.example.com"
	handler.ServeHTTP(w, r)
}

// backup copies the database of the server, for putBack.
func (h *hosted) backup() string {
	h.t.Helper()
	path := filepath.Join(h.t.TempDir(), "backup.db")
	conn, err := sql.Open("sqlite", h.path)
	h.must(err)
	defer conn.Close()
	_, err = conn.ExecContext(h.t.Context(), "VACUUM INTO ?", path)
	h.must(err)
	return path
}

// putBack serves the server's database as it was at a backup.
func (h *hosted) putBack(backup string) {
	h.t.Helper()
	data, err := os.ReadFile(backup)
	h.must(err)
	path := filepath.Join(h.t.TempDir(), "test.db")
	h.must(os.WriteFile(path, data, 0o600))
	h.serve(openWitt(h.t, path, core.SourceAPI))
}

// line is the way of a witt to the server, straight into its handler.
type line struct {
	server *hosted
	// on, if set, stands between: pass gives the request to the server.
	on       func(r *http.Request, pass func() *http.Response) (*http.Response, error)
	requests []*http.Request
	bodies   []string // of the requests
	token    string   // testToken if it is ""
}

func (l *line) RoundTrip(r *http.Request) (*http.Response, error) {
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	var body []byte
	if r.Body != nil {
		body, _ = io.ReadAll(r.Body)
	}
	l.requests, l.bodies = append(l.requests, r), append(l.bodies, string(body))
	at := len(l.bodies) - 1
	pass := func() *http.Response {
		// The server goes on with what it has got, whatever becomes of the client.
		passed := r.Clone(context.WithoutCancel(r.Context()))
		// What on has left of the body.
		passed.Body = io.NopCloser(strings.NewReader(l.bodies[at]))
		answer := httptest.NewRecorder()
		l.server.ServeHTTP(answer, passed)
		return answer.Result()
	}
	if l.on != nil {
		return l.on(r, pass)
	}
	return pass(), nil
}

func (l *line) client() *Client {
	return NewClient(Remote{"http://witt.example.com", cmp.Or(l.token, testToken)}, &http.Client{Transport: l})
}

// posted returns how many events each POST of the line has given.
func (l *line) posted() (all []int) {
	for i, r := range l.requests {
		if r.Method != http.MethodPost {
			continue
		}
		var body struct{ Events []json.RawMessage }
		if json.Unmarshal([]byte(l.bodies[i]), &body) == nil {
			all = append(all, len(body.Events))
		}
	}
	return all
}

// sync runs a sync of the witt over a new line, and wants no error.
func (w *witt) sync(server *hosted) []string {
	w.t.Helper()
	l := &line{server: server, token: w.token}
	warnings, err := Sync(w.t.Context(), w.app, l.client())
	if err != nil {
		w.t.Fatalf("sync: %v (warnings %q)", err, warnings)
	}
	return warnings
}
