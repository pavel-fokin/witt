package main

import (
	"context"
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
	"github.com/pavel-fokin/witt/internal/core"
)

func create(ctx context.Context, a *app.App, args []string) error {
	flags := newFlags("create")
	reason := addReasonFlag(flags)
	tagList := addTagsFlag(flags)
	args, err := parseArgs(flags, args, 0, 1)
	if err != nil {
		return err
	}
	tags, err := core.ParseTags(*tagList)
	if err != nil {
		return err
	}
	slug := ""
	if len(args) == 1 {
		slug = args[0]
	}
	content, err := readContent(os.Stdin)
	if err != nil {
		return err
	}

	note, err := a.Create(ctx, content, slug, tags, *reason)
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
	var note core.Note
	if flags.Changed("rev") {
		note, err = a.ReadRevision(ctx, args[0], *revision)
	} else {
		note, err = a.Read(ctx, args[0])
	}
	if err != nil {
		return err
	}
	_, err = io.WriteString(os.Stdout, note.Text())
	return err
}

func history(ctx context.Context, a *app.App, args []string) error {
	args, err := parseArgs(newFlags("history"), args, 1, 1)
	if err != nil {
		return err
	}
	revisions, err := a.History(ctx, args[0])
	if err != nil {
		return err
	}
	for _, r := range revisions {
		if _, err := fmt.Printf("%d\t%s\t%s\n", r.Number, r.CreatedAt.UTC().Format(time.RFC3339), printable(r.Reason)); err != nil {
			return err
		}
	}
	return nil
}

func update(ctx context.Context, a *app.App, args []string) error {
	flags := newFlags("update")
	reason := addReasonFlag(flags)
	tagList := addTagsFlag(flags)
	args, err := parseArgs(flags, args, 1, 1)
	if err != nil {
		return err
	}
	var newTags *[]string // nil keeps the tags
	if flags.Changed("tags") {
		tags, err := core.ParseTags(*tagList)
		if err != nil {
			return err
		}
		newTags = &tags
	}
	content, err := readContent(os.Stdin)
	if err != nil {
		return err
	}

	id := args[0]
	if _, err := a.Update(ctx, id, 0, content, newTags, *reason); err != nil {
		return err
	}
	fmt.Println(id)
	return nil
}

func rename(ctx context.Context, a *app.App, args []string) error {
	flags := newFlags("rename")
	reason := addReasonFlag(flags)
	args, err := parseArgs(flags, args, 2, 2)
	if err != nil {
		return err
	}
	id, slug := args[0], args[1]
	if err := a.Rename(ctx, id, slug, *reason); err != nil {
		return err
	}
	fmt.Println(id)
	return nil
}

func search(ctx context.Context, a *app.App, args []string) error {
	flags := newFlags("search")
	tagList := addTagsFlag(flags)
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

func addTagsFlag(flags *pflag.FlagSet) *string {
	return flags.String("tags", "", "comma-separated tags")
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
