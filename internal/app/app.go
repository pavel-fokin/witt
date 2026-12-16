// Package app holds what can be done with notes. Every call acts as the one
// local user.
package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/pavel-fokin/witt/internal/core"
)

const username = "local"

// App works on the notes in a store. The ids it takes are short ids.
type App struct {
	store  core.Store
	user   core.User
	source string // recorded in the revisions this App makes
}

// New returns an App for the local user, who is created in a new store. The
// source is one of the core.Source constants, or "" if unknown. Every revision
// the App makes has it.
func New(ctx context.Context, store core.Store, source string) (*App, error) {
	user, err := store.User(ctx, username)
	if errors.Is(err, core.ErrNotFound) {
		user, err = createUser(ctx, store)
	}
	if err != nil {
		return nil, err
	}
	return &App{store: store, user: user, source: source}, nil
}

func createUser(ctx context.Context, store core.Store) (core.User, error) {
	var user core.User
	err := store.InTx(ctx, func(s core.Store) error {
		// Another process may have just created the user.
		var err error
		if user, err = s.User(ctx, username); !errors.Is(err, core.ErrNotFound) {
			return err
		}
		user = core.NewUser(username, now())
		return s.CreateUser(ctx, user)
	})
	return user, err
}

// User returns the local user.
func (a *App) User() core.User { return a.user }

// Create makes a note. The slug may be any text, or "" for none. The tags are
// as core.ParseTags returns them.
func (a *App) Create(ctx context.Context, content, slug string, tags []string, reason string) (core.Note, error) {
	now := now()
	note, err := core.NewNote(a.user.ID, content, slug, tags, now)
	if err != nil {
		return core.Note{}, err
	}
	err = a.store.InTx(ctx, func(s core.Store) error {
		if err := checkSlugIsFree(ctx, s, note); err != nil {
			return err
		}
		err := s.CreateNote(ctx, note)
		for errors.Is(err, core.ErrShortIDTaken) {
			note.ShortID = core.NewShortID()
			err = s.CreateNote(ctx, note)
		}
		if err != nil {
			return err
		}
		return s.CreateRevision(ctx, note.Snapshot(reason, a.source, now))
	})
	return note, err
}

// Read returns a note.
func (a *App) Read(ctx context.Context, id string) (core.Note, error) {
	return a.note(ctx, a.store, id)
}

// ReadRevision returns a note as it was in a revision.
func (a *App) ReadRevision(ctx context.Context, id string, number int) (core.Note, error) {
	note, revision, err := a.revision(ctx, id, number)
	if err != nil {
		return core.Note{}, err
	}
	return note.At(revision), nil
}

// Revision returns a revision of a note, with its reason and source.
func (a *App) Revision(ctx context.Context, id string, number int) (core.Revision, error) {
	_, revision, err := a.revision(ctx, id, number)
	return revision, err
}

func (a *App) revision(ctx context.Context, id string, number int) (core.Note, core.Revision, error) {
	note, err := a.note(ctx, a.store, id)
	if err != nil {
		return core.Note{}, core.Revision{}, err
	}
	revision, err := a.store.Revision(ctx, note.ID, number)
	if errors.Is(err, core.ErrNotFound) {
		return core.Note{}, core.Revision{}, core.Errorf(core.NotFound, "the note %q has no revision %d, the last is %d", id, number, note.Revision)
	}
	return note, revision, err
}

// History returns the revisions of a note, the newest first.
func (a *App) History(ctx context.Context, id string) ([]core.Revision, error) {
	note, err := a.note(ctx, a.store, id)
	if err != nil {
		return nil, err
	}
	return a.store.Revisions(ctx, note.ID)
}

// Update replaces the content of a note, and its tags unless they are nil. The
// revision is the one the edit started from, or 0 to not check: if the note has
// another revision by now, nothing is changed. It returns the note as it is
// after the update.
func (a *App) Update(ctx context.Context, id string, revision int, content string, tags *[]string, reason string) (core.Note, error) {
	return a.change(ctx, id, reason, func(note *core.Note, now time.Time) (bool, error) {
		if revision != 0 && revision != note.Revision {
			return false, core.Errorf(core.Conflict, "the note was changed meanwhile: it is at revision %d, the edit started from %d", note.Revision, revision)
		}
		return note.Edit(content, tags, now)
	})
}

// Rename changes the slug of a note.
func (a *App) Rename(ctx context.Context, id, slug, reason string) error {
	_, err := a.change(ctx, id, reason, func(note *core.Note, _ time.Time) (bool, error) {
		return note.Rename(slug)
	})
	return err
}

// change saves what edit does to a note, together with a revision, if edit
// reports that the note has changed. It returns the note as it is after that.
func (a *App) change(ctx context.Context, id, reason string, edit func(*core.Note, time.Time) (bool, error)) (core.Note, error) {
	var result core.Note
	err := a.store.InTx(ctx, func(s core.Store) error {
		note, err := a.note(ctx, s, id)
		if err != nil {
			return err
		}
		result = note
		now := now()
		changed, err := edit(&note, now)
		if err != nil || !changed {
			return err
		}
		if err := checkSlugIsFree(ctx, s, note); err != nil {
			return err
		}
		if err := s.UpdateNote(ctx, note); err != nil {
			return err
		}
		result = note
		return s.CreateRevision(ctx, note.Snapshot(reason, a.source, now))
	})
	if err != nil {
		return core.Note{}, err
	}
	return result, nil
}

// Search returns the notes that have the query somewhere in their text, in any
// case, and all of the tags. The most recently updated come first.
func (a *App) Search(ctx context.Context, query string, tags []string) ([]core.Note, error) {
	// Unlike LIKE in SQLite, (?i) ignores case in all alphabets. Unlike comparing
	// lowercased text, it also matches letters with several lowercase forms, such
	// as the Greek sigma.
	pattern, err := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
	if err != nil {
		return nil, fmt.Errorf("bad query: %w", err)
	}
	notes, err := a.store.Notes(ctx, a.user.ID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(notes, func(note core.Note) bool {
		return !note.HasTags(tags) || !pattern.MatchString(note.Text())
	}), nil
}

func (a *App) note(ctx context.Context, s core.Store, id string) (core.Note, error) {
	note, err := s.Note(ctx, a.user.ID, id)
	if errors.Is(err, core.ErrNotFound) {
		return core.Note{}, core.Errorf(core.NotFound, "no note %q", id)
	}
	return note, err
}

// checkSlugIsFree returns an error if another note has the slug. The error gives
// the id of that note, so that it can be read.
func checkSlugIsFree(ctx context.Context, s core.Store, note core.Note) error {
	if note.Slug == "" {
		return nil
	}
	owner, err := s.NoteBySlug(ctx, note.UserID, note.Slug)
	if errors.Is(err, core.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if owner.ID != note.ID {
		return core.Errorf(core.Conflict, "the slug %q is taken by the note %q", note.Slug, owner.ShortID)
	}
	return nil
}

// now is cut to the millisecond, which is what the store keeps.
func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }
