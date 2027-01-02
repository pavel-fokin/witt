package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/pflag"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/archive"
	"github.com/pavel-fokin/witt/internal/core"
)

func create(ctx context.Context, a *app.App, args []string) error {
	flags := newFlags("create")
	reason := addReasonFlag(flags)
	if _, err := parseArgs(flags, args, 0, 0); err != nil {
		return err
	}
	content, err := readContent(os.Stdin)
	if err != nil {
		return err
	}

	note, err := a.Create(ctx, content, *reason)
	if err != nil {
		return err
	}
	fmt.Println(note.ShortID)
	return nil
}

func read(ctx context.Context, a *app.App, args []string) error {
	flags := newFlags("read")
	revision := flags.Int("rev", 0, "number of a revision")
	args, err := parseArgs(flags, args, 1, 1)
	if err != nil {
		return err
	}
	id := core.NoteID(args[0])
	var note core.Note
	if flags.Changed("rev") {
		note, _, err = a.Revision(ctx, id, *revision)
	} else {
		note, err = a.Read(ctx, id)
	}
	if err != nil {
		return err
	}
	shared, err := a.Shared(ctx)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(os.Stdout, note.Text(sharingLines(shared[note.ID])...)); err != nil {
		return err
	}
	// The note is read whether or not that can be recorded.
	_ = a.RecordRead(ctx, note.ShortID, note.Revision)
	return nil
}

// sharingLines tell who else has a note, for its frontmatter.
func sharingLines(sharing app.Sharing) (lines []string) {
	if sharing.Owner != "" {
		lines = append(lines, "shared_by: "+sharing.Owner)
	}
	if others := sharing.Usernames(); len(others) > 0 {
		lines = append(lines, "shared_with: ["+strings.Join(others, ", ")+"]")
	}
	return lines
}

func history(ctx context.Context, a *app.App, args []string) error {
	args, err := parseArgs(newFlags("history"), args, 1, 1)
	if err != nil {
		return err
	}
	revisions, err := a.History(ctx, core.NoteID(args[0]))
	if err != nil {
		return err
	}
	for _, r := range revisions {
		line := fmt.Sprintf("%d\t%s\t%s", r.Number, r.CreatedAt.UTC().Format(time.RFC3339), printable(r.Reason))
		if other := otherAuthor(r); other != "" {
			line += "\t" + other
		}
		if _, err := fmt.Println(line); err != nil {
			return err
		}
	}
	return nil
}

// otherAuthor returns the other person who made a revision of a shared note, with
// their agent if it did, or "".
func otherAuthor(r core.Revision) string {
	switch {
	case r.Actor.Type == core.ActorUser:
		return r.Actor.ID
	case r.Person == "" || r.Actor.ID == "":
		return r.Person
	}
	return r.Actor.ID + " · " + r.Person
}

func write(ctx context.Context, a *app.App, args []string) error {
	flags := newFlags("write")
	reason := addReasonFlag(flags)
	args, err := parseArgs(flags, args, 1, 1)
	if err != nil {
		return err
	}
	content, err := readContent(os.Stdin)
	if err != nil {
		return err
	}

	id := core.NoteID(args[0])
	if _, err := a.Write(ctx, id, app.Base{}, content, *reason); err != nil {
		return err
	}
	fmt.Println(id)
	return nil
}

func patch(ctx context.Context, a *app.App, args []string) error {
	flags := newFlags("patch")
	reason := addReasonFlag(flags)
	args, err := parseArgs(flags, args, 1, 1)
	if err != nil {
		return err
	}
	input, err := readContent(os.Stdin)
	if err != nil {
		return err
	}
	edits, err := core.DecodeEdits([]byte(input))
	if err != nil {
		return err
	}
	result, err := a.Patch(ctx, core.NoteID(args[0]), app.Base{}, edits, *reason)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}

func search(ctx context.Context, a *app.App, args []string) error {
	flags := newFlags("search")
	tagList := flags.String("tags", "", "comma-separated tags")
	args, err := parseArgs(flags, args, 0, math.MaxInt)
	if err != nil {
		return err
	}
	tags, err := core.ParseTags(*tagList)
	if err != nil {
		return err
	}
	found, err := a.Search(ctx, strings.Join(args, " "), tags)
	if err != nil {
		return err
	}
	for _, note := range found {
		if _, err := fmt.Printf("%s\t%s\t%s\n", note.ShortID, printable(note.Title()), strings.Join(note.Tags, ",")); err != nil {
			return err
		}
	}
	return nil
}

func exportNotes(ctx context.Context, a *app.App, args []string) error {
	args, err := parseArgs(newFlags("export"), args, 1, 1)
	if err != nil {
		return err
	}
	notes, err := a.Export(ctx)
	if err != nil {
		return err
	}
	if err := writeArchive(args[0], notes); err != nil {
		return err
	}
	fmt.Printf("exported %d notes\n", len(notes))
	return nil
}

// writeArchive writes the notes to a new file, which only its owner can read.
// An existing file is not overwritten, and the new one is removed if writing fails.
func writeArchive(path string, notes []core.NoteHistory) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if err := errors.Join(archive.Write(file, notes), file.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}

func importNotes(ctx context.Context, a *app.App, args []string) error {
	args, err := parseArgs(newFlags("import"), args, 1, 1)
	if err != nil {
		return err
	}
	notes, err := readArchive(args[0])
	if err != nil {
		return err
	}
	skipped, err := a.Import(ctx, notes)
	if err != nil {
		return err
	}
	for _, id := range skipped {
		warn(fmt.Sprintf("skipped the note %s: its id is taken", id))
	}
	fmt.Printf("imported %d notes, skipped %d\n", len(notes)-len(skipped), len(skipped))
	return nil
}

func readArchive(path string) ([]core.NoteHistory, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	return archive.Read(file, info.Size())
}

func help(args []string) error {
	if _, err := parseArgs(newFlags("help"), args, 0, 0); err != nil {
		return err
	}
	fmt.Print(usage)
	return nil
}

func newFlags(command string) *pflag.FlagSet {
	flags := pflag.NewFlagSet(command, pflag.ContinueOnError)
	flags.Usage = func() {} // main prints the usage
	return flags
}

func addReasonFlag(flags *pflag.FlagSet) *string {
	return flags.StringP("m", "m", "", "reason for the change")
}

// parseArgs parses the flags and returns the other arguments, of which there
// must be from minArgs to maxArgs.
func parseArgs(flags *pflag.FlagSet, args []string, minArgs, maxArgs int) ([]string, error) {
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	if flags.NArg() < minArgs {
		return nil, fmt.Errorf("%s: missing argument, see witt help", flags.Name())
	}
	if flags.NArg() > maxArgs {
		return nil, fmt.Errorf("%s: unexpected argument %q, see witt help", flags.Name(), flags.Arg(maxArgs))
	}
	return flags.Args(), nil
}

// readContent reads the content of a note from stdin, unless that is a
// terminal.
func readContent(stdin *os.File) (string, error) {
	info, err := stdin.Stat()
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeCharDevice != 0 {
		return "", errors.New("no content: pass it on stdin")
	}
	input, err := io.ReadAll(stdin)
	return string(input), err
}

// printable replaces tabs, line breaks and other control characters by spaces,
// so that a text fits into one column of the output.
func printable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)
}
