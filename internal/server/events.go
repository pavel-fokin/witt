package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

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
}

// givenJSON is what another witt sends: the account that its database has
// joined, and events that it has to give.
type givenJSON struct {
	UserID string            `json:"userId"`
	Events []json.RawMessage `json:"events"`
}

type resultJSON struct {
	ID     string `json:"id"`
	Status string `json:"status"` // accepted, stale, taken or invalid
	Error  string `json:"error,omitempty"`
}

// events returns the handler of /api/events, by which witts exchange their
// events. It acts on the App that the request carries, see withApp.
func events() http.Handler {
	give, take := handle(giveEvents), handle(takeEvents)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			give(w, r)
		case http.MethodPost:
			take(w, r)
		default:
			notAllowed(w, r)
		}
	})
}

// giveEvents answers with a page of the events after the one that the request
// names.
func giveEvents(r *http.Request) (int, any, error) {
	query := r.URL.Query()
	var after int64
	if text := query.Get("after"); text != "" {
		var err error
		if after, err = strconv.ParseInt(text, 10, 64); err != nil || after < 0 {
			return 0, nil, core.Errorf(core.Invalid, "after is the number of an event, or 0.")
		}
	}
	a := appOf(r)
	// One more than a page, to tell whether there are more.
	found, err := a.EventsAfter(r.Context(), after, query.Get("receipt"), pageEvents+1)
	if err != nil {
		return 0, nil, err
	}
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
	return http.StatusOK, page, nil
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
