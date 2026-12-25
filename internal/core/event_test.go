package core

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

var eventTime = time.Date(2026, 12, 16, 10, 15, 30, 0, time.UTC)

func TestPayloadKeepsTextByteForByte(t *testing.T) {
	text := "\"quotes\" \\ back\t\x00\x01\x1f\x7f\r\n emoji 🌍 <a & b>    \uFFFD"
	want := Payload{ShortID: "x7k2m9", Revision: 3, Content: text, Reason: text}
	data, err := want.Encode()
	if err != nil {
		t.Fatal(err)
	}
	var got Payload
	if err := json.Unmarshal([]byte(data), &got); err != nil || got != want {
		t.Errorf("payload = %#v, %v, want %#v", got, err, want)
	}
	if data, err := (Payload{}).Encode(); err != nil || data != "{}" {
		t.Errorf("empty payload = %q, %v, want {}", data, err)
	}
}

func TestPayloadRefusesTextThatIsNotUTF8(t *testing.T) {
	for name, payload := range map[string]Payload{"content": {Content: "a\xffb"}, "reason": {Reason: "\xc3"}} {
		_, err := payload.Encode()
		if e, ok := errors.AsType[Error](err); !ok || e.Kind != Invalid || !strings.Contains(e.Message, "not UTF-8") {
			t.Errorf("%s: %v, want invalid", name, err)
		}
	}
}

func TestEditsOfTextThatIsNotUTF8AreRefused(t *testing.T) {
	note, err := NewNote(newID(), "one", eventTime)
	if err != nil {
		t.Fatal(err)
	}
	broken := "a\xffb"
	checks := map[string]error{}
	_, checks["new"] = NewNote(note.UserID, broken, eventTime)
	_, checks["edit"] = note.Edit(broken, eventTime)
	_, checks["patch"] = note.Patch([]Edit{{Op: "append", Text: &broken}}, eventTime)
	_, checks["edits"] = DecodeEdits([]byte(`[{"op":"append","text":"` + broken + `"}]`))
	for name, err := range checks {
		if e, ok := errors.AsType[Error](err); !ok || e.Kind != Invalid || !strings.Contains(e.Message, "not UTF-8") {
			t.Errorf("%s: %v, want invalid", name, err)
		}
	}
	if note.Content != "one" || note.Revision != 1 {
		t.Errorf("note = %+v, want unchanged", note)
	}
}

func TestActorThroughJSON(t *testing.T) {
	id := newID()
	for actor, want := range map[Actor]string{
		{Type: ActorUser, ID: id.String()}:    `{"type":"user","id":"` + id.String() + `"}`,
		{Type: ActorAgent, ID: "claude-code"}: `{"type":"agent","id":"claude-code"}`,
		{Type: ActorAgent}:                    `{"type":"agent"}`,
		{Type: ActorUnknown}:                  `{"type":"unknown"}`,
		{Type: ActorWitt}:                     `{"type":"witt"}`,
	} {
		data, err := json.Marshal(actor)
		var got Actor
		if err == nil {
			err = json.Unmarshal(data, &got)
		}
		if err != nil || string(data) != want || got != actor || !got.Valid() {
			t.Errorf("actor %+v = %s, %+v, %v", actor, data, got, err)
		}
	}
	for _, actor := range []Actor{
		{}, {Type: "robot"}, {Type: ActorUser}, {Type: ActorUser, ID: "me"}, {Type: ActorWitt, ID: "x"},
		{Type: ActorUser, ID: "{" + id.String() + "}"}, {Type: ActorUser, ID: strings.ToUpper(id.String())},
		{Type: ActorUnknown, ID: "x"}, {Type: ActorAgent, ID: "Claude Code"}, {Type: ActorAgent, ID: strings.Repeat("a", 65)},
	} {
		if actor.Valid() {
			t.Errorf("Valid(%+v) = true", actor)
		}
	}
}

// apply applies events that have to follow.
func apply(t *testing.T, note Note, events ...Event) Note {
	t.Helper()
	for _, event := range events {
		var err error
		if note, err = Apply(note, event); err != nil {
			t.Fatal(err)
		}
	}
	return note
}

// textEvent returns the event of the next revision of the note.
func textEvent(note Note, content string, at time.Time) Event {
	note.Content, note.Revision = content, note.Revision+1
	return note.TextEvent(note.Snapshot("why", Actor{Type: ActorUnknown}, SourceCLI, at))
}

// created returns a note that one note.created made, and that event.
func created(t *testing.T, content string) (Note, Event) {
	t.Helper()
	event := textEvent(EmptyNote(newID(), "x7k2m9"), content, eventTime)
	return apply(t, Note{}, event), event
}

func TestApplyEachKind(t *testing.T) {
	note, first := created(t, "one #a [b](witt://notes/abc234)")
	want := Note{
		ID: first.SubjectID, ShortID: "x7k2m9", UserID: first.UserID, Revision: 1, Content: first.Payload.Content,
		Tags: []string{"a"}, Links: []string{"abc234"}, UpdatedAt: eventTime, TextEventID: first.ID,
	}
	if first.Kind != NoteCreated || first.ParentID != uuid.Nil || !reflect.DeepEqual(note, want) {
		t.Errorf("created = %+v by %+v, want %+v", note, first, want)
	}

	edit := textEvent(note, "two", eventTime.Add(time.Minute))
	note = apply(t, note, edit)
	want.Revision, want.Content, want.Tags, want.Links = 2, "two", nil, nil
	want.UpdatedAt, want.TextEventID = eventTime.Add(time.Minute), edit.ID
	if edit.Kind != NoteEdited || edit.ParentID != first.ID || !reflect.DeepEqual(note, want) {
		t.Errorf("edited = %+v by %+v, want %+v", note, edit, want)
	}

	deletion := note.TrashEvent(NoteDeleted, Actor{Type: ActorUnknown}, SourceWeb, eventTime.Add(time.Hour))
	note = apply(t, note, deletion)
	want.DeletedAt, want.TrashEventID = eventTime.Add(time.Hour), deletion.ID
	if deletion.ParentID != uuid.Nil || !reflect.DeepEqual(note, want) {
		t.Errorf("deleted = %+v by %+v, want %+v", note, deletion, want)
	}

	// An edit and a deletion made at the same time do not clash.
	note = apply(t, note, textEvent(note, "three", eventTime))
	if note.Revision != 3 || note.Content != "three" || !note.Deleted() {
		t.Errorf("edited in the trash = %+v, want revision 3, still deleted", note)
	}

	restore := note.TrashEvent(NoteRestored, Actor{Type: ActorUnknown}, SourceWeb, eventTime)
	note = apply(t, note, restore)
	if restore.ParentID != deletion.ID || note.Deleted() || note.TrashEventID != restore.ID {
		t.Errorf("restored = %+v by %+v", note, restore)
	}
	note = apply(t, note, note.TrashEvent(NoteDeleted, Actor{Type: ActorUnknown}, SourceWeb, eventTime))
	if !note.Deleted() {
		t.Errorf("deleted again = %+v", note)
	}
}

func TestApplyRefusesWhatDoesNotFollow(t *testing.T) {
	note, first := created(t, "one")
	edit := textEvent(note, "two", eventTime)
	moved := apply(t, note, edit)
	deletion := moved.TrashEvent(NoteDeleted, Actor{Type: ActorUnknown}, SourceWeb, eventTime)
	deleted := apply(t, moved, deletion)

	wrongNumber := textEvent(moved, "three", eventTime)
	wrongNumber.Payload.Revision = 4
	otherUser := textEvent(moved, "three", eventTime)
	otherUser.UserID = newID()
	otherNote := textEvent(moved, "three", eventTime)
	otherNote.SubjectID = newID()
	orphan := textEvent(moved, "three", eventTime)
	orphan.ParentID = uuid.Nil

	for name, c := range map[string]struct {
		note  Note
		event Event
	}{
		"an edit of an older text":   {moved, textEvent(note, "other", eventTime)},
		"an edit without a parent":   {moved, orphan},
		"a wrong revision number":    {moved, wrongNumber},
		"an edit of no note":         {Note{}, edit},
		"created again":              {moved, first},
		"another user":               {moved, otherUser},
		"another note":               {moved, otherNote},
		"restored while live":        {moved, moved.TrashEvent(NoteRestored, Actor{}, "", eventTime)},
		"deleted twice":              {deleted, deleted.TrashEvent(NoteDeleted, Actor{}, "", eventTime)},
		"restored after an old move": {deleted, moved.TrashEvent(NoteRestored, Actor{}, "", eventTime)},
	} {
		if _, err := Apply(c.note, c.event); !errors.Is(err, ErrRevisionConflict) {
			t.Errorf("%s: %v, want %v", name, err, ErrRevisionConflict)
		}
	}

	blank, unknown, other := textEvent(moved, " \n", eventTime), textEvent(moved, "three", eventTime), textEvent(moved, "three", eventTime)
	unknown.Kind, other.SubjectType = "note.tagged", "tags"
	for name, event := range map[string]Event{"no content": blank, "unknown kind": unknown, "not a note": other} {
		if _, err := Apply(moved, event); err == nil {
			t.Errorf("%s is applied", name)
		}
	}
}

func TestEventGivesItsRevision(t *testing.T) {
	note, _ := created(t, "one")
	event := textEvent(note, "two #a", eventTime)
	want := Revision{NoteID: note.ID, Number: 2, Content: "two #a", Reason: "why", Source: SourceCLI, Actor: Actor{Type: ActorUnknown}, CreatedAt: eventTime}
	if got := event.Revision(); !reflect.DeepEqual(got, want) {
		t.Errorf("revision = %+v, want %+v", got, want)
	}
}

func TestAReadChangesNothing(t *testing.T) {
	note, _ := created(t, "one")
	trashed := apply(t, note, note.TrashEvent(NoteDeleted, Actor{Type: ActorUnknown}, SourceWeb, eventTime))
	for name, n := range map[string]Note{"a live note": note, "a note in the trash": trashed} {
		if got := apply(t, n, readOf(n)); !reflect.DeepEqual(got, n) {
			t.Errorf("%s = %+v, want %+v", name, got, n)
		}
	}
	if _, err := Apply(Note{}, readOf(note)); !errors.Is(err, ErrRevisionConflict) {
		t.Errorf("a read of no note: %v, want %v", err, ErrRevisionConflict)
	}
}

// readOf is the event of a read of the note's text.
func readOf(n Note) Event {
	return n.ReadEvent(n.TextEventID, Actor{Type: ActorUnknown}, SourceCLI, eventTime)
}

func TestCheckRefusesWhatNoNoteCouldHave(t *testing.T) {
	note, first := created(t, "one")
	edit := textEvent(note, "two", eventTime)
	deletion := note.TrashEvent(NoteDeleted, Actor{Type: ActorUnknown}, SourceWeb, eventTime)
	read := readOf(note)
	view, err := NewSavedView(note.UserID, "Work", []string{"witt", "idea"})
	if err != nil {
		t.Fatal(err)
	}
	saved := view.SavedEvent(Actor{Type: ActorUnknown}, SourceWeb, eventTime)
	gone := view.DeletedEvent(Actor{Type: ActorUnknown}, SourceWeb, eventTime)
	for name, event := range map[string]Event{
		"creation": first, "edit": edit, "deletion": deletion, "read": read, "view": saved, "deletion of a view": gone,
	} {
		if err := event.Check(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	for name, c := range map[string]struct {
		event  Event
		change func(*Event)
	}{
		"no id":                      {edit, func(e *Event) { e.ID = uuid.Nil }},
		"no subject":                 {edit, func(e *Event) { e.SubjectID = uuid.Nil }},
		"another subject":            {edit, func(e *Event) { e.SubjectType = "tags" }},
		"unknown source":             {edit, func(e *Event) { e.Source = "fax" }},
		"no author":                  {edit, func(e *Event) { e.Actor = Actor{} }},
		"unknown kind":               {edit, func(e *Event) { e.Kind, e.Payload = "note.tagged", Payload{} }},
		"creation with a parent":     {first, func(e *Event) { e.ParentID = newID() }},
		"creation at revision 2":     {first, func(e *Event) { e.Payload.Revision = 2 }},
		"creation without a note id": {first, func(e *Event) { e.Payload.ShortID = "" }},
		"edit without a parent":      {edit, func(e *Event) { e.ParentID = uuid.Nil }},
		"edit with a note id":        {edit, func(e *Event) { e.Payload.ShortID = "abc234" }},
		"deletion with a text":       {deletion, func(e *Event) { e.Payload.Content = "one" }},
		"read with a parent":         {read, func(e *Event) { e.ParentID = newID() }},
		"read of nothing":            {read, func(e *Event) { e.Payload.TextEventID = uuid.Nil }},
		"read with a reason":         {read, func(e *Event) { e.Payload.Reason = "why" }},
		"content that is not UTF-8":  {edit, func(e *Event) { e.Payload.Content = "a\xffb" }},
		"reason that is not UTF-8":   {edit, func(e *Event) { e.Payload.Reason = "a\xffb" }},
		"edit of a view":             {edit, func(e *Event) { e.SubjectType = SubjectView }},
		"view that is a note":        {saved, func(e *Event) { e.SubjectType = SubjectNote }},
		"view with a parent":         {saved, func(e *Event) { e.ParentID = newID() }},
		"view without a name":        {saved, func(e *Event) { e.Payload.Name = "" }},
		"view with spaces around":    {saved, func(e *Event) { e.Payload.Name = " Work" }},
		"view of two lines":          {saved, func(e *Event) { e.Payload.Name = "Work\nplay" }},
		"view that is not UTF-8":     {saved, func(e *Event) { e.Payload.Name = "a\xffb" }},
		"view with a long name":      {saved, func(e *Event) { e.Payload.Name = strings.Repeat("я", 101) }},
		"view without tags":          {saved, func(e *Event) { e.Payload.Tags = "" }},
		"view with a tag twice":      {saved, func(e *Event) { e.Payload.Tags = "witt,witt" }},
		"view with a bad tag":        {saved, func(e *Event) { e.Payload.Tags = "a b" }},
		"view with an uppercase tag": {saved, func(e *Event) { e.Payload.Tags = "Witt" }},
		"view with a text":           {saved, func(e *Event) { e.Payload.Content = "one" }},
		"deleted view with a name":   {gone, func(e *Event) { e.Payload.Name = "Work" }},
	} {
		event := c.event
		c.change(&event)
		err := event.Check()
		if e, ok := errors.AsType[Error](err); !ok || e.Kind != Invalid {
			t.Errorf("%s: %v, want invalid", name, err)
		}
	}
}

func TestArchiveIsAChainOfItsOwn(t *testing.T) {
	note, _ := created(t, "one")
	person := Actor{Type: ActorUser, ID: note.UserID.String()}
	archive := note.ArchiveEvent(NoteArchived, person, SourceWeb, eventTime.Add(time.Hour))
	if err := archive.Check(); err != nil {
		t.Fatal(err)
	}
	before := note
	note = apply(t, note, archive)
	want := before
	want.ArchivedAt, want.ArchiveEventID = eventTime.Add(time.Hour), archive.ID
	if archive.ParentID != uuid.Nil || !note.Archived() || !reflect.DeepEqual(note, want) {
		t.Errorf("archived = %+v by %+v, want %+v", note, archive, want)
	}

	// An edit and a deletion made at the same time do not clash.
	note = apply(t, note, before.TrashEvent(NoteDeleted, person, SourceWeb, eventTime), textEvent(before, "two", eventTime))
	if !note.Archived() || !note.Deleted() || note.Content != "two" {
		t.Errorf("edited and deleted = %+v, want all three", note)
	}
	for name, event := range map[string]Event{
		"archived again":    note.ArchiveEvent(NoteArchived, person, SourceWeb, eventTime),
		"does not follow":   before.ArchiveEvent(NoteUnarchived, person, SourceWeb, eventTime),
		"follows the trash": before.TrashEvent(NoteRestored, person, SourceWeb, eventTime),
	} {
		if _, err := Apply(note, event); !errors.Is(err, ErrRevisionConflict) {
			t.Errorf("%s: %v, want ErrRevisionConflict", name, err)
		}
	}
	note = apply(t, note, note.ArchiveEvent(NoteUnarchived, person, SourceWeb, eventTime))
	if note.Archived() || !note.Deleted() {
		t.Errorf("unarchived = %+v, want it still deleted", note)
	}
}
