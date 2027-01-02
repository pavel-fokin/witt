package server

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

// api returns the handler of the JSON API, to be mounted at /api. It acts on
// the App that the request carries, see withApp. The API of a person, through
// the page, deletes and restores notes, and is told which the person has read.
// That of a program does neither, and what a program reads is recorded. The
// sessions of a signed-in person have acc, nil for the others: the page offers
// to sign out, to make tokens, and on the hosted server to share notes, as all
// who have a note have their accounts there.
func api(person bool, acc *accounts) http.Handler {
	sharing := acc != nil && acc.hosted
	s := notes{person, acc != nil, sharing}
	r := chi.NewRouter()
	r.NotFound(handle(func(*http.Request) (int, any, error) {
		return 0, nil, core.Errorf(core.NotFound, "There is nothing here.")
	}))
	r.MethodNotAllowed(notAllowed)
	r.Get("/user", handle(s.user))
	r.Get("/notes", handle(s.search))
	r.Post("/notes", handle(s.create))
	r.Get("/notes/{id}", handle(s.read))
	r.Put("/notes/{id}", handle(s.write))
	r.Patch("/notes/{id}", handle(s.patch))
	if person {
		r.Delete("/notes/{id}", handle(s.delete))
		r.Get("/trash", handle(s.listTrash))
		r.Post("/trash/{id}/restore", handle(s.restore))
		r.Get("/notes/{id}/reads", handle(s.reads))
		r.Post("/notes/{id}/reads", handle(s.opened))
		r.Get("/notes/{id}/sharing", handle(whoHas))
		r.Get("/invitations", handle(listInvitations))
		r.Get("/views", handle(listViews))
		r.Post("/views", handle(saveView))
		r.Put("/views/{id}", handle(changeView))
		r.Delete("/views/{id}", handle(deleteView))
	}
	if acc != nil {
		r.Get("/tokens", handle(acc.listTokens))
		r.Post("/tokens", handle(acc.createToken))
		r.Delete("/tokens/{id}", handle(acc.revokeToken))
	}
	if sharing {
		sharingRoutes(r)
	}
	r.Get("/notes/{id}/revisions", handle(s.history))
	r.Get("/notes/{id}/revisions/{number}", handle(s.revision))
	return r
}

var errTagsField = core.Errorf(core.Invalid, "Leave out tags: they are read from the content, where they are written as #tag.")

var errNoRevision = core.Errorf(core.Invalid, "The revision that the edit started from is missing.")

// notes has the handlers of the API.
type notes struct {
	person  bool // whether the API is that of the page, for a person
	signOut bool // whether the API is for a session
	sharing bool // whether the person can change who has a note: only on the hosted server
}

type appKey struct{}

// withApp returns the request with the App that serves it: the one of its user.
func withApp(r *http.Request, a *app.App) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), appKey{}, a))
}

func appOf(r *http.Request) *app.App { return r.Context().Value(appKey{}).(*app.App) }

func (n notes) user(r *http.Request) (int, any, error) {
	user, err := appOf(r).User(r.Context())
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, userJSON{user.ID.String(), user.Username, n.signOut, n.sharing}, nil
}

func (n notes) delete(r *http.Request) (int, any, error) {
	if err := appOf(r).Delete(r.Context(), chi.URLParam(r, "id"), time.Now()); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}

func (n notes) listTrash(r *http.Request) (int, any, error) {
	deleted, err := appOf(r).Trash(r.Context())
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, each(deleted, toDeletedSummary), nil
}

func (n notes) restore(r *http.Request) (int, any, error) {
	note, err := appOf(r).Restore(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, toNote(note, app.Sharing{}), nil
}

func (n notes) search(r *http.Request) (int, any, error) {
	tags, err := core.ParseTags(r.URL.Query().Get("tags"))
	if err != nil {
		return 0, nil, err
	}
	found, err := appOf(r).Search(r.Context(), r.URL.Query().Get("q"), tags)
	if err != nil {
		return 0, nil, err
	}
	// What the person has read is not for a program.
	var unread []uuid.UUID
	if n.person {
		if unread, err = appOf(r).Unread(r.Context()); err != nil {
			return 0, nil, err
		}
	}
	shared, err := appOf(r).Shared(r.Context())
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, each(found, func(f core.Found) foundJSON {
		return toFound(f, shared[f.ID], slices.Contains(unread, f.ID))
	}), nil
}

func (n notes) create(r *http.Request) (int, any, error) {
	var body newNoteJSON
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	if body.Tags != nil {
		return 0, nil, errTagsField
	}
	note, err := appOf(r).Create(r.Context(), body.Content, body.Reason)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, toNote(note, app.Sharing{}), nil
}

func (n notes) read(r *http.Request) (int, any, error) {
	note, err := appOf(r).Read(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return 0, nil, err
	}
	n.countRead(r, note)
	return answerNote(r, note)
}

// answerNote answers with a note and with whom it is shared.
func answerNote(r *http.Request, note core.Note) (int, any, error) {
	shared, err := appOf(r).Shared(r.Context())
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, toNote(note, shared[note.ID]), nil
}

// countRead records that a program was given the note. The page asks for notes
// that nobody reads, such as on each poll, so it says itself what was read.
func (n notes) countRead(r *http.Request, note core.Note) {
	if n.person {
		return
	}
	// The note is given whether or not that can be recorded.
	_ = appOf(r).RecordRead(r.Context(), note.ShortID, note.Revision)
}

// opened records that the person has had a revision of a note on the screen.
func (n notes) opened(r *http.Request) (int, any, error) {
	var body openedJSON
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	if err := appOf(r).RecordRead(r.Context(), chi.URLParam(r, "id"), body.Revision); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}

func (n notes) reads(r *http.Request) (int, any, error) {
	reads, err := appOf(r).Reads(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, each(reads, toReadCount), nil
}

func (n notes) write(r *http.Request) (int, any, error) {
	var body editJSON
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	// A program is to read the note again and see what its edit means there.
	merge := n.person && body.Base != nil
	if !merge && body.Revision < 1 {
		return 0, nil, errNoRevision
	}
	if body.Tags != nil {
		return 0, nil, errTagsField
	}
	a, id := appOf(r), chi.URLParam(r, "id")
	if n.person {
		a = a.WithEditID(body.ID)
	}
	var note core.Note
	var err error
	if merge {
		note, err = a.Merge(r.Context(), id, *body.Base, body.Content, body.Overwrite, body.Reason)
	} else {
		note, err = a.Write(r.Context(), id, app.Base{Revision: body.Revision, Hash: body.Hash}, body.Content, body.Reason)
	}
	if err != nil {
		return 0, nil, err
	}
	return answerNote(r, note)
}

func (n notes) patch(r *http.Request) (int, any, error) {
	var body patchJSON
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	if body.Revision < 1 {
		return 0, nil, errNoRevision
	}
	if body.Tags != nil {
		return 0, nil, errTagsField
	}
	edits, err := core.DecodeEdits(body.Edits)
	if err != nil {
		return 0, nil, err
	}
	result, err := appOf(r).Patch(r.Context(), chi.URLParam(r, "id"), app.Base{Revision: body.Revision, Hash: body.Hash}, edits, body.Reason)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, result, nil
}

func (n notes) history(r *http.Request) (int, any, error) {
	revisions, err := appOf(r).History(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, each(revisions, toRevisionSummary), nil
}

func (n notes) revision(r *http.Request) (int, any, error) {
	id, text := chi.URLParam(r, "id"), chi.URLParam(r, "number")
	number, err := strconv.Atoi(text)
	if err != nil {
		return 0, nil, core.Errorf(core.NotFound, "no revision %q", text)
	}
	note, revision, err := appOf(r).Revision(r.Context(), id, number)
	if err != nil {
		return 0, nil, err
	}
	n.countRead(r, note)
	return http.StatusOK, toRevision(note, revision), nil
}
