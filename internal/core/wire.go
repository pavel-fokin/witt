package core

import (
	"bytes"
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// wireTime is how witts write the time of an event to each other.
const wireTime = "2006-01-02T15:04:05.000Z"

// eventJSON is an event as witts exchange it.
type eventJSON struct {
	ID uuid.UUID `json:"id"`
	// UserID is not read: the log is that of the token's user.
	UserID      json.RawMessage `json:"userId,omitempty"`
	ParentID    uuid.UUID       `json:"parentId,omitzero"`
	Actor       Actor           `json:"actor"`
	Kind        string          `json:"kind"`
	Source      string          `json:"source"`
	SubjectType string          `json:"subjectType"`
	SubjectID   uuid.UUID       `json:"subjectId"`
	Payload     Payload         `json:"payload"`
	CreatedAt   string          `json:"createdAt"`
	// Seq and Receipt are given by the server; those of a request are not read.
	Seq     int64  `json:"seq,omitempty"`
	Receipt string `json:"receipt,omitempty"`
}

// EncodeEvent returns the event as witts exchange it. The user is not in it.
func EncodeEvent(e Event) ([]byte, error) {
	return json.Marshal(eventJSON{
		ID: e.ID, ParentID: e.ParentID, Actor: e.Actor, Kind: e.Kind, Source: e.Source,
		SubjectType: e.SubjectType, SubjectID: e.SubjectID, Payload: e.Payload,
		CreatedAt: e.CreatedAt.UTC().Format(wireTime), Seq: e.Seq, Receipt: e.Receipt,
	})
}

// DecodeEvent reads an event that another witt sent. It refuses, with an Error
// of kind Invalid, what it would not keep as it is, such as a field that it
// does not know. Whether a note could have the event is for Check.
func DecodeEvent(data []byte) (Event, error) {
	// Checked first: the decoder replaces broken bytes.
	if !utf8.Valid(data) {
		return Event{}, Errorf(Invalid, "the event is not UTF-8")
	}
	var in eventJSON
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		return Event{}, Errorf(Invalid, "not an event: %v", err)
	}
	// Only the form in which it is kept, or the time would change.
	at, err := time.Parse(wireTime, in.CreatedAt)
	if err != nil {
		return Event{}, Errorf(Invalid, "createdAt is not a date like 2026-12-16T10:15:30.000Z")
	}
	return Event{
		ID: in.ID, ParentID: in.ParentID, Actor: in.Actor, Kind: in.Kind, Source: in.Source,
		SubjectType: in.SubjectType, SubjectID: in.SubjectID, Payload: in.Payload, CreatedAt: at,
		Seq: in.Seq, Receipt: in.Receipt,
	}, nil
}

// BesideOf returns what is kept beside the events, by their ids, without those
// that have nothing.
func BesideOf(events []Event) map[uuid.UUID]Beside {
	all := map[uuid.UUID]Beside{}
	for _, event := range events {
		if event.Beside != (Beside{}) {
			all[event.ID] = event.Beside
		}
	}
	return all
}

// SharedNote tells a witt of a note that its user has and that is shared: who
// has it, and the last of its events that the server has.
type SharedNote struct {
	ID        uuid.UUID   `json:"id"`
	ShortID   string      `json:"shortId"`
	OwnerID   uuid.UUID   `json:"ownerId"`
	MemberIDs []uuid.UUID `json:"memberIds"`
	Seq       int64       `json:"seq"`
	Receipt   string      `json:"receipt"`
}
