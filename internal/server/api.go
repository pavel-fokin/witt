package server

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

// api returns the handler of the JSON API, to be mounted at /api. Only with
// trash does it let a note be deleted and restored: that is for the signed-in
// person alone.
func api(a *app.App, trash bool) http.Handler {
	s := notes{a, trash}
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
	r.Put("/notes/{id}", handle(s.update))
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
	app   *app.App
	trash bool // whether the API deletes and restores notes
}

func (n notes) user(*http.Request) (int, any, error) {
	return http.StatusOK, userJSON{n.app.User().Username, n.trash}, nil
}

func (n notes) delete(r *http.Request) (int, any, error) {
	if err := n.app.Delete(r.Context(), chi.URLParam(r, "id"), time.Now()); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}

func (n notes) listTrash(r *http.Request) (int, any, error) {
	deleted, err := n.app.Trash(r.Context())
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, each(deleted, toDeletedSummary), nil
}

func (n notes) restore(r *http.Request) (int, any, error) {
	note, err := n.app.Restore(r.Context(), chi.URLParam(r, "id"))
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
	found, err := n.app.Search(r.Context(), r.URL.Query().Get("q"), tags)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, each(found, toNoteSummary), nil
}

// searchAll lists the deleted notes with the others, each with when it was
// deleted. It is what another witt reads to sync.
func (n notes) searchAll(r *http.Request, tags []string) (int, any, error) {
	all, err := n.app.SearchAll(r.Context(), r.URL.Query().Get("q"), tags)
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
	note, err := n.app.Create(r.Context(), body.Content, body.Reason)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, toNote(note), nil
}

func (n notes) read(r *http.Request) (int, any, error) {
	note, err := n.app.Read(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, toNote(note), nil
}

func (n notes) update(r *http.Request) (int, any, error) {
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
	note, err := n.app.Update(r.Context(), chi.URLParam(r, "id"), app.Base{Revision: body.Revision, Hash: body.Hash}, body.Content, body.Reason)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, toNote(note), nil
}

func (n notes) history(r *http.Request) (int, any, error) {
	revisions, err := n.app.History(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, each(revisions, toRevisionSummary), nil
}

// fullHistory returns the revisions with their content, the oldest first. It
// is what another witt reads to sync.
func (n notes) fullHistory(r *http.Request) (int, any, error) {
	revisions, err := n.app.History(r.Context(), chi.URLParam(r, "id"))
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
	note, err := n.app.Append(r.Context(), chi.URLParam(r, "id"), body.After, revisions)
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
	note, revision, err := n.app.Revision(r.Context(), id, number)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, toRevision(note, revision), nil
}
