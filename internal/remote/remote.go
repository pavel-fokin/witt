// Package remote talks to another witt server. This file reads where that
// server is and how to log in to it.
package remote

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Remote is the server this witt syncs with.
type Remote struct {
	URL   string
	Token string
}

// Load reads <home>/remote. The file has one `key = value` per line, with
// the keys url and token. Blank lines and lines starting with # are
// skipped. A missing file means no remote: it returns nil, nil.
//
// The token is a secret, so a file that group or others can read is an
// error.
func Load(home string) (*Remote, error) {
	path := filepath.Join(home, "remote")
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s is open to other users (mode %04o); run: chmod 600 %s",
			path, info.Mode().Perm(), path)
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var r Remote
	scanner := bufio.NewScanner(f)
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s line %d: expected key = value", path, n)
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "url":
			r.URL = value
		case "token":
			r.Token = value
		default:
			return nil, fmt.Errorf("%s line %d: unknown key %q", path, n, strings.TrimSpace(key))
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if r.URL == "" {
		return nil, fmt.Errorf("%s: url is missing", path)
	}
	if r.Token == "" {
		return nil, fmt.Errorf("%s: token is missing", path)
	}
	return &r, nil
}
