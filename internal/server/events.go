package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// A page of events has at most pageEvents of them, or about pageBytes, but
// always one. A command has two seconds for its sync, and what a page brings is
// kept, so a page has to come through a slow line in less.
const (
	pageEvents = 100
	pageBytes  = 128 << 10
)

// eventsJSON is a page of events.
type eventsJSON struct {
	UserID uuid.UUID         `json:"userId"`
	Events []json.RawMessage `json:"events"`
	More   bool              `json:"more"` // whether there are events after these
	// A witt of before does not read the rest. Shared is only in the last page of
	// the account, and is an empty list for one without shared notes.
	Beside map[uuid.UUID]core.Beside `json:"beside,omitempty"`
	People map[uuid.UUID]string      `json:"people,omitempty"`
	Shared []core.SharedNote         `json:"shared,omitzero"`
}

// givenJSON is what another witt sends: the account that its database has
// joined, and events that it has to give.
type givenJSON struct {
	UserID string                    `json:"userId"`
	Events []json.RawMessage         `json:"events"`
	Beside map[uuid.UUID]core.Beside `json:"beside"`
}

type resultJSON struct {
	ID     string `json:"id"`
	Status string `json:"status"` // accepted, stale, taken or invalid
	Error  string `json:"error,omitempty"`
}

// events returns the handler of /api/events, by which witts exchange their
// events. It acts on the App that the request carries, see withApp.
func events() http.Handler {
	r := chi.NewRouter()
	r.MethodNotAllowed(notAllowed)
	r.Get("/", handle(giveEvents))
	r.Post("/", handle(takeEvents))
	r.Get("/{id}", handle(giveNoteEvents))
	return r
}

// giveEvents answers with a page of the events after the one that the request
// names.
func giveEvents(r *http.Request) (int, any, error) {
	after, err := afterOf(r)
	if err != nil {
		return 0, nil, err
	}
	a := appOf(r)
	// One more than a page, to tell whether there are more.
	found, err := a.EventsAfter(r.Context(), after, r.URL.Query().Get("receipt"), pageEvents+1)
	if isConflict(err) {
		user, userErr := a.User(r.Context())
		if userErr != nil {
			return 0, nil, userErr
		}
		// The event can also be of another account, whose witt has the wrong token.
		if of := r.URL.Query().Get("user"); of == "" || of == user.ID.String() {
			err = a.PutBack(r.Context(), after)
		}
	}
	if err != nil {
		return 0, nil, err
	}
	return answerPage(r, found, true)
}

func isConflict(err error) bool {
	e, ok := errors.AsType[core.Error](err)
	return ok && e.Kind == core.Conflict
}

// giveNoteEvents is giveEvents for one note that is shared with the user, from
// the log of its owner.
func giveNoteEvents(r *http.Request) (int, any, error) {
	after, err := afterOf(r)
	if err != nil {
		return 0, nil, err
	}
	found, err := appOf(r).NoteEventsAfter(r.Context(), uuidOf(r, "id"), after, r.URL.Query().Get("receipt"), pageEvents+1)
	if err != nil {
		return 0, nil, err
	}
	return answerPage(r, found, false)
}

func afterOf(r *http.Request) (after int64, err error) {
	if text := r.URL.Query().Get("after"); text != "" {
		if after, err = strconv.ParseInt(text, 10, 64); err != nil || after < 0 {
			return 0, core.Errorf(core.Invalid, "after is the number of an event, or 0.")
		}
	}
	return after, nil
}

// answerPage answers with as many of the events as a page has, and for the
// account, if these are all, with the shared notes.
func answerPage(r *http.Request, found []core.Event, ofAccount bool) (int, any, error) {
	a := appOf(r)
	user, err := a.User(r.Context())
	if err != nil {
		return 0, nil, err
	}
	page := eventsJSON{UserID: user.ID, Events: []json.RawMessage{}}
	size := 0
	for _, event := range found[:min(len(found), pageEvents)] {
		data, err := core.EncodeEvent(event)
		if err != nil {
			return 0, nil, err
		}
		if size += len(data); size > pageBytes && len(page.Events) > 0 {
			break
		}
		page.Events = append(page.Events, data)
	}
	page.More = len(page.Events) < len(found)
	given := found[:len(page.Events)]
	page.Beside = core.BesideOf(given)
	if ofAccount && !page.More {
		if page.Shared, err = a.SharedNotes(r.Context()); err != nil {
			return 0, nil, err
		}
	}
	page.People, err = a.PeopleOf(r.Context(), given, page.Shared)
	return http.StatusOK, page, err
}

// takeEvents records the events of a request one by one, each on its own: one
// that is refused, or a failure halfway, leaves those before it.
func takeEvents(r *http.Request) (int, any, error) {
	body, err := readBody(r)
	if err != nil {
		return 0, nil, err
	}
	var in givenJSON
	if err := json.Unmarshal(body, &in); err != nil {
		return 0, nil, errBadJSON
	}
	a := appOf(r)
	user, err := a.User(r.Context())
	if err != nil {
		return 0, nil, err
	}
	// Or the notes of one account would go to another, if the server was
	// started anew with another database and the same token.
	if in.UserID != user.ID.String() {
		return http.StatusForbidden, errorJSON{"The sync token is of another account."}, nil
	}
	results := make([]resultJSON, len(in.Events))
	for i, data := range in.Events {
		var named struct{ ID string }
		_ = json.Unmarshal(data, &named) // without an id, the result has none
		results[i] = resultJSON{ID: named.ID, Status: "accepted"}

		event, err := core.DecodeEvent(data)
		event.Seq, event.Receipt = 0, "" // those of a request are not read
		event.Beside = in.Beside[event.ID]
		if err == nil {
			err = a.Accept(r.Context(), event)
		}
		switch e, ok := errors.AsType[core.Error](err); {
		case err == nil:
		case errors.Is(err, core.ErrShortIDTaken):
			results[i].Status = "taken"
		case errors.Is(err, core.ErrRevisionConflict):
			results[i].Status = "stale"
		case ok && e.Kind == core.Invalid:
			results[i].Status, results[i].Error = "invalid", e.Message
		default:
			return 0, nil, err
		}
	}
	return http.StatusOK, struct {
		Results []resultJSON `json:"results"`
	}{results}, nil
}
