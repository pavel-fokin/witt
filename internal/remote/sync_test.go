package remote

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

func noWarnings(t *testing.T, warnings []string) {
	t.Helper()
	if len(warnings) != 0 {
		t.Errorf("warnings = %q, want none", warnings)
	}
}

func TestBothSidesGetWhatTheOtherHas(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	mine := local.create("one #work")
	agent := core.Actor{Type: core.ActorAgent, ID: "claude-code"}
	for _, content := range []string{"two", "three"} {
		_, err := local.app.WithActor(agent).Patch(t.Context(), mine, app.Base{}, []core.Edit{{Op: "replace", OldText: new(local.note(mine).Content), NewText: new(content)}}, "why "+content)
		local.must(err)
	}
	theirs := server.create("from ChatGPT")

	noWarnings(t, local.sync(server))
	same(t, server.witt, local)
	history, err := server.app.History(t.Context(), mine)
	server.must(err)
	if len(history) != 3 || history[0].Source != core.SourceCLI || history[0].Actor != agent || history[0].Reason != "why three" {
		t.Errorf("history on the server = %+v", history)
	}
	if got, err := local.app.History(t.Context(), theirs); err != nil || len(got) != 1 || got[0].Source != core.SourceAPI {
		t.Errorf("history here = %+v, %v", got, err)
	}

	// The trash goes both ways.
	local.delete(mine)
	server.delete(theirs)
	noWarnings(t, local.sync(server))
	same(t, server.witt, local)
	if !server.note(mine).Deleted() || !local.note(theirs).Deleted() {
		t.Error("a deletion has not reached the other side")
	}
	local.restore(theirs)
	server.restore(mine)
	noWarnings(t, local.sync(server))
	same(t, server.witt, local)
	if server.note(theirs).Deleted() || local.note(mine).Deleted() {
		t.Error("a restore has not reached the other side")
	}

	// With nothing new, a sync only asks.
	quiet := &line{server: server}
	warnings, err := Sync(t.Context(), local.app, quiet.client())
	if err != nil || len(warnings) != 0 || len(quiet.requests) != 1 {
		t.Errorf("sync with nothing new = %v, %q, %d requests", err, warnings, len(quiet.requests))
	}
}

func TestClocksDoNotMatter(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	id := local.create("text")
	local.sync(server)
	// Deleted here by a clock that runs an hour ahead, then restored there.
	local.must(local.app.Delete(t.Context(), id, time.Now().Add(time.Hour)))
	local.sync(server)
	server.restore(id)
	noWarnings(t, local.sync(server))
	same(t, server.witt, local)
	if local.note(id).Deleted() {
		t.Error("the deletion with the later time has won")
	}
}

// loseAnswer gives one request with the method to the server, and loses what it
// says.
func loseAnswer(method string) func(*http.Request, func() *http.Response) (*http.Response, error) {
	lost := false
	return func(r *http.Request, pass func() *http.Response) (*http.Response, error) {
		answer := pass()
		if r.Method == method && !lost {
			lost = true
			return nil, errors.New("the connection broke")
		}
		return answer, nil
	}
}

func TestEditAfterALostAnswer(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	id := local.create("one")
	local.sync(server)
	local.write(id, "two")
	warnings, err := Sync(t.Context(), local.app, (&line{server: server, on: loseAnswer("POST")}).client())
	if err == nil || !strings.Contains(err.Error(), "stopped before it was done") {
		t.Fatalf("sync = %q, %v, want it stopped", warnings, err)
	}
	local.write(id, "three")

	noWarnings(t, local.sync(server))
	same(t, server.witt, local)
	if got := server.contents(id); !slices.Equal(got, []string{"one", "two", "three"}) || len(server.notes()) != 1 {
		t.Errorf("contents = %q of %d notes, want each edit once", got, len(server.notes()))
	}
}

// A sync can run out of time after any request, and after the server has a
// request whose answer does not arrive.
func TestSyncStoppedAfterEachStep(t *testing.T) {
	for _, answered := range []bool{false, true} {
		for stop := 1; ; stop++ {
			server, local := newHosted(t), newWitt(t, core.SourceCLI)
			both := local.create("one")
			local.sync(server)
			local.write(both, "mine")
			server.write(both, "theirs")
			local.create("made here")
			server.create("made there")

			ctx, cancel := context.WithCancel(t.Context())
			l := &line{server: server}
			l.on = func(r *http.Request, pass func() *http.Response) (*http.Response, error) {
				answer := pass()
				if len(l.requests) == stop {
					cancel()
					if !answered {
						return nil, ctx.Err()
					}
				}
				return answer, nil
			}
			_, err := Sync(ctx, local.app, l.client())
			cancel()
			done := len(l.requests) < stop
			if err != nil && !errors.Is(err, context.Canceled) {
				t.Fatalf("stopped after request %d: %v", stop, err)
			}

			local.sync(server)
			local.sync(server)
			same(t, server.witt, local)
			if got := len(server.notes()); got != 4 {
				t.Fatalf("stopped after request %d, answered %v: %d notes, want 4 with one copy", stop, answered, got)
			}
			if done {
				break
			}
		}
	}
}

// rewritten changes the pages that the server gives.
func rewritten(change func(page string) string) func(*http.Request, func() *http.Response) (*http.Response, error) {
	return func(r *http.Request, pass func() *http.Response) (*http.Response, error) {
		answer := pass()
		if r.Method == http.MethodGet {
			data, err := io.ReadAll(answer.Body)
			if err != nil {
				return nil, err
			}
			answer.Body = io.NopCloser(strings.NewReader(change(string(data))))
		}
		return answer, nil
	}
}

func TestEventThatThisWittDoesNotKnow(t *testing.T) {
	// Each changes the second event of the page.
	for name, change := range map[string][2]string{
		"kind":  {`"kind":"note.created"`, `"kind":"note.pinned"`},
		"field": {`"kind":"note.created"`, `"kind":"note.created","color":"red"`},
	} {
		t.Run(name, func(t *testing.T) {
			server, local := newHosted(t), newWitt(t, core.SourceCLI)
			first := server.create("first")
			server.create("second")
			server.create("third")
			local.create("made here")

			l := &line{server: server, on: rewritten(func(page string) string {
				head, tail, _ := strings.Cut(page, change[0])
				return head + change[0] + strings.Replace(tail, change[0], change[1], 1)
			})}
			_, err := Sync(t.Context(), local.app, l.client())
			if !errors.Is(err, app.ErrNeedsUpdate) || !strings.Contains(err.Error(), "update witt") {
				t.Fatalf("sync: %v, want to update witt", err)
			}
			// What was before it is kept, and nothing is given.
			if got := len(local.notes()); got != 2 || local.note(first).Content != "first" {
				t.Errorf("%d notes here, want the one made here and the first of the server", got)
			}
			if len(l.posted()) != 0 || len(server.notes()) != 3 {
				t.Errorf("posted %v", l.posted())
			}

			noWarnings(t, local.sync(server))
			same(t, server.witt, local)
		})
	}
}

func TestExchangeInPages(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	for range 120 {
		local.create("made here")
		server.create("made there")
	}
	l := &line{server: server}
	warnings, err := Sync(t.Context(), local.app, l.client())
	if err != nil || len(warnings) != 0 {
		t.Fatalf("sync: %v, %q", err, warnings)
	}
	same(t, server.witt, local)
	if got := l.posted(); !slices.Equal(got, []int{100, 20}) {
		t.Errorf("posts of %v events, want 100 and 20", got)
	}

	// About 128 KB go in one request.
	big := strings.Repeat("x", 90_000)
	local.create(big)
	local.create(big)
	l = &line{server: server}
	warnings, err = Sync(t.Context(), local.app, l.client())
	if err != nil || len(warnings) != 0 {
		t.Fatalf("sync: %v, %q", err, warnings)
	}
	same(t, server.witt, local)
	if got := l.posted(); !slices.Equal(got, []int{1, 1}) {
		t.Errorf("posts of %v events, want one each", got)
	}
}

// onFirstPage calls fn when the server has answered the first request, before
// the answer arrives.
func onFirstPage(fn func()) func(*http.Request, func() *http.Response) (*http.Response, error) {
	first := true
	return func(_ *http.Request, pass func() *http.Response) (*http.Response, error) {
		answer := pass()
		if first {
			first = false
			fn()
		}
		return answer, nil
	}
}

func TestPageThatArrivesAfterAnotherSync(t *testing.T) {
	for name, c := range map[string]struct {
		between func(server *hosted, local *witt, older, newer string)
		notes   int // on both sides at the end
	}{
		"gone on": {func(server *hosted, local *witt, _, _ string) { local.sync(server) }, 3},
		// After the numbers are cleared twice the last event known is the one
		// that the page was asked for again. What the page holds is not on the
		// server any more, and must not come back from it.
		"cleared the numbers twice": {func(server *hosted, local *witt, older, newer string) {
			server.putBack(older)
			local.sync(server)
			server.putBack(newer)
			local.sync(server)
		}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			server, local := newHosted(t), newWitt(t, core.SourceCLI)
			server.create("first")
			local.sync(server)
			older := server.backup()
			server.create("second")
			local.sync(server)
			newer := server.backup()

			l := &line{server: server, on: onFirstPage(func() {
				c.between(server, local, older, newer)
			})}
			server.create("third")
			warnings, err := Sync(t.Context(), local.app, l.client())
			if err != nil || len(warnings) != 0 {
				t.Fatalf("sync: %v, %q", err, warnings)
			}
			local.sync(server)
			same(t, server.witt, local)
			if got := len(local.notes()); got != c.notes {
				t.Errorf("%d notes, want %d", got, c.notes)
			}
		})
	}
}

// conflictLine is what a conflict copy says of where it is from.
func conflictLine(id string) string {
	return "\n\nConflict copy of " + id + ", changed here and on the server. #conflict"
}

func TestTextChangedOnBothSides(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	id := local.create("one")
	local.sync(server)
	agent := core.Actor{Type: core.ActorAgent, ID: "claude-code"}
	_, err := local.app.WithActor(agent).Write(t.Context(), id, app.Base{}, "two here", "by an agent")
	local.must(err)
	_, err = local.app.WithSource(core.SourceWeb).Write(t.Context(), id, app.Base{}, "three here #mine", "by hand")
	local.must(err)
	mine := local.events()[1:]
	local.read(id, mine[1].ID, time.Now())
	server.write(id, "two there")

	warnings := local.sync(server)
	same(t, server.witt, local)
	if got := local.contents(id); !slices.Equal(got, []string{"one", "two there"}) {
		t.Errorf("the note = %q, want the server's text", got)
	}
	var copied core.Note
	for _, note := range local.notes() {
		if note.ShortID != id {
			copied = note
		}
	}
	if want := "note " + id + " was changed here and on the server: it now has the server's text, and yours is in note " + copied.ShortID; !slices.Equal(warnings, []string{want}) {
		t.Errorf("warnings = %q, want %q", warnings, want)
	}
	if !copied.HasTags([]string{"mine", "conflict"}) {
		t.Errorf("tags of the copy = %v", copied.Tags)
	}

	revisions, err := server.app.History(t.Context(), copied.ShortID)
	server.must(err)
	slices.Reverse(revisions)
	if len(revisions) != 3 {
		t.Fatalf("revisions of the copy = %+v, want 3", revisions)
	}
	for i, event := range mine {
		got := revisions[i]
		if got.Content != event.Payload.Content || got.Reason != event.Payload.Reason || got.Source != event.Source ||
			got.Actor != event.Actor || !got.CreatedAt.Equal(event.CreatedAt) {
			t.Errorf("revision %d of the copy = %+v, want it as made: %+v", i+1, got, event)
		}
	}
	last := revisions[2]
	if last.Content != "three here #mine"+conflictLine(id) || last.Reason != "sync: conflict with "+id ||
		last.Actor != (core.Actor{Type: core.ActorWitt}) || last.Source != core.SourceCLI {
		t.Errorf("the last revision of the copy = %+v", last)
	}
	for _, event := range server.events() {
		if event.ID == mine[0].ID || event.ID == mine[1].ID {
			t.Errorf("an event of the copy keeps its id: %+v", event)
		}
		// The read stays with the note that was read.
		if event.Kind == core.NoteRead && (event.SubjectID != local.note(id).ID || event.Payload.TextEventID != mine[1].ID) {
			t.Errorf("read = %+v", event)
		}
	}
	noWarnings(t, local.sync(server))
}

func TestTrashChangedOnBothSides(t *testing.T) {
	for name, c := range map[string]struct {
		here, there []bool // deletes and restores, true to delete
		deleted     bool
	}{
		"deleted on both":        {[]bool{true}, []bool{true}, true},
		"restored here":          {[]bool{true, false}, []bool{true}, true},
		"restored there":         {[]bool{true}, []bool{true, false}, false},
		"restored and once more": {[]bool{true, false, true}, []bool{true, false}, false},
	} {
		t.Run(name, func(t *testing.T) {
			server, local := newHosted(t), newWitt(t, core.SourceCLI)
			id := local.create("one")
			local.sync(server)
			change := func(w *witt, changes []bool) {
				for _, deletes := range changes {
					if deletes {
						w.delete(id)
					} else {
						w.restore(id)
					}
				}
			}
			change(local, c.here)
			change(server.witt, c.there)
			want := server.events()

			noWarnings(t, local.sync(server))
			same(t, server.witt, local)
			if len(server.events()) != len(want) || len(local.notes()) != 1 || local.note(id).Deleted() != c.deleted {
				t.Errorf("events = %+v, want the server's changes alone", local.events())
			}
		})
	}

	// Text and trash are apart: neither makes the other clash.
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	id := local.create("one")
	local.sync(server)
	local.write(id, "two")
	server.delete(id)
	noWarnings(t, local.sync(server))
	same(t, server.witt, local)
	if !local.note(id).Deleted() || local.note(id).Content != "two" || len(local.notes()) != 1 {
		t.Errorf("note = %+v, want it deleted with the text from here", local.note(id))
	}
}

// noteWithHistory makes a note with two texts, a read of each, in the trash.
func noteWithHistory(local *witt) string {
	id := local.create("one")
	first := local.note(id).TextEventID
	local.write(id, "two")
	local.read(id, first, time.Now())
	local.read(id, local.note(id).TextEventID, time.Now())
	local.delete(id)
	return id
}

// carried checks that the local note with the id has moved to another, as
// noteWithHistory made it, and that the warning names both.
func carried(t *testing.T, server *hosted, local *witt, id string, old []core.Event, warnings []string) {
	t.Helper()
	same(t, server.witt, local)
	if got := local.note(id).Content; got != "the server's" || len(local.notes()) != 2 {
		t.Fatalf("note %s = %q among %d notes, want the server's", id, got, len(local.notes()))
	}
	var moved core.Note
	for _, note := range local.notes() {
		if note.ShortID != id {
			moved = note
		}
	}
	want := "another note on the server has the id " + id + ", so your note " + id + " is now " + moved.ShortID + "; links to " + id + " lead to the server's note"
	if !slices.Equal(warnings, []string{want}) {
		t.Errorf("warnings = %q, want %q", warnings, want)
	}
	if got := server.contents(moved.ShortID); !slices.Equal(got, []string{"one", "two"}) || !moved.Deleted() {
		t.Errorf("moved note = %q, deleted %v, want both texts, in the trash", got, moved.Deleted())
	}
	var texts, read []uuid.UUID
	for _, event := range server.events() {
		if event.SubjectID != moved.ID {
			continue
		}
		if slices.ContainsFunc(old, func(o core.Event) bool { return o.ID == event.ID }) {
			t.Errorf("event keeps its id: %+v", event)
		}
		switch event.Kind {
		case core.NoteCreated, core.NoteEdited:
			texts = append(texts, event.ID)
		case core.NoteRead:
			read = append(read, event.Payload.TextEventID)
		}
	}
	if !slices.Equal(read, texts) {
		t.Errorf("reads of %v, want of the moved texts %v", read, texts)
	}
}

func TestTwoNotesWithOneShortID(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	id := noteWithHistory(local)
	old := local.events()
	server.must(server.createWithID(id, "the server's"))

	warnings := local.sync(server)
	carried(t, server, local, id, old, warnings)
	noWarnings(t, local.sync(server))
}

func TestShortIDTakenDuringTheSync(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	id := noteWithHistory(local)
	old := local.events()
	l := &line{server: server}
	l.on = func(r *http.Request, pass func() *http.Response) (*http.Response, error) {
		if r.Method == http.MethodPost {
			server.must(server.createWithID(id, "the server's"))
		}
		return pass(), nil
	}
	warnings, err := Sync(t.Context(), local.app, l.client())
	if err != nil {
		t.Fatalf("sync: %v, %q", err, warnings)
	}
	// The server takes nothing of the local note; the same sync, taking once
	// more, gives it another short id.
	if got := len(server.events()); got != 1 {
		t.Fatalf("the server has %d events, want its own alone", got)
	}

	noWarnings(t, local.sync(server))
	carried(t, server, local, id, old, warnings)
}

// The app and a command can sync one database at once.
func TestTwoSyncsMakeOneConflictNote(t *testing.T) {
	for range 5 {
		server, local := newHosted(t), newWitt(t, core.SourceCLI)
		id := local.create("one")
		local.sync(server)
		local.write(id, "mine")
		server.write(id, "theirs")
		other := openWitt(t, local.path, core.SourceWeb)

		var done sync.WaitGroup
		for _, w := range []*witt{local, other} {
			done.Go(func() {
				l := &line{server: server}
				if _, err := Sync(t.Context(), w.app, l.client()); err != nil {
					t.Error(err)
				}
			})
		}
		done.Wait()
		local.sync(server)
		same(t, server.witt, local)
		if got := len(local.notes()); got != 2 {
			t.Fatalf("%d notes, want the note and one copy", got)
		}
	}
}

func TestFirstSyncTakesTheUserOfTheServer(t *testing.T) {
	server := newHosted(t)
	server.create("there")

	empty := newWitt(t, core.SourceCLI)
	noWarnings(t, empty.sync(server))
	same(t, server.witt, empty)
	if empty.user() != server.user() {
		t.Errorf("user = %v, want %v", empty.user(), server.user())
	}

	// A database used without a remote, with the app and a session open.
	used := newWitt(t, core.SourceWeb)
	id := used.create("here")
	used.write(id, "here too")
	used.delete(id)
	old := used.user()
	now := time.Now()
	used.must(used.db.CreateSession(t.Context(), db.HashToken("session"), old, now, now.Add(time.Hour)))
	used.must(used.db.ReplaceTokens(t.Context(), old, db.ScopeAPI, db.HashToken(testToken), now))
	command := openWitt(t, used.path, core.SourceCLI)

	noWarnings(t, command.sync(server))
	// The App that was open goes on, on the notes of both sides.
	found, err := used.app.Search(t.Context(), "", nil, false)
	if err != nil || len(found) != 1 {
		t.Errorf("notes = %+v, %v, want the server's", found, err)
	}
	used.restore(id)
	used.write(id, "after the sync")
	noWarnings(t, command.sync(server))
	noWarnings(t, empty.sync(server))
	same(t, server.witt, empty, used)

	user, err := used.db.SessionUser(t.Context(), db.HashToken("session"), now)
	if err != nil || user.ID != server.user() {
		t.Errorf("user of the session = %v, %v, want %v", user.ID, err, server.user())
	}
	user, _, err = used.db.UseToken(t.Context(), db.HashToken(testToken), db.ScopeAPI, now)
	if err != nil || user.ID != server.user() {
		t.Errorf("user of the token = %v, %v, want %v", user.ID, err, server.user())
	}
	for _, event := range server.events() {
		if event.Actor.Type == core.ActorUser && event.Actor.ID != server.user().String() {
			t.Errorf("author = %+v, want the server's user", event.Actor)
		}
	}
}

func TestNeverToAnotherAccount(t *testing.T) {
	gotNothing := func(t *testing.T, other *hosted, l *line, warnings []string, err error) {
		t.Helper()
		if !errors.Is(err, app.ErrOtherAccount) || len(l.posted()) != 0 || len(other.events()) != 1 {
			t.Errorf("sync = %q, %v, posts %v, %d events there", warnings, err, l.posted(), len(other.events()))
		}
	}

	t.Run("remote changed", func(t *testing.T) {
		server, other, local := newHosted(t), newHosted(t), newWitt(t, core.SourceCLI)
		local.create("synced")
		local.sync(server)
		local.create("not yet")
		other.create("theirs")

		l := &line{server: other}
		warnings, err := Sync(t.Context(), local.app, l.client())
		gotNothing(t, other, l, warnings, err)
		if len(local.notes()) != 2 {
			t.Error("notes of the other account have come here")
		}
	})

	t.Run("remote changed after an interrupted recovery", func(t *testing.T) {
		server, other, local := newHosted(t), newHosted(t), newWitt(t, core.SourceCLI)
		local.create("first")
		local.sync(server)
		backup := server.backup()
		local.create("second")
		local.sync(server)
		server.putBack(backup)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		stopping := &line{server: server}
		stopping.on = func(_ *http.Request, pass func() *http.Response) (*http.Response, error) {
			if len(stopping.requests) > 1 {
				cancel()
				return nil, ctx.Err()
			}
			return pass(), nil
		}
		if _, err := Sync(ctx, local.app, stopping.client()); !errors.Is(err, context.Canceled) {
			t.Fatalf("sync: %v, want it stopped", err)
		}
		mark, err := local.app.Mark(t.Context())
		if err != nil || mark.Seq != 0 || mark.Resets != 1 {
			t.Fatalf("mark = %+v, %v, want the numbers cleared", mark, err)
		}
		other.create("theirs")

		l := &line{server: other}
		warnings, err := Sync(t.Context(), local.app, l.client())
		gotNothing(t, other, l, warnings, err)
	})

	// The server starts anew with another database and the same token.
	t.Run("account changed during a sync", func(t *testing.T) {
		server, other, local := newHosted(t), newHosted(t), newWitt(t, core.SourceCLI)
		local.create("one")
		on := func(r *http.Request, pass func() *http.Response) (*http.Response, error) {
			if r.Method == http.MethodPost {
				server.serve(other.witt)
			}
			return pass(), nil
		}
		l := &line{server: server, on: on}
		_, err := Sync(t.Context(), local.app, l.client())
		if err == nil || !strings.Contains(err.Error(), "403") || len(other.events()) != 0 {
			t.Errorf("sync: %v, %d events there, want them refused", err, len(other.events()))
		}
	})
}

func TestOldDatabaseSendsNothing(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	local.create("from before")
	// As the migration to version 9 marks a database with notes.
	conn, err := sql.Open("sqlite", local.path)
	local.must(err)
	defer conn.Close()
	_, err = conn.ExecContext(t.Context(), "UPDATE installation SET sync = 'old'")
	local.must(err)
	want := local.state()

	l := &line{server: server}
	_, err = Sync(t.Context(), local.app, l.client())
	if !errors.Is(err, app.ErrOldDatabase) || !regexp.MustCompile(`docs/cli\.md#a-database-from-before-the-exchange-of-events$`).MatchString(err.Error()) {
		t.Errorf("sync: %v, want to be told how to move the notes", err)
	}
	if len(l.requests) != 0 || local.state() != want {
		t.Errorf("%d requests", len(l.requests))
	}
}

// synced returns a server and a local witt that have the same note, a backup of
// the server from then, and changes made since that both have.
func synced(t *testing.T) (server *hosted, local *witt, backup string) {
	server, local = newHosted(t), newWitt(t, core.SourceCLI)
	id := local.create("yesterday")
	gone := local.create("to be deleted")
	local.sync(server)
	backup = server.backup()
	local.write(id, "today here")
	local.create("made today")
	server.create("made today there")
	server.delete(gone)
	local.sync(server)
	return server, local, backup
}

func TestServerPutBack(t *testing.T) {
	server, local, backup := synced(t)
	want := len(local.events()) + 1
	server.putBack(backup)
	server.create("made after it was put back")

	noWarnings(t, local.sync(server))
	same(t, server.witt, local)
	if got := len(server.events()); got != want {
		t.Errorf("%d events, want %d: all of before and the new one", got, want)
	}
}

func TestRecoveryStoppedHalfway(t *testing.T) {
	for stop := 1; ; stop++ {
		server, local, backup := synced(t)
		want := len(local.events()) + 1
		server.putBack(backup)
		server.create("made after it was put back")

		ctx, cancel := context.WithCancel(t.Context())
		l := &line{server: server}
		l.on = func(_ *http.Request, pass func() *http.Response) (*http.Response, error) {
			if len(l.requests) == stop {
				pass()
				cancel()
				return nil, ctx.Err()
			}
			return pass(), nil
		}
		_, err := Sync(ctx, local.app, l.client())
		cancel()
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("stopped at request %d: %v", stop, err)
		}
		noWarnings(t, local.sync(server))
		same(t, server.witt, local)
		if got := len(server.events()); got != want {
			t.Fatalf("stopped at request %d: %d events, want %d", stop, got, want)
		}
		if len(l.requests) < stop {
			break
		}
	}
}

// Another computer gives the events back first, under the numbers that they had
// and with other receipts.
func TestServerPutBackWithTwoComputers(t *testing.T) {
	server, a := newHosted(t), newWitt(t, core.SourceCLI)
	b := newWitt(t, core.SourceCLI)
	a.create("before")
	a.sync(server)
	b.sync(server)
	backup := server.backup()
	a.create("of a")
	a.sync(server)
	b.sync(server)
	b.create("of b")
	b.sync(server)
	a.sync(server)
	want := len(a.events()) + 1

	server.putBack(backup)
	server.create("new on the server")
	noWarnings(t, b.sync(server))
	noWarnings(t, a.sync(server))
	noWarnings(t, b.sync(server))
	same(t, server.witt, a, b)
	if got := len(server.events()); got != want {
		t.Errorf("%d events, want %d", got, want)
	}
}

func TestSyncWithAServerThatCannotBeReached(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	l := &line{server: server, on: func(*http.Request, func() *http.Response) (*http.Response, error) {
		return nil, errors.New("no route")
	}}
	_, err := Sync(t.Context(), local.app, l.client())
	if err == nil || !strings.HasPrefix(err.Error(), "sync with the server failed: ") {
		t.Errorf("sync: %v", err)
	}
}

func TestServerThatDoesNotTakeAChange(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	id := local.create("one")
	local.create("two")
	l := &line{server: server}
	l.on = func(r *http.Request, pass func() *http.Response) (*http.Response, error) {
		if r.Method != http.MethodPost {
			return pass(), nil
		}
		results := `{"results":[{"status":"invalid","error":"it is too long"},{"status":"accepted"}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(results))}, nil
	}
	warnings, err := Sync(t.Context(), local.app, l.client())
	want := "the server does not take a change of note " + id + ": it is too long"
	if err != nil || !slices.Equal(warnings, []string{want}) {
		t.Errorf("sync = %q, %v, want %q", warnings, err, want)
	}
}

// A server from before the views says that it does not know them.
func TestServerThatDoesNotTakeAView(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceWeb)
	_, err := local.app.SaveView(t.Context(), "Work", []string{"witt"})
	local.must(err)
	l := &line{server: server}
	l.on = func(r *http.Request, pass func() *http.Response) (*http.Response, error) {
		if r.Method != http.MethodPost {
			return pass(), nil
		}
		results := `{"results":[{"status":"invalid","error":"unknown kind"}]}`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(results))}, nil
	}
	warnings, err := Sync(t.Context(), local.app, l.client())
	if err != nil || !slices.Equal(warnings, []string{"the server does not take a change of a view: unknown kind"}) {
		t.Errorf("sync = %q, %v, want one warning", warnings, err)
	}
	// It takes the view once it knows them.
	noWarnings(t, local.sync(server))
	same(t, server.witt, local)
}

// The last change to reach the server wins, also over a deletion.
func TestViewChangedOnBothSides(t *testing.T) {
	server, first, second := newHosted(t), newWitt(t, core.SourceWeb), newWitt(t, core.SourceWeb)
	view, err := first.app.SaveView(t.Context(), "Work", []string{"witt", "idea"})
	first.must(err)
	first.sync(server)
	second.sync(server)

	first.must(first.app.DeleteView(t.Context(), view.ID))
	_, err = second.app.ChangeView(t.Context(), view.ID, "Ideas", view.Tags)
	second.must(err)
	for _, local := range []*witt{first, second, first} {
		noWarnings(t, local.sync(server))
	}
	same(t, server.witt, first, second)
	views, err := first.app.Views(t.Context())
	if err != nil || len(views) != 1 || views[0].Name != "Ideas" || !slices.Equal(views[0].Tags, view.Tags) {
		t.Errorf("views = %+v, %v, want the renamed one", views, err)
	}
}

// A sync that asks from the start has nothing to clear, so it does not ask again.
func TestServerThatRefusesTheStart(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	l := &line{server: server}
	l.on = func(*http.Request, func() *http.Response) (*http.Response, error) {
		if len(l.requests) > 1 {
			return nil, errors.New("asked again")
		}
		return &http.Response{StatusCode: 409, Body: io.NopCloser(strings.NewReader(`{"error":"no"}`))}, nil
	}
	if _, err := Sync(t.Context(), local.app, l.client()); !errors.Is(err, ErrPutBack) {
		t.Errorf("sync: %v, want %v", err, ErrPutBack)
	}
}

func TestArchiveChangedOnBothSides(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	id := local.create("one")
	local.sync(server)

	// Archive and trash are apart: neither makes the other clash.
	local.archive(id, true)
	server.delete(id)
	noWarnings(t, local.sync(server))
	same(t, server.witt, local)
	if note := local.note(id); !note.Archived() || !note.Deleted() {
		t.Errorf("note = %+v, want it archived and deleted", note)
	}
	server.restore(id)
	noWarnings(t, local.sync(server))

	// Of two changes of the archive the server's wins.
	local.archive(id, false)
	local.archive(id, true)
	server.archive(id, false)
	noWarnings(t, local.sync(server))
	same(t, server.witt, local)
	if note := local.note(id); note.Archived() || note.Deleted() {
		t.Errorf("note = %+v, want it as on the server, not archived", note)
	}
}

func TestEditOfANoteArchivedMeanwhile(t *testing.T) {
	for name, source := range map[string]string{"by an agent": core.SourceCLI, "by the person": core.SourceWeb} {
		t.Run(name, func(t *testing.T) {
			server, local := newHosted(t), newWitt(t, source)
			id := local.create("one")
			local.sync(server)
			server.archive(id, true)
			local.write(id, "two")

			warnings := local.sync(server)
			if source == core.SourceWeb {
				noWarnings(t, warnings)
			} else if len(warnings) != 1 || !strings.Contains(warnings[0], id) || !strings.Contains(warnings[0], "archived") {
				t.Errorf("warnings = %q, want one that names the archived note", warnings)
			}
			same(t, server.witt, local)
			if note := server.note(id); note.Content != "two" || !note.Archived() {
				t.Errorf("note = %+v, want the edit in it, archived", note)
			}
			noWarnings(t, local.sync(server))
		})
	}
}

func TestWarningOfAnArchivedNoteTellsHowItEnds(t *testing.T) {
	server, local := newHosted(t), newWitt(t, core.SourceCLI)
	id := local.create("one")
	local.sync(server)
	local.write(id, "two")
	server.archive(id, true)
	server.archive(id, false)
	noWarnings(t, local.sync(server))

	// Changes of the archive here, which the server's take the place of, do not hide it.
	local.archive(id, true)
	local.archive(id, false)
	local.write(id, "three")
	server.archive(id, true)
	if warnings := local.sync(server); len(warnings) != 1 || !strings.Contains(warnings[0], "archived note "+id) {
		t.Errorf("warnings = %q, want one of the archived note", warnings)
	}
	same(t, server.witt, local)
}
