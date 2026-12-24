package core

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// SavedView is a choice of tags that the person has given a name. It shows the
// notes that have all of them.
type SavedView struct {
	ID     uuid.UUID // UUIDv7, so views sort by when they were first saved
	UserID uuid.UUID
	Name   string
	Tags   []string
	// Deleted views are kept, as their events are: one that is saved again is
	// back in its place.
	Deleted bool
}

// maxViewName is how long the name of a view can be, in characters.
const maxViewName = 100

// NewSavedView returns a view of the user with a new id.
func NewSavedView(userID uuid.UUID, name string, tags []string) (SavedView, error) {
	return SavedView{ID: newID(), UserID: userID}.With(name, tags)
}

// With returns the view with another name and other tags, without the spaces
// around them, and not deleted.
func (v SavedView) With(name string, tags []string) (SavedView, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return SavedView{}, Errorf(Invalid, "A view needs a name.")
	case !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl):
		return SavedView{}, Errorf(Invalid, "The name of a view is one line of text.")
	case utf8.RuneCountInString(name) > maxViewName:
		return SavedView{}, Errorf(Invalid, "The name of a view has at most %d characters.", maxViewName)
	}
	clean, err := ParseTags(strings.Join(tags, ","))
	if err != nil {
		return SavedView{}, err
	}
	if len(clean) == 0 {
		return SavedView{}, Errorf(Invalid, "A view needs a tag.")
	}
	v.Name, v.Tags, v.Deleted = name, clean, false
	return v, nil
}

// Same reports whether both have the same name and tags, and neither or both
// are deleted.
func (v SavedView) Same(other SavedView) bool {
	return v.Name == other.Name && slices.Equal(v.Tags, other.Tags) && v.Deleted == other.Deleted
}

// SavedEvent returns the event that gives the view its name and tags. It makes
// the view, if there is none yet, and brings back a deleted one.
func (v SavedView) SavedEvent(actor Actor, source string, at time.Time) Event {
	event := v.event(ViewSaved, actor, source, at)
	event.Payload = Payload{Name: v.Name, Tags: strings.Join(v.Tags, ",")}
	return event
}

// DeletedEvent returns the event that deletes the view.
func (v SavedView) DeletedEvent(actor Actor, source string, at time.Time) Event {
	return v.event(ViewDeleted, actor, source, at)
}

func (v SavedView) event(kind string, actor Actor, source string, at time.Time) Event {
	return Event{
		ID: newID(), UserID: v.UserID, Actor: actor, Kind: kind, Source: source,
		SubjectType: SubjectView, SubjectID: v.ID, CreatedAt: at,
	}
}

// ApplyToView returns the state of a view after the event. The last event alone
// tells it, so there is nothing to settle when two witts have changed a view:
// the one that the order of the events has last wins.
func ApplyToView(view SavedView, event Event) SavedView {
	view.ID, view.UserID = event.SubjectID, event.UserID
	view.Deleted = event.Kind == ViewDeleted
	if event.Kind == ViewSaved {
		view.Name, view.Tags = event.Payload.Name, strings.Split(event.Payload.Tags, ",")
	}
	return view
}
