// Package app holds what can be done with notes. Every call acts as the App's
// user.
package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// localUsername is the name of the installation's user until it is claimed.
const localUsername = "local"

// App works on the notes in a store. The ids it takes are short ids.
type App struct {
	store core.Store
	// user is who the App of ForUser acts as. It is the zero User in the App of
	// the installation, whose user each call looks up: a first sync gives the
	// user another id.
	user   core.User
	source string // recorded in the events this App makes
	// actor is who makes the changes, the zero Actor for the one that the source
	// tells.
	actor core.Actor
}

// New returns an App for the installation's user, who is created in a new
// store as a user named "local" without a password. The source is one of the
// core.Source constants, or "" if unknown. Every change the App makes has
// it, and the author that core.ActorOfSource gives for it.
func New(ctx context.Context, store core.Store, source string) (*App, error) {
	_, err := store.Installation(ctx)
	if errors.Is(err, core.ErrNotFound) {
		err = createInstallationUser(ctx, store)
	}
	if err != nil {
		return nil, err
	}
	return &App{store: store, source: source}, nil
}

// createInstallationUser makes the installation's user in one transaction, so
// that two processes that start together make one.
func createInstallationUser(ctx context.Context, store core.Store) error {
	return store.InTx(ctx, func(s core.Store) error {
		// Another process may have just made the user.
		if _, err := s.Installation(ctx); !errors.Is(err, core.ErrNotFound) {
			return err
		}
		// A user named local without the row should not happen; use it if so.
		user, err := s.User(ctx, localUsername)
		if errors.Is(err, core.ErrNotFound) {
			user = core.NewUser(localUsername, now())
			err = s.CreateUser(ctx, user)
		}
		if err != nil {
			return err
		}
		return s.SetInstallation(ctx, user.ID)
	})
}

// ForUser returns an App on the notes of another user, with the same source.
func (a *App) ForUser(user core.User) *App {
	other := *a
	other.user = user
	return &other
}

// WithSource returns an App on the same notes whose changes have another
// source, and the author that it tells.
func (a *App) WithSource(source string) *App {
	other := *a
	other.source, other.actor = source, core.Actor{}
	return &other
}

// WithActor returns an App on the same notes whose changes are by the actor.
func (a *App) WithActor(actor core.Actor) *App {
	other := *a
	other.actor = actor
	return &other
}

// author returns who makes the changes of this App, which acts as the user.
func (a *App) author(user core.User) core.Actor {
	if a.actor == (core.Actor{}) {
		return core.ActorOfSource(a.source, user.ID)
	}
	return a.actor
}

// User returns the user the App acts as.
func (a *App) User(ctx context.Context) (core.User, error) {
	if a.user.ID != uuid.Nil {
		return a.user, nil
	}
	return a.store.Installation(ctx)
}

// inTx runs fn in a transaction, with the user that the App acts as.
func (a *App) inTx(ctx context.Context, fn func(core.Store, core.User) error) error {
	return a.store.InTx(ctx, a.as(ctx, fn))
}

// view is inTx for what only reads, which does not wait for who writes.
func (a *App) view(ctx context.Context, fn func(core.Store, core.User) error) error {
	return a.store.View(ctx, a.as(ctx, fn))
}

// as gives fn the user that the App acts as, who is looked up in the same
// transaction.
func (a *App) as(ctx context.Context, fn func(core.Store, core.User) error) func(core.Store) error {
	return func(s core.Store) error {
		user := a.user
		if user.ID == uuid.Nil {
			var err error
			if user, err = s.Installation(ctx); err != nil {
				return err
			}
		}
		return fn(s, user)
	}
}

// Create makes a note.
func (a *App) Create(ctx context.Context, content, reason string) (core.Note, error) {
	var note core.Note
	err := a.inTx(ctx, func(s core.Store, user core.User) error {
		now := now()
		made, err := core.NewNote(user.ID, content, now)
		if err != nil {
			return err
		}
		note, err = recordNew(ctx, s, made.TextEvent(made.Snapshot(reason, a.author(user), a.source, now)))
		return err
	})
	if err != nil {
		return core.Note{}, err
	}
	return note, nil
}

// recordNew records the note.created of a note that may have any free short id:
// if the one in the event is taken, the note gets another.
func recordNew(ctx context.Context, s core.Store, event core.Event) (core.Note, error) {
	note, err := s.Record(ctx, event)
	for errors.Is(err, core.ErrShortIDTaken) {
		event.Payload.ShortID = core.NewShortID()
		note, err = s.Record(ctx, event)
	}
	return note, err
}

// Accept records an event that another witt made and a sync gives, as it is,
// but in the log of the App's user. An event that is there already changes
// nothing. It returns an error that wraps core.ErrRevisionConflict for one that
// does not follow what is here, core.ErrShortIDTaken for a new note with the
// short id of another, and a core.Error of kind Invalid for one that no note or
// view could have.
func (a *App) Accept(ctx context.Context, event core.Event) error {
	return a.inTx(ctx, func(s core.Store, user core.User) error {
		event.UserID = user.ID
		known, err := s.Event(ctx, event.ID)
		if err == nil {
			if known != event {
				return core.Errorf(core.Invalid, "another event has this id")
			}
			return nil
		}
		if !errors.Is(err, core.ErrNotFound) {
			return err
		}
		if err := event.Check(); err != nil {
			return err
		}
		if event.SubjectType == core.SubjectView {
			return s.RecordView(ctx, event)
		}
		note, err := s.NoteByID(ctx, event.SubjectID)
		if err != nil && !errors.Is(err, core.ErrNotFound) {
			return err
		}
		own := err == nil && note.UserID == user.ID
		switch {
		case event.Kind == core.NoteCreated && err == nil && !own:
			return core.Errorf(core.Invalid, "another note has this id")
		case event.Kind != core.NoteCreated && !own, !note.Follows(event):
			return core.ErrRevisionConflict
		}
		// What the store would refuse, told apart from a failure of the store.
		if _, err := core.Apply(note, event); err != nil {
			return core.Errorf(core.Invalid, "%v", err)
		}
		_, err = s.Record(ctx, event)
		return err
	})
}

// EventsAfter returns the events of the user that follow the one with the
// number and the receipt, at most limit of them, in the order of their numbers.
// Number 0 is before the first. If there is no event with this number and
// receipt, it returns a core.Error of kind Conflict: the number is from a
// database that this one no longer is.
func (a *App) EventsAfter(ctx context.Context, after int64, receipt string, limit int) (events []core.Event, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		if after > 0 {
			have, err := s.Receipt(ctx, user.ID, after)
			if err != nil && !errors.Is(err, core.ErrNotFound) {
				return err
			}
			if err != nil || have != receipt {
				return core.Errorf(core.Conflict, "There is no event %d with this receipt.", after)
			}
		}
		events, err = s.EventsAfter(ctx, user.ID, after, limit)
		return err
	})
	return events, err
}

// Read returns a note.
func (a *App) Read(ctx context.Context, id string) (note core.Note, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		note, err = a.note(ctx, s, user, id)
		return err
	})
	return note, err
}

// Revision returns a note as it was in a revision, and the revision itself, with
// its author as nameActors has it.
func (a *App) Revision(ctx context.Context, id string, number int) (note core.Note, revision core.Revision, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		latest, err := a.note(ctx, s, user, id)
		if err != nil {
			return err
		}
		revision, err = s.Revision(ctx, user.ID, latest.ID, number)
		if errors.Is(err, core.ErrNotFound) {
			return core.Errorf(core.NotFound, "the note %q has no revision %d, the last is %d", id, number, latest.Revision)
		}
		if err != nil {
			return err
		}
		note = latest.At(revision)
		return nameActors(ctx, s, user)(&revision.Actor)
	})
	if err != nil {
		return core.Note{}, core.Revision{}, err
	}
	return note, revision, nil
}

// History returns the revisions of a note, the newest first, with their authors
// as nameActors has them.
func (a *App) History(ctx context.Context, id string) (revisions []core.Revision, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		note, err := a.note(ctx, s, user, id)
		if err != nil {
			return err
		}
		if revisions, err = s.Revisions(ctx, user.ID, note.ID); err != nil {
			return err
		}
		name := nameActors(ctx, s, user)
		for i := range revisions {
			if err := name(&revisions[i].Actor); err != nil {
				return err
			}
		}
		return nil
	})
	return revisions, err
}

// readWait is how long RecordRead waits for the database.
const readWait = 500 * time.Millisecond

// RecordRead records that the author of this App has read a revision of a note.
// Reading must not wait for it, so it gives up if the database is not free
// within half a second.
func (a *App) RecordRead(ctx context.Context, id string, revision int) error {
	ctx, cancel := context.WithTimeout(ctx, readWait)
	defer cancel()
	return a.inTx(ctx, func(s core.Store, user core.User) error {
		note, err := a.note(ctx, s, user, id)
		if err != nil {
			return err
		}
		text, err := s.TextEventID(ctx, user.ID, note.ID, revision)
		if errors.Is(err, core.ErrNotFound) {
			return core.Errorf(core.NotFound, "the note %q has no revision %d, the last is %d", id, revision, note.Revision)
		}
		if err != nil {
			return err
		}
		_, err = s.Record(ctx, note.ReadEvent(text, a.author(user), a.source, now()))
		return err
	})
}

// Reads returns how often each author has read a note, the App's user first.
// The authors are as nameActors has them.
func (a *App) Reads(ctx context.Context, id string) (reads []core.ReadCount, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		note, err := a.note(ctx, s, user, id)
		if err != nil {
			return err
		}
		if reads, err = s.ReadCounts(ctx, user.ID, note.ID); err != nil {
			return err
		}
		name := nameActors(ctx, s, user)
		for i := range reads {
			if err := name(&reads[i].Actor); err != nil {
				return err
			}
		}
		return nil
	})
	return reads, err
}

// anotherPerson stands for the name of a person that this witt does not know. No
// username has a space.
const anotherPerson = "another person"

// nameActors returns a function that gives an actor the id that people know it
// by. A person gets their username, and the user who asks gets none.
func nameActors(ctx context.Context, s core.Store, user core.User) func(*core.Actor) error {
	names := map[string]string{user.ID.String(): ""}
	return func(actor *core.Actor) error {
		if actor.Type != core.ActorUser {
			return nil
		}
		name, found := names[actor.ID]
		if !found {
			var err error
			name, err = s.Username(ctx, actor.ID)
			if errors.Is(err, core.ErrNotFound) {
				name, err = anotherPerson, nil
			}
			if err != nil {
				return err
			}
			names[actor.ID] = name
		}
		actor.ID = name
		return nil
	}
}

// Unread returns the ids of the notes that somebody else has made or changed and
// the App's user has not read since, see core.Store.
func (a *App) Unread(ctx context.Context) (ids []uuid.UUID, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		ids, err = s.UnreadNotes(ctx, user.ID)
		return err
	})
	return ids, err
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

// Merge is Write for an edit that started from the text base: what was changed
// in the note since then stays, see core.Note.Merge. It returns a core.Error of
// kind Conflict, and changes nothing, if both changed the same lines.
func (a *App) Merge(ctx context.Context, id, base, content, reason string) (core.Note, error) {
	return a.change(ctx, id, reason, func(note *core.Note, now time.Time) (bool, error) {
		return note.Merge(base, content, now)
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

// change records the revision that edit gives a note, if edit reports that the
// note has changed. It returns the note as it is after that.
func (a *App) change(ctx context.Context, id, reason string, edit func(*core.Note, time.Time) (bool, error)) (core.Note, error) {
	var result core.Note
	err := a.inTx(ctx, func(s core.Store, user core.User) error {
		note, err := a.note(ctx, s, user, id)
		if err != nil {
			return err
		}
		now := now()
		changed, err := edit(&note, now)
		result = note
		if err != nil || !changed {
			return err
		}
		result, err = s.Record(ctx, note.TextEvent(note.Snapshot(reason, a.author(user), a.source, now)))
		return err
	})
	if err != nil {
		return core.Note{}, err
	}
	return result, nil
}

// Search returns the notes that answer the query, see core.Search, and have all
// of the tags. Without a query the most recently updated come first.
func (a *App) Search(ctx context.Context, query string, tags []string) ([]core.Found, error) {
	var notes []core.Note
	err := a.view(ctx, func(s core.Store, user core.User) (err error) {
		notes, err = s.Notes(ctx, user.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	notes = slices.DeleteFunc(notes, func(note core.Note) bool { return !note.HasTags(tags) })
	return core.Search(notes, query), nil
}

// Export returns the notes with their revisions, as they are at one moment.
// Those in the trash are left out.
func (a *App) Export(ctx context.Context) ([]core.NoteHistory, error) {
	var all []core.NoteHistory
	err := a.inTx(ctx, func(s core.Store, user core.User) error {
		notes, err := s.Notes(ctx, user.ID)
		if err != nil {
			return err
		}
		for _, note := range notes {
			revisions, err := s.Revisions(ctx, user.ID, note.ID)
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

// Import makes the notes with their short ids and revisions, each with its
// content, reason, source, author and time. A note whose id is taken, also by
// one in the trash, is left out, and its id is returned. If any note is invalid,
// nothing changes.
func (a *App) Import(ctx context.Context, notes []core.NoteHistory) (skipped []string, err error) {
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		for _, n := range notes {
			id := n.Note.ShortID
			err := importNote(ctx, s, user, id, n.Revisions)
			if errors.Is(err, core.ErrShortIDTaken) {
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

// importNote makes a note of revisions made elsewhere. It returns
// core.ErrShortIDTaken, and changes nothing, if the user has a note with the id.
func importNote(ctx context.Context, s core.Store, user core.User, id string, revisions []core.Revision) error {
	if !core.ValidShortID(id) {
		return core.Errorf(core.Invalid, "%q is not a note id", id)
	}
	if _, err := s.Note(ctx, user.ID, id); err == nil {
		return core.ErrShortIDTaken
	} else if !errors.Is(err, core.ErrNotFound) {
		return err
	}
	if len(revisions) == 0 {
		return core.Errorf(core.Invalid, "no revisions to append")
	}
	note := core.EmptyNote(user.ID, id)
	for _, revision := range revisions {
		own, err := note.Append(revision)
		if err != nil {
			return err
		}
		if note, err = s.Record(ctx, note.TextEvent(own)); err != nil {
			return err
		}
	}
	return nil
}

// trashDays is how long a deleted note is listed in the trash.
const trashDays = 30

// Delete puts a note in the trash, as deleted at the time. Its text and
// revisions stay.
func (a *App) Delete(ctx context.Context, id string, at time.Time) error {
	return a.inTx(ctx, func(s core.Store, user core.User) error {
		note, err := a.note(ctx, s, user, id)
		if err != nil {
			return err
		}
		_, err = s.Record(ctx, note.TrashEvent(core.NoteDeleted, a.author(user), a.source, at))
		return err
	})
}

// Restore takes a note out of the trash and returns it.
func (a *App) Restore(ctx context.Context, id string) (core.Note, error) {
	var note core.Note
	err := a.inTx(ctx, func(s core.Store, user core.User) error {
		deleted, err := s.DeletedNote(ctx, user.ID, id)
		if errors.Is(err, core.ErrNotFound) {
			return core.Errorf(core.NotFound, "no deleted note with id %q", id)
		}
		if err != nil {
			return err
		}
		note, err = s.Record(ctx, deleted.TrashEvent(core.NoteRestored, a.author(user), a.source, now()))
		return err
	})
	return note, err
}

// Trash returns the notes deleted in the last 30 days, the most recently
// deleted first. Older ones stay in the store, and Restore still finds them.
func (a *App) Trash(ctx context.Context) (notes []core.Note, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		notes, err = s.DeletedNotes(ctx, user.ID, now().AddDate(0, 0, -trashDays))
		return err
	})
	return notes, err
}

func (a *App) note(ctx context.Context, s core.Store, user core.User, id string) (core.Note, error) {
	note, err := s.Note(ctx, user.ID, id)
	if errors.Is(err, core.ErrNotFound) {
		return core.Note{}, core.Errorf(core.NotFound, "no note with id %q", id)
	}
	return note, err
}

// now is cut to the millisecond, which is what the store keeps.
func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }
