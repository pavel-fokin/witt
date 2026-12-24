package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"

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
// brings the numbers of what it gave.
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

// take takes pages after the last event known until there are no more.
func (s *exchange) take(ctx context.Context) error {
	for {
		mark, err := s.a.Mark(ctx)
		if err != nil {
			return err
		}
		page, err := s.c.Events(ctx, mark.Seq, mark.Receipt)
		if errors.Is(err, ErrPutBack) && mark.Seq > 0 {
			if err := s.a.Forget(ctx, mark); err != nil && !errors.Is(err, app.ErrMoved) {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		s.answered = true

		// Those before an event that cannot be read are still taken.
		var events []core.Event
		var unread error
		for _, data := range page.Events {
			event, err := core.DecodeEvent(data)
			if err != nil {
				unread = fmt.Errorf("%w (%v)", app.ErrNeedsUpdate, err)
				break
			}
			events = append(events, event)
		}
		warnings, err := s.a.Take(ctx, mark, page.UserID, events)
		s.warnings = append(s.warnings, warnings...)
		switch {
		case errors.Is(err, app.ErrMoved):
			continue
		case err != nil:
			return err
		case unread != nil:
			return unread
		case !page.More:
			return nil
		case len(page.Events) == 0:
			return errors.New("the server says it has more events and gives none")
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
		results, err := s.c.Give(ctx, account, batch)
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
