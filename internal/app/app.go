// Package app holds what can be done with notes. Every call acts as the App's
// user.
package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// localUsername is the name of the installation's user until it is claimed.
const localUsername = "local"

// App works on the notes in a store. The ids it takes are short ids.
type App struct {
	store  core.Store
	user   core.User
	source string // recorded in the revisions this App makes
}

// New returns an App for the installation's user, who is created in a new
// store as a user named "local" without a password. The source is one of the
// core.Source constants, or "" if unknown. Every revision the App makes has
// it.
func New(ctx context.Context, store core.Store, source string) (*App, error) {
	user, err := store.Installation(ctx)
	if errors.Is(err, core.ErrNotFound) {
		user, err = createInstallationUser(ctx, store)
	}
	if err != nil {
		return nil, err
	}
	return &App{store: store, user: user, source: source}, nil
}

// createInstallationUser makes the installation's user in one transaction, so
// that two processes that start together make one.
func createInstallationUser(ctx context.Context, store core.Store) (core.User, error) {
	var user core.User
	err := store.InTx(ctx, func(s core.Store) error {
		// Another process may have just made the user.
		var err error
		if user, err = s.Installation(ctx); !errors.Is(err, core.ErrNotFound) {
			return err
		}
		// A user named local without the row should not happen; use it if so.
		if user, err = s.User(ctx, localUsername); errors.Is(err, core.ErrNotFound) {
			user = core.NewUser(localUsername, now())
			err = s.CreateUser(ctx, user)
		}
		if err != nil {
			return err
		}
		return s.SetInstallation(ctx, user.ID)
	})
	return user, err
}

// ForUser returns an App on the notes of another user, with the same source.
func (a *App) ForUser(user core.User) *App {
	other := *a
	other.user = user
	return &other
}

// WithSource returns an App on the same notes whose revisions have another
// source.
func (a *App) WithSource(source string) *App {
	other := *a
	other.source = source
	return &other
}

// User returns the user the App acts as.
func (a *App) User() core.User { return a.user }

// Create makes a note.
func (a *App) Create(ctx context.Context, content, reason string) (core.Note, error) {
	now := now()
	note, err := core.NewNote(a.user.ID, content, now)
	if err != nil {
		return core.Note{}, err
	}
	err = a.store.InTx(ctx, func(s core.Store) error {
		return a.create(ctx, s, &note, reason, now)
	})
	return note, err
}

// create saves a new note with its first revision. If the short id is taken,
// the note gets another.
func (a *App) create(ctx context.Context, s core.Store, note *core.Note, reason string, now time.Time) error {
	err := s.CreateNote(ctx, *note)
	for errors.Is(err, core.ErrShortIDTaken) {
		note.ChangeShortID()
		err = s.CreateNote(ctx, *note)
	}
	if err != nil {
		return err
	}
	return s.CreateRevision(ctx, note.Snapshot(reason, a.source, now))
}

// Append adds revisions that another witt made to a note, numbered from
// after+1, with their content, reason, source and time. After 0 creates the
// note with the id. If the note is not at revision after, nothing changes.
func (a *App) Append(ctx context.Context, id string, after int, revisions []core.Revision) (core.Note, error) {
	if !core.ValidShortID(id) {
		return core.Note{}, core.Errorf(core.Invalid, "%q is not a note id", id)
	}
	if after < 0 {
		return core.Note{}, core.Errorf(core.Invalid, "there is no revision %d to append after", after)
	}
	var result core.Note
	err := a.store.InTx(ctx, func(s core.Store) error {
		note, err := s.Note(ctx, a.user.ID, id)
		if errors.Is(err, core.ErrNotFound) {
			note, err = core.EmptyNote(a.user.ID, id), nil
		}
		if err != nil {
			return err
		}
		if note.Revision != after {
			return core.Errorf(core.Conflict, "the note %q is at revision %d, not %d", id, note.Revision, after)
		}
		save := s.SetNote
		if after == 0 {
			save = s.CreateNote
		}
		result, err = appendRevisions(ctx, s, note, revisions, save)
		return err
	})
	if err != nil {
		return core.Note{}, clash(err, id)
	}
	return result, nil
}

// ResolveConflict is for a note changed both here and elsewhere since revision
// common. It keeps the note's text in a new note, which it returns, and makes
// the revisions after common the ones made elsewhere, as Append does. If
// another sync has done that already, nothing changes.
func (a *App) ResolveConflict(ctx context.Context, id string, common int, theirs []core.Revision) (core.Note, error) {
	var kept core.Note
	err := a.store.InTx(ctx, func(s core.Store) error {
		note, err := a.note(ctx, s, id)
		if err != nil {
			return err
		}
		if common < 1 || common > note.Revision {
			return core.Errorf(core.Invalid, "the note %q has no revision %d to keep, the last is %d", id, common, note.Revision)
		}
		if len(theirs) > 0 {
			next, err := s.Revision(ctx, note.ID, common+1)
			if err != nil {
				return err
			}
			if next.Content == theirs[0].Content {
				return core.Errorf(core.Conflict, "the conflict in the note %q is already resolved", id)
			}
		}
		now := now()
		text := note.Content + "\n\nConflict copy of " + id + ", changed here and on the server. #conflict"
		if kept, err = core.NewNote(a.user.ID, text, now); err != nil {
			return err
		}
		if err := a.create(ctx, s, &kept, "sync: conflict with "+id, now); err != nil {
			return err
		}
		base, err := s.Revision(ctx, note.ID, common)
		if err != nil {
			return err
		}
		if err := s.DeleteRevisionsAfter(ctx, note.ID, common); err != nil {
			return err
		}
		_, err = appendRevisions(ctx, s, note.At(base), theirs, s.SetNote)
		return err
	})
	if err != nil {
		return core.Note{}, clash(err, id)
	}
	return kept, nil
}

// appendRevisions saves revisions made elsewhere that follow the note's own.
// save writes the note as it is after them, before the revisions are written.
func appendRevisions(ctx context.Context, s core.Store, note core.Note, revisions []core.Revision, save func(context.Context, core.Note) error) (core.Note, error) {
	if len(revisions) == 0 {
		return core.Note{}, core.Errorf(core.Invalid, "no revisions to append")
	}
	own := make([]core.Revision, len(revisions))
	for i, revision := range revisions {
		var err error
		if own[i], err = note.Append(revision); err != nil {
			return core.Note{}, err
		}
	}
	if err := save(ctx, note); err != nil {
		return core.Note{}, err
	}
	for _, revision := range own {
		if err := s.CreateRevision(ctx, revision); err != nil {
			return core.Note{}, err
		}
	}
	return note, nil
}

// clash turns what the store says when a note was changed or created at the
// same time into an error for the person.
func clash(err error, id string) error {
	switch {
	case errors.Is(err, core.ErrShortIDTaken):
		return core.Errorf(core.Conflict, "the id %q is taken by another note", id)
	case errors.Is(err, core.ErrRevisionConflict), errors.Is(err, core.ErrNotFound):
		return core.Errorf(core.Conflict, "the note %q was changed meanwhile", id)
	}
	return err
}

// Read returns a note.
func (a *App) Read(ctx context.Context, id string) (core.Note, error) {
	return a.note(ctx, a.store, id)
}

// Revision returns a note as it was in a revision, and the revision itself.
func (a *App) Revision(ctx context.Context, id string, number int) (core.Note, core.Revision, error) {
	note, err := a.note(ctx, a.store, id)
	if err != nil {
		return core.Note{}, core.Revision{}, err
	}
	revision, err := a.store.Revision(ctx, note.ID, number)
	if errors.Is(err, core.ErrNotFound) {
		err = core.Errorf(core.NotFound, "the note %q has no revision %d, the last is %d", id, number, note.Revision)
	}
	return note.At(revision), revision, err
}

// History returns the revisions of a note, the newest first.
func (a *App) History(ctx context.Context, id string) ([]core.Revision, error) {
	note, err := a.note(ctx, a.store, id)
	if err != nil {
		return nil, err
	}
	return a.store.Revisions(ctx, note.ID)
}

// Base is the state of a note that an edit started from. A zero field is not
// checked.
type Base struct {
	Revision int
	// Hash is the core.ContentHash of the content. A sync that resolves a
	// conflict can put another text under the same revision number.
	Hash string
}

// Write replaces the content of a note. If the note is not as in base by now,
// nothing is changed. It returns the note as it is after the write.
func (a *App) Write(ctx context.Context, id string, base Base, content, reason string) (core.Note, error) {
	return a.change(ctx, id, reason, func(note *core.Note, now time.Time) (bool, error) {
		before := *note
		changed, err := note.Edit(content, now)
		// Checked after the edit: the same content is not a conflict, so a
		// repeated request is safe.
		if changed {
			return changed, base.check(before)
		}
		return changed, err
	})
}

func (b Base) check(note core.Note) error {
	if b.Revision != 0 && b.Revision != note.Revision {
		return core.Errorf(core.Conflict, "the note was changed meanwhile: it is at revision %d, the edit started from %d", note.Revision, b.Revision)
	}
	if b.Hash != "" && b.Hash != core.ContentHash(note.Content) {
		return core.Errorf(core.Conflict, "the note was changed meanwhile: revision %d has another text than the edit started from", note.Revision)
	}
	return nil
}

// PatchResult tells the caller which edits ran without returning the full note.
type PatchResult struct {
	ID       string      `json:"id"`
	Revision int         `json:"revision"`
	Hash     string      `json:"hash"`
	Changed  bool        `json:"changed"`
	Edits    []core.Edit `json:"edits"`
}

// Patch checks the base before applying edits: append and prepend, for
// example, must not be replayed against a different revision.
func (a *App) Patch(ctx context.Context, id string, base Base, edits []core.Edit, reason string) (PatchResult, error) {
	var changed bool
	note, err := a.change(ctx, id, reason, func(note *core.Note, now time.Time) (bool, error) {
		if err := base.check(*note); err != nil {
			return false, err
		}
		var err error
		changed, err = note.Patch(edits, now)
		return changed, err
	})
	if err != nil {
		return PatchResult{}, err
	}
	return PatchResult{note.ShortID, note.Revision, core.ContentHash(note.Content), changed, edits}, nil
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
		now := now()
		changed, err := edit(&note, now)
		result = note
		if err != nil || !changed {
			return err
		}
		if err := s.UpdateNote(ctx, note); err != nil {
			return err
		}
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
	return a.search(ctx, a.store.Notes, query, tags)
}

// SearchAll is Search that includes the deleted notes, which have DeletedAt.
// It is for sync, which must know the notes that are in the trash.
func (a *App) SearchAll(ctx context.Context, query string, tags []string) ([]core.Note, error) {
	return a.search(ctx, a.store.AllNotes, query, tags)
}

func (a *App) search(ctx context.Context, list func(context.Context, uuid.UUID) ([]core.Note, error), query string, tags []string) ([]core.Note, error) {
	// Unlike LIKE in SQLite, (?i) ignores case in all alphabets. Unlike comparing
	// lowercased text, it also matches letters with several lowercase forms, such
	// as the Greek sigma.
	pattern, err := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
	if err != nil {
		return nil, fmt.Errorf("bad query: %w", err)
	}
	notes, err := list(ctx, a.user.ID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(notes, func(note core.Note) bool {
		return !note.HasTags(tags) || query != "" && !pattern.MatchString(note.Text())
	}), nil
}

// Export returns the notes with their revisions, as they are at one moment.
// Those in the trash are left out.
func (a *App) Export(ctx context.Context) ([]core.NoteHistory, error) {
	var all []core.NoteHistory
	err := a.store.InTx(ctx, func(s core.Store) error {
		notes, err := s.Notes(ctx, a.user.ID)
		if err != nil {
			return err
		}
		for _, note := range notes {
			revisions, err := s.Revisions(ctx, note.ID)
			if err != nil {
				return err
			}
			slices.Reverse(revisions)
			all = append(all, core.NoteHistory{Note: note, Revisions: revisions})
		}
		return nil
	})
	return all, err
}

// Import makes the notes with their short ids and revisions, as Append does.
// A note whose id is taken, also by one in the trash, is left out, and its id
// is returned. If any note is invalid, nothing changes.
func (a *App) Import(ctx context.Context, notes []core.NoteHistory) (skipped []string, err error) {
	err = a.store.InTx(ctx, func(s core.Store) error {
		tx := *a
		tx.store = s
		for _, n := range notes {
			id := n.Note.ShortID
			_, err := tx.Append(ctx, id, 0, n.Revisions)
			if e, ok := errors.AsType[core.Error](err); ok && e.Kind == core.Conflict {
				skipped = append(skipped, id)
				continue
			}
			if err != nil {
				return fmt.Errorf("note %q: %w", id, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return skipped, nil
}

// trashDays is how long a deleted note is listed in the trash.
const trashDays = 30

// Delete puts a note in the trash, as deleted at the time. Its text and
// revisions stay.
func (a *App) Delete(ctx context.Context, id string, at time.Time) error {
	err := a.store.SetDeletedAt(ctx, a.user.ID, id, at)
	if errors.Is(err, core.ErrNotFound) {
		return core.Errorf(core.NotFound, "no note with id %q", id)
	}
	return err
}

// Restore takes a note out of the trash and returns it.
func (a *App) Restore(ctx context.Context, id string) (core.Note, error) {
	var note core.Note
	err := a.store.InTx(ctx, func(s core.Store) error {
		err := s.ClearDeletedAt(ctx, a.user.ID, id)
		if errors.Is(err, core.ErrNotFound) {
			return core.Errorf(core.NotFound, "no deleted note with id %q", id)
		}
		if err != nil {
			return err
		}
		note, err = s.Note(ctx, a.user.ID, id)
		return err
	})
	return note, err
}

// Trash returns the notes deleted in the last 30 days, the most recently
// deleted first. Older ones stay in the store, and Restore still finds them.
func (a *App) Trash(ctx context.Context) ([]core.Note, error) {
	return a.store.DeletedNotes(ctx, a.user.ID, now().AddDate(0, 0, -trashDays))
}

func (a *App) note(ctx context.Context, s core.Store, id string) (core.Note, error) {
	note, err := s.Note(ctx, a.user.ID, id)
	if errors.Is(err, core.ErrNotFound) {
		return core.Note{}, core.Errorf(core.NotFound, "no note with id %q", id)
	}
	return note, err
}

// now is cut to the millisecond, which is what the store keeps.
func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }
