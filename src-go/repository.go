package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// repository is the git repository that keeps the history of the notes.
type repository struct {
	dir string
}

// init makes the repository, or does nothing if there is one.
func (r repository) init() error {
	if _, err := os.Stat(filepath.Join(r.dir, ".git")); err == nil {
		return nil
	}
	_, err := r.git("init", "--quiet")
	return err
}

// commitNotes commits all changes in the notes folder, if there are any.
func (r repository) commitNotes(message string) error {
	if _, err := r.git("add", "--all", "--", "notes"); err != nil {
		return err
	}
	changed, err := r.git("diff", "--cached", "--name-only", "--", "notes")
	if err != nil || changed == "" {
		return err
	}
	args := []string{"commit", "--quiet", "--no-gpg-sign", "--message", message, "--", "notes"}
	if !r.hasIdentity() {
		args = append([]string{"-c", "user.name=witt", "-c", "user.email=witt@localhost"}, args...)
	}
	_, err = r.git(args...)
	return err
}

// hasIdentity reports whether the person has told git their name and email.
// Without useConfigOnly git would make them up from the user and host names.
func (r repository) hasIdentity() bool {
	_, err := r.git("-c", "user.useConfigOnly=true", "var", "GIT_COMMITTER_IDENT")
	return err == nil
}

// git runs a git command in the repository and returns its output.
func (r repository) git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	// Set when witt runs inside a git hook, these point to another repository.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		return name == "GIT_DIR" || name == "GIT_WORK_TREE" || name == "GIT_INDEX_FILE"
	})
	output, err := cmd.Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return "", fmt.Errorf("git: %w: %s", err, strings.TrimSpace(string(exit.Stderr)))
	}
	return string(output), err
}
