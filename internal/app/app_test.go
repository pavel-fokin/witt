package app

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/db"
)

// What the use cases do for a person is tested in cmd/witt. Here are the cases
// that can't be reached from there.

// brokenStore is a store that fails to record an event when told to.
type brokenStore struct {
	core.Store
	record func(core.Event) error
}

func (s *brokenStore) InTx(ctx context.Context, fn func(core.Store) error) error {
	return s.Store.InTx(ctx, func(tx core.Store) error {
		return fn(&brokenStore{tx, s.record})
	})
}

func (s *brokenStore) Record(ctx context.Context, event core.Event) (core.Note, error) {
	if s.record != nil {
		if err := s.record(event); err != nil {
			return core.Note{}, err
		}
	}
	return s.Store.Record(ctx, event)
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
	store.record = func(event core.Event) error {
		tried = append(tried, event.Payload.ShortID)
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

// A note must not change without an event that tells so.
func TestNothingChangesWithoutAnEvent(t *testing.T) {
	a, store := newApp(t)
	note, err := a.Create(t.Context(), "text", "")
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("failure")
	store.record = func(core.Event) error { return failure }

	if _, err := a.Create(t.Context(), "new", ""); !errors.Is(err, failure) {
		t.Errorf("create: %v, want %v", err, failure)
	}
	if _, err := a.Write(t.Context(), note.ShortID, Base{}, "new", ""); !errors.Is(err, failure) {
		t.Errorf("write: %v, want %v", err, failure)
	}
	if err := a.Delete(t.Context(), note.ShortID, now()); !errors.Is(err, failure) {
		t.Errorf("delete: %v, want %v", err, failure)
	}
	notes, err := a.Search(t.Context(), "", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].Revision != 1 || notes[0].Content != "text" || !reflect.DeepEqual(notes[0].UpdatedAt, note.UpdatedAt) {
		t.Errorf("notes = %v, want only %v", notes, note)
	}
}

func TestWriteChecksTheRevisionItStartedFrom(t *testing.T) {
	a, _ := newApp(t)
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Write(t.Context(), note.ShortID, Base{Revision: 1}, "two", ""); err != nil {
		t.Fatal(err)
	}
	_, err = a.Write(t.Context(), note.ShortID, Base{Revision: 1}, "three", "")
	if e, ok := errors.AsType[core.Error](err); !ok || e.Kind != core.Conflict || e.Message != "the note was changed meanwhile: it is at revision 2, the edit started from 1" {
		t.Errorf("stale write: %v, want a conflict", err)
	}
	got, err := a.Write(t.Context(), note.ShortID, Base{}, "three", "") // an empty base does not check
	if err != nil || got.Revision != 3 || got.Content != "three" {
		t.Errorf("write = %+v, %v, want revision 3", got, err)
	}
}

func TestWriteRepeatedAfterALostAnswerSucceeds(t *testing.T) {
	a, _ := newApp(t)
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Write(t.Context(), note.ShortID, Base{Revision: 1}, "two", ""); err != nil {
		t.Fatal(err)
	}
	got, err := a.Write(t.Context(), note.ShortID, Base{Revision: 1}, "two", "")
	if err != nil || got.Revision != 2 || got.Content != "two" {
		t.Errorf("repeated write = %+v, %v, want revision 2 unchanged", got, err)
	}
	if history, err := a.History(t.Context(), note.ShortID); err != nil || len(history) != 2 {
		t.Errorf("history = %v, %v, want 2 revisions", history, err)
	}
	_, err = a.Write(t.Context(), note.ShortID, Base{Revision: 1}, "three", "")
	if e, ok := errors.AsType[core.Error](err); !ok || e.Kind != core.Conflict {
		t.Errorf("stale write with other content: %v, want a conflict", err)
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
	if _, err := web.Write(t.Context(), note.ShortID, Base{}, "two", ""); err != nil {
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

// checkHistory fails unless the note has revisions with these contents, reasons,
// sources, and authors and times if given, the oldest first.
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
		if got.Number != i+1 || got.Content != w.Content || got.Reason != w.Reason || got.Source != w.Source ||
			w.Actor != (core.Actor{}) && got.Actor != w.Actor || !w.CreatedAt.IsZero() && !got.CreatedAt.Equal(w.CreatedAt) {
			t.Errorf("revision %d = %+v, want %+v", i+1, got, w)
		}
	}
}

// archived is a note of an archive, for Import.
func archived(id string, revisions ...core.Revision) core.NoteHistory {
	return core.NoteHistory{Note: core.Note{ShortID: id}, Revisions: revisions}
}

func TestImportMakesTheNoteAsItWas(t *testing.T) {
	a, _ := newApp(t)
	theirs := []core.Revision{
		{Number: 1, Content: "---\nid: x7k2m9\n---\n\none #work", Source: core.SourceAPI, CreatedAt: at(1)},
		{Number: 2, Content: "two", Reason: "why", Source: "", CreatedAt: at(2)},
	}
	if skipped, err := a.Import(t.Context(), []core.NoteHistory{archived("x7k2m9", theirs...)}); err != nil || len(skipped) != 0 {
		t.Fatalf("import: %v, skipped %v", err, skipped)
	}
	got, err := a.Read(t.Context(), "x7k2m9")
	if err != nil || got.Revision != 2 || got.Content != "two" || !got.UpdatedAt.Equal(at(2)) {
		t.Errorf("note = %+v, %v, want revision 2 from %v", got, err, at(2))
	}
	// kept as it was made, frontmatter and all
	checkHistory(t, a, "x7k2m9", theirs...)
	if then, _, err := a.Revision(t.Context(), "x7k2m9", 1); err != nil || !slices.Equal(then.Tags, []string{"work"}) {
		t.Errorf("revision 1 = %+v, %v, want the tag from its content", then, err)
	}
}

func TestImportRefusesBadInput(t *testing.T) {
	a, _ := newApp(t)
	one := core.Revision{Number: 1, Content: "one", CreatedAt: at(1)}
	for name, note := range map[string]core.NoteHistory{
		"not an id":       archived("NOT-AN-ID", one),
		"no revisions":    archived("x7k2m9"),
		"not from 1":      archived("x7k2m9", core.Revision{Number: 2, Content: "two"}),
		"without number":  archived("x7k2m9", core.Revision{Content: "one"}),
		"not consecutive": archived("x7k2m9", one, core.Revision{Number: 3, Content: "three"}),
		"unknown source":  archived("x7k2m9", one, core.Revision{Number: 2, Content: "two", Source: "mobile"}),
		"no content":      archived("x7k2m9", one, core.Revision{Number: 2, Content: "\n \n"}),
		"not UTF-8":       archived("x7k2m9", one, core.Revision{Number: 2, Content: "a\xffb"}),
		"unknown author":  archived("x7k2m9", one, core.Revision{Number: 2, Content: "two", Actor: core.Actor{Type: "robot"}}),
	} {
		if _, err := a.Import(t.Context(), []core.NoteHistory{archived("abc234", one), note}); !isKind(err, core.Invalid) {
			t.Errorf("%s: %v, want invalid", name, err)
		}
	}
	if notes, err := a.Search(t.Context(), "", nil, false); err != nil || len(notes) != 0 {
		t.Errorf("notes = %v, %v, want none", notes, err)
	}
}

func TestImportSkipsATakenID(t *testing.T) {
	a, _ := newApp(t)
	live, err := a.Create(t.Context(), "live", "")
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := a.Create(t.Context(), "deleted", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Delete(t.Context(), deleted.ShortID, now()); err != nil {
		t.Fatal(err)
	}
	other := core.Revision{Number: 1, Content: "other", CreatedAt: at(1)}
	skipped, err := a.Import(t.Context(), []core.NoteHistory{archived(live.ShortID, other), archived(deleted.ShortID, other)})
	if err != nil || !slices.Equal(skipped, []string{live.ShortID, deleted.ShortID}) {
		t.Errorf("skipped = %v, %v, want both", skipped, err)
	}
	checkHistory(t, a, live.ShortID, core.Revision{Content: "live", Source: core.SourceCLI})
	if note, err := a.Restore(t.Context(), deleted.ShortID); err != nil || note.Content != "deleted" {
		t.Errorf("restored = %+v, %v, want it as it was", note, err)
	}
}

func TestImportWithAnIDOfAnotherUserMakesTheNote(t *testing.T) {
	a, store := newApp(t)
	// Short ids are unique for each user, so the note of another user does not
	// take the id.
	other := core.NewUser("other", at(0))
	if err := store.CreateUser(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	for owner, content := range map[*App]string{a.ForUser(other): "theirs", a: "mine"} {
		note := archived("x7k2m9", core.Revision{Number: 1, Content: content, CreatedAt: at(1)})
		if skipped, err := owner.Import(t.Context(), []core.NoteHistory{note}); err != nil || len(skipped) != 0 {
			t.Errorf("import: %v, skipped %v", err, skipped)
		}
	}
	if notes, err := a.Search(t.Context(), "", nil, false); err != nil || len(notes) != 1 || notes[0].Content != "mine" {
		t.Errorf("notes = %v, %v, want mine only", notes, err)
	}
}

func TestImportFailingInTheMiddleChangesNothing(t *testing.T) {
	a, store := newApp(t)
	failure := errors.New("failure")
	calls := 0
	store.record = func(core.Event) error {
		if calls++; calls == 2 {
			return failure
		}
		return nil
	}
	note := archived("x7k2m9", core.Revision{Number: 1, Content: "one", CreatedAt: at(1)}, core.Revision{Number: 2, Content: "two", CreatedAt: at(2)})
	if _, err := a.Import(t.Context(), []core.NoteHistory{note}); !errors.Is(err, failure) {
		t.Errorf("import: %v, want %v", err, failure)
	}
	if notes, err := a.Search(t.Context(), "", nil, false); err != nil || len(notes) != 0 {
		t.Errorf("notes = %+v, %v, want none", notes, err)
	}
}

func TestImportedRevisionsByThePersonAreByTheUserHere(t *testing.T) {
	a, _ := newApp(t)
	there := core.Actor{Type: core.ActorUser, ID: uuid.NewString()}
	here := core.Actor{Type: core.ActorUser, ID: userOf(t, a).ID.String()}
	theirs := core.Revision{Number: 1, Content: "one", Source: core.SourceWeb, Actor: there, CreatedAt: at(1)}
	if _, err := a.Import(t.Context(), []core.NoteHistory{archived("abc234", theirs)}); err != nil {
		t.Fatal(err)
	}
	theirs.Actor = here
	checkHistory(t, a, "abc234", theirs)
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

	if found, err := a.Search(ctx, "", nil, false); err != nil || len(found) != 0 {
		t.Errorf("search = %v, %v, want nothing", found, err)
	}
	checks := map[string]error{}
	_, checks["read"] = a.Read(ctx, note.ShortID)
	_, checks["history"] = a.History(ctx, note.ShortID)
	_, _, checks["revision"] = a.Revision(ctx, note.ShortID, 1)
	_, checks["write"] = a.Write(ctx, note.ShortID, Base{Revision: 1}, "new text", "")
	_, checks["patch"] = a.Patch(ctx, note.ShortID, Base{Revision: 1}, nil, "")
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
		if note, err = a.Write(ctx, note.ShortID, Base{}, text, ""); err != nil {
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
	if found, err := a.Search(ctx, "", nil, false); err != nil || len(found) != 1 {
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

func TestEachChangeIsOneEvent(t *testing.T) {
	a, store := newApp(t)
	var events []core.Event
	store.record = func(event core.Event) error {
		events = append(events, event)
		return nil
	}
	note, err := a.Create(t.Context(), "one\ntwo", "start")
	if err != nil {
		t.Fatal(err)
	}
	edits := []core.Edit{
		{Op: "replace", OldText: new("one"), NewText: new("1")},
		{Op: "replace", OldText: new("two"), NewText: new("2")},
		{Op: "append", Text: new("3")},
	}
	if _, err := a.Patch(t.Context(), note.ShortID, Base{}, edits, "why"); err != nil {
		t.Fatal(err)
	}
	// Nothing changed, or the patch failed: no events.
	if _, err := a.Write(t.Context(), note.ShortID, Base{}, "1\n2\n3", "again"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Patch(t.Context(), note.ShortID, Base{}, []core.Edit{edits[2], edits[0]}, ""); !isKind(err, core.Invalid) {
		t.Fatalf("failing patch: %v", err)
	}
	deletedAt := at(1)
	if err := a.Delete(t.Context(), note.ShortID, deletedAt); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Restore(t.Context(), note.ShortID); err != nil {
		t.Fatal(err)
	}

	kinds := []string{core.NoteCreated, core.NoteEdited, core.NoteDeleted, core.NoteRestored}
	if len(events) != len(kinds) {
		t.Fatalf("events = %+v, want %v", events, kinds)
	}
	for i, event := range events {
		if event.Kind != kinds[i] || event.UserID != userOf(t, a).ID || event.SubjectID != note.ID || event.SubjectType != core.SubjectNote ||
			event.Source != core.SourceCLI || event.Actor != (core.Actor{Type: core.ActorUnknown}) || event.CreatedAt.IsZero() {
			t.Errorf("event %d = %+v, want %s of the note", i+1, event, kinds[i])
		}
	}
	if events[1].Payload.Content != "1\n2\n3" || events[1].Payload.Reason != "why" || events[1].ParentID != events[0].ID ||
		!events[2].CreatedAt.Equal(deletedAt) || events[2].ParentID != uuid.Nil || events[3].ParentID != events[2].ID {
		t.Errorf("events = %+v", events)
	}
}

func TestChangesHaveAnAuthor(t *testing.T) {
	a, store := newApp(t)
	web, err := New(t.Context(), store.Store, core.SourceWeb)
	if err != nil {
		t.Fatal(err)
	}
	other := core.NewUser("other", at(0))
	if err := store.CreateUser(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	person := core.Actor{Type: core.ActorUser, ID: userOf(t, a).ID.String()}
	agent := core.Actor{Type: core.ActorAgent, ID: "claude-code"}
	for name, c := range map[string]struct {
		app  *App
		want core.Actor
	}{
		"the page and the app": {web, person},
		"a session":            {web.ForUser(other), core.Actor{Type: core.ActorUser, ID: other.ID.String()}},
		"the API token":        {web.ForUser(other).WithSource(core.SourceAPI), core.Actor{Type: core.ActorAgent}},
		"the CLI":              {a, core.Actor{Type: core.ActorUnknown}},
		"an agent in the CLI":  {a.WithActor(agent), agent},
		"its sync of a delete": {a.WithActor(agent).WithSource(core.SourceWeb), person},
	} {
		note, err := c.app.Create(t.Context(), name, "")
		if err != nil {
			t.Fatal(err)
		}
		checkHistory(t, c.app, note.ShortID, core.Revision{Content: name, Source: c.app.source, Actor: c.want})
	}
}

// userOf returns the user that the App acts as.
func userOf(t *testing.T, a *App) core.User {
	t.Helper()
	user, err := a.User(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return user
}

// A read does not wait for another process that writes.
func TestReadsDoNotWaitForAWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	open := func() (*App, *db.DB) {
		d, err := db.Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { d.Close() })
		a, err := New(t.Context(), d, core.SourceCLI)
		if err != nil {
			t.Fatal(err)
		}
		return a, d
	}
	a, _ := open()
	other, writer := open()
	note, err := a.Create(t.Context(), "text", "")
	if err != nil {
		t.Fatal(err)
	}
	err = writer.InTx(t.Context(), func(s core.Store) error {
		tx := *other
		tx.store = s
		if _, err := tx.Write(t.Context(), note.ShortID, Base{}, "not yet", ""); err != nil {
			return err
		}
		// Far less than the time that a write waits for another.
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		_, readErr := a.Read(ctx, note.ShortID)
		_, _, revisionErr := a.Revision(ctx, note.ShortID, 1)
		_, historyErr := a.History(ctx, note.ShortID)
		_, searchErr := a.Search(ctx, "", nil, false)
		_, trashErr := a.Trash(ctx)
		return errors.Join(readErr, revisionErr, historyErr, searchErr, trashErr)
	})
	if err != nil {
		t.Error(err)
	}
}
