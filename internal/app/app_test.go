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
	note, err := a.Create(t.Context(), "text", "", nil, "")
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
	note, err := a.Create(t.Context(), "text", "slug", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("failure")
	store.createRevision = func() error { return failure }

	if _, err := a.Create(t.Context(), "new", "", nil, ""); !errors.Is(err, failure) {
		t.Errorf("create: %v, want %v", err, failure)
	}
	if err := a.Update(t.Context(), note.ShortID, "new", nil, ""); !errors.Is(err, failure) {
		t.Errorf("update: %v, want %v", err, failure)
	}
	if err := a.Rename(t.Context(), note.ShortID, "new", ""); !errors.Is(err, failure) {
		t.Errorf("rename: %v, want %v", err, failure)
	}
	notes, err := a.Search(t.Context(), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].Revision != 1 || notes[0].Content != "text" || notes[0].Slug != "slug" || !reflect.DeepEqual(notes[0].UpdatedAt, note.UpdatedAt) {
		t.Errorf("notes = %v, want only %v", notes, note)
	}
}
