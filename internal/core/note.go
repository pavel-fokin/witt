// Package core holds what witt is about: notes, their revisions and the users
// they belong to, with the rules for them and the Store that keeps them.
package core

import (
	"crypto/rand"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// User is who notes belong to.
type User struct {
	ID        uuid.UUID
	Username  string
	CreatedAt time.Time
}

// Note is a note as it is now.
type Note struct {
	ID        uuid.UUID // for the store, never shown
	ShortID   string    // what people and agents call the id
	UserID    uuid.UUID
	Revision  int    // the number of the current revision, from 1
	Slug      string // "" for none
	Tags      []string
	Content   string    // without blank lines around it
	UpdatedAt time.Time // a new slug does not count
}

// Where a change came from.
const (
	SourceCLI = "cli"
	SourceWeb = "web"
)

// Revision is a state that a note has had.
type Revision struct {
	NoteID    uuid.UUID
	Number    int
	Slug      string
	Tags      []string
	Content   string
	Reason    string // why the note was changed, or ""
	Source    string // where the change came from: a Source constant, or "" if unknown
	CreatedAt time.Time
}

// NewUser returns a user with a new id.
func NewUser(username string, now time.Time) User {
	return User{ID: newID(), Username: username, CreatedAt: now}
}

// NewNote returns the first revision of a note. The slug may be any text, or ""
// for none. The tags are as ParseTags returns them.
func NewNote(userID uuid.UUID, content, slug string, tags []string, now time.Time) (Note, error) {
	content, err := cleanContent(content)
	if err != nil {
		return Note{}, err
	}
	return Note{
		ID:        newID(),
		ShortID:   NewShortID(),
		UserID:    userID,
		Revision:  1,
		Slug:      slugify(slug),
		Tags:      tags,
		Content:   content,
		UpdatedAt: now,
	}, nil
}

// Edit replaces the content, and the tags unless they are nil. It reports
// whether that makes a new revision: the same content and tags do not.
func (n *Note) Edit(content string, tags *[]string, now time.Time) (changed bool, err error) {
	content, err = cleanContent(content)
	if err != nil {
		return false, err
	}
	newTags := n.Tags
	if tags != nil {
		newTags = *tags
	}
	if content == n.Content && slices.Equal(newTags, n.Tags) {
		return false, nil
	}
	n.Content, n.Tags, n.UpdatedAt = content, newTags, now
	n.Revision++
	return true, nil
}

// Rename changes the slug, which may be made of any text with letters a-z or
// digits. It reports whether that makes a new revision: the same slug does not.
func (n *Note) Rename(newSlug string) (changed bool, err error) {
	slug := slugify(newSlug)
	if slug == "" {
		return false, fmt.Errorf("slug %q has no letters a-z or digits", newSlug)
	}
	if slug == n.Slug {
		return false, nil
	}
	n.Slug = slug
	n.Revision++
	return true, nil
}

// Snapshot returns the current state of the note as a revision.
func (n Note) Snapshot(reason, source string, now time.Time) Revision {
	return Revision{
		NoteID:    n.ID,
		Number:    n.Revision,
		Slug:      n.Slug,
		Tags:      n.Tags,
		Content:   n.Content,
		Reason:    strings.TrimSpace(reason),
		Source:    source,
		CreatedAt: now,
	}
}

// At returns the note as it was in a revision.
func (n Note) At(revision Revision) Note {
	n.Revision = revision.Number
	n.Slug, n.Tags, n.Content = revision.Slug, revision.Tags, revision.Content
	n.UpdatedAt = revision.CreatedAt
	return n
}

// Title returns the first non-blank line of the content without leading #s.
func (n Note) Title() string {
	line, _, _ := strings.Cut(strings.TrimSpace(n.Content), "\n")
	return strings.TrimSpace(strings.TrimLeft(line, "#"))
}

// HasTags reports whether the note has all of the tags.
func (n Note) HasTags(tags []string) bool {
	return !slices.ContainsFunc(tags, func(tag string) bool { return !slices.Contains(n.Tags, tag) })
}

// NewShortID returns a random id in lowercase Crockford Base32, which has no
// letters that look like digits.
func NewShortID() string {
	const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"
	var id [6]byte
	rand.Read(id[:]) // never fails
	for i := range id {
		id[i] = alphabet[id[i]%32]
	}
	return string(id[:])
}

func newID() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}
