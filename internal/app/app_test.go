package app

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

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
	if _, err := a.Update(t.Context(), note.ShortID, 0, "new", ""); !errors.Is(err, failure) {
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
	if _, err := a.Update(t.Context(), note.ShortID, 1, "two", ""); err != nil {
		t.Fatal(err)
	}
	_, err = a.Update(t.Context(), note.ShortID, 1, "three", "")
	if e, ok := errors.AsType[core.Error](err); !ok || e.Kind != core.Conflict || e.Message != "the note was changed meanwhile: it is at revision 2, the edit started from 1" {
		t.Errorf("stale update: %v, want a conflict", err)
	}
	got, err := a.Update(t.Context(), note.ShortID, 0, "three", "") // 0 does not check
	if err != nil || got.Revision != 3 || got.Content != "three" {
		t.Errorf("update = %+v, %v, want revision 3", got, err)
	}
}

func TestUpdateRepeatedAfterALostAnswerSucceeds(t *testing.T) {
	a, _ := newApp(t)
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Update(t.Context(), note.ShortID, 1, "two", ""); err != nil {
		t.Fatal(err)
	}
	got, err := a.Update(t.Context(), note.ShortID, 1, "two", "")
	if err != nil || got.Revision != 2 || got.Content != "two" {
		t.Errorf("repeated update = %+v, %v, want revision 2 unchanged", got, err)
	}
	if history, err := a.History(t.Context(), note.ShortID); err != nil || len(history) != 2 {
		t.Errorf("history = %v, %v, want 2 revisions", history, err)
	}
	_, err = a.Update(t.Context(), note.ShortID, 1, "three", "")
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
	if _, err := web.Update(t.Context(), note.ShortID, 0, "two", ""); err != nil {
		t.Fatal(err)
	}
	revisions, err := a.History(t.Context(), note.ShortID)
	if err != nil || len(revisions) != 2 || revisions[0].Source != core.SourceWeb || revisions[1].Source != core.SourceCLI {
		t.Errorf("revisions = %+v, %v, want one from the web after one from the CLI", revisions, err)
	}
}
