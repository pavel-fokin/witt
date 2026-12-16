// Package notes keeps markdown notes in a folder, one file per note, with every
// change committed to git.
package notes

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Summary is what Search tells about a note. Its texts have no tabs or line
// breaks.
type Summary struct {
	ID    string
	Title string
	Tags  []string
}

// Create makes a note and returns its id. The slug may be any text, or "" for
// none. The tags are as ParseTags returns them.
func (s Store) Create(content, slug string, tags []string, reason string) (string, error) {
	content, err := cleanContent(content)
	if err != nil {
		return "", err
	}
	id, err := s.newID()
	if err != nil {
		return "", err
	}
	var n note
	n.setID(id)
	n.setTags(tags)
	n.setContent(content)
	text, err := n.text()
	if err != nil {
		return "", err
	}
	slug = slugify(slug)
	created := file{name: fileName(id, slug), text: text}
	if err := s.save(file{}, created, commitMessage("create", id, slug, reason)); err != nil {
		return "", err
	}
	return id, nil
}

// Read returns the text of a note's file.
func (s Store) Read(id string) (string, error) {
	stored, err := s.find(id)
	if err != nil {
		return "", err
	}
	return stored.file.text, nil
}

// Update replaces the content of a note, and its tags unless they are nil.
func (s Store) Update(id, content string, tags *[]string, reason string) error {
	stored, err := s.find(id)
	if err != nil {
		return err
	}
	content, err = cleanContent(content)
	if err != nil {
		return err
	}
	stored.note.setID(stored.id)
	if tags != nil {
		stored.note.setTags(*tags)
	}
	stored.note.setContent(content)
	text, err := stored.note.text()
	if err != nil {
		return err
	}
	updated := file{name: stored.file.name, text: text}
	return s.save(stored.file, updated, commitMessage("update", stored.id, stored.slug(), reason))
}

// Rename changes the slug, which is the name of a note's file. The new slug may
// be made of any text with letters a-z or digits.
func (s Store) Rename(id, newSlug, reason string) error {
	slug := slugify(newSlug)
	if slug == "" {
		return fmt.Errorf("slug %q has no letters a-z or digits", newSlug)
	}
	stored, err := s.find(id)
	if err != nil {
		return err
	}
	// The new file name no longer gives the id, so the frontmatter has to.
	stored.note.setID(stored.id)
	text, err := stored.note.text()
	if err != nil {
		return err
	}
	renamed := file{name: fileName(stored.id, slug), text: text, modTime: stored.file.modTime}
	return s.save(stored.file, renamed, commitMessage("rename", stored.id, slug, reason))
}

// Search returns the notes that have the query somewhere in their text, in any
// case, and all of the tags. The most recently modified come first.
func (s Store) Search(query string, tags []string) ([]Summary, error) {
	// Unlike comparing lowercased text, (?i) also matches letters with several
	// lowercase forms, such as the Greek sigma.
	pattern, err := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
	if err != nil {
		return nil, fmt.Errorf("bad query: %w", err)
	}
	notes, err := s.notes()
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(notes, func(a, b storedNote) int {
		return b.file.modTime.Compare(a.file.modTime)
	})
	var found []Summary
	for _, stored := range notes {
		if !stored.hasTags(tags) || !pattern.MatchString(stored.file.text) {
			continue
		}
		summary := Summary{ID: stored.id, Title: printable(stored.note.title())}
		for _, tag := range stored.note.tags() {
			summary.Tags = append(summary.Tags, printable(tag))
		}
		found = append(found, summary)
	}
	return found, nil
}

// cleanContent drops the blank lines around the content of a note. Frontmatter
// with an id is dropped too, so that what Read returns can be passed to Update.
func cleanContent(input string) (string, error) {
	content := trimBlankLines(input)
	if n := parseNote(content); n.id() != "" {
		content = trimBlankLines(n.content)
	}
	if content == "" {
		return "", errors.New("no content")
	}
	return content, nil
}

func commitMessage(command, id, slug, reason string) string {
	message := command + " " + id
	if reason = strings.TrimSpace(reason); reason != "" {
		return message + ": " + reason
	}
	if slug != "" {
		return message + " " + slug
	}
	return message
}
