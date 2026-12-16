package main

import (
	"bytes"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// These tests check the witt command against docs/cli.md. They run it as a
// person would and look at its output, the files and the git history.

// runMain is set in the environment of the test binary to make it act as witt.
const runMain = "WITT_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMain) != "" {
		main()
		return
	}
	os.Exit(m.Run())
}

// commands

func TestHelp(t *testing.T) {
	c := newCLI(t)
	for _, command := range []string{"help", "-h", "--help"} {
		contains(t, c.witt("", command), "search")
	}
}

func TestUsageErrors(t *testing.T) {
	c := newCLI(t)
	c.refuses("")
	c.refuses("", "bogus")
	c.refuses("", "read")
	c.refuses("", "read", "a", "b")
	c.refuses("", "rename", "a")
	c.refuses("", "rename", "a", "b", "c")
	c.refuses("x\n", "create", "a", "b")
	c.refuses("x\n", "create", "--bogus")
	c.refuses("x\n", "create", "-m")
	c.refuses("x\n", "create", "--tags")
	c.refuses("x\n", "update")
	c.refuses("", "search", "--bogus")
}

func TestOptionsGoAnywhere(t *testing.T) {
	c := newCLI(t)
	a := c.create("one\n", "-m", "why", "--tags", "x", "first")
	b := c.create("two\n", "second", "-m", "why", "--tags", "x")
	equal(t, "file", c.fileOf(a), "first.md")
	equal(t, "file", c.fileOf(b), "second.md")
	equal(t, "ids", c.ids("one", "--tags", "x"), a)
	equal(t, "ids", c.ids("--tags", "x", "one"), a)
}

// create

func TestCreate(t *testing.T) {
	c := newCLI(t)
	id := c.create("# Title\n\nText.\n", "some-slug")
	if !regexp.MustCompile(`^[a-z0-9]{5}$`).MatchString(id) {
		t.Errorf("bad id %q", id)
	}
	equal(t, "file", c.fileOf(id), "some-slug.md")
	equal(t, "note", c.read(id), "---\nid: "+id+"\n---\n\n# Title\n\nText.\n")
}

func TestCreateWithoutSlug(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n")
	equal(t, "file", c.fileOf(id), id+".md")
}

func TestCreateMakesSlug(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n", "  Some, BIG idea! ")
	equal(t, "file", c.fileOf(id), "some-big-idea.md")

	id = c.create("text\n", "aaaaaaaaa-aaaaaaaaa-aaaaaaaaa-aaaaaaaaa-aaaaaaaaa")
	name := c.fileOf(id)
	if len(name) > len(".md")+40 {
		t.Errorf("slug is too long: %s", name)
	}
	if strings.HasSuffix(name, "-.md") {
		t.Errorf("slug ends with -: %s", name)
	}
}

func TestCreateTrimsBlankLines(t *testing.T) {
	c := newCLI(t)
	id := c.create("\n \n  indented\n\nend\n\n\n")
	equal(t, "note", c.read(id), "---\nid: "+id+"\n---\n\n  indented\n\nend\n")
}

func TestCreateRefusesNoContent(t *testing.T) {
	c := newCLI(t)
	c.refuses("", "create")
	c.refuses("\n  \n\n", "create")
}

func TestCreateRefusesTakenName(t *testing.T) {
	c := newCLI(t)
	id := c.create("one\n", "topic")
	contains(t, c.refuses("two\n", "create", "Topic"), id)
	c.note("hand.md", "by hand\n")
	contains(t, c.refuses("two\n", "create", "hand"), `"hand"`)
	c.note("folder.md/inner.md", "inner\n")
	if _, stderr, err := c.run("two\n", "create", "folder"); err == nil || stderr == "" {
		t.Error("the name of a folder is accepted")
	}
}

func TestCreateDropsFrontmatterWithID(t *testing.T) {
	c := newCLI(t)
	id := c.create("---\nid: zzzzz\ntags: [old]\n---\n\ntext\n")
	text := c.read(id)
	contains(t, text, "id: "+id)
	lacks(t, text, "zzzzz")
	lacks(t, text, "old")
}

func TestCreateKeepsBlockWithoutID(t *testing.T) {
	c := newCLI(t)
	id := c.create("---\nnot: an id\n---\ntext\n")
	contains(t, c.read(id), "\n\n---\nnot: an id\n---\ntext")
	id = c.create("---\nid: never closed\n")
	contains(t, c.read(id), "id: never closed")
}

// read

func TestReadPrintsFile(t *testing.T) {
	c := newCLI(t)
	text := "# By hand\r\n\r\ntext without newline"
	c.note("hand.md", text)
	equal(t, "note", c.read("hand"), text)
}

func TestReadUnknown(t *testing.T) {
	c := newCLI(t)
	c.create("text\n")
	c.write(filepath.Join(c.wittHome, "outside.md"), "outside\n")
	c.refuses("", "read", "nope0")
	c.refuses("", "read", "../outside")
	c.refuses("", "read", "")
}

func TestReadWhateverSearchLists(t *testing.T) {
	c := newCLI(t)
	c.note("what [draft].md", "# One\n")
	c.note("with space.md", "# Two\n")
	c.note("renamed-by-hand.md", "---\nid: abc12\n---\n\n# Three\n")
	c.note("заметка.md", "# Four\n")
	found := c.search()
	equal(t, "number of notes", len(found), 4)
	for _, n := range found {
		c.read(n.id)
	}
	contains(t, c.read("abc12"), "# Three")
}

// update

func TestUpdate(t *testing.T) {
	c := newCLI(t)
	id := c.create("old text\n", "slug", "--tags", "a,b")
	equal(t, "output", c.witt("new text\n", "update", id), id+"\n")
	text := c.read(id)
	contains(t, text, "new text")
	lacks(t, text, "old text")
	equal(t, "file", c.fileOf(id), "slug.md")
	equal(t, "tags", c.tags(), "a,b")
}

func TestUpdateTakesReadOutput(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n", "slug", "--tags", "a")
	changed := strings.Replace(c.read(id), "text", "changed", 1)
	c.witt(changed, "update", id)
	equal(t, "note", c.read(id), changed)
}

func TestUpdateTags(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n", "--tags", "a,b")
	c.witt("text\n", "update", id, "--tags", "c")
	equal(t, "tags", c.tags(), "c")
	c.witt("text\n", "update", id, "--tags", "")
	equal(t, "tags", c.tags(), "")
}

func TestUpdateKeepsOtherFields(t *testing.T) {
	c := newCLI(t)
	c.note("abc12.md", "---\nid: abc12\nsource: a book\ntags: [a]\ndate: 2026-01-02\n---\n\nold\n")
	c.witt("new\n", "update", "abc12", "--tags", "b")
	text := c.read("abc12")
	contains(t, text, "source: a book")
	contains(t, text, "date: 2026-01-02")
	contains(t, text, "new")
	equal(t, "tags", c.tags(), "b")
}

func TestUpdateFileWithoutID(t *testing.T) {
	c := newCLI(t)
	c.note("hand.md", "# By hand\n")
	equal(t, "output", c.witt("# Changed\n", "update", "hand"), "hand\n")
	equal(t, "note", c.read("hand"), "---\nid: hand\n---\n\n# Changed\n")

	c.note("fields.md", "---\nsource: a book\n---\n\nold\n")
	c.witt("new\n", "update", "fields")
	contains(t, c.read("fields"), "id: fields")
	contains(t, c.read("fields"), "source: a book")
}

func TestUpdateRefuses(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n")
	c.refuses("x\n", "update", "nope0")
	c.refuses("", "update", id)
	c.refuses("x\n", "update", id, "--tags", "bad tag")
}

// rename

func TestRename(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n", "old", "--tags", "a")
	before := c.read(id)
	equal(t, "output", c.witt("", "rename", id, "New Slug"), id+"\n")
	equal(t, "file", c.fileOf(id), "new-slug.md")
	equal(t, "note", c.read(id), before)
}

func TestRenameFileWithoutID(t *testing.T) {
	c := newCLI(t)
	c.note("hand.md", "# By hand\n")
	c.witt("", "rename", "hand", "topic")
	equal(t, "file", c.fileOf("hand"), "topic.md")
	contains(t, c.read("hand"), "id: hand")
	contains(t, c.read("hand"), "# By hand")
}

// Notes made before the slug became the whole file name.
func TestRenameFileWithIDInName(t *testing.T) {
	c := newCLI(t)
	text := "---\nid: abc12\n---\n\ntext\n"
	c.note("abc12-topic.md", text)
	c.witt("", "rename", "abc12", "topic")
	equal(t, "file", c.fileOf("abc12"), "topic.md")
	equal(t, "note", c.read("abc12"), text)
}

func TestRenameKeepsSearchOrder(t *testing.T) {
	c := newCLI(t)
	c.noteFromDay(1, "one.md", "# One\n")
	c.noteFromDay(2, "two.md", "# Two\n")
	c.witt("", "rename", "one", "first")
	equal(t, "ids", c.ids(), "two one")
}

func TestRenameRefuses(t *testing.T) {
	c := newCLI(t)
	c.note("one.md", "---\nid: abc12\n---\n\none\n")
	c.note("two.md", "---\nid: other\n---\n\ntwo\n")
	contains(t, c.refuses("", "rename", "abc12", "two"), "other")
	c.refuses("", "rename", "abc12", "!!!")
	c.refuses("", "rename", "nope0", "slug")
}

// tags

func TestTagsAreNormalized(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n", "--tags", " Idea, b-2,,idea ")
	contains(t, c.read(id), "tags: [idea, b-2]")
	equal(t, "tags", c.tags(), "idea,b-2")
}

func TestTagsRefused(t *testing.T) {
	c := newCLI(t)
	for _, tags := range []string{"two words", "a_b", "-a", "идея", "a,[b]"} {
		c.refuses("text\n", "create", "--tags", tags)
	}
	c.refuses("", "search", "--tags", "a_b")
}

func TestTagsAsYAMLList(t *testing.T) {
	c := newCLI(t)
	c.note("abc12.md", "---\nid: abc12\ntags:\n  - idea\n  - witt\nsource: a book\n---\n\ntext\n")
	equal(t, "tags", c.tags(), "idea,witt")
	equal(t, "ids", c.ids("--tags", "idea"), "abc12")
	c.witt("text\n", "update", "abc12", "--tags", "new")
	equal(t, "tags", c.tags(), "new")
	lacks(t, c.read("abc12"), "- idea")
	contains(t, c.read("abc12"), "source: a book")
}

func TestTagsThatLookLikeOtherTypes(t *testing.T) {
	c := newCLI(t)
	c.note("abc12.md", "---\nid: abc12\ntags: [2026, true, null]\n---\n\ntext\n")
	equal(t, "tags", c.tags(), "2026,true,null")
}

// frontmatter

func TestIDIsText(t *testing.T) {
	c := newCLI(t)
	ids := []string{"00123", "12345", "1e100"}
	for _, id := range ids {
		c.note(id+"-n.md", "---\nid: "+id+"\n---\n\nnote "+id+"\n")
		contains(t, c.read(id), "note "+id)
		c.witt("new\n", "update", id)
		contains(t, c.read(id), "new")
	}
	equal(t, "sorted ids", c.sortedIDs(), strings.Join(ids, " "))
}

func TestCRLF(t *testing.T) {
	c := newCLI(t)
	c.note("file.md", "---\r\nid: abc12\r\ntags: [a]\r\n---\r\n\r\n# Title\r\n")
	equal(t, "output", c.witt("", "search"), "abc12\tTitle\ta\n")
}

func TestUnclosedFrontmatterIsContent(t *testing.T) {
	c := newCLI(t)
	c.note("hand.md", "---\nid: abc12\n")
	equal(t, "ids", c.ids(), "hand")
}

func TestBrokenFrontmatterStopsNothing(t *testing.T) {
	c := newCLI(t)
	c.note("broken.md", "---\nfoo: [unclosed\n  bar: \"x\n---\n\ntext\n")
	id := c.create("fine\n")
	contains(t, c.ids(), id)
	contains(t, c.read(id), "fine")
	c.witt("", "rename", id, "slug")
}

// search

func TestSearchListsNewestFirst(t *testing.T) {
	c := newCLI(t)
	c.noteFromDay(1, "one.md", "# One\n")
	c.noteFromDay(3, "three.md", "---\nid: abc12\ntags: [a, b]\n---\n\n\n## Three\nmore\n")
	c.noteFromDay(2, "two.md", "Two\n")
	equal(t, "output", c.witt("", "search"), "abc12\tThree\ta,b\ntwo\tTwo\t\none\tOne\t\n")
}

func TestSearchQuery(t *testing.T) {
	c := newCLI(t)
	c.note("one.md", "a.c is Here\n")
	c.note("two.md", "abc is here\n")
	equal(t, "ids", c.ids("a.c"), "one")
	equal(t, "number of notes", len(c.search("IS", "here")), 2)
	equal(t, "output", c.witt("", "search", "here is"), "")
	equal(t, "output", c.witt("", "search", "nothing"), "")
}

func TestSearchIgnoresCaseInAnyLocale(t *testing.T) {
	c := newCLI(t)
	c.note("one.md", "# Привет Мир\n")
	c.setenv("LC_ALL", "C")
	equal(t, "ids", c.ids("привет"), "one")
	c.setenv("LC_ALL", "en_US.UTF-8")
	equal(t, "ids", c.ids("МИР"), "one")
}

func TestSearchTags(t *testing.T) {
	c := newCLI(t)
	c.note("one.md", "---\ntags: [a, b]\n---\n\none\n")
	c.note("two.md", "---\ntags: [a]\n---\n\ntwo\n")
	c.note("three.md", "---\ntags: [ab]\n---\n\nthree\n")
	equal(t, "sorted ids", c.sortedIDs("--tags", "a"), "one two")
	equal(t, "ids", c.ids("--tags", "B,a"), "one")
	equal(t, "ids", c.ids("--tags", "a", "two"), "two")
}

func TestSearchEmpty(t *testing.T) {
	c := newCLI(t)
	equal(t, "output", c.witt("", "search"), "")
	equal(t, "output", c.witt("", "search", "query"), "")
}

func TestSearchSkipsOtherFiles(t *testing.T) {
	c := newCLI(t)
	c.note(".hidden.md", "hidden\n")
	c.note("notes.txt", "text\n")
	c.note("folder.md/inner.md", "inner\n")
	c.note("one.md", "one\n")
	equal(t, "ids", c.ids(), "one")
}

// history

func TestCommitMessages(t *testing.T) {
	c := newCLI(t)
	id := c.create("a\n", "slug")
	c.witt("b\n", "update", id)
	c.witt("c\n", "update", id, "-m", "new facts")
	c.witt("", "rename", id, "other")
	c.witt("", "rename", id, "third", "-m", "clearer")
	plain := c.create("a\n")
	equal(t, "log", strings.Join(c.log(), "\n"), strings.Join([]string{
		"create " + plain,
		"rename " + id + ": clearer",
		"rename " + id + " other",
		"update " + id + ": new facts",
		"update " + id + " slug",
		"create " + id + " slug",
	}, "\n"))
}

func TestNoChangeNoCommit(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n", "slug")
	c.witt("text\n", "update", id)
	c.witt("", "rename", id, "slug")
	equal(t, "number of commits", len(c.log()), 1)
}

func TestHandEditsAreSyncedFirst(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n")
	name := c.fileOf(id)
	c.note(name, c.read(id)+"more\n")
	c.note("hand.md", "by hand\n")
	c.witt("new\n", "update", id)
	equal(t, "log", strings.Join(c.log()[:2], "\n"), "update "+id+"\nsync: edits made outside witt")
	equal(t, "files in the last commit", c.git("show", "--name-only", "--format=", "HEAD"), "notes/"+name)
}

func TestCommitsOnlyNotes(t *testing.T) {
	c := newCLI(t)
	c.create("text\n")
	c.write(filepath.Join(c.wittHome, "other.txt"), "private\n")
	c.create("text\n")
	equal(t, "tracked files", c.git("ls-files", "other.txt"), "")
}

func TestCommitIdentity(t *testing.T) {
	c := newCLI(t)
	c.create("text\n")
	equal(t, "author", c.git("log", "-1", "--format=%an <%ae>"), "witt <witt@localhost>")
	c.git("config", "--global", "user.name", "Person")
	c.git("config", "--global", "user.email", "person@example.com")
	c.git("config", "--global", "commit.gpgsign", "true")
	c.git("config", "--global", "gpg.program", "false")
	c.create("text\n")
	equal(t, "author", c.git("log", "-1", "--format=%an <%ae>"), "Person <person@example.com>")
}

func TestDefaultHome(t *testing.T) {
	c := newCLI(t)
	c.setenv("WITT_HOME", "")
	id := c.create("text\n")
	if _, err := os.Stat(filepath.Join(c.home, ".witt", "notes", id+".md")); err != nil {
		t.Error(err)
	}
}

// helpers

// cli runs witt with its own empty HOME and WITT_HOME, so real notes are safe.
type cli struct {
	t        *testing.T
	home     string
	wittHome string
	notes    string // the folder with the notes
	env      []string
}

func newCLI(t *testing.T) *cli {
	t.Helper()
	t.Parallel()
	dir := t.TempDir()
	c := &cli{t: t, home: filepath.Join(dir, "home"), wittHome: filepath.Join(dir, "witt")}
	c.notes = filepath.Join(c.wittHome, "notes")
	if err := os.Mkdir(c.home, 0o755); err != nil {
		t.Fatal(err)
	}
	// Nothing from the caller's git setup may reach the tests.
	c.env = slices.DeleteFunc(os.Environ(), func(variable string) bool {
		return strings.HasPrefix(variable, "GIT_") || strings.HasPrefix(variable, "XDG_CONFIG_HOME=")
	})
	c.setenv("GIT_CONFIG_NOSYSTEM", "1")
	c.setenv("HOME", c.home)
	c.setenv("WITT_HOME", c.wittHome)
	c.setenv(runMain, "1")
	return c
}

// setenv sets a variable for the commands that follow.
func (c *cli) setenv(name, value string) {
	c.env = append(c.env, name+"="+value) // the last value counts
}

// run runs witt. Without input its stdin is the null device.
func (c *cli) run(input string, args ...string) (stdout, stderr string, err error) {
	c.t.Helper()
	program, err := os.Executable()
	if err != nil {
		c.t.Fatal(err)
	}
	cmd := exec.Command(program, args...)
	cmd.Dir = c.home
	cmd.Env = c.env
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	if _, failed := errors.AsType[*exec.ExitError](err); err != nil && !failed {
		c.t.Fatal(err)
	}
	return out.String(), errOut.String(), err
}

// witt runs a command that has to succeed and returns its output.
func (c *cli) witt(input string, args ...string) string {
	c.t.Helper()
	stdout, stderr, err := c.run(input, args...)
	if err != nil {
		c.t.Fatalf("witt %q: %v: %s", args, err, stderr)
	}
	return stdout
}

// refuses runs a command that has to fail with a message and leave the notes
// as they were. It returns the message.
func (c *cli) refuses(input string, args ...string) string {
	c.t.Helper()
	before := c.files()
	_, stderr, err := c.run(input, args...)
	if err == nil {
		c.t.Errorf("witt %q is accepted", args)
	}
	if stderr == "" {
		c.t.Errorf("witt %q: no message on stderr", args)
	}
	if after := c.files(); !maps.Equal(after, before) {
		c.t.Errorf("witt %q: notes = %q, want %q", args, after, before)
	}
	return stderr
}

// create makes a note and returns its id.
func (c *cli) create(content string, args ...string) string {
	c.t.Helper()
	return strings.TrimSuffix(c.witt(content, append([]string{"create"}, args...)...), "\n")
}

func (c *cli) read(id string) string {
	c.t.Helper()
	return c.witt("", "read", id)
}

// found is a line of the search output.
type found struct{ id, title, tags string }

func (c *cli) search(args ...string) []found {
	c.t.Helper()
	var notes []found
	for line := range strings.Lines(c.witt("", append([]string{"search"}, args...)...)) {
		columns := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(columns) != 3 {
			c.t.Fatalf("search prints %q, want 3 columns", line)
		}
		notes = append(notes, found{columns[0], columns[1], columns[2]})
	}
	return notes
}

// ids returns the ids that search prints, separated by spaces.
func (c *cli) ids(args ...string) string {
	c.t.Helper()
	var ids []string
	for _, n := range c.search(args...) {
		ids = append(ids, n.id)
	}
	return strings.Join(ids, " ")
}

func (c *cli) sortedIDs(args ...string) string {
	c.t.Helper()
	return strings.Join(slices.Sorted(strings.FieldsSeq(c.ids(args...))), " ")
}

// tags returns the tags that search prints for the only note.
func (c *cli) tags() string {
	c.t.Helper()
	notes := c.search()
	if len(notes) != 1 {
		c.t.Fatalf("got %d notes, want 1", len(notes))
	}
	return notes[0].tags
}

// note writes a file into the notes folder by hand.
func (c *cli) note(name, text string) {
	c.t.Helper()
	c.write(filepath.Join(c.notes, name), text)
}

// noteFromDay is note with a modification time, a day of January 2020.
func (c *cli) noteFromDay(day int, name, text string) {
	c.t.Helper()
	c.note(name, text)
	modTime := time.Date(2020, 1, day, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(c.notes, name), modTime, modTime); err != nil {
		c.t.Fatal(err)
	}
}

func (c *cli) write(path, text string) {
	c.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		c.t.Fatal(err)
	}
}

// files returns the texts of the files in the notes folder by name.
func (c *cli) files() map[string]string {
	c.t.Helper()
	files := map[string]string{}
	entries, err := os.ReadDir(c.notes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		c.t.Fatal(err)
	}
	for _, entry := range entries {
		text, err := os.ReadFile(filepath.Join(c.notes, entry.Name()))
		if err != nil {
			c.t.Fatal(err)
		}
		files[entry.Name()] = string(text)
	}
	return files
}

// fileOf returns the name of the only file with the id in its frontmatter.
func (c *cli) fileOf(id string) string {
	c.t.Helper()
	var names []string
	for name, text := range c.files() {
		if strings.HasPrefix(text, "---\nid: "+id+"\n") {
			names = append(names, name)
		}
	}
	if len(names) != 1 {
		c.t.Fatalf("files of %s = %q, want one", id, names)
	}
	return names[0]
}

// git runs git in WITT_HOME and returns its output without the last newline.
func (c *cli) git(args ...string) string {
	c.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = c.wittHome
	cmd.Env = c.env
	output, err := cmd.CombinedOutput()
	if err != nil {
		c.t.Fatalf("git %q: %v: %s", args, err, output)
	}
	return strings.TrimSuffix(string(output), "\n")
}

// log returns the commit messages, the last one first.
func (c *cli) log() []string {
	c.t.Helper()
	return strings.Split(c.git("log", "--format=%s"), "\n")
}

func equal[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

func contains(t *testing.T, text, part string) {
	t.Helper()
	if !strings.Contains(text, part) {
		t.Errorf("no %q in %q", part, text)
	}
}

func lacks(t *testing.T, text, part string) {
	t.Helper()
	if strings.Contains(text, part) {
		t.Errorf("unexpected %q in %q", part, text)
	}
}
