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
	// theirs are revisions made elsewhere that follow revision after.
	made := 0 // so that no text made elsewhere is one that is here
	theirs := func(after int) []core.Revision {
		var all []core.Revision
		for i := range 1 + random.IntN(2) {
			made++
			all = append(all, core.Revision{Number: after + 1 + i, Content: fmt.Sprintf("theirs %d %s", made, content()), Source: core.SourceAPI, CreatedAt: now})
		}
		return all
	}
	for i := range 300 {
		a := apps[random.IntN(len(apps))]
		owner := a.User().ID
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
		note, err := a.Read(ctx, id)
		if err != nil { // in the trash
			if _, err := a.Restore(ctx, id); err != nil {
				t.Fatalf("operation %d: restore %s: %v", i, id, err)
			}
			continue
		}
		switch random.IntN(6) {
		case 0:
			_, err = a.Write(ctx, id, app.Base{}, content(), "write")
		case 1:
			_, err = a.Patch(ctx, id, app.Base{}, []core.Edit{{Op: "append", Text: new(content())}}, "patch")
		case 2:
			err = a.Delete(ctx, id, time.Now())
		case 3:
			_, err = a.Append(ctx, id, note.Revision, theirs(note.Revision))
		case 4:
			common := 1 + random.IntN(note.Revision)
			if common < note.Revision {
				var kept core.Note
				kept, err = a.ResolveConflict(ctx, id, common, theirs(common))
				ids[owner] = append(ids[owner], kept.ShortID)
			}
		case 5:
			_, err = a.Write(ctx, id, app.Base{}, note.Content, "the same")
		}
		if err != nil {
			t.Fatalf("operation %d on %s: %v", i, id, err)
		}
	}

	users := []core.User{first.User(), apps[2].User()}
	all := func() (notes []core.Note) {
		for _, user := range users {
			own, err := d.AllNotes(ctx, user.ID)
			if err != nil {
				t.Fatal(err)
			}
			notes = append(notes, own...)
		}
		return notes
	}
	want := all()

	if _, err := d.conn.Exec("DELETE FROM notes"); err != nil {
		t.Fatal(err)
	}
	rows, err := d.conn.QueryContext(ctx, selectEvents+"ORDER BY rowid")
	events, err := scanAll(rows, err, scanEvent)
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
	t.Logf("%d events gave %d notes", len(events), len(want))
}
