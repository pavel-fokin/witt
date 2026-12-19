package app

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

// What the use cases do for a person is tested in cmd/witt. Here are the cases
// that can't be reached from there.

// brokenStore is a store that fails when told to.
type brokenStore struct {
	core.Store
	createNote     func(core.Note) error
	createRevision func() error
}

func (s *brokenStore) InTx(ctx context.Context, fn func(core.Store) error) error {
	return s.Store.InTx(ctx, func(tx core.Store) error {
		return fn(&brokenStore{tx, s.createNote, s.createRevision})
	})
}

func (s *brokenStore) CreateNote(ctx context.Context, note core.Note) error {
	if s.createNote != nil {
		if err := s.createNote(note); err != nil {
			return err
		}
	}
	return s.Store.CreateNote(ctx, note)
}

func (s *brokenStore) CreateRevision(ctx context.Context, revision core.Revision) error {
	if s.createRevision != nil {
		if err := s.createRevision(); err != nil {
			return err
		}
	}
	return s.Store.CreateRevision(ctx, revision)
}

func newApp(t *testing.T) (*App, *brokenStore) {
	t.Helper()
	d, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	store := &brokenStore{Store: d}
	a, err := New(t.Context(), store, core.SourceCLI)
	if err != nil {
		t.Fatal(err)
	}
	return a, store
}

func TestCreateTriesAnotherIDWhenTaken(t *testing.T) {
	a, store := newApp(t)
	var tried []string
	store.createNote = func(note core.Note) error {
		tried = append(tried, note.ShortID)
		if len(tried) < 3 {
			return core.ErrShortIDTaken
		}
		return nil
	}
	note, err := a.Create(t.Context(), "text", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tried) != 3 || tried[0] == tried[1] || note.ShortID != tried[2] {
		t.Errorf("tried %q and returned %q", tried, note.ShortID)
	}
	if _, err := a.Read(t.Context(), note.ShortID); err != nil {
		t.Error(err)
	}
}

// A note must not change without a revision that tells so.
func TestNothingChangesWithoutRevision(t *testing.T) {
	a, store := newApp(t)
	note, err := a.Create(t.Context(), "text", "")
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("failure")
	store.createRevision = func() error { return failure }

	if _, err := a.Create(t.Context(), "new", ""); !errors.Is(err, failure) {
		t.Errorf("create: %v, want %v", err, failure)
	}
	if _, err := a.Update(t.Context(), note.ShortID, Base{}, "new", ""); !errors.Is(err, failure) {
		t.Errorf("update: %v, want %v", err, failure)
	}
	notes, err := a.Search(t.Context(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].Revision != 1 || notes[0].Content != "text" || !reflect.DeepEqual(notes[0].UpdatedAt, note.UpdatedAt) {
		t.Errorf("notes = %v, want only %v", notes, note)
	}
}

func TestUpdateChecksTheRevisionItStartedFrom(t *testing.T) {
	a, _ := newApp(t)
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Update(t.Context(), note.ShortID, Base{Revision: 1}, "two", ""); err != nil {
		t.Fatal(err)
	}
	_, err = a.Update(t.Context(), note.ShortID, Base{Revision: 1}, "three", "")
	if e, ok := errors.AsType[core.Error](err); !ok || e.Kind != core.Conflict || e.Message != "the note was changed meanwhile: it is at revision 2, the edit started from 1" {
		t.Errorf("stale update: %v, want a conflict", err)
	}
	got, err := a.Update(t.Context(), note.ShortID, Base{}, "three", "") // an empty base does not check
	if err != nil || got.Revision != 3 || got.Content != "three" {
		t.Errorf("update = %+v, %v, want revision 3", got, err)
	}
}

func TestUpdateChecksTheTextItStartedFrom(t *testing.T) {
	a, _ := newApp(t)
	note, theirs := conflicted(t, a)
	mine := Base{note.Revision, core.ContentHash(note.Content)}
	if _, err := a.ResolveConflict(t.Context(), note.ShortID, 1, theirs); err != nil {
		t.Fatal(err)
	}
	// The sync has put another text under the number that the edit started from.
	if _, err := a.Update(t.Context(), note.ShortID, mine, "more here", ""); !isKind(err, core.Conflict) {
		t.Errorf("stale update: %v, want a conflict", err)
	}
	got, err := a.Read(t.Context(), note.ShortID)
	if err != nil || got.Revision != mine.Revision || got.Content != theirs[1].Content {
		t.Errorf("note = %+v, %v, want it as made there", got, err)
	}
	got, err = a.Update(t.Context(), note.ShortID, Base{got.Revision, core.ContentHash(got.Content)}, "more there", "")
	if err != nil || got.Revision != 4 || got.Content != "more there" {
		t.Errorf("update = %+v, %v, want revision 4", got, err)
	}
}

func TestUpdateRepeatedAfterALostAnswerSucceeds(t *testing.T) {
	a, _ := newApp(t)
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Update(t.Context(), note.ShortID, Base{Revision: 1}, "two", ""); err != nil {
		t.Fatal(err)
	}
	got, err := a.Update(t.Context(), note.ShortID, Base{Revision: 1}, "two", "")
	if err != nil || got.Revision != 2 || got.Content != "two" {
		t.Errorf("repeated update = %+v, %v, want revision 2 unchanged", got, err)
	}
	if history, err := a.History(t.Context(), note.ShortID); err != nil || len(history) != 2 {
		t.Errorf("history = %v, %v, want 2 revisions", history, err)
	}
	_, err = a.Update(t.Context(), note.ShortID, Base{Revision: 1}, "three", "")
	if e, ok := errors.AsType[core.Error](err); !ok || e.Kind != core.Conflict {
		t.Errorf("stale update with other content: %v, want a conflict", err)
	}
}

func TestRevisionsHaveTheSourceOfTheApp(t *testing.T) {
	a, store := newApp(t)
	web, err := New(t.Context(), store.Store, core.SourceWeb)
	if err != nil {
		t.Fatal(err)
	}
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := web.Update(t.Context(), note.ShortID, Base{}, "two", ""); err != nil {
		t.Fatal(err)
	}
	revisions, err := a.History(t.Context(), note.ShortID)
	if err != nil || len(revisions) != 2 || revisions[0].Source != core.SourceWeb || revisions[1].Source != core.SourceCLI {
		t.Errorf("revisions = %+v, %v, want one from the web after one from the CLI", revisions, err)
	}
}

// at returns a time of the test day, as another witt would have kept it.
func at(minute int) time.Time { return time.Date(2026, 12, 16, 10, minute, 30, 0, time.UTC) }

// sameNote reports whether two notes are the same, whether the store or the
// code gave them: a store gives no tags as an empty list.
func sameNote(a, b core.Note) bool {
	return a.ID == b.ID && a.ShortID == b.ShortID && a.Revision == b.Revision && a.Content == b.Content &&
		slices.Equal(a.Tags, b.Tags) && a.UpdatedAt.Equal(b.UpdatedAt)
}

func isKind(err error, kind core.Kind) bool {
	e, ok := errors.AsType[core.Error](err)
	return ok && e.Kind == kind
}

// checkHistory fails unless the note has revisions with these contents, sources
// and times, the oldest first.
func checkHistory(t *testing.T, a *App, id string, want ...core.Revision) {
	t.Helper()
	history, err := a.History(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(history)
	if len(history) != len(want) {
		t.Fatalf("history of %s has %d revisions, want %d: %+v", id, len(history), len(want), history)
	}
	for i, got := range history {
		w := want[i]
		if got.Number != i+1 || got.Content != w.Content || got.Reason != w.Reason || got.Source != w.Source || !w.CreatedAt.IsZero() && !got.CreatedAt.Equal(w.CreatedAt) {
			t.Errorf("revision %d = %+v, want %+v", i+1, got, w)
		}
	}
}

func TestAppendToANote(t *testing.T) {
	a, _ := newApp(t)
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	theirs := []core.Revision{
		{Number: 2, Content: "two #work", Reason: "in the browser", Source: core.SourceWeb, CreatedAt: at(1)},
		{Number: 3, Content: "three", Reason: "by ChatGPT", Source: core.SourceAPI, CreatedAt: at(2)},
	}
	got, err := a.Append(t.Context(), note.ShortID, 1, theirs)
	if err != nil {
		t.Fatal(err)
	}
	if got.ShortID != note.ShortID || got.Revision != 3 || got.Content != "three" || !got.UpdatedAt.Equal(at(2)) {
		t.Errorf("note = %+v, want revision 3 of %s from %v", got, note.ShortID, at(2))
	}
	checkHistory(t, a, note.ShortID, core.Revision{Content: "one", Source: core.SourceCLI}, theirs[0], theirs[1])
	if _, revision, err := a.Revision(t.Context(), note.ShortID, 2); err != nil || !slices.Equal(revision.Tags, []string{"work"}) {
		t.Errorf("revision 2 = %+v, %v, want the tag from its content", revision, err)
	}
	if read, err := a.Read(t.Context(), note.ShortID); err != nil || !sameNote(read, got) {
		t.Errorf("read = %+v, %v, want %+v", read, err, got)
	}
}

func TestAppendCreatesTheNoteWithTheID(t *testing.T) {
	a, _ := newApp(t)
	theirs := []core.Revision{
		{Number: 1, Content: "---\nid: x7k2m9\n---\n\none", Source: core.SourceAPI, CreatedAt: at(1)},
		{Number: 2, Content: "two", Reason: "why", Source: "", CreatedAt: at(2)},
	}
	got, err := a.Append(t.Context(), "x7k2m9", 0, theirs)
	if err != nil {
		t.Fatal(err)
	}
	if got.ShortID != "x7k2m9" || got.Revision != 2 || got.Content != "two" {
		t.Errorf("note = %+v, want x7k2m9 at revision 2", got)
	}
	// kept as it was made, frontmatter and all
	checkHistory(t, a, "x7k2m9", theirs...)
}

func TestAppendRefusesBadInput(t *testing.T) {
	a, _ := newApp(t)
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	two := core.Revision{Number: 2, Content: "two", CreatedAt: at(1)}
	for name, c := range map[string]struct {
		id        string
		after     int
		revisions []core.Revision
	}{
		"not an id":          {"NOT-AN-ID", 0, []core.Revision{{Number: 1, Content: "one"}}},
		"no revisions":       {note.ShortID, 1, nil},
		"negative after":     {note.ShortID, -1, []core.Revision{two}},
		"not after+1":        {note.ShortID, 1, []core.Revision{{Number: 3, Content: "three"}}},
		"not consecutive":    {note.ShortID, 1, []core.Revision{two, {Number: 4, Content: "four"}}},
		"unknown source":     {note.ShortID, 1, []core.Revision{two, {Number: 3, Content: "three", Source: "mobile"}}},
		"no content":         {note.ShortID, 1, []core.Revision{two, {Number: 3, Content: "\n \n"}}},
		"new without number": {"x7k2m9", 0, []core.Revision{{Content: "one"}}},
	} {
		if _, err := a.Append(t.Context(), c.id, c.after, c.revisions); !isKind(err, core.Invalid) {
			t.Errorf("%s: %v, want invalid", name, err)
		}
	}
	checkHistory(t, a, note.ShortID, core.Revision{Content: "one", Source: core.SourceCLI})
	if notes, err := a.Search(t.Context(), "", nil); err != nil || len(notes) != 1 {
		t.Errorf("notes = %v, %v, want only %s", notes, err, note.ShortID)
	}
}

func TestAppendToAMovedNoteIsAConflict(t *testing.T) {
	a, _ := newApp(t)
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Update(t.Context(), note.ShortID, Base{}, "two", ""); err != nil {
		t.Fatal(err)
	}
	for _, after := range []int{0, 1, 3} {
		revision := core.Revision{Number: after + 1, Content: "other", CreatedAt: at(1)}
		if _, err := a.Append(t.Context(), note.ShortID, after, []core.Revision{revision}); !isKind(err, core.Conflict) {
			t.Errorf("after %d: %v, want a conflict", after, err)
		}
	}
	// A missing note is at revision 0.
	if _, err := a.Append(t.Context(), "x7k2m9", 1, []core.Revision{{Number: 2, Content: "two"}}); !isKind(err, core.Conflict) {
		t.Errorf("missing note: %v, want a conflict", err)
	}
	checkHistory(t, a, note.ShortID, core.Revision{Content: "one", Source: core.SourceCLI}, core.Revision{Content: "two", Source: core.SourceCLI})
}

func TestAppendWithATakenIDIsAConflict(t *testing.T) {
	a, store := newApp(t)
	// The note of another user has the id, so the local user has no note with it.
	other := core.NewUser("other", at(0))
	if err := store.CreateUser(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	theirs, err := core.NewNote(other.ID, "theirs", at(0))
	if err != nil {
		t.Fatal(err)
	}
	theirs.ShortID = "x7k2m9"
	if err := store.CreateNote(t.Context(), theirs); err != nil {
		t.Fatal(err)
	}
	_, err = a.Append(t.Context(), "x7k2m9", 0, []core.Revision{{Number: 1, Content: "mine", CreatedAt: at(1)}})
	if e, ok := errors.AsType[core.Error](err); !ok || e.Kind != core.Conflict || e.Message != `the id "x7k2m9" is taken by another note` {
		t.Errorf("append: %v, want a conflict", err)
	}
	if notes, err := a.Search(t.Context(), "", nil); err != nil || len(notes) != 0 {
		t.Errorf("notes = %v, %v, want none", notes, err)
	}
}

func TestAppendFailingInTheMiddleChangesNothing(t *testing.T) {
	a, store := newApp(t)
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("failure")
	calls := 0
	store.createRevision = func() error {
		if calls++; calls == 2 {
			return failure
		}
		return nil
	}
	theirs := []core.Revision{{Number: 2, Content: "two", CreatedAt: at(1)}, {Number: 3, Content: "three", CreatedAt: at(2)}}
	if _, err := a.Append(t.Context(), note.ShortID, 1, theirs); !errors.Is(err, failure) {
		t.Errorf("append: %v, want %v", err, failure)
	}
	calls = 0
	theirs = []core.Revision{{Number: 1, Content: "one", CreatedAt: at(1)}, {Number: 2, Content: "two", CreatedAt: at(2)}}
	if _, err := a.Append(t.Context(), "x7k2m9", 0, theirs); !errors.Is(err, failure) {
		t.Errorf("create: %v, want %v", err, failure)
	}
	notes, err := a.Search(t.Context(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !sameNote(notes[0], note) {
		t.Errorf("notes = %+v, want only %+v", notes, note)
	}
	checkHistory(t, a, note.ShortID, core.Revision{Content: "one", Source: core.SourceCLI})
}

// conflicted returns a note at revision 3 here, whose revisions 2 and 3 were
// made differently elsewhere, and those revisions.
func conflicted(t *testing.T, a *App) (core.Note, []core.Revision) {
	t.Helper()
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"two here", "three here #mine"} {
		if note, err = a.Update(t.Context(), note.ShortID, Base{}, content, ""); err != nil {
			t.Fatal(err)
		}
	}
	return note, []core.Revision{
		{Number: 2, Content: "two there", Reason: "by ChatGPT", Source: core.SourceAPI, CreatedAt: at(1)},
		{Number: 3, Content: "three there #theirs", Source: core.SourceWeb, CreatedAt: at(2)},
	}
}

func TestResolveConflict(t *testing.T) {
	a, _ := newApp(t)
	note, theirs := conflicted(t, a)

	kept, err := a.ResolveConflict(t.Context(), note.ShortID, 1, theirs)
	if err != nil {
		t.Fatal(err)
	}
	text := "three here #mine\n\nConflict copy of " + note.ShortID + ", changed here and on the server. #conflict"
	if kept.ShortID == note.ShortID || kept.Revision != 1 || kept.Content != text || !slices.Equal(kept.Tags, []string{"mine", "conflict"}) {
		t.Errorf("copy = %+v, want a new note with the local text and the conflict line", kept)
	}
	checkHistory(t, a, kept.ShortID, core.Revision{Content: text, Reason: "sync: conflict with " + note.ShortID, Source: core.SourceCLI})

	got, err := a.Read(t.Context(), note.ShortID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != 3 || got.Content != "three there #theirs" || !slices.Equal(got.Tags, []string{"theirs"}) || !got.UpdatedAt.Equal(at(2)) {
		t.Errorf("note = %+v, want revision 3 as made there", got)
	}
	checkHistory(t, a, note.ShortID, core.Revision{Content: "one", Source: core.SourceCLI}, theirs[0], theirs[1])
}

func TestResolveConflictReplacesALongerLocalHistory(t *testing.T) {
	a, _ := newApp(t)
	note, theirs := conflicted(t, a)
	got, err := a.ResolveConflict(t.Context(), note.ShortID, 1, theirs[:1])
	if err != nil {
		t.Fatal(err)
	}
	if read, err := a.Read(t.Context(), note.ShortID); err != nil || read.Revision != 2 || read.Content != "two there" {
		t.Errorf("note = %+v, %v, want revision 2 as made there; copy %s", read, err, got.ShortID)
	}
	checkHistory(t, a, note.ShortID, core.Revision{Content: "one", Source: core.SourceCLI}, theirs[0])
}

func TestResolveConflictTwiceMakesOneCopy(t *testing.T) {
	a, _ := newApp(t)
	note, theirs := conflicted(t, a)
	if _, err := a.ResolveConflict(t.Context(), note.ShortID, 1, theirs[:1]); err != nil {
		t.Fatal(err)
	}
	// Another sync found the same conflict, and the note has got a revision there meanwhile.
	if _, err := a.ResolveConflict(t.Context(), note.ShortID, 1, theirs); !isKind(err, core.Conflict) {
		t.Errorf("second time: %v, want a conflict", err)
	}
	if notes, err := a.Search(t.Context(), "", nil); err != nil || len(notes) != 2 {
		t.Errorf("notes = %+v, %v, want the note and one copy", notes, err)
	}
	checkHistory(t, a, note.ShortID, core.Revision{Content: "one", Source: core.SourceCLI}, theirs[0])
}

func TestResolveConflictRefusedOrFailingChangesNothing(t *testing.T) {
	a, store := newApp(t)
	note, theirs := conflicted(t, a)
	for name, c := range map[string]struct {
		id     string
		common int
		theirs []core.Revision
		kind   core.Kind
	}{
		"no revisions":    {note.ShortID, 1, nil, core.Invalid},
		"misnumbered":     {note.ShortID, 1, theirs[1:], core.Invalid},
		"common 0":        {note.ShortID, 0, theirs, core.Invalid},
		"common too high": {note.ShortID, 4, theirs, core.Invalid},
		"unknown note":    {"x7k2m9", 1, theirs, core.NotFound},
	} {
		if _, err := a.ResolveConflict(t.Context(), c.id, c.common, c.theirs); !isKind(err, c.kind) {
			t.Errorf("%s: %v, want kind %d", name, err, c.kind)
		}
	}
	failure := errors.New("failure")
	calls := 0
	store.createRevision = func() error {
		if calls++; calls == 3 { // after the copy's and the first of theirs
			return failure
		}
		return nil
	}
	if _, err := a.ResolveConflict(t.Context(), note.ShortID, 1, theirs); !errors.Is(err, failure) {
		t.Errorf("failing: %v, want %v", err, failure)
	}
	notes, err := a.Search(t.Context(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !sameNote(notes[0], note) {
		t.Errorf("notes = %+v, want only %+v", notes, note)
	}
	checkHistory(t, a, note.ShortID,
		core.Revision{Content: "one", Source: core.SourceCLI},
		core.Revision{Content: "two here", Source: core.SourceCLI},
		core.Revision{Content: "three here #mine", Source: core.SourceCLI})
}

func TestDeletedNoteIsNotFoundEverywhere(t *testing.T) {
	a, _ := newApp(t)
	ctx := t.Context()
	note, err := a.Create(ctx, "test note", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Delete(ctx, note.ShortID, now()); err != nil {
		t.Fatal(err)
	}

	if found, err := a.Search(ctx, "", nil); err != nil || len(found) != 0 {
		t.Errorf("search = %v, %v, want nothing", found, err)
	}
	checks := map[string]error{}
	_, checks["read"] = a.Read(ctx, note.ShortID)
	_, checks["history"] = a.History(ctx, note.ShortID)
	_, _, checks["revision"] = a.Revision(ctx, note.ShortID, 1)
	_, checks["update"] = a.Update(ctx, note.ShortID, Base{Revision: 1}, "new text", "")
	checks["delete"] = a.Delete(ctx, note.ShortID, now())
	for name, err := range checks {
		if !isKind(err, core.NotFound) {
			t.Errorf("%s: error = %v, want not found", name, err)
		}
	}
}

func TestRestoredNoteIsAsItWas(t *testing.T) {
	a, _ := newApp(t)
	ctx := t.Context()
	note, err := a.Create(ctx, "one", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"two", "three"} {
		if note, err = a.Update(ctx, note.ShortID, Base{}, text, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.Delete(ctx, note.ShortID, now()); err != nil {
		t.Fatal(err)
	}
	restored, err := a.Restore(ctx, note.ShortID)
	if err != nil || !sameNote(restored, note) {
		t.Fatalf("restored = %+v, %v, want %+v", restored, err, note)
	}
	checkHistory(t, a, note.ShortID, core.Revision{Content: "one", Source: core.SourceCLI}, core.Revision{Content: "two", Source: core.SourceCLI}, core.Revision{Content: "three", Source: core.SourceCLI})
	if found, err := a.Search(ctx, "", nil); err != nil || len(found) != 1 {
		t.Errorf("search = %v, %v, want the note", found, err)
	}
	if _, err := a.Restore(ctx, note.ShortID); !isKind(err, core.NotFound) {
		t.Errorf("restore of a live note: error = %v, want not found", err)
	}
}

func TestTrashListsTheLast30Days(t *testing.T) {
	a, _ := newApp(t)
	ctx := t.Context()
	var ids []string
	for _, text := range []string{"long ago", "two days", "just now", "live"} {
		note, err := a.Create(ctx, text, "")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, note.ShortID)
	}
	for i, ago := range []time.Duration{31 * 24 * time.Hour, 48 * time.Hour, 0} {
		if err := a.Delete(ctx, ids[i], now().Add(-ago)); err != nil {
			t.Fatal(err)
		}
	}

	trash, err := a.Trash(ctx)
	if err != nil || len(trash) != 2 || trash[0].ShortID != ids[2] || trash[1].ShortID != ids[1] {
		t.Fatalf("trash = %v, %v, want the notes of two days ago and just now, the newest first", trash, err)
	}
	// A note out of the trash window is still in the database and restorable.
	if note, err := a.Restore(ctx, ids[0]); err != nil || note.Content != "long ago" {
		t.Errorf("restore of an old one = %v, %v", note, err)
	}
}

func TestAppendToADeletedNoteIsAConflict(t *testing.T) {
	a, _ := newApp(t)
	note, err := a.Create(t.Context(), "text", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Delete(t.Context(), note.ShortID, now()); err != nil {
		t.Fatal(err)
	}
	// The id is taken: no other note gets it.
	_, err = a.Append(t.Context(), note.ShortID, 0, []core.Revision{{Number: 1, Content: "other", CreatedAt: at(1)}})
	if !isKind(err, core.Conflict) {
		t.Errorf("error = %v, want a conflict", err)
	}
}
