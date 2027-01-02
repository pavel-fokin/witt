package core

import (
	"time"

	"github.com/google/uuid"
)

// A note belongs to one person, its owner, who can share it with others. These
// are its members: they read and change the note as the owner does, and all that
// they and their agents do is in the log of the owner. Only the owner deletes the
// note, and says with whom it is shared.

// Member is a person with whom a note is shared.
type Member struct {
	NoteID   uuid.UUID
	OwnerID  uuid.UUID // of the note
	Owner    string    // their username
	UserID   uuid.UUID
	Username string
}

// Invitation waits for a person to become a member of a note. It is for one
// person, or for whoever has its link.
type Invitation struct {
	ID        uuid.UUID
	NoteID    uuid.UUID
	UserID    uuid.UUID // whom it is for, uuid.Nil with a link
	Username  string    // of that person, "" with a link
	CreatedAt time.Time
	ExpiresAt time.Time // zero for one that does not expire
}

// linkAge is how long the link of an invitation works.
const linkAge = 7 * 24 * time.Hour

// Invite returns an invitation of a person to the note, or with the zero User one
// for a link.
func (n Note) Invite(person User, now time.Time) Invitation {
	invitation := Invitation{ID: newID(), NoteID: n.ID, UserID: person.ID, Username: person.Username, CreatedAt: now}
	if person.ID == uuid.Nil {
		invitation.ExpiresAt = now.Add(linkAge)
	}
	return invitation
}
