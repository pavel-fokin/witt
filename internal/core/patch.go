package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// EditsHint shows the form of the edits, in the help and at the end of the
// error for edits of another form: agents guess the names of the fields.
const EditsHint = `The edits of a patch are a JSON array:
  [{"op":"replace","old_text":"text that is in the note once","new_text":"its replacement"},
   {"op":"append","text":"a new last line"},
   {"op":"prepend","text":"a new first line"}]`

// Edit is a literal change to the Markdown of a note. Pointers distinguish
// a missing field from an explicitly empty string (for example, deletion).
type Edit struct {
	Op      string  `json:"op"`
	OldText *string `json:"old_text,omitempty"`
	NewText *string `json:"new_text,omitempty"`
	Text    *string `json:"text,omitempty"`
}

// DecodeEdits reads the array shared by the CLI and API. Reject unexpected
// fields so a misspelled edit cannot silently take on a different meaning.
func DecodeEdits(input []byte) ([]Edit, error) {
	// Checked first: the decoder replaces broken bytes.
	if !utf8.Valid(input) {
		return nil, Errorf(Invalid, "Invalid edits JSON: it is not UTF-8")
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return nil, Errorf(Invalid, "Invalid edits JSON: %s\n%s", err, EditsHint)
	}
	edits := make([]Edit, len(raw))
	for i, value := range raw {
		decoder := json.NewDecoder(bytes.NewReader(value))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&edits[i]); err != nil {
			return nil, Errorf(Invalid, "Edit %d: %s\n%s", i+1, err, EditsHint)
		}
	}
	return edits, nil
}

// Patch runs edits in order and records their final content as a single
// revision. An invalid edit leaves the note untouched.
func (n *Note) Patch(edits []Edit, now time.Time) (bool, error) {
	if len(edits) == 0 {
		return false, Errorf(Invalid, "A patch must have at least one edit.\n%s", EditsHint)
	}
	content := n.Content
	for i, edit := range edits {
		next, err := edit.apply(content)
		if err != nil {
			return false, Errorf(Invalid, "Edit %d: %s", i+1, err)
		}
		content = next
	}
	// This is already the note's Markdown, so do not strip frontmatter
	// that may legitimately be part of it.
	if content == n.Content {
		return false, nil
	}
	if !utf8.ValidString(content) {
		return false, Errorf(Invalid, "The text of the patch is not UTF-8.")
	}
	content = trimBlankLines(content)
	if strings.TrimSpace(content) == "" {
		return false, Errorf(Invalid, "The patch would leave the note empty.")
	}
	return n.editContent(content, now), nil
}

func (e Edit) apply(content string) (string, error) {
	switch e.Op {
	case "replace":
		if e.OldText == nil || *e.OldText == "" || e.NewText == nil || e.Text != nil {
			return "", fmt.Errorf("replace needs non-empty old_text and a new_text field, with no text field.\n%s", EditsHint)
		}
		old := *e.OldText
		at := strings.Index(content, old)
		if at == -1 {
			return "", fmt.Errorf("old_text was not found.")
		}
		if strings.Contains(content[at+1:], old) {
			return "", fmt.Errorf("old_text matches more than once.")
		}
		return content[:at] + *e.NewText + content[at+len(old):], nil
	case "append", "prepend":
		if e.Text == nil || *e.Text == "" || e.OldText != nil || e.NewText != nil {
			return "", fmt.Errorf("%s needs non-empty text.\n%s", e.Op, EditsHint)
		}
		if e.Op == "append" {
			return content + "\n" + *e.Text, nil
		}
		return *e.Text + "\n" + content, nil
	default:
		return "", fmt.Errorf("Unknown operation %q.\n%s", e.Op, EditsHint)
	}
}
