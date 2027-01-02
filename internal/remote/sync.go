package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

// One request gives the server at most givenEvents events, or about
// givenBytes of them, but always one: as few as in a page, so that some come
// through a slow line before the time is up.
const (
	givenEvents = 100
	givenBytes  = 128 << 10
)

// Sync exchanges events with the server until each side has those of the
// other: it takes what is new there, settles what clashes with what was made
// here, gives what the server has not accepted and takes once more, which
// brings the numbers of what it gave. The notes that others share with the
// account are exchanged too, each in the log of its owner.
//
// It returns an error, with the warnings so far, if the server cannot be
// reached, ctx is done or it cannot go on. What was taken or given before that
// stays so, and the next sync goes on from there.
func Sync(ctx context.Context, a *app.App, c *Client) (warnings []string, err error) {
	s := &exchange{a: a, c: c}
	err = s.run(ctx)
	// A statement that ctx has stopped can fail with another error.
	if err != nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	var network *url.Error
	switch {
	case err == nil:
	// These say all there is to say.
	case errors.Is(err, app.ErrOldDatabase), errors.Is(err, app.ErrOtherAccount), errors.Is(err, app.ErrNeedsUpdate):
	case s.answered && (ctx.Err() != nil || errors.As(err, &network)):
		err = fmt.Errorf("sync stopped before it was done, the next one goes on: %w", err)
	default:
		err = fmt.Errorf("sync with the server failed: %w", err)
	}
	return s.warnings, err
}

// exchange is one sync.
type exchange struct {
	a        *app.App
	c        *Client
	warnings []string
	answered bool // whether the server has answered with events
}

func (s *exchange) run(ctx context.Context) error {
	if err := s.take(ctx); err != nil {
		return err
	}
	gave, err := s.give(ctx)
	if err != nil || !gave {
		return err
	}
	return s.take(ctx)
}

// take takes pages after the last event known until there are no more, and then
// what is new of the notes that others share.
func (s *exchange) take(ctx context.Context) error {
	for {
		mark, err := s.a.Mark(ctx)
		if err != nil {
			return err
		}
		user, err := s.a.User(ctx)
		if err != nil {
			return err
		}
		page, err := s.c.Events(ctx, user.ID, mark.Seq, mark.Receipt)
		if errors.Is(err, ErrPutBack) && mark.Seq > 0 {
			if err := s.forget(ctx, mark); err != nil && !errors.Is(err, app.ErrMoved) {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		s.answered = true
		more, err := s.apply(ctx, page, func(events []core.Event) ([]string, error) {
			return s.a.Take(ctx, mark, page.UserID, events)
		})
		if err != nil {
			return err
		}
		if more {
			continue
		}
		if page.Shared == nil {
			return nil
		}
		if err := s.takeShared(ctx, mark, page.UserID, page.Shared); !errors.Is(err, app.ErrMoved) {
			return err
		}
	}
}

// forget starts anew with a server that was put back to an earlier state, which has
// ended the sharing of all notes of the account.
func (s *exchange) forget(ctx context.Context, mark app.Mark) error {
	shared, err := s.a.Shared(ctx)
	if err != nil {
		return err
	}
	if err := s.a.Forget(ctx, mark); err != nil {
		return err
	}
	for _, sharing := range shared {
		if sharing.Owner == "" {
			s.warnings = append(s.warnings, "the server was put back to an earlier state, so your notes are no longer shared with anyone: share them again there")
			break
		}
	}
	return nil
}

// apply keeps what a page of events has, with take for the events themselves, and
// reports whether there is another page to ask for.
func (s *exchange) apply(ctx context.Context, page Page, take func([]core.Event) ([]string, error)) (more bool, err error) {
	// Those before an event that cannot be read are still taken.
	var events []core.Event
	var unread error
	for _, data := range page.Events {
		event, err := core.DecodeEvent(data)
		if err != nil {
			unread = fmt.Errorf("%w (%v)", app.ErrNeedsUpdate, err)
			break
		}
		event.Beside = page.Beside[event.ID]
		events = append(events, event)
	}
	// Before the events, which are in the logs of these people.
	if err := s.a.KeepPeople(ctx, page.UserID, page.People); err != nil {
		return false, err
	}
	warnings, err := take(events)
	s.warnings = append(s.warnings, warnings...)
	switch {
	case errors.Is(err, app.ErrMoved):
		return true, nil
	case err != nil:
		return false, err
	case unread != nil:
		return false, unread
	case page.More && len(page.Events) == 0:
		return false, errors.New("the server says it has more events and gives none")
	}
	return page.More, nil
}

// takeShared takes what is new of the notes that others share.
func (s *exchange) takeShared(ctx context.Context, mark app.Mark, account uuid.UUID, notes []core.SharedNote) error {
	departed, err := s.a.Departed(ctx, notes)
	if err != nil {
		return err
	}
	var lost []uuid.UUID
	for _, id := range departed {
		mark, err := s.a.NoteMark(ctx, id)
		if err != nil {
			return err
		}
		switch _, err := s.c.NoteEvents(ctx, id, mark.Seq, mark.Receipt); {
		case errors.Is(err, ErrPutBack):
			lost = append(lost, id)
		case err != nil && !errors.Is(err, errGone):
			return err
		}
	}
	behind, warnings, err := s.a.TakeShared(ctx, mark, account, notes, lost)
	s.warnings = append(s.warnings, warnings...)
	if err != nil {
		return err
	}
	for _, note := range behind {
		err := s.takeNote(ctx, note)
		if errors.Is(err, app.ErrNumberTaken) {
			// What the server has lost goes first, whichever note it is of.
			for _, other := range behind {
				if _, _, err := s.askNote(ctx, other); err != nil && !errors.Is(err, errGone) {
					return err
				}
			}
			err = s.takeNote(ctx, note)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// askNote asks for the page of a shared note after the mark that it returns. If the
// server has lost what is here of the note, that goes.
func (s *exchange) askNote(ctx context.Context, note core.SharedNote) (mark app.Mark, page Page, err error) {
	for {
		if mark, err = s.a.NoteMark(ctx, note.ID); err != nil {
			return mark, page, err
		}
		page, err = s.c.NoteEvents(ctx, note.ID, mark.Seq, mark.Receipt)
		if !errors.Is(err, ErrPutBack) || mark.Seq == 0 {
			return mark, page, err
		}
		warning, err := s.a.ForgetNote(ctx, mark, note)
		if err != nil && !errors.Is(err, app.ErrMoved) {
			return mark, page, err
		}
		if warning != "" {
			s.warnings = append(s.warnings, warning)
		}
	}
}

func (s *exchange) takeNote(ctx context.Context, note core.SharedNote) error {
	for {
		mark, page, err := s.askNote(ctx, note)
		if errors.Is(err, errGone) {
			return nil // the next sync is told so, and the note goes
		}
		if err != nil {
			return err
		}
		more, err := s.apply(ctx, page, func(events []core.Event) ([]string, error) {
			return s.a.TakeNote(ctx, mark, note, events)
		})
		if err != nil || !more {
			return err
		}
	}
}

// give sends the events that the server has not accepted, and reports whether
// there were any.
func (s *exchange) give(ctx context.Context) (bool, error) {
	account, events, err := s.a.Ungiven(ctx)
	if err != nil {
		return false, err
	}
	var batch []json.RawMessage
	var given []core.Event // those of the batch
	size := 0
	send := func() error {
		if len(batch) == 0 {
			return nil
		}
		results, err := s.c.Give(ctx, account, batch, core.BesideOf(given))
		if err != nil {
			return err
		}
		// stale and taken mean that the server has moved: the next sync takes
		// what it has and settles that.
		for i, result := range results {
			if result.Status != "invalid" || i >= len(given) {
				continue
			}
			if given[i].SubjectType == core.SubjectView {
				s.warnings = append(s.warnings, "the server does not take a change of a view: "+result.Error)
				continue
			}
			id, err := s.a.ShortID(ctx, given[i].SubjectID)
			if errors.Is(err, core.ErrNotFound) {
				continue // another sync has made it a new note meanwhile
			}
			if err != nil {
				return err
			}
			s.warnings = append(s.warnings, fmt.Sprintf("the server does not take a change of note %s: %s", id, result.Error))
		}
		batch, given, size = nil, nil, 0
		return nil
	}
	for _, event := range events {
		data, err := core.EncodeEvent(event)
		if err != nil {
			return false, err
		}
		if len(batch) == givenEvents || size+len(data) > givenBytes {
			if err := send(); err != nil {
				return false, err
			}
		}
		batch, size = append(batch, data), size+len(data)
		given = append(given, event)
	}
	return len(events) > 0, send()
}
