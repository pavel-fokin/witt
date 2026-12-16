package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

// serving is a running `witt serve`.
type serving struct {
	cmd    *exec.Cmd
	url    string
	stderr *bytes.Buffer
}

// serve starts witt serve with the options and reads the address it prints.
func (c *cli) serve(args ...string) *serving {
	c.t.Helper()
	program, err := os.Executable()
	if err != nil {
		c.t.Fatal(err)
	}
	cmd := exec.Command(program, append([]string{"serve"}, args...)...)
	cmd.Dir = c.home
	cmd.Env = c.env
	s := &serving{cmd: cmd, stderr: &bytes.Buffer{}}
	cmd.Stderr = s.stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		c.t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { cmd.Process.Kill() })
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		c.t.Fatalf("no address printed: %v: %s", err, s.stderr)
	}
	url, found := strings.CutPrefix(strings.TrimSpace(line), "witt is at ")
	if !found {
		c.t.Fatalf("first line is %q, want the address", line)
	}
	s.url = url
	return s
}

// stop interrupts the server and checks that it exits without an error.
func (s *serving) stop(t *testing.T, signal os.Signal) {
	t.Helper()
	if err := s.cmd.Process.Signal(signal); err != nil {
		t.Fatal(err)
	}
	if err := s.cmd.Wait(); err != nil {
		t.Errorf("serve ends with %v: %s", err, s.stderr)
	}
}

func TestServe(t *testing.T) {
	c := newCLI(t)
	id := c.create("# Served\n")
	s := c.serve("--addr", "127.0.0.1:0")
	if !strings.HasPrefix(s.url, "http://127.0.0.1:") || strings.HasSuffix(s.url, ":0") {
		t.Errorf("address = %q, want one with the real port", s.url)
	}

	res, err := http.Get(s.url + "/api/notes/" + id)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var note struct{ Title string }
	if err := json.NewDecoder(res.Body).Decode(&note); err != nil || res.StatusCode != 200 || note.Title != "Served" {
		t.Errorf("note = %+v, %d, %v", note, res.StatusCode, err)
	}
	s.stop(t, syscall.SIGINT)
	equal(t, "warning", s.stderr.String(), "")
}

func TestServeStopsOnTerminate(t *testing.T) {
	c := newCLI(t)
	c.serve("--addr", "127.0.0.1:0").stop(t, syscall.SIGTERM)
}

func TestServeMakesRevisionsFromTheWeb(t *testing.T) {
	c := newCLI(t)
	s := c.serve("--addr", "127.0.0.1:0")
	res, err := http.Post(s.url+"/api/notes", "application/json", strings.NewReader(`{"content":"from the web"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	equal(t, "status", res.StatusCode, 201)
	s.stop(t, syscall.SIGINT)
	equal(t, "sources", c.query(`SELECT group_concat(source) FROM revisions`), "web")

	id := c.create("from the CLI")
	equal(t, "cli source", c.query(`SELECT source FROM revisions WHERE note_id = (SELECT id FROM notes WHERE short_id = ?)`, id), "cli")
	lacks(t, c.witt("", "history", id), "cli")
}

func TestServeWarnsAboutTheNetwork(t *testing.T) {
	c := newCLI(t)
	s := c.serve("--addr", "0.0.0.0:0")
	if !strings.HasPrefix(s.url, "http://localhost:") {
		t.Errorf("address = %q, want localhost", s.url)
	}
	s.stop(t, syscall.SIGINT)
	contains(t, s.stderr.String(), "anyone on the network")
	contains(t, s.stderr.String(), "no password")
}

func TestServeRefuses(t *testing.T) {
	c := newCLI(t)
	c.refuses("", "serve", "extra")
	c.refuses("", "serve", "--addr")
	c.refuses("", "serve", "--addr", "not an address")
}
