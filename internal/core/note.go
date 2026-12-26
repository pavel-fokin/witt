// Package core holds what witt is about: notes, their revisions and the users
// they belong to, with the rules for them and the Store that keeps them.
package core

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// User is who notes belong to.
type User struct {
	ID       uuid.UUID
	Username string
	// PasswordHash is the password in the PHC string format, "" for a user who
	// cannot sign in.
	PasswordHash string
	CreatedAt    time.Time
}

// Note is a note as it is now.
type Note struct {
	ID        uuid.UUID // for the store, never shown
	ShortID   string    // what people and agents call the id
	UserID    uuid.UUID
	Revision  int      // the number of the current revision, from 1
	Tags      []string // as FindTags finds them in the content
	Links     []string // short ids of other notes, as FindLinks finds them in the content
	Content   string   // without blank lines around it
	UpdatedAt time.Time
	DeletedAt time.Time // when the note was put in the trash, zero for a live note
	// ArchivedAt is when the person put the note away, zero for a note in use.
	ArchivedAt time.Time
	// TextEventID, TrashEventID and ArchiveEventID are the last events of the
	// chains of the note, which the next event of each follows. The last two are
	// uuid.Nil until the note is deleted or archived for the first time.
	TextEventID    uuid.UUID
	TrashEventID   uuid.UUID
	ArchiveEventID uuid.UUID
}

// NoteHistory is a note with all the revisions it has had, the oldest first.
type NoteHistory struct {
	Note      Note
	Revisions []Revision
}

// Where a change came from.
const (
	SourceCLI = "cli"
	SourceWeb = "web"
	SourceAPI = "api" // a program with the API token
)

// Revision is a state that a note has had.
type Revision struct {
	NoteID    uuid.UUID
	Number    int
	Content   string
	Reason    string // why the note was changed, or ""
	Source    string // where the change came from: a Source constant, or "" if unknown
	Actor     Actor  // who made it
	CreatedAt time.Time
}

// NewUser returns a user with a new id.
func NewUser(username string, now time.Time) User {
	return User{ID: newID(), Username: username, CreatedAt: now}
}

// NewNote returns the first revision of a note.
func NewNote(userID uuid.UUID, content string, now time.Time) (Note, error) {
	content, err := cleanContent(content)
	if err != nil {
		return Note{}, err
	}
	note := Note{ID: newID(), ShortID: NewShortID(), UserID: userID, Revision: 1, UpdatedAt: now}
	note.setContent(content)
	return note, nil
}

// setContent replaces the content, with the tags and links found in it.
func (n *Note) setContent(content string) {
	n.Content, n.Tags, n.Links = content, FindTags(content), FindLinks(content, n.ShortID)
}

// Edit replaces the content. It reports whether that makes a new revision: the
// same content does not.
func (n *Note) Edit(content string, now time.Time) (changed bool, err error) {
	content, err = cleanContent(content)
	if err != nil {
		return false, err
	}
	return n.editContent(content, now), nil
}

func (n *Note) editContent(content string, now time.Time) bool {
	if content == n.Content {
		return false
	}
	n.setContent(content)
	n.UpdatedAt = now
	n.Revision++
	return true
}

// EmptyNote returns a note with a given short id and no revisions yet, for
// Append to fill with revisions made elsewhere.
func EmptyNote(userID uuid.UUID, shortID string) Note {
	return Note{ID: newID(), ShortID: shortID, UserID: userID}
}

// Append makes the note the revision that follows its own, as another witt
// made it: with its content, reason, source, author and time, and tags and links
// from the content. A revision without an author gets the one that its source
// tells, and one by the person gets the note's user. It returns that revision as this note's.
func (n *Note) Append(revision Revision) (Revision, error) {
	if revision.Number != n.Revision+1 {
		return Revision{}, Errorf(Invalid, "revision %d does not follow revision %d", revision.Number, n.Revision)
	}
	if !ValidSource(revision.Source) {
		return Revision{}, Errorf(Invalid, "revision %d has an unknown source %q", revision.Number, revision.Source)
	}
	// The content is kept as it is: it was cleaned where it was made, and
	// cleaning it again could change it, such as drop a second frontmatter.
	content := revision.Content
	if strings.TrimSpace(content) == "" {
		return Revision{}, Errorf(Invalid, "revision %d has no content", revision.Number)
	}
	if !utf8.ValidString(content) || !utf8.ValidString(revision.Reason) {
		return Revision{}, Errorf(Invalid, "revision %d is not UTF-8", revision.Number)
	}
	actor := revision.Actor
	if actor == (Actor{}) {
		actor = ActorOfSource(revision.Source, n.UserID)
	}
	if !actor.Valid() {
		return Revision{}, Errorf(Invalid, "revision %d has an unknown author", revision.Number)
	}
	// The person has another id in each witt.
	if actor.Type == ActorUser {
		actor.ID = n.UserID.String()
	}
	n.setContent(content)
	n.Revision, n.UpdatedAt = revision.Number, revision.CreatedAt
	return n.Snapshot(revision.Reason, actor, revision.Source, revision.CreatedAt), nil
}

// Snapshot returns the current state of the note as a revision.
func (n Note) Snapshot(reason string, actor Actor, source string, now time.Time) Revision {
	return Revision{
		NoteID:    n.ID,
		Number:    n.Revision,
		Content:   n.Content,
		Reason:    strings.TrimSpace(reason),
		Source:    source,
		Actor:     actor,
		CreatedAt: now,
	}
}

// At returns the note as it was in a revision.
func (n Note) At(revision Revision) Note {
	n.Revision = revision.Number
	n.setContent(revision.Content)
	n.UpdatedAt = revision.CreatedAt
	return n
}

// Deleted reports whether the note is in the trash.
func (n Note) Deleted() bool { return !n.DeletedAt.IsZero() }

// Archived reports whether the person has put the note away. It is not in the
// lists then, but words still find it.
func (n Note) Archived() bool { return !n.ArchivedAt.IsZero() }

// Title returns the first non-blank line of the content as a page shows it,
// without its markup. A line that shows no text, as an image alone, is kept as
// it is written.
func (n Note) Title() string {
	line := n.titleLine()
	// As a heading, or the number of "1. Plan" would be taken for that of a list.
	// It is closed, or the last # of "Learn C #" would be taken for its end.
	if shown := strings.TrimSpace(show("# " + line + " #").text); shown != "" {
		return shown
	}
	return line
}

// titleLine returns the first non-blank line of the content without leading #s.
func (n Note) titleLine() string {
	line, _, _ := strings.Cut(strings.TrimSpace(n.Content), "\n")
	return strings.TrimSpace(strings.TrimLeft(line, "#"))
}

// HasTags reports whether the note has all of the tags.
func (n Note) HasTags(tags []string) bool {
	return !slices.ContainsFunc(tags, func(tag string) bool { return !slices.Contains(n.Tags, tag) })
}

const shortIDAlphabet = "0123456789abcdefghjkmnpqrstvwxyz"

// shortIDPattern matches a short id in a regular expression.
const shortIDPattern = `[` + shortIDAlphabet + `]{6}`

// ValidShortID reports whether id looks like what NewShortID returns.
func ValidShortID(id string) bool {
	return len(id) == 6 && !strings.ContainsFunc(id, func(r rune) bool { return !strings.ContainsRune(shortIDAlphabet, r) })
}

// ValidSource reports whether source is a Source constant or "" for unknown.
func ValidSource(source string) bool {
	switch source {
	case SourceCLI, SourceWeb, SourceAPI, "":
		return true
	}
	return false
}

// ContentHash returns the SHA-256 of content in lowercase hex. The API gives
// it, so that an edit can say which text it started from.
func ContentHash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// NewShortID returns a random id in lowercase Crockford Base32, which has no
// letters that look like digits.
func NewShortID() string {
	var id [6]byte
	rand.Read(id[:]) // never fails
	for i := range id {
		id[i] = shortIDAlphabet[id[i]%32]
	}
	return string(id[:])
}

func newID() uuid.UUID {
	return uuid.Must(uuid.NewV7())
}
