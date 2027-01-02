package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

type viewJSON struct {
	ID uuid.UUID `json:"id"`
	viewBodyJSON
}

// viewBodyJSON is what the page sends to save a view.
type viewBodyJSON struct {
	Name string   `json:"name"`
	Tags []string `json:"tags"`
}

func toView(v core.SavedView) viewJSON { return viewJSON{v.ID, viewBodyJSON{v.Name, v.Tags}} }

func listViews(r *http.Request) (int, any, error) {
	views, err := appOf(r).Views(r.Context())
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, each(views, toView), nil
}

func saveView(r *http.Request) (int, any, error) {
	var body viewBodyJSON
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	view, err := appOf(r).SaveView(r.Context(), body.Name, body.Tags)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusCreated, toView(view), nil
}

func changeView(r *http.Request) (int, any, error) {
	var body viewBodyJSON
	if err := read(r, &body); err != nil {
		return 0, nil, err
	}
	view, err := appOf(r).ChangeView(r.Context(), uuidOf(r, "id"), body.Name, body.Tags)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, toView(view), nil
}

func deleteView(r *http.Request) (int, any, error) {
	if err := appOf(r).DeleteView(r.Context(), uuidOf(r, "id")); err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, nil
}

// uuidOf is the zero UUID, which nothing has, for what is not an id.
func uuidOf(r *http.Request, param string) uuid.UUID {
	id, _ := uuid.Parse(chi.URLParam(r, param))
	return id
}
