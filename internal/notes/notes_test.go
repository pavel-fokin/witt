package notes

import "testing"

func TestCommitMessage(t *testing.T) {
	tests := []struct{ slug, reason, want string }{
		{"", "", "update a"},
		{"slug", "", "update a slug"},
		{"slug", " why ", "update a: why"},
	}
	for _, tt := range tests {
		if got := commitMessage("update", "a", tt.slug, tt.reason); got != tt.want {
			t.Errorf("commitMessage(slug %q, reason %q) = %q, want %q", tt.slug, tt.reason, got, tt.want)
		}
	}
}
