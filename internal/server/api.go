package server

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

// api returns the handler of the JSON API, to be mounted at /api. It acts on
// the App that the request carries, see withApp. Only with trash does it let a
// note be deleted and restored: that is for the signed-in person alone. The
// sessions of a signed-in person have signOut, which the page offers.
func api(trash, signOut bool) http.Handler {
	s := notes{trash, signOut}
	r := chi.NewRouter()
	r.NotFound(handle(func(*http.Request) (int, any, error) {
		return 0, nil, core.Errorf(core.NotFound, "There is nothing here.")
	}))
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		write(w, http.StatusMethodNotAllowed, errorJSON{"This method is not allowed here."})
	})
	r.Get("/user", handle(s.user))
	r.Get("/notes", handle(s.search))
	r.Post("/notes", handle(s.create))
	r.Get("/notes/{id}", handle(s.read))
	r.Put("/notes/{id}", handle(s.write))
	r.Patch("/notes/{id}", handle(s.patch))
	if trash {
		r.Delete("/notes/{id}", handle(s.delete))
		r.Get("/trash", handle(s.listTrash))
		r.Post("/trash/{id}/restore", handle(s.restore))
	}
	r.Get("/notes/{id}/revisions", handle(s.history))
	r.Get("/notes/{id}/history", handle(s.fullHistory))
	r.Post("/notes/{id}/revisions", handle(s.append))
	r.Get("/notes/{id}/revisions/{number}", handle(s.revision))
	return r
}

var errTagsField = core.Errorf(core.Invalid, "Leave out tags: they are read from the content, where they are written as #tag.")

// notes has the handlers of the API.
type notes struct {
	trash   bool // whether the API deletes and restores notes
	signOut bool // whether the API is for a session
}

type appKey struct{}

// withApp returns the request with the App that serves it: the one of its user.
func withApp(r *http.Request, a *app.App) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), appKey{}, a))
}

func appOf(r *http.Request) *app.App { return r.Context().Value(appKey{}).(*app.App) }

func (n notes) user(r *http.Request) (int, any, error) {
	return http.StatusOK, userJSON{appOf(r).User().Username, n.trash, n.signOut}, nil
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
	return http.StatusOK, toNote(note), nil
}

func (n notes) search(r *http.Request) (int, any, error) {
	tags, err := core.ParseTags(r.URL.Query().Get("tags"))
	if err != nil {
		return 0, nil, err
	}
	switch r.URL.Query().Get("deleted") {
	case "":
	case "include":
		return n.searchAll(r, tags)
	default:
		return 0, nil, core.Errorf(core.Invalid, "The only value of deleted is include.")
	}
	found, err := appOf(r).Search(r.Context(), r.URL.Query().Get("q"), tags)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, each(found, toNoteSummary), nil
}

// searchAll lists the deleted notes with the others, each with when it was
// deleted. It is what another witt reads to sync.
func (n notes) searchAll(r *http.Request, tags []string) (int, any, error) {
	all, err := appOf(r).SearchAll(r.Context(), r.URL.Query().Get("q"), tags)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, each(all, toDeletedSummary), nil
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
	return http.StatusCreated, toNote(note), nil
}

func (n notes) read(r *http.Request) (int, any, error) {
	note, err := appOf(r).Read(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, toNote(note), nil
}

func (n notes) write(r *http.Request) (int, any, error) {
	var body editJSON
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	if body.Revision < 1 {
		return 0, nil, core.Errorf(core.Invalid, "The revision that the edit started from is missing.")
	}
	if body.Tags != nil {
		return 0, nil, errTagsField
	}
	note, err := appOf(r).Write(r.Context(), chi.URLParam(r, "id"), app.Base{Revision: body.Revision, Hash: body.Hash}, body.Content, body.Reason)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, toNote(note), nil
}

func (n notes) patch(r *http.Request) (int, any, error) {
	var body patchJSON
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	if body.Revision < 1 {
		return 0, nil, core.Errorf(core.Invalid, "The revision that the edit started from is missing.")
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

// fullHistory returns the revisions with their content, the oldest first. It
// is what another witt reads to sync.
func (n notes) fullHistory(r *http.Request) (int, any, error) {
	revisions, err := appOf(r).History(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return 0, nil, err
	}
	slices.Reverse(revisions)
	return http.StatusOK, each(revisions, toFullRevision), nil
}

// append adds revisions that another witt made. It is what that witt does
// to sync. The revisions keep their source, so the token does not turn them
// into "api".
func (n notes) append(r *http.Request) (int, any, error) {
	var body appendJSON
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	revisions, err := toRevisions(body.Revisions)
	if err != nil {
		return 0, nil, err
	}
	note, err := appOf(r).Append(r.Context(), chi.URLParam(r, "id"), body.After, revisions)
	if err != nil {
		return 0, nil, err
	}
	status := http.StatusOK
	if body.After == 0 {
		status = http.StatusCreated
	}
	return status, toNote(note), nil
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
	return http.StatusOK, toRevision(note, revision), nil
}
