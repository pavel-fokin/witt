package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// A shared note is in the log of its owner. The witt of the owner gets what its
// members do with the rest of the log. The witt of a member has a log of its own
// for the note, with the owner's numbers, and exchanges it note by note.

// SharedNotes returns the shared notes that the App's user has, for their witt.
func (a *App) SharedNotes(ctx context.Context) (notes []core.SharedNote, err error) {
	notes = []core.SharedNote{} // not nil, which says nothing of sharing
	err = a.view(ctx, func(s core.Store, user core.User) error {
		members, err := s.Members(ctx, user.ID)
		if err != nil {
			return err
		}
		for _, member := range members {
			at := slices.IndexFunc(notes, func(n core.SharedNote) bool { return n.ID == member.NoteID })
			if at < 0 {
				note, err := s.NoteByID(ctx, member.NoteID)
				if err != nil {
					return err
				}
				shared := core.SharedNote{ID: note.ID, ShortID: note.ShortID, OwnerID: note.UserID}
				if shared.Seq, shared.Receipt, err = s.LastNoteNumber(ctx, note.ID); err != nil {
					return err
				}
				at, notes = len(notes), append(notes, shared)
			}
			notes[at].MemberIDs = append(notes[at].MemberIDs, member.UserID)
		}
		return nil
	})
	return notes, err
}

// NoteEventsAfter is EventsAfter for the events of one note that is shared with
// the App's user. Without that it is NotFound, but still Conflict for an event that
// is not here: who has its receipt had the note, and learns whether this database
// has lost what they did in it.
func (a *App) NoteEventsAfter(ctx context.Context, noteID uuid.UUID, after int64, receipt string, limit int) (events []core.Event, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		if after > 0 {
			last, err := s.NoteEventsAfter(ctx, noteID, after-1, 1)
			if err != nil {
				return err
			}
			if len(last) == 0 || last[0].Seq != after || last[0].Receipt != receipt {
				return errNoEvent(after)
			}
		}
		if member, err := s.IsMember(ctx, noteID, user.ID); err != nil {
			return err
		} else if !member {
			return core.Errorf(core.NotFound, "This note is not shared with you.")
		}
		events, err = s.NoteEventsAfter(ctx, noteID, after, limit)
		return err
	})
	return events, err
}

// PeopleOf returns the usernames of all who did the events, whose agents did, or
// who have the notes, but for the App's user.
func (a *App) PeopleOf(ctx context.Context, events []core.Event, notes []core.SharedNote) (people map[uuid.UUID]string, err error) {
	ids := map[uuid.UUID]bool{}
	for _, event := range events {
		ids[event.Account] = true
		if event.Actor.Type == core.ActorUser {
			id, _ := uuid.Parse(event.Actor.ID)
			ids[id] = true
		}
	}
	for _, note := range notes {
		ids[note.OwnerID] = true
		for _, id := range note.MemberIDs {
			ids[id] = true
		}
	}
	people = map[uuid.UUID]string{}
	err = a.view(ctx, func(s core.Store, user core.User) error {
		delete(ids, uuid.Nil)
		delete(ids, user.ID)
		for id := range ids {
			name, err := s.Username(ctx, id.String())
			if errors.Is(err, core.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			people[id] = name
		}
		return nil
	})
	return people, err
}

// KeepPeople keeps the usernames that the server gives to the account, which is
// that of Take.
func (a *App) KeepPeople(ctx context.Context, account uuid.UUID, people map[uuid.UUID]string) error {
	if len(people) == 0 {
		return nil
	}
	return a.inTx(ctx, func(s core.Store, user core.User) error {
		if state, _, err := s.SyncState(ctx); err != nil {
			return err
		} else if state == core.SyncJoined && user.ID != account {
			return ErrOtherAccount
		}
		for id, username := range people {
			if err := s.KeepPerson(ctx, id, username, now()); err != nil {
				return err
			}
		}
		return nil
	})
}

// Departed returns the notes of others that the App's user has here and that are
// not among those that the server has as shared.
func (a *App) Departed(ctx context.Context, notes []core.SharedNote) (ids []uuid.UUID, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		members, err := s.Members(ctx, user.ID)
		for _, member := range members {
			if member.UserID == user.ID && !isShared(notes, member) {
				ids = append(ids, member.NoteID)
			}
		}
		return err
	})
	return ids, err
}

// isShared reports whether the member has their note among these.
func isShared(notes []core.SharedNote, member core.Member) bool {
	return slices.ContainsFunc(notes, func(n core.SharedNote) bool {
		return n.ID == member.NoteID && slices.Contains(n.MemberIDs, member.UserID)
	})
}

// TakeShared makes the notes that the server has as shared those that are shared
// here, for the account and asked for at the mark as Take has them. It returns those
// of others that have events there which are not here. A note that is no longer
// shared with the user goes, and if it has edits that the server never got, or has
// lost as in the notes lost, its text stays in a note of the user's own. The warnings
// tell about that.
func (a *App) TakeShared(ctx context.Context, asked Mark, account uuid.UUID, notes []core.SharedNote, lost []uuid.UUID) (behind []core.SharedNote, warnings []string, err error) {
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		if user.ID != account {
			return ErrMoved
		}
		// Another sync can know of a later change than this page.
		if state, err := sharedState(ctx, s, user); err != nil {
			return err
		} else if state != asked.Shared {
			return ErrMoved
		}
		here, err := s.Members(ctx, user.ID)
		if err != nil {
			return err
		}
		for _, member := range here {
			if isShared(notes, member) {
				continue
			}
			if err := s.RemoveMember(ctx, member.NoteID, member.UserID, now()); err != nil {
				return err
			}
			if member.UserID != user.ID {
				continue
			}
			var has int64 = math.MaxInt64
			if slices.Contains(lost, member.NoteID) {
				has = 0
			}
			note, kept, err := a.drop(ctx, s, user, member.NoteID, has)
			if err != nil {
				return err
			}
			if kept != "" {
				warnings = append(warnings, fmt.Sprintf("note %s is no longer shared with you; the server never got your last changes of it, so its text is now in your note %s", note.ShortID, kept))
			}
		}
		for _, shared := range notes {
			for _, id := range shared.MemberIDs {
				if slices.ContainsFunc(here, func(m core.Member) bool { return m.NoteID == shared.ID && m.UserID == id }) {
					continue
				}
				if err := s.AddMember(ctx, shared.ID, shared.ShortID, id, now()); err != nil {
					return err
				}
			}
			if shared.OwnerID == user.ID {
				continue
			}
			seq, receipt, err := s.LastNoteNumber(ctx, shared.ID)
			if err != nil {
				return err
			}
			if seq != shared.Seq || receipt != shared.Receipt {
				behind = append(behind, shared)
			}
		}
		return nil
	})
	return behind, warnings, err
}

// PutBack ends the sharing of all notes of the App's user, and returns an error of
// kind Conflict. It is for a server that was put back to an earlier state, which a
// witt of the user tells by an event that the server does not have. With whom the
// user shared notes then can be others than now, and would get what that witt gives
// back. So the user says anew who has a note.
func (a *App) PutBack(ctx context.Context, seq int64) error {
	err := a.inTx(ctx, func(s core.Store, user core.User) error { return s.EndSharingOf(ctx, user.ID, now()) })
	if err != nil {
		return err
	}
	return errNoEvent(seq)
}

// drop removes a note of another person from here. If the user has edited it and
// the server does not have that, as it never got the edit or has only the events up
// to the number has, the text becomes a note of the user's own, whose short id is
// kept, or else "".
func (a *App) drop(ctx context.Context, s core.Store, user core.User, noteID uuid.UUID, has int64) (note core.Note, kept string, err error) {
	if note, err = s.NoteByID(ctx, noteID); err != nil {
		return core.Note{}, "", err
	}
	events, err := s.NoteEvents(ctx, note.UserID, note.ID)
	if err != nil {
		return core.Note{}, "", err
	}
	ids := make([]uuid.UUID, len(events))
	lost := false
	for i, event := range events {
		ids[i] = event.ID
		lost = lost || event.Chain() == core.TextChain && event.Account == user.ID && (event.Seq == 0 || event.Seq > has)
	}
	if err := s.RemoveEvents(ctx, note.UserID, note.ID, ids); err != nil || !lost {
		return note, "", err
	}
	own := core.EmptyNote(user.ID, core.NewShortID())
	copied, err := recordNew(ctx, s, own.TextEvent(core.Revision{
		Number: 1, Content: note.Content, Reason: "sync: changes of the shared note " + note.ShortID + " that the server does not have",
		Source: a.source, Actor: core.Actor{Type: core.ActorWitt}, CreatedAt: now(),
	}))
	return note, copied.ShortID, err
}

// NoteMark is Mark for one note that is shared with the App's user.
func (a *App) NoteMark(ctx context.Context, noteID uuid.UUID) (mark Mark, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		mark.Seq, mark.Receipt, err = s.LastNoteNumber(ctx, noteID)
		return err
	})
	return mark, err
}

// ErrNumberTaken is for an event of a shared note whose number another event of its
// owner has here. The server was put back to an earlier state and has gone on, and
// what it has lost, which is of another note, is still here.
var ErrNumberTaken = errors.New("the server has another event with a number that is here")

// TakeNote is Take for a page of events of one shared note.
func (a *App) TakeNote(ctx context.Context, asked Mark, note core.SharedNote, events []core.Event) (warnings []string, err error) {
	var unknown error
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		if err := sameNoteMark(ctx, s, note.ID, asked); err != nil {
			return err
		}
		for _, event := range events {
			if receipt, err := s.Receipt(ctx, note.OwnerID, event.Seq); err == nil && receipt != event.Receipt {
				return ErrNumberTaken
			} else if err != nil && !errors.Is(err, core.ErrNotFound) {
				return err
			}
		}
		warnings, unknown, err = a.takeAll(ctx, s, user, note.OwnerID, events)
		return err
	})
	if err != nil {
		return nil, err
	}
	return warnings, unknown
}

// ForgetNote is Forget for one shared note, as the server tells of it. What is
// here of it goes, as what the server has lost is for the witt of its owner to give
// back. That one may not have the edits of the user.
func (a *App) ForgetNote(ctx context.Context, asked Mark, shared core.SharedNote) (warning string, err error) {
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		if err := sameNoteMark(ctx, s, shared.ID, asked); err != nil {
			return err
		}
		// It has those up to its last one if that is here. Otherwise it has gone on
		// since, and which it has is not known.
		has := shared.Seq
		if receipt, err := s.Receipt(ctx, shared.OwnerID, has); err != nil && !errors.Is(err, core.ErrNotFound) {
			return err
		} else if err != nil || receipt != shared.Receipt {
			has = 0
		}
		note, kept, err := a.drop(ctx, s, user, shared.ID, has)
		if kept != "" {
			warning = fmt.Sprintf("the server was put back to an earlier state, maybe without your last changes of note %s, so its text from here is now in your note %s", note.ShortID, kept)
		}
		return err
	})
	return warning, err
}

func sameNoteMark(ctx context.Context, s core.Store, noteID uuid.UUID, asked Mark) error {
	seq, receipt, err := s.LastNoteNumber(ctx, noteID)
	if err == nil && (Mark{Seq: seq, Receipt: receipt}) != asked {
		err = ErrMoved
	}
	return err
}
