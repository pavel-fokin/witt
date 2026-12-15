package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

const maxSlugLength = 40

// store is the folder with the notes and their git repository.
type store struct {
	home string
}

// file is a file in the notes folder. A file without a name does not exist.
type file struct {
	name    string
	text    string
	modTime time.Time // zero for a file that is yet to be written
}

type note struct {
	id   string
	file file
	doc  document
}

func newNote(f file) note {
	doc := parseDocument(f.text)
	id := doc.id()
	if id == "" {
		id = printable(strings.TrimSuffix(f.name, ".md"))
	}
	return note{id: id, file: f, doc: doc}
}

// slug returns the slug in the file name, or "" if witt did not name the file.
func (n note) slug() string {
	slug, ok := strings.CutPrefix(n.file.name, strings.TrimSuffix(fileName(n.id, ""), ".md")+"-")
	if !ok {
		return ""
	}
	return strings.TrimSuffix(slug, ".md")
}

func (n note) hasTags(tags []string) bool {
	for _, tag := range tags {
		same := func(t string) bool { return strings.EqualFold(t, tag) }
		if !slices.ContainsFunc(n.doc.tags(), same) {
			return false
		}
	}
	return true
}

// notes reads all notes.
func (s store) notes() ([]note, error) {
	entries, err := os.ReadDir(s.path(""))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var notes []note
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".md") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		text, err := os.ReadFile(s.path(name))
		if err != nil {
			return nil, err
		}
		notes = append(notes, newNote(file{name: name, text: string(text), modTime: info.ModTime()}))
	}
	return notes, nil
}

// find returns the note with the id.
func (s store) find(id string) (note, error) {
	notes, err := s.notes()
	if err != nil {
		return note{}, err
	}
	notes = slices.DeleteFunc(notes, func(n note) bool { return n.id != id })
	switch len(notes) {
	case 0:
		return note{}, fmt.Errorf("no note %q", id)
	case 1:
		return notes[0], nil
	default:
		return note{}, fmt.Errorf("several notes have the id %q: %s and %s", id, notes[0].file.name, notes[1].file.name)
	}
}

// newID returns a random id that no note has.
func (s store) newID() (string, error) {
	notes, err := s.notes()
	if err != nil {
		return "", err
	}
	for {
		id := strings.ToLower(rand.Text()[:5]) // a-z and 2-7
		if !slices.ContainsFunc(notes, func(n note) bool { return n.id == id }) {
			return id, nil
		}
	}
}

// save changes a note's file and commits that. To create a note, from is
// file{}. If anything fails, the file is put back as it was.
func (s store) save(from, to file, message string) error {
	if to.name == from.name && to.text == from.text {
		return nil
	}
	if to.name != from.name {
		if _, err := os.Lstat(s.path(to.name)); err == nil {
			return fmt.Errorf("%s already exists", to.name)
		}
	}
	if err := os.MkdirAll(s.path(""), 0o755); err != nil {
		return err
	}
	repo := repository{dir: s.home}
	if err := repo.init(); err != nil {
		return err
	}
	if err := repo.commitNotes("sync: edits made outside witt"); err != nil {
		return err
	}

	err := s.replace(from, to)
	if err == nil {
		err = repo.commitNotes(message)
	}
	if err != nil {
		return errors.Join(err, s.replace(to, from))
	}
	return nil
}

// replace turns one file into the other on disk. Either may be file{}, to
// create or remove a file.
func (s store) replace(from, to file) error {
	if to.name == "" {
		return os.Remove(s.path(from.name))
	}
	if from.name != "" && from.name != to.name {
		if err := os.Rename(s.path(from.name), s.path(to.name)); err != nil {
			return err
		}
	}
	if to.text != from.text {
		if err := os.WriteFile(s.path(to.name), []byte(to.text), 0o644); err != nil {
			return err
		}
	}
	// A zero time leaves the time as it is.
	return os.Chtimes(s.path(to.name), time.Time{}, to.modTime)
}

// path returns the path of a file in the notes folder.
func (s store) path(name string) string {
	return filepath.Join(s.home, "notes", name)
}

// fileName returns the name of the file for a note. An id written by hand may
// have characters that would move the file to another folder or hide it.
func fileName(id, slug string) string {
	name := strings.TrimLeft(strings.ReplaceAll(id, "/", "-"), ".")
	if slug != "" {
		name += "-" + slug
	}
	return name + ".md"
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slugify makes a slug out of any text. It may come out empty.
func slugify(text string) string {
	slug := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(text), "-"), "-")
	if len(slug) > maxSlugLength {
		slug = strings.TrimRight(slug[:maxSlugLength], "-")
	}
	return slug
}

// printable replaces tabs, line breaks and other control characters by spaces,
// so that a text fits into one column of the search output.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}
