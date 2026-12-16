package server

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

// api returns the handler of the JSON API, to be mounted at /api.
func api(a *app.App) http.Handler {
	s := notes{a}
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
	r.Get("/notes/{id}/revisions", handle(s.history))
	r.Get("/notes/{id}/revisions/{number}", handle(s.revision))
	return r
}

// notes has the handlers of the API.
type notes struct{ app *app.App }

func (n notes) user(*http.Request) (int, any, error) {
	return http.StatusOK, userJSON{n.app.User().Username}, nil
}

func (n notes) search(r *http.Request) (int, any, error) {
	tags, err := core.ParseTags(r.URL.Query().Get("tags"))
	if err != nil {
		return 0, nil, err
	}
	found, err := n.app.Search(r.Context(), r.URL.Query().Get("q"), tags)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, each(found, toNoteSummary), nil
}

func (n notes) create(r *http.Request) (int, any, error) {
	var body newNoteJSON
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	tags, err := core.TagList(body.Tags)
	if err != nil {
		return 0, nil, err
	}
	note, err := n.app.Create(r.Context(), body.Content, "", tags, body.Reason)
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
	var tags *[]string // nil keeps the tags
	if body.Tags != nil {
		list, err := core.TagList(*body.Tags)
		if err != nil {
			return 0, nil, err
		}
		tags = &list
	}
	note, err := n.app.Update(r.Context(), chi.URLParam(r, "id"), body.Revision, body.Content, tags, body.Reason)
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
