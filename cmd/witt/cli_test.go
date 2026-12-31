package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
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
	"time"

	"github.com/pavel-fokin/witt/internal/core"
)

// These tests check the witt command against docs/cli.md. They run it as a
// person would and look at its output and the database.

// runMain is set in the environment of the test binary to make it act as witt.
const runMain = "WITT_TEST_RUN_MAIN"

func TestMain(m *testing.M) {
	if os.Getenv(runMain) != "" {
		// The sync deadline has no flag or variable of its own, so the
		// tests shorten it here, in the subprocess only.
		if d, err := time.ParseDuration(os.Getenv("WITT_TEST_SYNC_TIMEOUT")); err == nil {
			syncTimeout = d
		}
		main()
		return
	}
	os.Exit(m.Run())
}

// commands

func TestHelp(t *testing.T) {
	c := newCLI(t)
	for _, command := range []string{"help", "-h", "--help"} {
		out := c.witt("", command)
		contains(t, out, "search")
		contains(t, out, "$WITT_HOME/remote")
	}
}

func TestUsageErrors(t *testing.T) {
	c := newCLI(t)
	c.refuses("")
	c.refuses("", "bogus")
	c.refuses("", "read")
	c.refuses("", "read", "a", "b")
	c.refuses("x\n", "create", "some-slug")
	c.refuses("x\n", "create", "--bogus")
	c.refuses("x\n", "create", "-m")
	c.refuses("x\n", "create", "--tags", "a")
	c.refuses("", "search", "--tags")
	c.refuses("x\n", "write")
	c.refuses("x\n", "update")
	c.refuses("[]", "patch")
	c.refuses("", "search", "--bogus")
	c.refuses("", "export")
	c.refuses("", "export", "a.zip", "b.zip")
	c.refuses("", "import")
	c.refuses("", "import", "a.zip", "b.zip")
	c.refuses("", "import", "missing.zip")
}

func TestLinkInPlaceOfID(t *testing.T) {
	c := newCLI(t)
	id := c.create("one\n")
	link := "witt://notes/" + id
	equal(t, "output of write", c.witt("two\n", "write", link), id+"\n")
	contains(t, c.witt(`[{"op":"append","text":"three"}]`, "patch", link), `"id":"`+id+`"`)
	equal(t, "note", c.read(link), c.read(id))
	contains(t, c.read(id), "two\nthree\n")
	equal(t, "old revision", c.witt("", "read", link, "--rev", "1"), c.witt("", "read", id, "--rev", "1"))
	equal(t, "history", c.witt("", "history", link), c.witt("", "history", id))

	c.refuses("", "read", "witt://notes/nope00")
	c.refuses("", "read", "witt://notes/")
	c.refuses("", "read", "https://witt.example/notes/"+id)
}

func TestOptionsGoAnywhere(t *testing.T) {
	c := newCLI(t)
	id := c.create("one #x\n")
	c.witt("one #x\n\nmore\n", "write", "-m", "why", id)
	c.witt("one #x\n\nagain\n", "write", id, "-m", "why")
	equal(t, "ids", c.ids("one", "--tags", "x"), id)
	equal(t, "ids", c.ids("--tags", "x", "one"), id)
}

// create

func TestCreate(t *testing.T) {
	c := newCLI(t)
	id := c.create("# Title\n\nText.\n")
	if !regexp.MustCompile(`^[0-9a-hjkmnp-tv-z]{6}$`).MatchString(id) {
		t.Errorf("bad id %q", id)
	}
	equal(t, "note", c.read(id), "---\nid: "+id+"\n---\n\n# Title\n\nText.\n")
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
	id := c.create("# Title\n\n#b #a\n")
	equal(t, "note", c.read(id), "---\nid: "+id+"\n---\n\n# Title\n\n#b #a\n")
}

func TestReadUnknown(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n")
	c.refuses("", "read", "nope00")
	c.refuses("", "read", id+" ")
	c.refuses("", "read", "")
}

// write

func TestWrite(t *testing.T) {
	c := newCLI(t)
	id := c.create("old text\n")
	equal(t, "output", c.witt("new text\n", "write", id), id+"\n")
	text := c.read(id)
	contains(t, text, "new text")
	lacks(t, text, "old text")
}

func TestWriteTakesReadOutput(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n\n#a\n")
	changed := strings.Replace(c.read(id), "text", "changed", 1)
	c.witt(changed, "write", id)
	equal(t, "note", c.read(id), changed)
}

func TestWriteRefuses(t *testing.T) {
	c := newCLI(t)
	id := c.create("text\n")
	c.refuses("x\n", "write", "nope0")
	c.refuses("", "write", id)
	c.refuses("x\n", "write", id, "--tags", "a")
}

func TestPatch(t *testing.T) {
	c := newCLI(t)
	id := c.create("Title\n\nold #a\n")
	edits := `[{"op":"replace","old_text":"old #a","new_text":"new #b"},{"op":"append","text":"Later"},{"op":"prepend","text":"Heading"},{"op":"replace","old_text":"Later","new_text":"Done"}]`
	var result struct {
		ID       string            `json:"id"`
		Revision int               `json:"revision"`
		Changed  bool              `json:"changed"`
		Edits    []json.RawMessage `json:"edits"`
	}
	if err := json.Unmarshal([]byte(c.witt(edits, "patch", id, "-m", "why")), &result); err != nil {
		t.Fatal(err)
	}
	equal(t, "id", result.ID, id)
	equal(t, "revision", result.Revision, 2)
	equal(t, "changed", result.Changed, true)
	equal(t, "edits", len(result.Edits), 4)
	equal(t, "note", c.read(id), "---\nid: "+id+"\n---\n\nHeading\nTitle\n\nnew #b\nDone\n")
	equal(t, "tags", c.tags(), "b")
	contains(t, c.witt("", "history", id), "why")
	equal(t, "old revision", c.witt("", "read", id, "--rev", "1"), "---\nid: "+id+"\n---\n\nTitle\n\nold #a\n")
}

func TestPatchRefusesInvalidEditsWithoutChangingNote(t *testing.T) {
	c := newCLI(t)
	id := c.create("Title\n\naaa\n")
	before := c.read(id)
	for _, input := range []string{
		"", "[]", "null", "{}",
		`[{"op":"replace","old_text":"aa","new_text":"b"}]`,
		`[{"op":"replace","old_text":"aaa"}]`,
		`[{"op":"replace","old_text":"","new_text":"b"}]`,
		`[{"op":"append","text":"x","extra":true}]`,
		`[{"op":"prepend","text":""}]`,
		`[{"op":"replace","old_text":"Title\n\naaa","new_text":""}]`,
		`[{"op":"replace","old_text":"Title\n\naaa","new_text":"\u00a0"}]`,
	} {
		c.refuses(input, "patch", id)
		equal(t, input, c.read(id), before)
	}
	message := c.refuses(`[{"op":"append","text":"x"},{"op":"replace","old_text":"missing","new_text":"b"}]`, "patch", id)
	contains(t, message, "Edit 2")
	contains(t, message, "not found")
	equal(t, "note after failed patch", c.read(id), before)
	equal(t, "history", len(strings.Split(strings.TrimSpace(c.witt("", "history", id)), "\n")), 1)
}

func TestPatchShowsTheFormOfTheEdits(t *testing.T) {
	c := newCLI(t)
	contains(t, c.witt("", "help"), core.EditsHint)
	id := c.create("text that is in the note once\n")
	for _, input := range []string{
		"not JSON", "{}", "null", "[]",
		`[{"old":"a","new":"b"}]`,
		`[{"op":"change"}]`,
		`[{"op":"replace","old_text":"a"}]`,
		`[{"op":"append"}]`,
	} {
		contains(t, c.refuses(input, "patch", id), core.EditsHint)
	}
	// The form is right, the text is not.
	lacks(t, c.refuses(`[{"op":"replace","old_text":"missing","new_text":"b"}]`, "patch", id), core.EditsHint)

	_, example, _ := strings.Cut(core.EditsHint, "\n")
	c.witt(example, "patch", id)
	equal(t, "note", c.read(id), "---\nid: "+id+"\n---\n\na new first line\nits replacement\na new last line\n")
}

func TestPatchNoChangeAndDeletion(t *testing.T) {
	c := newCLI(t)
	id := c.create("Title\n\nremove me")
	out := c.witt(`[{"op":"replace","old_text":"Title","new_text":"Other"},{"op":"replace","old_text":"Other","new_text":"Title"}]`, "patch", id)
	contains(t, out, `"changed":false`)
	contains(t, out, `"revision":1`)
	c.witt(`[{"op":"replace","old_text":"remove me","new_text":""}]`, "patch", id)
	equal(t, "note", c.read(id), "---\nid: "+id+"\n---\n\nTitle\n")
}

// tags

func TestTagsAreFoundInTheContent(t *testing.T) {
	c := newCLI(t)
	id := c.create("# About #Go\n\nNot `#code`, #123 or a#b.\n\n#идея #go\n")
	equal(t, "tags", c.tags(), "go,идея")
	equal(t, "ids", c.ids("--tags", "Идея"), id)
	c.witt("text #b-2\n", "write", id)
	equal(t, "tags", c.tags(), "b-2")
	c.witt("text\n", "write", id)
	equal(t, "tags", c.tags(), "")
}

func TestTagsRefused(t *testing.T) {
	c := newCLI(t)
	for _, tags := range []string{"two words", "a_b", "-a", "#a", "a,[b]"} {
		c.refuses("", "search", "--tags", tags)
	}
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
	three := c.create("\n\n## Three\nmore #a #b\n")
	equal(t, "output", c.witt("", "search"), three+"\tThree\ta,b\n"+two+"\tTwo with a tab\t\n"+one+"\tOne\t\n")
	c.witt("# One again\n", "write", one)
	equal(t, "ids", c.ids(), one+" "+three+" "+two)
}

func TestSearchQuery(t *testing.T) {
	c := newCLI(t)
	one := c.create("a.c is Here\n")
	c.create("abc is here\n")
	equal(t, "ids", c.ids("a.c"), one)
	equal(t, "ids", c.ids(one), one)
	equal(t, "number of notes", len(c.search("IS", "here")), 2)
	equal(t, "number of notes in another order", len(c.search("here is")), 2)
	equal(t, "output", c.witt("", "search", "nothing"), "")
}

func TestSearchListsTheBestFirst(t *testing.T) {
	c := newCLI(t)
	named := c.create("# Roasting coffee\n")
	linking := c.create("# Drinks\n\nSee [how to roast](witt://notes/" + named + ")\n")
	c.create("# Tea\n\nNot a coffee\n")
	equal(t, "ids", c.ids("coffee")[:6], named)
	equal(t, "ids by an id", c.ids(named), named+" "+linking)
	equal(t, "ids by a link", c.ids("[Roasting coffee](witt://notes/"+named+")"), named+" "+linking)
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
	one := c.create("one #a #b\n")
	two := c.create("two #a\n")
	c.create("three #ab\n")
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
	id := c.create("a\n", "-m", "first")
	c.witt("b\n", "write", id)
	c.witt("b #x #y\n", "write", id, "-m", " tagged ")
	equal(t, "revisions", c.revisions(), strings.Join([]string{
		`1 a (first)`,
		`2 b ()`,
		`3 b #x #y (tagged)`,
	}, "\n"))
}

func TestNoChangeNoRevision(t *testing.T) {
	c := newCLI(t)
	id := c.create("text #a\n")
	printed := c.read(id) // before the state, which keeps that it was read
	before := c.state()
	c.witt("text #a\n", "write", id, "-m", "why")
	c.witt(printed, "write", id)
	equal(t, "state", c.state(), before)
}

func TestHistory(t *testing.T) {
	c := newCLI(t)
	id := c.create("a\n")
	c.witt("b\n", "write", id, "-m", "new\tfacts")
	c.create("another note\n", "-m", "not here")
	output := c.witt("", "history", id)
	times := regexp.MustCompile(`\t\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ\t`)
	equal(t, "output", times.ReplaceAllString(output, " TIME "), "2 TIME new facts\n1 TIME \n")
	c.refuses("", "history", "nope00")
	c.refuses("", "history")
}

func TestReadRevision(t *testing.T) {
	c := newCLI(t)
	id := c.create("old #a\n")
	old := c.read(id)
	c.witt("new #b\n", "write", id)
	equal(t, "revision 1", c.witt("", "read", id, "--rev", "1"), old)
	equal(t, "revision 2", c.witt("", "read", "--rev=2", id), c.read(id))
	for _, number := range []string{"0", "3", "-1", "x", ""} {
		c.refuses("", "read", id, "--rev", number)
	}
	c.refuses("", "read", "nope00", "--rev", "1")
}

func TestRestoreRevision(t *testing.T) {
	c := newCLI(t)
	id := c.create("old #a\n")
	c.witt("new\n", "write", id)
	c.witt(c.witt("", "read", id, "--rev", "1"), "write", id, "-m", "back")
	contains(t, c.read(id), "old")
	equal(t, "revisions", c.revisions(), "1 old #a ()\n2 new ()\n3 old #a (back)")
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
	id := c.create("text\n")
	equal(t, "content", c.query("SELECT content FROM notes WHERE short_id = ?", id), "text")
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
		group.Go(func() { c.witt(fmt.Sprintf("text %d\n", i), "write", id) })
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
	return freshCLI(t)
}

// freshCLI is newCLI for the second witt of a test.
func freshCLI(t *testing.T) *cli {
	t.Helper()
	dir := t.TempDir()
	c := &cli{t: t, home: filepath.Join(dir, "home"), wittHome: filepath.Join(dir, "witt")}
	if err := os.Mkdir(c.home, 0o755); err != nil {
		t.Fatal(err)
	}
	c.env = os.Environ()
	c.setenv("HOME", c.home)
	c.setenv("WITT_HOME", c.wittHome)
	c.setenv(runMain, "1")
	// The tests may be run by an agent, which would be the author.
	for _, name := range agentVariables {
		c.setenv(name, "")
	}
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

// revisions returns all revisions, the oldest first.
func (c *cli) revisions() string {
	c.t.Helper()
	return c.query(`SELECT json_extract(payload, '$.revision') || ' ' || json_extract(payload, '$.content') ||
		' (' || coalesce(json_extract(payload, '$.reason'), '') || ')'
		FROM events WHERE kind IN ('note.created', 'note.edited') ORDER BY subject_id, json_extract(payload, '$.revision')`)
}

// state returns all that the database has about the notes.
func (c *cli) state() string {
	c.t.Helper()
	notes := c.query(`SELECT json_array(id, short_id, revision, tags, content, updated_at) FROM notes ORDER BY id`)
	return notes + "\n" + c.query(`SELECT json_array(id, subject_id, kind, actor, source, payload, created_at) FROM events ORDER BY rowid`)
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
