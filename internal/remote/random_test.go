package remote

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

var (
	seed = flag.Uint64("seed", 0, "seed of the first random run of two witts and a server, 0 for a new one")
	runs = flag.Int("runs", 20, "how many random runs, each with the next seed")
)

var errBroken = errors.New("the connection broke")

// Two witts and a server end with the same notes, history, trash, archive and views, whatever
// is done on each of them, and whatever becomes of the syncs in between: their
// requests and answers are lost or come late, they are stopped, two sync one
// database at once, and the server is put back from a copy.
func TestRandomWitts(t *testing.T) {
	first := *seed
	if first == 0 {
		first = uint64(time.Now().UnixNano())
	}
	t.Logf("run again with -seed=%d -runs=%d", first, *runs)
	for i := range *runs {
		ok := t.Run(fmt.Sprintf("seed %d", first+uint64(i)), func(t *testing.T) {
			newWorld(t, first+uint64(i)).run()
		})
		if !ok {
			t.Fatalf("run %d failed, run it again with -seed=%d -runs=1", i+1, first+uint64(i))
		}
	}
}

// world is one random run.
type world struct {
	t      *testing.T
	rng    *rand.Rand
	server *hosted
	witts  []*witt

	backups []string
	made    int // things made, to tell each from the others
	// What must be on the server at the end: the texts that a witt has had, the
	// names of its views among them, and
	// the reads made on one, each told by its time.
	texts map[string]bool
	reads map[time.Time]bool
}

func newWorld(t *testing.T, seed uint64) *world {
	return &world{
		t: t, rng: rand.New(rand.NewPCG(seed, 0)), server: newHosted(t),
		witts: []*witt{newWitt(t, core.SourceCLI), newWitt(t, core.SourceWeb)},
		texts: map[string]bool{}, reads: map[time.Time]bool{},
	}
}

func (w *world) oneIn(n int) bool { return w.rng.IntN(n) == 0 }

func (w *world) run() {
	for range 40 {
		switch n := w.rng.IntN(100); {
		case n < 50:
			w.change()
		case n < 90:
			w.sync(w.witts[w.rng.IntN(2)], 0)
		case n < 95:
			w.backups = append(w.backups, w.server.backup())
		default:
			w.putBack()
		}
		w.note()
	}

	// Syncs that nothing disturbs.
	for range 3 {
		for _, local := range w.witts {
			w.warned(local.sync(w.server))
		}
	}
	same(w.t, w.server.witt, w.witts...)
	w.check()
}

func (w *world) putBack() {
	if len(w.backups) > 0 {
		w.server.putBack(w.backups[w.rng.IntN(len(w.backups))])
	}
}

// note keeps what the witts have now, which must not be lost from here on.
func (w *world) note() {
	for _, local := range w.witts {
		for _, event := range local.events() {
			if event.Kind == core.NoteCreated || event.Kind == core.NoteEdited {
				w.texts[event.Payload.Content] = true
			}
			if event.Kind == core.ViewSaved {
				w.texts[event.Payload.Name] = true
			}
		}
	}
}

func (w *world) check() {
	w.t.Helper()
	texts, reads := map[string]bool{}, map[time.Time]bool{}
	for _, event := range w.server.events() {
		switch event.Kind {
		case core.NoteCreated, core.NoteEdited:
			texts[event.Payload.Content] = true
		case core.ViewSaved:
			texts[event.Payload.Name] = true
		case core.NoteRead:
			reads[event.CreatedAt] = true
		}
		if event.Actor.Type == core.ActorUser && event.Actor.ID != w.server.user().String() {
			w.t.Errorf("author = %+v, want the server's user", event.Actor)
		}
	}
	for text := range w.texts {
		if !texts[text] {
			w.t.Errorf("text %q is lost", text)
		}
	}
	for at := range w.reads {
		if !reads[at] {
			w.t.Errorf("the read at %v is lost", at)
		}
	}
}

// change does something on the server or on one of the witts.
func (w *world) change() {
	at := w.server.witt
	local := w.rng.IntN(3)
	if local < 2 {
		at = w.witts[local]
	}
	w.made++
	text := fmt.Sprintf("text %d", w.made)
	if w.oneIn(5) {
		w.changeView(at)
		return
	}

	// In an order that does not depend on random ids.
	notes := at.notes()
	slices.SortStableFunc(notes, func(x, y core.Note) int { return strings.Compare(x.Content, y.Content) })
	kind := w.rng.IntN(10)
	if len(notes) == 0 || kind < 2 {
		w.create(at, text)
		return
	}
	note := notes[w.rng.IntN(len(notes))]
	switch {
	case kind < 4 || note.Deleted() && kind < 7:
		if note.Deleted() {
			at.restore(note.ShortID)
		} else {
			at.delete(note.ShortID)
		}
	case note.Deleted():
	case w.oneIn(4):
		at.archive(note.ShortID, !note.Archived())
	case kind < 7 && !note.Archived():
		at.write(note.ShortID, text)
	case kind < 7:
		// Only the person changes it there.
		_, err := at.app.WithSource(core.SourceWeb).Write(w.t.Context(), note.ShortID, app.Base{}, text, "")
		at.must(err)
	default:
		events, err := at.db.NoteEvents(w.t.Context(), at.user(), note.ID)
		at.must(err)
		events = slices.DeleteFunc(events, func(e core.Event) bool { return e.Kind != core.NoteCreated && e.Kind != core.NoteEdited })
		when := time.Date(2026, 12, 16, 0, 0, 0, w.made*int(time.Millisecond), time.UTC)
		at.read(note.ShortID, events[w.rng.IntN(len(events))].ID, when)
		if local < 2 {
			w.reads[when] = true
		}
	}
	if local < 2 {
		w.note()
	}
}

// changeView saves a view, changes one or brings it back, or deletes one.
func (w *world) changeView(at *witt) {
	ctx, name, tags := w.t.Context(), fmt.Sprintf("view %d", w.made), []string{fmt.Sprintf("t%d", w.made)}
	views, err := at.db.SavedViews(ctx, at.user())
	at.must(err)
	slices.SortFunc(views, func(x, y core.SavedView) int { return strings.Compare(x.Name, y.Name) })
	if len(views) == 0 || w.oneIn(3) {
		_, err = at.app.SaveView(ctx, name, tags)
	} else if view := views[w.rng.IntN(len(views))]; w.oneIn(2) {
		_, err = at.app.ChangeView(ctx, view.ID, name, tags)
	} else {
		err = at.app.DeleteView(ctx, view.ID)
	}
	at.must(err)
}

// create makes a note, mostly with one of a few short ids, so that two have the
// same one.
func (w *world) create(at *witt, text string) {
	id := fmt.Sprintf("abc%03d", w.rng.IntN(8))
	err := at.createWithID(id, text)
	if errors.Is(err, core.ErrShortIDTaken) {
		at.create(text)
		return
	}
	at.must(err)
}

func (w *world) warned(warnings []string) {
	w.t.Helper()
	for _, warning := range warnings {
		if strings.Contains(warning, "does not take") {
			w.t.Errorf("warning: %s", warning)
		}
	}
}

// sync syncs a witt over a line on which things go wrong. The depth is how many
// syncs of it are under way.
func (w *world) sync(local *witt, depth int) {
	w.t.Helper()
	ctx, cancel := context.WithCancel(w.t.Context())
	defer cancel()
	l := &line{server: w.server}
	l.on = func(r *http.Request, pass func() *http.Response) (*http.Response, error) {
		w.meanwhile(local, depth)
		switch {
		case w.oneIn(20):
			return nil, errBroken
		case r.Method == http.MethodPost && w.oneIn(10):
			w.cutShort(l)
			pass()
			return nil, errBroken
		}
		answer := pass()
		if r.Method == http.MethodGet && answer.StatusCode == http.StatusOK {
			w.smaller(answer)
		}
		w.meanwhile(local, depth)
		switch {
		case w.oneIn(20):
			return nil, errBroken
		case w.oneIn(30):
			cancel() // the time is up once the answer is here
		}
		return answer, nil
	}
	warnings, err := Sync(ctx, local.app, l.client())
	if err != nil && !errors.Is(err, errBroken) && !errors.Is(err, context.Canceled) {
		w.t.Fatalf("sync: %v", err)
	}
	w.warned(warnings)
}

// meanwhile is what happens while a request or its answer is on the way.
func (w *world) meanwhile(local *witt, depth int) {
	switch {
	case w.oneIn(8):
		w.change()
	case depth < 2 && w.oneIn(10):
		w.sync(local, depth+1)
	case w.oneIn(40):
		w.putBack()
	}
}

// cutShort leaves the request with only the first of its events, as one that
// the server got part of.
func (w *world) cutShort(l *line) {
	var body map[string]any
	if err := json.Unmarshal([]byte(l.bodies[len(l.bodies)-1]), &body); err != nil {
		w.t.Fatal(err)
	}
	events := body["events"].([]any)
	body["events"] = events[:w.rng.IntN(len(events))]
	data, _ := json.Marshal(body)
	l.bodies[len(l.bodies)-1] = string(data)
}

// smaller cuts a page of events to a few, as the server does with more of them.
func (w *world) smaller(answer *http.Response) {
	var page Page
	if err := json.NewDecoder(answer.Body).Decode(&page); err != nil {
		w.t.Fatal(err)
	}
	if size := 1 + w.rng.IntN(4); len(page.Events) > size {
		page.Events, page.More = page.Events[:size], true
	}
	data, _ := json.Marshal(page)
	answer.Body = io.NopCloser(strings.NewReader(string(data)))
}
