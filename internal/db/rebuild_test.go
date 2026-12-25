package db

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
)

var seed = flag.Uint64("seed", 0, "seed of the random run of operations, 0 for a new one")

// The notes follow from the log: built again from the events alone, they are the
// ones that the store has after any run of operations.
func TestNotesBuiltAgainFromTheEvents(t *testing.T) {
	run := *seed
	if run == 0 {
		run = uint64(time.Now().UnixNano())
	}
	t.Logf("run again with -seed=%d", run)
	random := rand.New(rand.NewPCG(run, 0))
	ctx := t.Context()
	d := open(t, filepath.Join(t.TempDir(), "test.db"))

	first, err := app.New(ctx, d, core.SourceWeb)
	if err != nil {
		t.Fatal(err)
	}
	apps := []*app.App{first, first.WithSource(core.SourceCLI), first.ForUser(addUser(t, d, "other"))}
	ids := map[uuid.UUID][]string{} // the notes of each user
	content := func() string {
		return fmt.Sprintf("# %d\n\n#t%d [to](witt://notes/abc23%d)", random.IntN(9), random.IntN(3), random.IntN(9))
	}
	for i := range 300 {
		a := apps[random.IntN(len(apps))]
		owner := userOf(t, a).ID
		own := ids[owner]
		if len(own) == 0 || random.IntN(8) == 0 {
			note, err := a.Create(ctx, content(), "new")
			if err != nil {
				t.Fatal(err)
			}
			ids[owner] = append(own, note.ShortID)
			continue
		}
		id := own[random.IntN(len(own))]
		// The person, who can also change what is archived.
		a = a.WithActor(core.ActorOfSource(core.SourceWeb, owner))
		note, err := a.Read(ctx, id)
		if err != nil { // in the trash
			if _, err := a.Restore(ctx, id); err != nil {
				t.Fatalf("operation %d: restore %s: %v", i, id, err)
			}
			continue
		}
		if random.IntN(4) == 0 {
			if err := a.RecordRead(ctx, id, note.Revision); err != nil {
				t.Fatalf("operation %d: read %s: %v", i, id, err)
			}
		}
		switch random.IntN(6) {
		case 0:
			_, err = a.Write(ctx, id, app.Base{}, content(), "write")
		case 1:
			_, err = a.Patch(ctx, id, app.Base{}, []core.Edit{{Op: "append", Text: new(content())}}, "patch")
		case 2:
			err = a.Delete(ctx, id, time.Now())
		case 3:
			// What a sync does with edits that clash.
			if note.Revision > 1 {
				err = removeEditsAfter(t, d, note, 1+random.IntN(note.Revision-1))
			}
		case 4:
			_, err = a.Write(ctx, id, app.Base{}, note.Content, "the same")
		case 5:
			_, err = a.WithSource(core.SourceWeb).Archive(ctx, id, !note.Archived())
		}
		if err != nil {
			t.Fatalf("operation %d on %s: %v", i, id, err)
		}
	}

	users := []core.User{userOf(t, first), userOf(t, apps[2])}
	all := func() (notes []core.Note) {
		for _, user := range users {
			notes = append(notes, allNotes(t, d, user.ID)...)
		}
		return notes
	}
	want := all()

	if _, err := d.conn.Exec("DELETE FROM notes"); err != nil {
		t.Fatal(err)
	}
	rows, err := d.conn.QueryContext(ctx, selectEvents+"ORDER BY rowid")
	events, err := scanAll(rows, err, func(r row) (core.Event, error) { return scanEvent(r) })
	if err != nil {
		t.Fatal(err)
	}
	built := map[uuid.UUID]core.Note{}
	for _, event := range events {
		id := event.SubjectID
		if built[id], err = core.Apply(built[id], event); err != nil {
			t.Fatal(err)
		}
	}
	for _, note := range built {
		if err := d.insertNote(ctx, note); err != nil {
			t.Fatal(err)
		}
	}
	if got := all(); !reflect.DeepEqual(got, want) {
		t.Errorf("built again = %+v, want %+v", got, want)
	}

	// Nothing depends on the reads: without them the notes are the same.
	without := map[uuid.UUID]core.Note{}
	reads := 0
	for _, event := range events {
		if event.Kind == core.NoteRead {
			reads++
			continue
		}
		if without[event.SubjectID], err = core.Apply(without[event.SubjectID], event); err != nil {
			t.Fatal(err)
		}
	}
	if reads == 0 || !reflect.DeepEqual(without, built) {
		t.Errorf("without the %d reads = %+v, want %+v", reads, without, built)
	}
	t.Logf("%d events gave %d notes", len(events), len(want))
}

// userOf returns the user that the App acts as.
func userOf(t *testing.T, a *app.App) core.User {
	t.Helper()
	user, err := a.User(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return user
}

// removeEditsAfter takes the edits of a note after a revision out of the log.
func removeEditsAfter(t *testing.T, d *DB, note core.Note, revision int) error {
	t.Helper()
	events, err := d.NoteEvents(t.Context(), note.UserID, note.ID)
	if err != nil {
		t.Fatal(err)
	}
	var ids []uuid.UUID
	for _, event := range events {
		if event.Payload.Revision > revision {
			ids = append(ids, event.ID)
		}
	}
	return d.RemoveEvents(t.Context(), note.UserID, note.ID, ids)
}
