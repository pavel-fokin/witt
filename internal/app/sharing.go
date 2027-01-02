package app

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// Sharing tells who has a note besides the App's user.
type Sharing struct {
	Owner   string        // the username of the person whose note it is, "" for the App's user
	Members []core.Member // the others with whom it is shared
}

// Usernames returns those of the members.
func (s Sharing) Usernames() []string {
	var names []string
	for _, member := range s.Members {
		names = append(names, member.Username)
	}
	return names
}

// Shared returns the sharing of each note that the App's user has and that is
// shared, by the id of the note.
func (a *App) Shared(ctx context.Context) (shared map[uuid.UUID]Sharing, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		shared, err = sharedOf(ctx, s, user)
		return err
	})
	return shared, err
}

func sharedOf(ctx context.Context, s core.Store, user core.User) (map[uuid.UUID]Sharing, error) {
	members, err := s.Members(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	shared := map[uuid.UUID]Sharing{}
	for _, member := range members {
		sharing := shared[member.NoteID]
		if member.OwnerID != user.ID {
			sharing.Owner = member.Owner
		}
		if member.UserID != user.ID {
			sharing.Members = append(sharing.Members, member)
		}
		shared[member.NoteID] = sharing
	}
	return shared, nil
}

// SharingOf returns with whom a note is shared, and the invitations to it that
// wait, which only its owner gets.
func (a *App) SharingOf(ctx context.Context, id string) (sharing Sharing, waiting []core.Invitation, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		note, err := a.note(ctx, s, user, id)
		if err != nil {
			return err
		}
		shared, err := sharedOf(ctx, s, user)
		if err != nil {
			return err
		}
		sharing = shared[note.ID]
		if note.UserID == user.ID {
			waiting, err = s.InvitationsTo(ctx, note.ID, now())
		}
		return err
	})
	return sharing, waiting, err
}

// ownNote returns a note of the App's user, who alone says with whom it is
// shared.
func (a *App) ownNote(ctx context.Context, s core.Store, user core.User, id string) (core.Note, error) {
	note, err := a.note(ctx, s, user, id)
	if err == nil && note.UserID != user.ID {
		err = core.Errorf(core.Forbidden, "Only the person whose note this is can change who has it.")
	}
	return note, err
}

// Invite invites the person with the username to a note. Until they accept,
// the invitation waits in their witt.
func (a *App) Invite(ctx context.Context, id, username string) (invitation core.Invitation, err error) {
	username = strings.ToLower(strings.TrimSpace(username))
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		note, err := a.ownNote(ctx, s, user, id)
		if err != nil {
			return err
		}
		person, err := s.User(ctx, username)
		// One without a password cannot sign in to answer.
		if errors.Is(err, core.ErrNotFound) || err == nil && person.PasswordHash == "" {
			return core.Errorf(core.Invalid, "There is no account with this username. To invite somebody who has none, make a link.")
		}
		if err != nil {
			return err
		}
		if person.ID == user.ID {
			return core.Errorf(core.Invalid, "This is your own username.")
		}
		if member, err := s.IsMember(ctx, note.ID, person.ID); err != nil {
			return err
		} else if member {
			return core.Errorf(core.Conflict, "%s already has this note.", person.Username)
		}
		waiting, err := s.InvitationsTo(ctx, note.ID, now())
		if err != nil {
			return err
		}
		if at := slices.IndexFunc(waiting, func(i core.Invitation) bool { return i.UserID == person.ID }); at >= 0 {
			invitation = waiting[at]
			return nil
		}
		invitation = note.Invite(person, now())
		return s.AddInvitation(ctx, invitation, "")
	})
	return invitation, err
}

// InviteByLink makes an invitation for whoever has the token first. The token is
// only in this answer.
func (a *App) InviteByLink(ctx context.Context, id string) (invitation core.Invitation, token string, err error) {
	token = rand.Text()
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		note, err := a.ownNote(ctx, s, user, id)
		if err != nil {
			return err
		}
		invitation = note.Invite(core.User{}, now())
		return s.AddInvitation(ctx, invitation, token)
	})
	return invitation, token, err
}

// Uninvite takes an invitation to a note back.
func (a *App) Uninvite(ctx context.Context, id string, invitationID uuid.UUID) error {
	return a.inTx(ctx, func(s core.Store, user core.User) error {
		note, err := a.ownNote(ctx, s, user, id)
		if err != nil {
			return err
		}
		return gone(s.DeleteInvitation(ctx, note.ID, invitationID), "This invitation is gone. It may be accepted already.")
	})
}

// RemoveMember takes a note away from a person with whom it is shared.
func (a *App) RemoveMember(ctx context.Context, id string, personID uuid.UUID) error {
	return a.inTx(ctx, func(s core.Store, user core.User) error {
		note, err := a.ownNote(ctx, s, user, id)
		if err != nil {
			return err
		}
		return gone(s.RemoveMember(ctx, note.ID, personID, now()), "The note is not shared with this person.")
	})
}

// StopSharing takes a note away from all with whom it is shared, and its
// invitations back.
func (a *App) StopSharing(ctx context.Context, id string) error {
	return a.inTx(ctx, func(s core.Store, user core.User) error {
		note, err := a.ownNote(ctx, s, user, id)
		if err != nil {
			return err
		}
		return s.EndSharing(ctx, note.ID, now())
	})
}

// Leave gives up a note of another person. With keepCopy the App's user gets a
// note of their own with its text, which Leave returns.
func (a *App) Leave(ctx context.Context, id string, keepCopy bool) (kept core.Note, err error) {
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		note, err := a.note(ctx, s, user, id)
		if err != nil {
			return err
		}
		if note.UserID == user.ID {
			return core.Errorf(core.Invalid, "This note is yours. Stop sharing it, or delete it.")
		}
		if err := s.LeaveNote(ctx, note.ID, user.ID); err != nil || !keepCopy {
			return err
		}
		kept, err = a.create(ctx, s, user, note.Content, "copy of a shared note")
		return err
	})
	return kept, err
}

// Waiting is an invitation that waits for the answer of the App's user.
type Waiting struct {
	core.Invitation
	From  string // the username of the person who shares the note
	Title string // of the note
}

// Invitations returns the invitations of the App's user, the newest first.
func (a *App) Invitations(ctx context.Context) (waiting []Waiting, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		invitations, err := s.InvitationsFor(ctx, user.ID, now())
		if err != nil {
			return err
		}
		for _, invitation := range invitations {
			note, err := s.NoteByID(ctx, invitation.NoteID)
			if err != nil {
				return err
			}
			from, err := s.Username(ctx, note.UserID.String())
			if err != nil {
				return err
			}
			waiting = append(waiting, Waiting{invitation, from, note.Title()})
		}
		return nil
	})
	return waiting, err
}

// errNoInvitation is for a link too, so it does not tell why it does not work.
var errNoInvitation = core.Errorf(core.NotFound, "This invitation no longer works. Ask for a new one.")

// InvitedBy returns the username of the person who shares a note with whoever
// has the token of a link. It tells nothing of the note: anybody may come by the
// link.
func (a *App) InvitedBy(ctx context.Context, token string) (from string, err error) {
	err = a.store.View(ctx, func(s core.Store) error {
		invitation, err := invitationOfLink(ctx, s, token)
		if err != nil {
			return err
		}
		note, err := s.NoteByID(ctx, invitation.NoteID)
		if err != nil {
			return err
		}
		from, err = s.Username(ctx, note.UserID.String())
		return err
	})
	return from, err
}

// AcceptInvitation makes the App's user a member of the note to which they are
// invited, and returns the note.
func (a *App) AcceptInvitation(ctx context.Context, id uuid.UUID) (note core.Note, err error) {
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		invitation, err := invitationOf(ctx, s, user, id)
		if err != nil {
			return err
		}
		note, err = join(ctx, s, user, invitation)
		return err
	})
	return note, err
}

// AcceptLink is AcceptInvitation for the token of a link, which works once.
func (a *App) AcceptLink(ctx context.Context, token string) (note core.Note, err error) {
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		invitation, err := invitationOfLink(ctx, s, token)
		if err != nil {
			return err
		}
		note, err = join(ctx, s, user, invitation)
		return err
	})
	return note, err
}

// Decline drops an invitation of the App's user.
func (a *App) Decline(ctx context.Context, id uuid.UUID) error {
	return a.inTx(ctx, func(s core.Store, user core.User) error {
		invitation, err := invitationOf(ctx, s, user, id)
		if err != nil {
			return err
		}
		return s.DeleteInvitation(ctx, invitation.NoteID, id)
	})
}

func invitationOfLink(ctx context.Context, s core.Store, token string) (core.Invitation, error) {
	invitation, err := s.InvitationOf(ctx, token, now())
	return invitation, gone(err, errNoInvitation.Error())
}

// invitationOf returns the invitation of the user with the id.
func invitationOf(ctx context.Context, s core.Store, user core.User, id uuid.UUID) (core.Invitation, error) {
	all, err := s.InvitationsFor(ctx, user.ID, now())
	if err != nil {
		return core.Invitation{}, err
	}
	at := slices.IndexFunc(all, func(i core.Invitation) bool { return i.ID == id })
	if at < 0 {
		return core.Invitation{}, errNoInvitation
	}
	return all[at], nil
}

// join makes the user a member of the note of an invitation, and uses it up.
func join(ctx context.Context, s core.Store, user core.User, invitation core.Invitation) (core.Note, error) {
	note, err := s.NoteByID(ctx, invitation.NoteID)
	if err != nil {
		return core.Note{}, err
	}
	if note.UserID == user.ID {
		return core.Note{}, core.Errorf(core.Conflict, "This is your own note. The link is for the person you share it with.")
	}
	// Who has the note already leaves the link to others.
	if member, err := s.IsMember(ctx, note.ID, user.ID); err != nil || member {
		return note, err
	}
	_, err = s.Note(ctx, user.ID, note.ShortID)
	if errors.Is(err, core.ErrNotFound) {
		_, err = s.DeletedNote(ctx, user.ID, note.ShortID)
	}
	if err == nil {
		return core.Note{}, core.Errorf(core.Conflict, "You have another note with the id %s, maybe in the trash, so you cannot get this one. Ask for a copy of it under another id.", note.ShortID)
	}
	if !errors.Is(err, core.ErrNotFound) {
		return core.Note{}, err
	}
	// The one by username too, if the person has come by a link.
	waiting, err := s.InvitationsTo(ctx, note.ID, now())
	if err != nil {
		return core.Note{}, err
	}
	for _, other := range waiting {
		if other.ID == invitation.ID || other.UserID == user.ID {
			if err := s.DeleteInvitation(ctx, note.ID, other.ID); err != nil {
				return core.Note{}, err
			}
		}
	}
	return note, s.AddMember(ctx, note.ID, note.ShortID, user.ID, now())
}

// gone gives core.ErrNotFound a message for the person.
func gone(err error, message string) error {
	if errors.Is(err, core.ErrNotFound) {
		return core.Errorf(core.NotFound, "%s", message)
	}
	return err
}
