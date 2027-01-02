package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// numbered gives events the numbers from 1, as a server does.
func numbered(events []core.Event) []core.Event {
	for i := range events {
		events[i].Seq, events[i].Receipt = int64(i+1), "receipt"
	}
	return events
}

func TestWriteChecksTheTextItStartedFrom(t *testing.T) {
	a, _ := newApp(t)
	note, err := a.Create(t.Context(), "one", "")
	if err != nil {
		t.Fatal(err)
	}
	made := note
	if note, err = a.Write(t.Context(), note.ShortID, Base{}, "two here", ""); err != nil {
		t.Fatal(err)
	}
	mine := Base{note.Revision, core.ContentHash(note.Content)}

	// The sync puts another text under the number that the edit started from:
	// the server has the note and another edit of it.
	_, events, err := a.Ungiven(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	theirs := made.TextEvent(core.Revision{Number: 2, Content: "two there", Actor: core.Actor{Type: core.ActorAgent}, CreatedAt: at(1)})
	mark, err := a.Mark(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	warnings, err := a.Take(t.Context(), mark, uuid.New(), numbered([]core.Event{events[0], theirs}))
	if err != nil || len(warnings) != 1 {
		t.Fatalf("take = %v, %v, want one warning", warnings, err)
	}

	if _, err := a.Write(t.Context(), note.ShortID, mine, "more here", ""); !isKind(err, core.Conflict) {
		t.Errorf("stale write: %v, want a conflict", err)
	}
	_, was, err := a.Revision(t.Context(), note.ShortID, mine.Revision)
	if err != nil || was.Content != "two there" {
		t.Errorf("revision %d = %+v, %v, want it as made there", mine.Revision, was, err)
	}
	got, err := a.Read(t.Context(), note.ShortID)
	if err != nil || got.Revision != 3 || got.Content != "two here" {
		t.Errorf("note = %+v, %v, want the edit from here after it", got, err)
	}
	got, err = a.Write(t.Context(), note.ShortID, Base{got.Revision, core.ContentHash(got.Content)}, "more here", "")
	if err != nil || got.Revision != 4 || got.Content != "more here" {
		t.Errorf("write = %+v, %v, want revision 4", got, err)
	}
}

// A page asked for before another sync went on, or cleared the numbers, is not
// applied: nothing would ask again for what is before it.
func TestPageOfAnotherMomentIsNotApplied(t *testing.T) {
	a, _ := newApp(t)
	if _, err := a.Create(t.Context(), "one", ""); err != nil {
		t.Fatal(err)
	}
	account := uuid.New()
	start, err := a.Mark(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Take(t.Context(), start, account, nil); err != nil {
		t.Fatal(err)
	}
	_, events, err := a.Ungiven(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Take(t.Context(), start, account, numbered(events)); err != nil {
		t.Fatal(err)
	}
	// The mark has moved on.
	if _, err := a.Take(t.Context(), start, account, nil); !errors.Is(err, ErrMoved) {
		t.Errorf("take after another: %v, want %v", err, ErrMoved)
	}
	if err := a.Forget(t.Context(), start); !errors.Is(err, ErrMoved) {
		t.Errorf("forget after another: %v, want %v", err, ErrMoved)
	}

	// After two clearings the last event can be the same again, but not the mark.
	before, err := a.Mark(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Forget(t.Context(), before); err != nil {
		t.Fatal(err)
	}
	again, err := a.Mark(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Take(t.Context(), again, account, numbered(events)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Take(t.Context(), before, account, nil); !errors.Is(err, ErrMoved) {
		t.Errorf("take after a reset: %v, want %v", err, ErrMoved)
	}
}

// What the server gives and what is here cannot go together, which no sync
// makes: nothing of the page is kept.
func TestTakeStopsAtWhatCannotBe(t *testing.T) {
	account := uuid.New()
	for _, c := range []struct {
		name string
		give func(made core.Note, events []core.Event) core.Event
		want string
	}{
		{"a known event with another text", func(_ core.Note, events []core.Event) core.Event {
			event := events[1]
			event.Payload.Content = "another"
			return event
		}, "the one here with this id is another"},
		{"another event in place of one of the server", func(made core.Note, _ []core.Event) core.Event {
			return made.TextEvent(core.Revision{Number: 2, Content: "another", Actor: core.Actor{Type: core.ActorAgent}, CreatedAt: at(1)})
		}, "it does not go with what the server has given before"},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, _ := newApp(t)
			made, err := a.Create(t.Context(), "one", "")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := a.Write(t.Context(), made.ShortID, Base{}, "two", ""); err != nil {
				t.Fatal(err)
			}
			_, events, err := a.Ungiven(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			take := func(events ...core.Event) error {
				mark, err := a.Mark(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				_, err = a.Take(t.Context(), mark, account, events)
				return err
			}
			if err := take(numbered(events)...); err != nil {
				t.Fatal(err)
			}
			before, err := a.Mark(t.Context())
			if err != nil {
				t.Fatal(err)
			}

			event := c.give(made, events)
			event.Seq, event.Receipt = 3, "receipt"
			if err := take(event); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("take: %v, want %q", err, c.want)
			}
			if after, err := a.Mark(t.Context()); err != nil || after != before {
				t.Errorf("mark = %+v, %v, want %+v", after, err, before)
			}
			if got, err := a.Read(t.Context(), made.ShortID); err != nil || got.Content != "two" {
				t.Errorf("note = %+v, %v, want it as it was", got, err)
			}
		})
	}
}
