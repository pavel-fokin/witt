// Package archive keeps notes with their history in one zip file, to back them
// up or move them to another witt. witt.json has all of it. The files in
// notes/ are the current texts, only for people to read.
package archive

import (
	"archive/zip"
	"encoding/json"
	"io"
	"time"
	"unicode/utf8"

	"github.com/pavel-fokin/witt/internal/core"
)

// version is that of the format of witt.json. Version 1 did not tell which
// notes are archived, and is read as well.
const version = 2

const dataFile = "witt.json"

// data is witt.json. The notes are decoded once the version is known, as
// another one may give them another shape.
type data struct {
	Version int             `json:"version"`
	Notes   json.RawMessage `json:"notes"`
}

type note struct {
	ID         string     `json:"id"`
	ArchivedAt time.Time  `json:"archivedAt,omitzero"`
	Revisions  []revision `json:"revisions"`
}

type revision struct {
	Number    int        `json:"number"`
	Content   string     `json:"content"`
	Reason    string     `json:"reason"`
	Source    string     `json:"source"`
	Actor     core.Actor `json:"actor,omitzero"` // archives made before have none
	CreatedAt time.Time  `json:"createdAt"`
}

// Write writes the archive of the notes.
func Write(w io.Writer, notes []core.NoteHistory) error {
	z := zip.NewWriter(w)
	all := make([]note, len(notes)) // [] in JSON, not null, when there are none
	for i, n := range notes {
		all[i] = note{ID: n.Note.ShortID, ArchivedAt: n.Note.ArchivedAt, Revisions: make([]revision, len(n.Revisions))}
		for j, r := range n.Revisions {
			all[i].Revisions[j] = revision{r.Number, r.Content, r.Reason, r.Source, r.Actor, r.CreatedAt}
		}
		file, err := z.Create("notes/" + n.Note.ShortID + ".md")
		if err != nil {
			return err
		}
		if _, err := io.WriteString(file, n.Note.Text()); err != nil {
			return err
		}
	}
	file, err := z.Create(dataFile)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	encoder.SetEscapeHTML(false)
	err = encoder.Encode(struct {
		Version int    `json:"version"`
		Notes   []note `json:"notes"`
	}{version, all})
	if err != nil {
		return err
	}
	return z.Close()
}

// Read returns the notes of an archive, which have only their short ids, when
// they were archived and revisions. It does not check them: that is for those who keep them.
func Read(r io.ReaderAt, size int64) ([]core.NoteHistory, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, invalid(err)
	}
	file, err := z.Open(dataFile)
	if err != nil {
		return nil, invalid(err)
	}
	defer file.Close()
	// Reading to the end checks the file against its checksum.
	text, err := io.ReadAll(file)
	if err != nil {
		return nil, invalid(err)
	}
	// Checked first: the decoder replaces broken bytes.
	if !utf8.Valid(text) {
		return nil, core.Errorf(core.Invalid, "the text of the archive is not UTF-8")
	}
	var d data
	if err := json.Unmarshal(text, &d); err != nil {
		return nil, invalid(err)
	}
	if d.Version != 1 && d.Version != version {
		return nil, core.Errorf(core.Invalid, "the archive has version %d, this witt reads up to %d", d.Version, version)
	}
	var all []note
	if err := json.Unmarshal(d.Notes, &all); err != nil {
		return nil, invalid(err)
	}
	notes := make([]core.NoteHistory, len(all))
	for i, n := range all {
		notes[i].Note.ShortID, notes[i].Note.ArchivedAt = n.ID, n.ArchivedAt
		for _, r := range n.Revisions {
			notes[i].Revisions = append(notes[i].Revisions, core.Revision{
				Number: r.Number, Content: r.Content, Reason: r.Reason, Source: r.Source, Actor: r.Actor, CreatedAt: r.CreatedAt,
			})
		}
	}
	return notes, nil
}

func invalid(err error) error {
	return core.Errorf(core.Invalid, "not a witt archive: %v", err)
}
