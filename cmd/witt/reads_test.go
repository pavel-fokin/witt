package main

import (
	"database/sql"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// reads returns who read which revision, through what, the oldest read first.
func (c *cli) reads() string {
	c.t.Helper()
	return c.query(`SELECT r.source || ' ' || r.actor || ' ' || json_extract(t.payload, '$.revision')
		FROM events r JOIN events t ON t.id = json_extract(r.payload, '$.text_event_id')
		WHERE r.kind = 'note.read' ORDER BY r.rowid`)
}

func TestReadIsRecorded(t *testing.T) {
	c := newCLI(t)
	id := c.create("one\n")
	c.witt("two\n", "write", id)
	equal(t, "reads before", c.reads(), "")

	c.read(id)
	c.setenv("AI_AGENT", "claude-code_2-1-357_agent")
	c.read(id)
	c.witt("", "read", id, "--rev", "1")
	equal(t, "reads", c.reads(), strings.Join([]string{
		`cli {"type":"unknown"} 2`,
		`cli {"type":"agent","id":"claude-code"} 2`,
		`cli {"type":"agent","id":"claude-code"} 1`,
	}, "\n"))

	// What is not there is not read.
	c.refuses("", "read", "nope00")
	c.refuses("", "read", id, "--rev", "3")
}

func TestOtherCommandsRecordNoRead(t *testing.T) {
	server, ts := hosted(t)
	if _, err := server.Create(t.Context(), "from the server\n", ""); err != nil {
		t.Fatal(err)
	}
	c := newCLI(t)
	id := c.create("made here\n")
	c.remoteFile(ts.URL, 0o600)
	// Each syncs.
	c.witt("", "search")
	c.witt("", "history", id)
	c.witt("", "export", filepath.Join(t.TempDir(), "notes.zip"))
	c.witt("made here\n\nmore\n", "write", id)
	equal(t, "reads", c.reads(), "")
}

// A read that cannot be recorded changes nothing of what the person gets.
func TestReadWhileTheDatabaseIsHeld(t *testing.T) {
	c := newCLI(t)
	id := c.create("one\n")
	want := c.read(id)
	before := c.reads()

	held, err := sql.Open("sqlite", "file:"+(&url.URL{Path: filepath.Join(c.wittHome, "witt.db")}).EscapedPath())
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	held.SetMaxOpenConns(1)
	if _, err := held.Exec("BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	stdout, stderr, err := c.run("", "read", id)
	took := time.Since(start)
	if err != nil {
		t.Fatalf("read: %v: %s", err, stderr)
	}
	equal(t, "output", stdout, want)
	equal(t, "stderr", stderr, "")
	// Far less than the 10 seconds that other writes wait, with room for a busy computer.
	if took > 5*time.Second {
		t.Errorf("read took %v", took)
	}
	if _, err := held.Exec("ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	equal(t, "reads", c.reads(), before)
}
