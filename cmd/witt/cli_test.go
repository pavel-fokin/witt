package main

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// These tests check the witt command against docs/cli.md. They run it as a
// person would and look at its output and the database.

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
	equal(t, "slug", c.slug(a), "first")
	equal(t, "slug", c.slug(b), "second")
	equal(t, "ids", c.ids("one", "--tags", "x"), a)
	equal(t, "ids", c.ids("--tags", "x", "one"), a)
}

// create

func TestCreate(t *testing.T) {
	c := newCLI(t)
	id := c.create("# Title\n\nText.\n", "some-slug")
	if !regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{6}$`).MatchString(id) {
		t.Errorf("bad id %q", id)
	}
	equal(t, "slug", c.slug(id), "some-slug")
	equal(t, "note", c.read(id), "---\nid: "+id+"\n---\n\n# Title\n\nText.\n")
}

func TestCreateWithoutSlug(t *testing.T) {
	c := newCLI(t)
	for range 2 {
		equal(t, "slug", c.slug(c.create("text\n")), "")
	}
	equal(t, "slug", c.slug(c.create("text\n", "идея")), "")
}

func TestCreateMakesSlug(t *testing.T) {
	c := newCLI(t)
	equal(t, "slug", c.slug(c.create("text\n", "  Some, BIG idea! ")), "some-big-idea")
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

func TestCreateRefusesTakenSlug(t *testing.T) {
	c := newCLI(t)
	id := c.create("one\n", "topic")
	contains(t, c.refuses("two\n", "create", "Topic"), id)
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
	id = c.create("---\nid: a\nfoo: [unclosed\n---\ntext\n")
	contains(t, c.read(id), "foo: [unclosed")
}

// read

func TestReadPrintsNote(t *testing.T) {
	c := newCLI(t)
	id := c.create("# Title\n", "--tags", "b,a")
	equal(t, "note", c.read(id), "---\nid: "+id+"\ntags: [b, a]\n---\n\n# Title\n")
}

func TestReadUnknown(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n", "slug")
	c.refuses("", "read", "nope00")
	c.refuses("", "read", "slug")
	c.refuses("", "read", id+" ")
	c.refuses("", "read", "")
}

// update

func TestUpdate(t *testing.T) {
	c := newCLI(t)
	id := c.create("old text\n", "slug", "--tags", "a,b")
	equal(t, "output", c.witt("new text\n", "update", id), id+"\n")
	text := c.read(id)
	contains(t, text, "new text")
	lacks(t, text, "old text")
	equal(t, "slug", c.slug(id), "slug")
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
	equal(t, "slug", c.slug(id), "new-slug")
	equal(t, "note", c.read(id), before)
}

func TestRenameKeepsSearchOrder(t *testing.T) {
	c := newCLI(t)
	one := c.create("# One\n", "one")
	two := c.create("# Two\n")
	c.witt("", "rename", one, "first")
	equal(t, "ids", c.ids(), two+" "+one)
}

func TestRenameFreesSlug(t *testing.T) {
	c := newCLI(t)
	c.witt("", "rename", c.create("one\n", "topic"), "other")
	c.create("two\n", "topic")
}

func TestRenameRefuses(t *testing.T) {
	c := newCLI(t)
	one := c.create("one\n", "one")
	two := c.create("two\n", "two")
	contains(t, c.refuses("", "rename", one, "two"), two)
	c.refuses("", "rename", one, "!!!")
	c.refuses("", "rename", "nope00", "slug")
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

func TestCRLF(t *testing.T) {
	c := newCLI(t)
	id := c.create("---\r\nid: zzzzz\r\n---\r\n\r\n# Title\r\nmore\r\n")
	equal(t, "output", c.witt("", "search"), id+"\tTitle\t\n")
}

// search

func TestSearchListsNewestFirst(t *testing.T) {
	c := newCLI(t)
	one := c.create("# One\n")
	two := c.create("Two\twith a tab\n")
	three := c.create("\n\n## Three\nmore\n", "--tags", "a,b")
	equal(t, "output", c.witt("", "search"), three+"\tThree\ta,b\n"+two+"\tTwo with a tab\t\n"+one+"\tOne\t\n")
	c.witt("# One again\n", "update", one)
	equal(t, "ids", c.ids(), one+" "+three+" "+two)
}

func TestSearchQuery(t *testing.T) {
	c := newCLI(t)
	one := c.create("a.c is Here\n")
	c.create("abc is here\n")
	equal(t, "ids", c.ids("a.c"), one)
	equal(t, "ids", c.ids(one), one)
	equal(t, "number of notes", len(c.search("IS", "here")), 2)
	equal(t, "output", c.witt("", "search", "here is"), "")
	equal(t, "output", c.witt("", "search", "nothing"), "")
}

func TestSearchIgnoresCaseInAnyLocale(t *testing.T) {
	c := newCLI(t)
	id := c.create("# Привет Мир\n")
	c.setenv("LC_ALL", "C")
	equal(t, "ids", c.ids("привет"), id)
	c.setenv("LC_ALL", "en_US.UTF-8")
	equal(t, "ids", c.ids("МИР"), id)
}

func TestSearchTags(t *testing.T) {
	c := newCLI(t)
	one := c.create("one\n", "--tags", "a,b")
	two := c.create("two\n", "--tags", "a")
	c.create("three\n", "--tags", "ab")
	equal(t, "ids", c.ids("--tags", "a"), two+" "+one)
	equal(t, "ids", c.ids("--tags", "B,a"), one)
	equal(t, "ids", c.ids("--tags", "a", "two"), two)
}

func TestSearchEmpty(t *testing.T) {
	c := newCLI(t)
	equal(t, "output", c.witt("", "search"), "")
	equal(t, "output", c.witt("", "search", "query"), "")
}

// revisions

func TestEveryChangeIsARevision(t *testing.T) {
	c := newCLI(t)
	id := c.create("a\n", "slug", "-m", "first")
	c.witt("b\n", "update", id)
	c.witt("b\n", "update", id, "--tags", "x,y", "-m", " tagged ")
	c.witt("", "rename", id, "other", "-m", "clearer")
	equal(t, "revisions", c.revisions(), strings.Join([]string{
		`1 slug [] a (first)`,
		`2 slug [] b ()`,
		`3 slug ["x","y"] b (tagged)`,
		`4 other ["x","y"] b (clearer)`,
	}, "\n"))
}

func TestNoChangeNoRevision(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n", "slug", "--tags", "a")
	before := c.state()
	c.witt("text\n", "update", id, "-m", "why")
	c.witt(c.read(id), "update", id, "--tags", "a")
	c.witt("", "rename", id, "Slug")
	equal(t, "state", c.state(), before)
}

func TestHistory(t *testing.T) {
	c := newCLI(t)
	id := c.create("a\n", "slug")
	c.witt("b\n", "update", id, "-m", "new\tfacts")
	c.witt("", "rename", id, "other", "-m", "clearer")
	c.create("another note\n", "-m", "not here")
	output := c.witt("", "history", id)
	times := regexp.MustCompile(`\t\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\t`)
	equal(t, "output", times.ReplaceAllString(output, " TIME "), "3 TIME clearer\n2 TIME new facts\n1 TIME \n")
	c.refuses("", "history", "nope00")
	c.refuses("", "history")
}

func TestReadRevision(t *testing.T) {
	c := newCLI(t)
	id := c.create("old\n", "--tags", "a")
	old := c.read(id)
	c.witt("new\n", "update", id, "--tags", "b")
	equal(t, "revision 1", c.witt("", "read", id, "--rev", "1"), old)
	equal(t, "revision 2", c.witt("", "read", "--rev=2", id), c.read(id))
	for _, number := range []string{"0", "3", "-1", "x", ""} {
		c.refuses("", "read", id, "--rev", number)
	}
	c.refuses("", "read", "nope00", "--rev", "1")
}

func TestRestoreRevision(t *testing.T) {
	c := newCLI(t)
	id := c.create("old\n")
	c.witt("new\n", "update", id)
	c.witt(c.witt("", "read", id, "--rev", "1"), "update", id, "-m", "back")
	contains(t, c.read(id), "old")
	equal(t, "revisions", c.revisions(), "1  [] old ()\n2  [] new ()\n3  [] old (back)")
}

// storage

func TestDefaultHome(t *testing.T) {
	c := newCLI(t)
	c.setenv("WITT_HOME", "")
	c.create("text\n")
	if _, err := os.Stat(filepath.Join(c.home, ".witt", "witt.db")); err != nil {
		t.Error(err)
	}
}

func TestHomeMayHaveAnyName(t *testing.T) {
	c := newCLI(t)
	c.wittHome = filepath.Join(c.home, "my notes?a=1&b#c%20 заметки")
	c.setenv("WITT_HOME", c.wittHome)
	id := c.create("text\n", "slug")
	equal(t, "slug", c.slug(id), "slug")
}

func TestCommandsWaitForEachOther(t *testing.T) {
	c := newCLI(t)
	const count = 20
	var group sync.WaitGroup
	for range count { // the first of them make the database
		group.Go(func() { c.witt("text\n", "create") })
	}
	group.Wait()
	equal(t, "number of notes", len(c.search()), count)

	id := c.create("text\n")
	for i := range count {
		group.Go(func() { c.witt(fmt.Sprintf("text %d\n", i), "update", id) })
	}
	group.Wait()
	equal(t, "revision", c.query("SELECT revision FROM notes WHERE short_id = ?", id), fmt.Sprint(count+1))
}

// helpers

// cli runs witt with its own empty HOME and WITT_HOME, so real notes are safe.
type cli struct {
	t        *testing.T
	home     string
	wittHome string
	env      []string
}

func newCLI(t *testing.T) *cli {
	t.Helper()
	t.Parallel()
	dir := t.TempDir()
	c := &cli{t: t, home: filepath.Join(dir, "home"), wittHome: filepath.Join(dir, "witt")}
	if err := os.Mkdir(c.home, 0o755); err != nil {
		t.Fatal(err)
	}
	c.env = os.Environ()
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
	before := c.state()
	_, stderr, err := c.run(input, args...)
	if err == nil {
		c.t.Errorf("witt %q is accepted", args)
	}
	if stderr == "" {
		c.t.Errorf("witt %q: no message on stderr", args)
	}
	if after := c.state(); after != before {
		c.t.Errorf("witt %q: notes = %s, want %s", args, after, before)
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

// tags returns the tags that search prints for the only note.
func (c *cli) tags() string {
	c.t.Helper()
	notes := c.search()
	if len(notes) != 1 {
		c.t.Fatalf("got %d notes, want 1", len(notes))
	}
	return notes[0].tags
}

// slug returns the slug of a note, which no command prints.
func (c *cli) slug(id string) string {
	c.t.Helper()
	return c.query("SELECT coalesce(slug, '') FROM notes WHERE short_id = ?", id)
}

// revisions returns all revisions, the oldest first.
func (c *cli) revisions() string {
	c.t.Helper()
	return c.query(`SELECT revision || ' ' || coalesce(slug, '') || ' ' || tags || ' ' || content || ' (' || coalesce(reason, '') || ')'
		FROM revisions ORDER BY note_id, revision`)
}

// state returns all that the database has about the notes.
func (c *cli) state() string {
	c.t.Helper()
	notes := c.query(`SELECT json_array(id, short_id, revision, slug, tags, content, updated_at) FROM notes ORDER BY id`)
	return notes + "\n" + c.revisions()
}

// query returns the only column of the rows, one row per line.
func (c *cli) query(query string, args ...any) string {
	c.t.Helper()
	path := filepath.Join(c.wittHome, "witt.db")
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath())
	if err != nil {
		c.t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(query, args...)
	if err != nil {
		c.t.Fatal(err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			c.t.Fatal(err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		c.t.Fatal(err)
	}
	return strings.Join(lines, "\n")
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
