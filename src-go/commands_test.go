package main

import (
	"slices"
	"testing"
)

func TestParseTags(t *testing.T) {
	tests := []struct {
		list string
		want []string
	}{
		{"", nil},
		{" , ", nil},
		{" Idea, b-2,,idea ", []string{"idea", "b-2"}},
	}
	for _, tt := range tests {
		got, err := parseTags(tt.list)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("parseTags(%q) = %q, %v, want %q", tt.list, got, err, tt.want)
		}
	}
	for _, list := range []string{"two words", "a_b", "-a", "идея", "a,[b]"} {
		if got, err := parseTags(list); err == nil {
			t.Errorf("parseTags(%q) = %q, want an error", list, got)
		}
	}
}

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
