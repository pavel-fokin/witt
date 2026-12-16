package notes

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Store is the folder with the notes and their git repository.
type Store struct {
	home string
}

// NewStore returns the store in the folder home. The folder and its repository
// are made when first needed.
func NewStore(home string) Store {
	return Store{home: home}
}

// file is a file in the notes folder. A file without a name does not exist.
type file struct {
	name    string
	text    string
	modTime time.Time // zero for a file that is yet to be written
}

// storedNote is a note together with its file. Its id is the one in the
// frontmatter, or the file name if there is none.
type storedNote struct {
	id   string
	file file
	note note
}

func newStoredNote(f file) storedNote {
	n := parseNote(f.text)
	id := n.id()
	if id == "" {
		id = printable(strings.TrimSuffix(f.name, ".md"))
	}
	return storedNote{id: id, file: f, note: n}
}

// slug returns the slug that is the file name, or "" if the file is named by
// the id or has a name that witt would not give it.
func (n storedNote) slug() string {
	name := strings.TrimSuffix(n.file.name, ".md")
	if n.file.name == fileName(n.id, "") || name != slugify(name) {
		return ""
	}
	return name
}

func (n storedNote) hasTags(tags []string) bool {
	for _, tag := range tags {
		same := func(t string) bool { return strings.EqualFold(t, tag) }
		if !slices.ContainsFunc(n.note.tags(), same) {
			return false
		}
	}
	return true
}

// notes reads all notes.
func (s Store) notes() ([]storedNote, error) {
	entries, err := os.ReadDir(s.path(""))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var notes []storedNote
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
		notes = append(notes, newStoredNote(file{name: name, text: string(text), modTime: info.ModTime()}))
	}
	return notes, nil
}

// find returns the note with the id.
func (s Store) find(id string) (storedNote, error) {
	notes, err := s.notes()
	if err != nil {
		return storedNote{}, err
	}
	notes = slices.DeleteFunc(notes, func(n storedNote) bool { return n.id != id })
	switch len(notes) {
	case 0:
		return storedNote{}, fmt.Errorf("no note %q", id)
	case 1:
		return notes[0], nil
	default:
		return storedNote{}, fmt.Errorf("several notes have the id %q: %s and %s", id, notes[0].file.name, notes[1].file.name)
	}
}

// newID returns a random id that no note has.
func (s Store) newID() (string, error) {
	notes, err := s.notes()
	if err != nil {
		return "", err
	}
	for {
		id := strings.ToLower(rand.Text()[:5]) // a-z and 2-7
		if !slices.ContainsFunc(notes, func(n storedNote) bool { return n.id == id }) {
			return id, nil
		}
	}
}

// save changes a note's file and commits that. To create a note, from is
// file{}. If anything fails, the file is put back as it was.
func (s Store) save(from, to file, message string) error {
	if to.name == from.name && to.text == from.text {
		return nil
	}
	if to.name != from.name {
		if err := s.checkNameIsFree(to.name); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(s.path(""), 0o755); err != nil {
		return err
	}
	r := repo{dir: s.home}
	if err := r.init(); err != nil {
		return err
	}
	if err := r.commitNotes("sync: edits made outside witt"); err != nil {
		return err
	}

	err := s.replace(from, to)
	if err == nil {
		err = r.commitNotes(message)
	}
	if err != nil {
		return errors.Join(err, s.replace(to, from))
	}
	return nil
}

// checkNameIsFree returns an error if there is a file with the name. The error
// gives the id of the note in that file, so that the note can be read.
func (s Store) checkNameIsFree(name string) error {
	taken, err := os.Lstat(s.path(name))
	if err != nil {
		return nil // writing the file will tell if anything is wrong
	}
	notes, err := s.notes()
	if err != nil {
		return err
	}
	for _, n := range notes {
		// The names may differ in case if the file system ignores it.
		info, err := os.Lstat(s.path(n.file.name))
		if err == nil && os.SameFile(info, taken) {
			return fmt.Errorf("%s already exists, it is the note %q", name, n.id)
		}
	}
	return fmt.Errorf("%s already exists", name)
}

// replace turns one file into the other on disk. Either may be file{}, to
// create or remove a file.
func (s Store) replace(from, to file) error {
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
func (s Store) path(name string) string {
	return filepath.Join(s.home, "notes", name)
}

// fileName returns the name of the file for a note: the slug, or the id if
// there is none. An id written by hand may have characters that would move the
// file to another folder or hide it.
func fileName(id, slug string) string {
	if slug != "" {
		return slug + ".md"
	}
	return strings.TrimLeft(strings.ReplaceAll(id, "/", "-"), ".") + ".md"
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
