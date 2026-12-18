package remote

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()
	home := t.TempDir()
	path := filepath.Join(home, "remote")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestLoad(t *testing.T) {
	home := write(t, "# my server\n\nurl = https://example.com\n  token=secret value \n", 0o600)
	r, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if r == nil || r.URL != "https://example.com" || r.Token != "secret value" {
		t.Fatalf("got %+v", r)
	}
}

func TestLoadMissingFile(t *testing.T) {
	r, err := Load(t.TempDir())
	if r != nil || err != nil {
		t.Fatalf("got %+v, %v; want nil, nil", r, err)
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name, content, mode, want string
	}{
		{"group readable", "url = u\ntoken = t\n", "0640", "0640"},
		{"others readable", "url = u\ntoken = t\n", "0604", "0604"},
		{"missing url", "token = t\n", "0600", "url is missing"},
		{"missing token", "url = u\n", "0600", "token is missing"},
		{"unknown key", "url = u\ntoken = t\nname = x\n", "0600", `unknown key "name"`},
		{"no equals sign", "url u\n", "0600", "expected key = value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var mode os.FileMode
			switch tt.mode {
			case "0640":
				mode = 0o640
			case "0604":
				mode = 0o604
			default:
				mode = 0o600
			}
			home := write(t, tt.content, mode)
			r, err := Load(home)
			if err == nil || r != nil {
				t.Fatalf("got %+v, %v; want an error", r, err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error %q does not contain %q", err, tt.want)
			}
			if !strings.Contains(err.Error(), filepath.Join(home, "remote")) {
				t.Fatalf("error %q does not name the file", err)
			}
		})
	}
}
