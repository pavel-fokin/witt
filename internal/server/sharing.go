package server

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

// The handlers of the API here are for the page alone: a person decides who has
// their notes, not a program.

type personJSON struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
}

// whoHasJSON tells who has a note, and the invitations to it.
type whoHasJSON struct {
	Owner       string           `json:"owner,omitempty"` // the person whose note it is, if that is another
	Members     []personJSON     `json:"members"`         // the other people with whom it is shared
	Invitations []invitationJSON `json:"invitations"`     // only for the owner
}

// invitationJSON is an invitation as its owner has it.
type invitationJSON struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username,omitempty"` // left out for one by a link
	ExpiresAt string    `json:"expiresAt,omitempty"`
}

// newInvitationJSON has the path of the link, which is only in this answer.
type newInvitationJSON struct {
	invitationJSON
	Link string `json:"link,omitempty"`
}

// waitingJSON is an invitation as the person whom it is for has it.
type waitingJSON struct {
	ID    uuid.UUID `json:"id"`
	From  string    `json:"from"`
	Title string    `json:"title"`
}

func toInvitation(i core.Invitation) invitationJSON {
	invitation := invitationJSON{ID: i.ID, Username: i.Username}
	if !i.ExpiresAt.IsZero() {
		invitation.ExpiresAt = timestamp(i.ExpiresAt)
	}
	return invitation
}

// whoHas also answers where sharing is not changed: what a sync has brought is
// shown there too.
func whoHas(r *http.Request) (int, any, error) {
	sharing, waiting, err := appOf(r).SharingOf(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return 0, nil, err
	}
	members := each(sharing.Members, func(m core.Member) personJSON { return personJSON{m.UserID, m.Username} })
	return http.StatusOK, whoHasJSON{sharing.Owner, members, each(waiting, toInvitation)}, nil
}

func sharingRoutes(r chi.Router) {
	r.Post("/notes/{id}/invitations", handle(invite))
	r.Delete("/notes/{id}/invitations/{other}", handle(uninvite))
	r.Delete("/notes/{id}/members/{other}", handle(removeMember))
	r.Delete("/notes/{id}/members", handle(stopSharing))
	r.Post("/notes/{id}/leave", handle(leave))
	r.Post("/invitations/{id}/accept", handle(acceptInvitation))
	r.Delete("/invitations/{id}", handle(declineInvitation))
}

// invite invites the person with the username, or without one makes a link.
func invite(r *http.Request) (int, any, error) {
	var body struct {
		Username string `json:"username"`
	}
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	id := chi.URLParam(r, "id")
	if body.Username != "" {
		invitation, err := appOf(r).Invite(r.Context(), id, body.Username)
		return http.StatusCreated, newInvitationJSON{invitationJSON: toInvitation(invitation)}, err
	}
	invitation, token, err := appOf(r).InviteByLink(r.Context(), id)
	return http.StatusCreated, newInvitationJSON{toInvitation(invitation), invitePath + token}, err
}

func uninvite(r *http.Request) (int, any, error) {
	return http.StatusNoContent, nil, appOf(r).Uninvite(r.Context(), chi.URLParam(r, "id"), uuidOf(r, "other"))
}

func removeMember(r *http.Request) (int, any, error) {
	return http.StatusNoContent, nil, appOf(r).RemoveMember(r.Context(), chi.URLParam(r, "id"), uuidOf(r, "other"))
}

func stopSharing(r *http.Request) (int, any, error) {
	return http.StatusNoContent, nil, appOf(r).StopSharing(r.Context(), chi.URLParam(r, "id"))
}

// leave answers with the copy that the person keeps, if they want one.
func leave(r *http.Request) (int, any, error) {
	var body struct {
		Copy bool `json:"copy"`
	}
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	kept, err := appOf(r).Leave(r.Context(), chi.URLParam(r, "id"), body.Copy)
	if err != nil || !body.Copy {
		return http.StatusNoContent, nil, err
	}
	return http.StatusCreated, toNote(kept, app.Sharing{}), nil
}

func listInvitations(r *http.Request) (int, any, error) {
	waiting, err := appOf(r).Invitations(r.Context())
	return http.StatusOK, each(waiting, func(w app.Waiting) waitingJSON { return waitingJSON{w.ID, w.From, w.Title} }), err
}

func acceptInvitation(r *http.Request) (int, any, error) {
	note, err := appOf(r).AcceptInvitation(r.Context(), uuidOf(r, "id"))
	if err != nil {
		return 0, nil, err
	}
	return answerNote(r, note)
}

func declineInvitation(r *http.Request) (int, any, error) {
	return http.StatusNoContent, nil, appOf(r).Decline(r.Context(), uuidOf(r, "id"))
}

// invitePath is where the link of an invitation leads, before its token.
const invitePath = "/invite/"

// showInvite asks a person who has come by a link whether they want the note. To
// open the link takes nothing and uses nothing up: programs open links too, such
// as the one that shows what is behind a link in a chat.
func (s *accounts) showInvite(w http.ResponseWriter, r *http.Request) {
	from, err := s.base.InvitedBy(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		refuseInvite(w, err)
		return
	}
	user, _, err := s.sessionUser(r)
	if err != nil {
		refuseInvite(w, err)
		return
	}
	query := inviteQuery + chi.URLParam(r, "token")
	renderPage(w, http.StatusOK, "invite.html", struct {
		Title, From, Action, Username string
		UserID                        uuid.UUID
		SignIn, SignUp                string
	}{
		Title: from + " shares a note with you", From: from, Action: r.URL.Path, Username: user.Username, UserID: user.ID,
		SignIn: "/login" + query, SignUp: "/signup" + query,
	}, "'self'")
}

// inviteQuery, with a token after it, makes the sign-in and the sign-up bring the
// person back to the invitation.
const inviteQuery = "?invite="

func (s *accounts) acceptInvite(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	user, found, err := s.sessionUser(r)
	if err != nil {
		refuseInvite(w, err)
		return
	}
	if !found {
		http.Redirect(w, r, "/login"+inviteQuery+token, http.StatusSeeOther)
		return
	}
	// The page may be from before a sign-in to another account in another tab: it asks
	// again, with the other name.
	if err := parseForm(w, r); err != nil || r.PostForm.Get("user") != user.ID.String() {
		http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
		return
	}
	note, err := s.base.ForUser(user).AcceptLink(r.Context(), token)
	if err != nil {
		refuseInvite(w, err)
		return
	}
	http.Redirect(w, r, "/notes/"+note.ShortID, http.StatusSeeOther)
}

func refuseInvite(w http.ResponseWriter, err error) {
	if e, ok := errors.AsType[core.Error](err); ok {
		renderRefused(w, statusOf(e.Kind), "Cannot open the invitation", e.Message)
		return
	}
	log.Printf("invitation: %v", err)
	renderRefused(w, http.StatusServiceUnavailable, "Cannot open the invitation", sessionUnavailable)
}

// invitedBy returns the token of the invitation from which a request to sign in
// came, or "".
func invitedBy(r *http.Request) string {
	token := r.URL.Query().Get("invite")
	// Only what rand.Text makes: it goes into the address of a redirect.
	if strings.Trim(token, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") != "" {
		return ""
	}
	return token
}
