package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSlugify(t *testing.T) {
	tests := []struct{ text, want string }{
		{"  Some, BIG idea! ", "some-big-idea"},
		{"a -- b", "a-b"},
		{"идея", ""},
		{strings.Repeat("a", 39) + "-bc", strings.Repeat("a", 39)},
		{strings.Repeat("a", 50), strings.Repeat("a", 40)},
	}
	for _, tt := range tests {
		if got := slugify(tt.text); got != tt.want {
			t.Errorf("slugify(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestFileName(t *testing.T) {
	tests := []struct{ id, slug, want string }{
		{"k3f9x", "", "k3f9x.md"},
		{"k3f9x", "slug", "k3f9x-slug.md"},
		{"../a/b", "slug", "-a-b-slug.md"},
	}
	for _, tt := range tests {
		if got := fileName(tt.id, tt.slug); got != tt.want {
			t.Errorf("fileName(%q, %q) = %q, want %q", tt.id, tt.slug, got, tt.want)
		}
	}
}

func TestNoteSlug(t *testing.T) {
	tests := []struct{ name, text, want string }{
		{"a-some-slug.md", "---\nid: a\n---\n", "some-slug"},
		{"a.md", "---\nid: a\n---\n", ""},
		{"other-name.md", "---\nid: a\n---\n", ""},
		{"no-id.md", "text", ""},
	}
	for _, tt := range tests {
		if got := newNote(file{name: tt.name, text: tt.text}).slug(); got != tt.want {
			t.Errorf("slug of %s = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// A commit can fail, for example because of the person's own git hooks. The
// notes must then be as they were.
func TestSaveUndoesWhatItCannotCommit(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	s := store{home: t.TempDir()}
	if err := s.save(file{}, file{name: "a.md", text: "old"}, "create a"); err != nil {
		t.Fatal(err)
	}
	modTime := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(s.path("a.md"), modTime, modTime); err != nil {
		t.Fatal(err)
	}
	old := onlyFile(t, s)

	hook := filepath.Join(s.home, ".git", "hooks", "pre-commit")
	if err := os.MkdirAll(filepath.Dir(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hook, []byte("#!/bin/sh\necho refused >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		from, to file
	}{
		{"create", file{}, file{name: "b.md", text: "new"}},
		{"update", old, file{name: "a.md", text: "new"}},
		{"rename", old, file{name: "a-slug.md", text: "with id", modTime: old.modTime}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := s.save(tt.from, tt.to, tt.name)
			if err == nil || !strings.Contains(err.Error(), "refused") {
				t.Errorf("error = %v, want the message of the hook", err)
			}
			if got := onlyFile(t, s); got != old {
				t.Errorf("file = %v, want %v", got, old)
			}
		})
	}
}

// onlyFile returns the file of the only note in the store.
func onlyFile(t *testing.T, s store) file {
	t.Helper()
	notes, err := s.notes()
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 {
		t.Fatalf("got %d notes, want 1", len(notes))
	}
	return notes[0].file
}
