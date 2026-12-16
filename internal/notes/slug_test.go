package notes

import (
	"strings"
	"testing"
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
