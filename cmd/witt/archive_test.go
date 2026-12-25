package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pavel-fokin/witt/internal/app"
	"github.com/pavel-fokin/witt/internal/core"
	"github.com/pavel-fokin/witt/internal/local"
)

// export saves the notes of c to a new file and returns its path.
func (c *cli) export() string {
	c.t.Helper()
	path := filepath.Join(c.t.TempDir(), "notes.zip")
	c.witt("", "export", path)
	return path
}

// asPerson does what the CLI cannot, as the page does.
func (c *cli) asPerson(do func(*app.App) error) {
	c.t.Helper()
	a, store, err := local.Open(c.t.Context(), c.wittHome, core.SourceWeb)
	if err != nil {
		c.t.Fatal(err)
	}
	defer store.Close()
	if err := do(a); err != nil {
		c.t.Fatal(err)
	}
}

func (c *cli) trash(id string) {
	c.t.Helper()
	c.asPerson(func(a *app.App) error { return a.Delete(c.t.Context(), id, time.Now()) })
}

func (c *cli) archive(id string) {
	c.t.Helper()
	c.asPerson(func(a *app.App) error {
		_, err := a.Archive(c.t.Context(), id, true)
		return err
	})
}

// kept returns what an import has to preserve. The ids of the store are not.
func (c *cli) kept() string {
	c.t.Helper()
	return c.query(`SELECT json_array(n.short_id, n.updated_at, e.kind, e.payload, e.source, e.actor, e.created_at)
		FROM notes n JOIN events e ON e.subject_id = n.id WHERE e.kind IN ('note.created', 'note.edited')
		ORDER BY n.short_id, json_extract(e.payload, '$.revision')`) + "\n" +
		c.query(`SELECT json_array(short_id, revision, tags, links, content, archived_at) FROM notes ORDER BY short_id`)
}

func TestExportAndImportKeepTheNotes(t *testing.T) {
	c := newCLI(t)
	one := c.create("# Привет <мир> & 🌍\n\n#идея\n", "-m", "первая")
	two := c.create("see [one](witt://notes/" + one + ")\n\n#a #b\n")
	c.witt("see [one](witt://notes/"+one+") again\n\n#a\n", "write", two, "-m", "why <b> & \"c\"")
	c.witt(`[{"op":"append","text":"more"}]`, "patch", two)
	c.archive(two)
	path := filepath.Join(c.t.TempDir(), "notes.zip")
	equal(t, "output", c.witt("", "export", path), "exported 2 notes\n")

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "mode", info.Mode().Perm(), os.FileMode(0o600))
	files := unzip(t, path)
	equal(t, "number of files", len(files), 3)
	equal(t, "markdown", files["notes/"+one+".md"], c.read(one))
	contains(t, files["witt.json"], "<мир> & 🌍")

	other := freshCLI(t)
	equal(t, "output", other.witt("", "import", path), "imported 2 notes, skipped 0\n")
	equal(t, "kept", other.kept(), c.kept())
	for _, id := range []string{one, two} {
		equal(t, "read", other.read(id), c.read(id))
		equal(t, "history", other.witt("", "history", id), c.witt("", "history", id))
	}

	before := other.state()
	stdout, stderr, err := other.run("", "import", path)
	if err != nil {
		t.Fatalf("import again: %v: %s", err, stderr)
	}
	equal(t, "output", stdout, "imported 0 notes, skipped 2\n")
	contains(t, stderr, "witt: warning: ")
	contains(t, stderr, one)
	contains(t, stderr, two)
	equal(t, "state", other.state(), before)
}

func TestImportLeavesTakenIDs(t *testing.T) {
	c := newCLI(t)
	changed := c.create("changed\n")
	trashed := c.create("trashed\n")

	other := freshCLI(t)
	other.witt("", "import", c.export())
	other.witt("another text\n", "write", changed)
	other.trash(trashed)
	before := other.read(changed)

	added := c.create("added\n")
	stdout, stderr, err := other.run("", "import", c.export())
	if err != nil {
		t.Fatalf("import: %v: %s", err, stderr)
	}
	equal(t, "output", stdout, "imported 1 notes, skipped 2\n")
	contains(t, stderr, changed)
	contains(t, stderr, trashed)
	lacks(t, stderr, added)
	equal(t, "changed note", other.read(changed), before)
	other.refuses("", "read", trashed)
	contains(t, other.read(added), "added")
}

func TestExportLeavesOutTheTrash(t *testing.T) {
	c := newCLI(t)
	id := c.create("kept\n")
	trashed := c.create("trashed\n")
	c.trash(trashed)
	files := unzip(t, c.export())
	equal(t, "number of files", len(files), 2)
	contains(t, files["witt.json"], id)
	lacks(t, files["witt.json"], trashed)
}

func TestExportDoesNotOverwrite(t *testing.T) {
	c := newCLI(t)
	c.create("text\n")
	path := filepath.Join(c.home, "notes.zip")
	if err := os.WriteFile(path, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	c.refuses("", "export", path)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "file", string(got), "mine")
}

func TestExportAndImportNothing(t *testing.T) {
	c := newCLI(t)
	path := c.export()
	contains(t, unzip(t, path)["witt.json"], `"notes":[]`)
	equal(t, "output", freshCLI(t).witt("", "import", path), "imported 0 notes, skipped 0\n")
}

func TestImportRefusesBadFiles(t *testing.T) {
	c := newCLI(t)
	c.create("text\n")
	const good = `{"id":"x7k2m9","revisions":[{"number":1,"content":"good"}]}`
	for name, content := range map[string]string{
		"not a zip":        "text",
		"no witt.json":     zipped(t, "notes/x7k2m9.md", "text"),
		"not JSON":         zipped(t, "witt.json", "text"),
		"unknown version":  zipped(t, "witt.json", `{"version":2,"notes":{}}`),
		"invalid revision": zipped(t, "witt.json", `{"version":1,"notes":[`+good+`,{"id":"y7k2m9","revisions":[{"number":1,"content":"a"},{"number":3,"content":"b"}]}]}`),
	} {
		path := filepath.Join(c.home, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		message := c.refuses("", "import", path)
		if name == "invalid revision" {
			contains(t, message, "y7k2m9")
		}
	}
}

// zipped returns a zip with one file.
func zipped(t *testing.T, name, content string) string {
	t.Helper()
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	file, err := z.Create(name)
	if err == nil {
		_, err = io.WriteString(file, content)
	}
	if err == nil {
		err = z.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	return buffer.String()
}

// unzip returns the files of a zip.
func unzip(t *testing.T, path string) map[string]string {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	files := map[string]string{}
	for _, f := range z.File {
		content, err := fs.ReadFile(z, f.Name)
		if err != nil {
			t.Fatal(err)
		}
		files[f.Name] = string(content)
	}
	return files
}

func TestExportAndImportKeepTheAuthors(t *testing.T) {
	c := newCLI(t)
	id := c.create("one\n", "-m", "first")
	c.setenv("AI_AGENT", "claude-code_1")
	c.witt("two\n", "write", id, "-m", "second")
	a, store, err := local.Open(t.Context(), c.wittHome, core.SourceWeb)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Write(t.Context(), id, app.Base{}, "three", "third"); err != nil {
		t.Fatal(err)
	}
	here := userOf(t, a).ID.String()
	store.Close()

	other := freshCLI(t)
	other.witt("", "import", c.export())
	a, store, err = local.Open(t.Context(), other.wittHome, core.SourceWeb)
	if err != nil {
		t.Fatal(err)
	}
	// The person is the user of the witt that imports.
	there := userOf(t, a).ID.String()
	store.Close()
	person := `{"type":"user","id":"` + there + `"}`
	equal(t, "kept", other.kept(), strings.ReplaceAll(c.kept(), here, there))
	equal(t, "authors", other.query(`SELECT source || ' ' || actor FROM events ORDER BY rowid`),
		"cli {\"type\":\"unknown\"}\ncli {\"type\":\"agent\",\"id\":\"claude-code\"}\nweb "+person)
}

// An archive made before revisions had authors is imported with all of them.
func TestImportArchiveWithoutAuthors(t *testing.T) {
	c := newCLI(t)
	path := filepath.Join(c.home, "old.zip")
	var revisions []string
	for i, source := range []string{"cli", "web", "api", ""} {
		revisions = append(revisions, fmt.Sprintf(`{"number":%d,"content":"text %d","reason":"","source":%q,"createdAt":"2026-12-16T10:15:30Z"}`, i+1, i+1, source))
	}
	content := `{"version":1,"notes":[{"id":"x7k2m9","revisions":[` + strings.Join(revisions, ",") + `]}]}`
	if err := os.WriteFile(path, []byte(zipped(t, "witt.json", content)), 0o600); err != nil {
		t.Fatal(err)
	}
	equal(t, "output", c.witt("", "import", path), "imported 1 notes, skipped 0\n")
	equal(t, "authors", c.query(`SELECT json_extract(actor, '$.type') FROM events ORDER BY rowid`), "unknown\nuser\nagent\nunknown")
	contains(t, c.read("x7k2m9"), "text 4")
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

func TestArchivedNotes(t *testing.T) {
	c := newCLI(t)
	away, used := c.create("# Old sync\n\n#witt\n"), c.create("# New\n\nsync #witt\n")
	c.archive(away)

	equal(t, "without a query", c.ids(), used)
	equal(t, "by a tag", c.ids("--tags", "witt"), used)
	equal(t, "by a word", c.witt("", "search", "sync"), used+"\tNew\twitt\n"+away+"\tOld sync\twitt\tarchived\n")
	equal(t, "only archived", c.witt("", "search", "--archived"), away+"\tOld sync\twitt\tarchived\n")
	equal(t, "only archived, by a word", c.witt("", "search", "--archived", "new"), "")

	text := "---\nid: " + away + "\narchived: true\n---\n\n# Old sync\n\n#witt\n"
	equal(t, "read", c.read(away), text)
	equal(t, "read a revision", c.witt("", "read", away, "--rev", "1"), text)
	contains(t, c.refuses("new text\n", "write", away), "archived")
	contains(t, c.refuses(`[{"op":"append","text":"more"}]`, "patch", away), "archived")
	equal(t, "after the refusals", c.read(away), text)

	// The mark is not taken for content.
	equal(t, "made from it", c.read(c.create(text)) != "", true)
	lacks(t, c.read(strings.Fields(c.ids())[0]), "archived")
}
