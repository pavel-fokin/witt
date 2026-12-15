package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/pflag"
)

func create(s store, args []string) error {
	flags := newFlags("create")
	reason := addReasonFlag(flags)
	tagList := addTagsFlag(flags)
	args, err := parseArgs(flags, args, 0, 1)
	if err != nil {
		return err
	}
	tags, err := parseTags(*tagList)
	if err != nil {
		return err
	}
	slug := ""
	if len(args) == 1 {
		slug = slugify(args[0])
	}
	content, err := readContent(os.Stdin)
	if err != nil {
		return err
	}

	id, err := s.newID()
	if err != nil {
		return err
	}
	var doc document
	doc.setID(id)
	doc.setTags(tags)
	doc.setContent(content)
	text, err := doc.text()
	if err != nil {
		return err
	}
	created := file{name: fileName(id, slug), text: text}
	if err := s.save(file{}, created, commitMessage("create", id, slug, *reason)); err != nil {
		return err
	}
	fmt.Println(id)
	return nil
}

func read(s store, args []string) error {
	args, err := parseArgs(newFlags("read"), args, 1, 1)
	if err != nil {
		return err
	}
	n, err := s.find(args[0])
	if err != nil {
		return err
	}
	_, err = io.WriteString(os.Stdout, n.file.text)
	return err
}

func update(s store, args []string) error {
	flags := newFlags("update")
	reason := addReasonFlag(flags)
	tagList := addTagsFlag(flags)
	args, err := parseArgs(flags, args, 1, 1)
	if err != nil {
		return err
	}
	tags, err := parseTags(*tagList)
	if err != nil {
		return err
	}
	n, err := s.find(args[0])
	if err != nil {
		return err
	}
	content, err := readContent(os.Stdin)
	if err != nil {
		return err
	}

	n.doc.setID(n.id)
	if flags.Changed("tags") {
		n.doc.setTags(tags)
	}
	n.doc.setContent(content)
	text, err := n.doc.text()
	if err != nil {
		return err
	}
	updated := file{name: n.file.name, text: text}
	if err := s.save(n.file, updated, commitMessage("update", n.id, n.slug(), *reason)); err != nil {
		return err
	}
	fmt.Println(n.id)
	return nil
}

func rename(s store, args []string) error {
	flags := newFlags("rename")
	reason := addReasonFlag(flags)
	args, err := parseArgs(flags, args, 2, 2)
	if err != nil {
		return err
	}
	slug := slugify(args[1])
	if slug == "" {
		return fmt.Errorf("slug %q has no letters a-z or digits", args[1])
	}
	n, err := s.find(args[0])
	if err != nil {
		return err
	}

	// The new file name no longer gives the id, so the frontmatter has to.
	n.doc.setID(n.id)
	text, err := n.doc.text()
	if err != nil {
		return err
	}
	renamed := file{name: fileName(n.id, slug), text: text, modTime: n.file.modTime}
	if err := s.save(n.file, renamed, commitMessage("rename", n.id, slug, *reason)); err != nil {
		return err
	}
	fmt.Println(n.id)
	return nil
}

func search(s store, args []string) error {
	flags := newFlags("search")
	tagList := addTagsFlag(flags)
	args, err := parseArgs(flags, args, 0, math.MaxInt)
	if err != nil {
		return err
	}
	tags, err := parseTags(*tagList)
	if err != nil {
		return err
	}
	// Unlike comparing lowercased text, (?i) also matches letters with several
	// lowercase forms, such as the Greek sigma.
	query, err := regexp.Compile("(?i)" + regexp.QuoteMeta(strings.Join(args, " ")))
	if err != nil {
		return fmt.Errorf("bad query: %w", err)
	}

	notes, err := s.notes()
	if err != nil {
		return err
	}
	slices.SortStableFunc(notes, func(a, b note) int {
		return b.file.modTime.Compare(a.file.modTime)
	})
	for _, n := range notes {
		if !n.hasTags(tags) || !query.MatchString(n.file.text) {
			continue
		}
		title := printable(n.doc.title())
		tags := printable(strings.Join(n.doc.tags(), ","))
		if _, err := fmt.Printf("%s\t%s\t%s\n", n.id, title, tags); err != nil {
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

var validTag = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func parseTags(list string) ([]string, error) {
	var tags []string
	for tag := range strings.SplitSeq(list, ",") {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" || slices.Contains(tags, tag) {
			continue
		}
		if !validTag.MatchString(tag) {
			return nil, fmt.Errorf("bad tag %q: use a-z, 0-9 and -, not starting with -", tag)
		}
		tags = append(tags, tag)
	}
	return tags, nil
}

// readContent reads the content of a note from stdin. Frontmatter with an id
// is dropped, so that the output of witt read can be passed to witt update.
func readContent(stdin *os.File) (string, error) {
	info, err := stdin.Stat()
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeCharDevice != 0 {
		return "", errors.New("no content: pass it on stdin")
	}
	input, err := io.ReadAll(stdin)
	if err != nil {
		return "", err
	}
	content := trimBlankLines(string(input))
	if doc := parseDocument(content); doc.id() != "" {
		content = trimBlankLines(doc.content)
	}
	if content == "" {
		return "", errors.New("no content on stdin")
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
