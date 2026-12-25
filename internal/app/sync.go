package app

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// What stops a sync, with the notes as they were.
var (
	// ErrMoved is for a page that was asked for before another sync went on: it
	// is to be asked for again.
	ErrMoved        = errors.New("another sync has gone on meanwhile")
	ErrOldDatabase  = errors.New("this database is from before witt could exchange events, so it does not sync: see https://github.com/pavel-fokin/witt/blob/main/docs/cli.md#a-database-from-before-the-exchange-of-events")
	ErrOtherAccount = errors.New("this database belongs to another account than the remote leads to, so nothing was synced")
	ErrNeedsUpdate  = errors.New("the server has a change that this witt does not know: update witt")
)

// Mark is where the exchange of events has got to.
type Mark struct {
	Seq     int64  // the largest number of an event here, 0 if none has one
	Receipt string // the receipt of that event
	Resets  int64  // how many times the numbers were cleared
}

// Mark returns where to ask the server to go on from. It returns
// ErrOldDatabase for a database that must not sync.
func (a *App) Mark(ctx context.Context) (mark Mark, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		mark, _, err = markOf(ctx, s, user)
		return err
	})
	return mark, err
}

func markOf(ctx context.Context, s core.Store, user core.User) (mark Mark, state string, err error) {
	if state, mark.Resets, err = s.SyncState(ctx); err != nil {
		return Mark{}, "", err
	}
	if state == core.SyncOld {
		return Mark{}, "", ErrOldDatabase
	}
	mark.Seq, mark.Receipt, err = s.LastNumbered(ctx, user.ID)
	return mark, state, err
}

// Take applies a page of the server's events, in their order, asked for at the
// mark, in one transaction. The account is the server's user: the first page
// gives its id to the user here, and another account is refused with
// ErrOtherAccount. If the mark has changed, it returns ErrMoved.
//
// An event that is here gets its number. One that is not is applied, and if
// local events without a number are in its way, they are settled: text goes to
// a new note, which the server is yet to get; changes of the trash and of the
// archive are dropped; a note that has the short id of the server's gets
// another. It returns what the person should know about that.
//
// At an event of a kind that this witt does not know, it keeps those before it
// and returns ErrNeedsUpdate.
func (a *App) Take(ctx context.Context, asked Mark, account uuid.UUID, events []core.Event) (warnings []string, err error) {
	var unknown error
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		mark, state, err := markOf(ctx, s, user)
		if err != nil {
			return err
		}
		if mark != asked {
			return ErrMoved
		}
		switch {
		case account == uuid.Nil:
			return errors.New("the server does not say whose events it gives")
		case state == core.SyncNew:
			if err := s.Join(ctx, account); err != nil {
				return err
			}
			user.ID = account
		case user.ID != account:
			return ErrOtherAccount
		}
		var archived []uuid.UUID // the notes that this page archives
		for _, event := range events {
			event.UserID = user.ID
			if event.Kind == core.NoteArchived && !slices.Contains(archived, event.SubjectID) {
				_, err := s.Event(ctx, event.ID)
				if errors.Is(err, core.ErrNotFound) {
					archived = append(archived, event.SubjectID)
				} else if err != nil {
					return err
				}
			}
			warning, err := a.take(ctx, s, user, event)
			if errors.Is(err, ErrNeedsUpdate) {
				unknown = err
				break
			}
			if err != nil {
				return fmt.Errorf("change %s of the server cannot be applied: %w", event.ID, err)
			}
			if warning != "" {
				warnings = append(warnings, warning)
			}
		}
		// Only now, as a note may have come out of the archive again.
		for _, id := range archived {
			warning, err := editedMeanwhile(ctx, s, user, id)
			if err != nil {
				return err
			}
			if warning != "" {
				warnings = append(warnings, warning)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return warnings, unknown
}

// take applies one event of the server.
func (a *App) take(ctx context.Context, s core.Store, user core.User, event core.Event) (warning string, err error) {
	seq, receipt := event.Seq, event.Receipt
	event.Seq, event.Receipt = 0, ""
	if seq <= 0 || receipt == "" {
		return "", errors.New("it has no number")
	}
	known, err := s.Event(ctx, event.ID)
	if err == nil {
		if known != event {
			return "", errors.New("the one here with this id is another")
		}
		return "", s.SetNumber(ctx, event.ID, seq, receipt)
	}
	if !errors.Is(err, core.ErrNotFound) {
		return "", err
	}
	if err := event.Check(); err != nil {
		return "", fmt.Errorf("%w (%v)", ErrNeedsUpdate, err)
	}
	if event.SubjectType == core.SubjectView {
		if err := s.RecordView(ctx, event); err != nil {
			return "", err
		}
		return "", s.SetNumber(ctx, event.ID, seq, receipt)
	}

	note, err := s.NoteByID(ctx, event.SubjectID)
	found := err == nil
	if err != nil && !errors.Is(err, core.ErrNotFound) {
		return "", err
	}
	switch {
	case event.Kind == core.NoteCreated && found:
		return "", errors.New("another note here has this id")
	case event.Kind == core.NoteCreated:
		warning, err = a.takeNew(ctx, s, user, event)
	case !found || note.UserID != user.ID:
		return "", errors.New("its note is not here")
	case !note.Follows(event):
		warning, err = a.settle(ctx, s, user, note, event)
	default:
		_, err = s.Record(ctx, event)
	}
	if err != nil {
		return "", err
	}
	return warning, s.SetNumber(ctx, event.ID, seq, receipt)
}

// editedMeanwhile returns the warning for a note that a sync has archived, if an
// agent has changed its text here before that was known: the change is kept, but
// the person does not see the note in their lists.
func editedMeanwhile(ctx context.Context, s core.Store, user core.User, noteID uuid.UUID) (string, error) {
	note, err := s.NoteByID(ctx, noteID)
	if errors.Is(err, core.ErrNotFound) {
		return "", nil
	}
	if err != nil || !note.Archived() {
		return "", err
	}
	events, err := s.NoteEvents(ctx, user.ID, note.ID)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(events, func(own core.Event) bool {
		return own.Chain() == core.TextChain && own.Seq == 0 && own.Actor.Type != core.ActorUser
	}) {
		return "", nil
	}
	return fmt.Sprintf("the person has archived note %s, so they may not see that it was changed: tell them", note.ShortID), nil
}

// takeNew records a new note of the server. A note here that the server does
// not have and that has the same short id becomes a new note with another.
func (a *App) takeNew(ctx context.Context, s core.Store, user core.User, event core.Event) (warning string, err error) {
	id := event.Payload.ShortID
	local, err := s.Note(ctx, user.ID, id)
	if errors.Is(err, core.ErrNotFound) {
		local, err = s.DeletedNote(ctx, user.ID, id)
	}
	if errors.Is(err, core.ErrNotFound) {
		_, err = s.Record(ctx, event)
		return "", err
	}
	if err != nil {
		return "", err
	}
	mine, err := s.NoteEvents(ctx, user.ID, local.ID)
	if err != nil {
		return "", err
	}
	if err := takeOut(ctx, s, user, local.ID, mine); err != nil {
		return "", err
	}
	// The server's first, so that the other does not get its id again.
	if _, err := s.Record(ctx, event); err != nil {
		return "", err
	}
	renamed, err := recordAnew(ctx, s, mine)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("another note on the server has the id %s, so your note %s is now %s; links to %s lead to the server's note",
		id, id, renamed.ShortID, id), nil
}

// takeOut removes events that the server does not have, which the caller
// records anew or drops.
func takeOut(ctx context.Context, s core.Store, user core.User, noteID uuid.UUID, events []core.Event) error {
	ids := make([]uuid.UUID, len(events))
	for i, event := range events {
		// One with a number is on the server, which then has no other in its
		// place: the log here is not what a sync has made.
		if event.Seq != 0 {
			return errors.New("it does not go with what the server has given before")
		}
		ids[i] = event.ID
	}
	return s.RemoveEvents(ctx, user.ID, noteID, ids)
}

// settle records an event of the server that does not follow what is here:
// local events that the server does not have follow the same one.
func (a *App) settle(ctx context.Context, s core.Store, user core.User, note core.Note, event core.Event) (warning string, err error) {
	all, err := s.NoteEvents(ctx, user.ID, note.ID)
	if err != nil {
		return "", err
	}
	// Those of its chain after its parent. The first of the trash or the archive
	// has none.
	var mine []core.Event
	after := event.ParentID == uuid.Nil
	for _, own := range all {
		if own.Chain() != event.Chain() {
			continue
		}
		if after {
			mine = append(mine, own)
		}
		after = after || own.ID == event.ParentID
	}
	if len(mine) == 0 {
		return "", errors.New("it follows a change that is not here")
	}
	if err := takeOut(ctx, s, user, note.ID, mine); err != nil {
		return "", err
	}
	if _, err := s.Record(ctx, event); err != nil {
		return "", err
	}
	if event.Chain() != core.TextChain {
		return "", nil
	}
	kept, err := a.copyOf(ctx, s, note, mine)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("note %s was changed here and on the server: it now has the server's text, and yours is in note %s",
		note.ShortID, kept.ShortID), nil
}

// copyOf makes a new note of the edits of a note that were taken out, each as
// it was made, and one more by witt that says where they are from.
func (a *App) copyOf(ctx context.Context, s core.Store, note core.Note, edits []core.Event) (core.Note, error) {
	last := edits[len(edits)-1]
	note.TextEventID = last.ID
	edits = append(slices.Clone(edits), note.TextEvent(core.Revision{
		Content:   last.Payload.Content + "\n\nConflict copy of " + note.ShortID + ", changed here and on the server. #conflict",
		Reason:    "sync: conflict with " + note.ShortID,
		Source:    a.source,
		Actor:     core.Actor{Type: core.ActorWitt},
		CreatedAt: now(),
	}))
	for i := range edits {
		edits[i].Payload.Revision = i + 1
	}
	edits[0].Kind = core.NoteCreated
	return recordAnew(ctx, s, edits)
}

// recordAnew records events of one note, its note.created first, as those of a
// new note: with new ids, each parent and read text being the new one, and
// with a free short id. It returns that note.
func recordAnew(ctx context.Context, s core.Store, events []core.Event) (note core.Note, err error) {
	noteID := uuid.Must(uuid.NewV7())
	ids := map[uuid.UUID]uuid.UUID{}
	for _, event := range events {
		id := uuid.Must(uuid.NewV7())
		ids[event.ID], event.ID, event.SubjectID = id, id, noteID
		// The first of a chain, and of the copy, has no parent among them.
		event.ParentID = ids[event.ParentID]
		if read, ok := ids[event.Payload.TextEventID]; ok {
			event.Payload.TextEventID = read
		}
		if event.Kind == core.NoteCreated {
			event.Payload.ShortID = core.NewShortID()
			note, err = recordNew(ctx, s, event)
		} else {
			note, err = s.Record(ctx, event)
		}
		if err != nil {
			return core.Note{}, err
		}
	}
	return note, nil
}

// Forget clears the numbers of all events, for a server that no longer has the
// one at the mark: it was put back from a copy, and a sync goes through all of
// its events again. If the mark has changed, it returns ErrMoved.
func (a *App) Forget(ctx context.Context, asked Mark) error {
	return a.inTx(ctx, func(s core.Store, user core.User) error {
		mark, _, err := markOf(ctx, s, user)
		if err != nil {
			return err
		}
		if mark != asked {
			return ErrMoved
		}
		return s.ClearNumbers(ctx, user.ID)
	})
}

// Ungiven returns the account of this database and the events that the server
// has not accepted, each after those it needs there.
func (a *App) Ungiven(ctx context.Context) (account uuid.UUID, events []core.Event, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		account = user.ID
		events, err = s.Unnumbered(ctx, user.ID)
		return err
	})
	return account, events, err
}

// ShortID returns the id that people call the note with this UUID by.
func (a *App) ShortID(ctx context.Context, noteID uuid.UUID) (string, error) {
	note, err := a.store.NoteByID(ctx, noteID)
	return note.ShortID, err
}
