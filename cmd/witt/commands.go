package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	"github.com/spf13/pflag"

	"github.com/pavel-fokin/witt/internal/notes"
)

func create(store notes.Store, args []string) error {
	flags := newFlags("create")
	reason := addReasonFlag(flags)
	tagList := addTagsFlag(flags)
	args, err := parseArgs(flags, args, 0, 1)
	if err != nil {
		return err
	}
	tags, err := notes.ParseTags(*tagList)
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

	id, err := store.Create(content, slug, tags, *reason)
	if err != nil {
		return err
	}
	fmt.Println(id)
	return nil
}

func read(store notes.Store, args []string) error {
	args, err := parseArgs(newFlags("read"), args, 1, 1)
	if err != nil {
		return err
	}
	text, err := store.Read(args[0])
	if err != nil {
		return err
	}
	_, err = io.WriteString(os.Stdout, text)
	return err
}

func update(store notes.Store, args []string) error {
	flags := newFlags("update")
	reason := addReasonFlag(flags)
	tagList := addTagsFlag(flags)
	args, err := parseArgs(flags, args, 1, 1)
	if err != nil {
		return err
	}
	var newTags *[]string // nil keeps the tags
	if flags.Changed("tags") {
		tags, err := notes.ParseTags(*tagList)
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
	if err := store.Update(id, content, newTags, *reason); err != nil {
		return err
	}
	fmt.Println(id)
	return nil
}

func rename(store notes.Store, args []string) error {
	flags := newFlags("rename")
	reason := addReasonFlag(flags)
	args, err := parseArgs(flags, args, 2, 2)
	if err != nil {
		return err
	}
	id, slug := args[0], args[1]
	if err := store.Rename(id, slug, *reason); err != nil {
		return err
	}
	fmt.Println(id)
	return nil
}

func search(store notes.Store, args []string) error {
	flags := newFlags("search")
	tagList := addTagsFlag(flags)
	args, err := parseArgs(flags, args, 0, math.MaxInt)
	if err != nil {
		return err
	}
	tags, err := notes.ParseTags(*tagList)
	if err != nil {
		return err
	}
	found, err := store.Search(strings.Join(args, " "), tags)
	if err != nil {
		return err
	}
	for _, n := range found {
		if _, err := fmt.Printf("%s\t%s\t%s\n", n.ID, n.Title, strings.Join(n.Tags, ",")); err != nil {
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
	return flags.StringP("m", "m", "", "reason for the commit message")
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
