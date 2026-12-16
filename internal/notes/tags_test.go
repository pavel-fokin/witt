package notes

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
		got, err := ParseTags(tt.list)
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("ParseTags(%q) = %q, %v, want %q", tt.list, got, err, tt.want)
		}
	}
	for _, list := range []string{"two words", "a_b", "-a", "идея", "a,[b]"} {
		if got, err := ParseTags(list); err == nil {
			t.Errorf("ParseTags(%q) = %q, want an error", list, got)
		}
	}
}
