package app

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/core"
)

// Views returns the saved views, in the order in which they were first saved.
func (a *App) Views(ctx context.Context) (views []core.SavedView, err error) {
	err = a.view(ctx, func(s core.Store, user core.User) error {
		views, err = s.SavedViews(ctx, user.ID)
		return err
	})
	return slices.DeleteFunc(views, func(view core.SavedView) bool { return view.Deleted }), err
}

// SaveView makes a view of the notes that have all the tags.
func (a *App) SaveView(ctx context.Context, name string, tags []string) (view core.SavedView, err error) {
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		if view, err = core.NewSavedView(user.ID, name, tags); err != nil {
			return err
		}
		views, err := s.SavedViews(ctx, user.ID)
		if err != nil {
			return err
		}
		return a.recordView(ctx, s, user, views, view)
	})
	return view, err
}

// ChangeView gives a view another name and other tags. A deleted one is back
// with them, in the place it had.
func (a *App) ChangeView(ctx context.Context, id uuid.UUID, name string, tags []string) (view core.SavedView, err error) {
	err = a.inTx(ctx, func(s core.Store, user core.User) error {
		views, before, err := viewWith(ctx, s, user, id)
		if err != nil {
			return err
		}
		if view, err = before.With(name, tags); err != nil || view.Same(before) {
			return err
		}
		return a.recordView(ctx, s, user, views, view)
	})
	return view, err
}

// recordView saves the view, unless another of the views has its name.
func (a *App) recordView(ctx context.Context, s core.Store, user core.User, views []core.SavedView, view core.SavedView) error {
	if slices.ContainsFunc(views, func(other core.SavedView) bool {
		return !other.Deleted && other.ID != view.ID && strings.EqualFold(other.Name, view.Name)
	}) {
		return core.Errorf(core.Conflict, "There is a view with this name.")
	}
	return s.RecordView(ctx, view.SavedEvent(a.author(user), a.source, now()))
}

// DeleteView deletes a view. Its notes and their tags stay as they are.
func (a *App) DeleteView(ctx context.Context, id uuid.UUID) error {
	return a.inTx(ctx, func(s core.Store, user core.User) error {
		_, view, err := viewWith(ctx, s, user, id)
		if err != nil || view.Deleted {
			return err
		}
		return s.RecordView(ctx, view.DeletedEvent(a.author(user), a.source, now()))
	})
}

// viewWith returns all the views of the user and the one with the id, which may
// be deleted.
func viewWith(ctx context.Context, s core.Store, user core.User, id uuid.UUID) ([]core.SavedView, core.SavedView, error) {
	views, err := s.SavedViews(ctx, user.ID)
	if err != nil {
		return nil, core.SavedView{}, err
	}
	place := slices.IndexFunc(views, func(view core.SavedView) bool { return view.ID == id })
	if place < 0 {
		return nil, core.SavedView{}, core.Errorf(core.NotFound, "There is no such view.")
	}
	return views, views[place], nil
}
