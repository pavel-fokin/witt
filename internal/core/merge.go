package core

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

// Merge makes of the note what two edits that started from the same text come
// to: the one that is in the note by now, and the one that gives content. Base
// is the text that they started from. Edits of different lines are both kept,
// and lines that both add at the same place come one after the other, or once if
// one added all that the other did. If both
// changed the same line, it returns an Error of kind Conflict and the note
// stays as it was. It reports whether that makes a new revision.
func (n *Note) Merge(base, content string, now time.Time) (changed bool, err error) {
	// As the note was cleaned when it was saved, so that the lines around the
	// text are not taken for a change.
	if base, err = cleanContent(base); err != nil {
		return false, err
	}
	if content, err = cleanContent(content); err != nil {
		return false, err
	}
	merged, ok := mergeLines(base, n.Content, content)
	if !ok {
		return false, Errorf(Conflict, "the note was changed meanwhile, in the same place as the edit")
	}
	return n.Edit(merged, now)
}

// toDo matches a line with a box: what is before the mark, the mark and the rest.
var toDo = regexp.MustCompile(`^([\s>]*(?:[-*+]|\d+[.)])\s+\[)([ xX])(\]\s.*)$`)

// withMark returns the line with the mark in its box, or as it is if it has none.
func withMark(line, mark string) string { return toDo.ReplaceAllString(line, "${1}"+mark+"${3}") }

// unticked returns the line with its box empty, to tell whether two lines
// differ in more than that.
func unticked(line string) string { return withMark(line, " ") }

// hunk says that an edit puts lines in the place of base[from:to]. The two are
// the same number where it only adds.
type hunk struct {
	from, to int
	lines    []string
}

func (h hunk) equal(other hunk) bool {
	return h.from == other.from && h.to == other.to && slices.Equal(h.lines, other.lines)
}

// meets reports whether both change the same line, or add at the same place.
func (h hunk) meets(other hunk) bool {
	if h.from == h.to && other.from == other.to {
		return h.from == other.from
	}
	return h.from < other.to && other.from < h.to
}

// mergeLines returns base with the changes that first and second make to it, or
// false if they clash.
func mergeLines(base, first, second string) (string, bool) {
	switch {
	case first == second, second == base:
		return first, true
	case first == base:
		return second, true
	}
	lines := strings.Split(base, "\n")
	ours, ok := diffLines(lines, strings.Split(first, "\n"))
	if !ok {
		return "", false
	}
	theirs, ok := diffLines(lines, strings.Split(second, "\n"))
	if !ok {
		return "", false
	}

	var merged []string
	at := 0 // the lines of base before it are done
	apply := func(h hunk) {
		merged = append(append(merged, lines[at:h.from]...), h.lines...)
		at = h.to
	}
	for len(ours) > 0 && len(theirs) > 0 {
		a, b := ours[0], theirs[0]
		switch {
		case a.meets(b):
			both, ok := join(lines, a, b)
			if !ok {
				return "", false
			}
			apply(both)
			ours, theirs = ours[1:], theirs[1:]
		// What is added before a line comes before the change of that line.
		case a.from < b.from, a.from == b.from && a.to < b.to:
			apply(a)
			ours = ours[1:]
		default:
			apply(b)
			theirs = theirs[1:]
		}
	}
	for _, h := range append(ours, theirs...) {
		apply(h)
	}
	return strings.Join(append(merged, lines[at:]...), "\n"), true
}

// join returns the one change that two at the same place come to.
func join(base []string, a, b hunk) (hunk, bool) {
	if a.equal(b) {
		return a, true
	}
	if a.from == a.to && b.from == b.to {
		// What is there already is not added again, as when a save is repeated.
		if hasRun(a.lines, b.lines) {
			return a, true
		}
		if hasRun(b.lines, a.lines) {
			return b, true
		}
		a.lines = slices.Concat(a.lines, b.lines)
		return a, true
	}
	// One ticks the to-do, and the other writes it anew.
	if a.from != b.from || a.to != a.from+1 || b.to != b.from+1 || len(a.lines) != 1 || len(b.lines) != 1 {
		return hunk{}, false
	}
	onlyTicks := func(h hunk) bool { return unticked(h.lines[0]) == unticked(base[h.from]) }
	if !onlyTicks(b) {
		a, b = b, a
	}
	mark := toDo.FindStringSubmatch(b.lines[0])
	if !onlyTicks(b) || mark == nil || !toDo.MatchString(a.lines[0]) {
		return hunk{}, false
	}
	a.lines = []string{withMark(a.lines[0], mark[2])}
	return a, true
}

// hasRun reports whether the lines have those of run, one after the other.
func hasRun(lines, run []string) bool {
	for i := range len(lines) - len(run) + 1 {
		if slices.Equal(lines[i:i+len(run)], run) {
			return true
		}
	}
	return false
}

func eachUnticked(lines []string) []string {
	result := make([]string, len(lines))
	for i, line := range lines {
		result[i] = unticked(line)
	}
	return result
}

// maxCells limits the table that diffLines makes. Two texts of 2000 lines that
// have nothing in common fit in it.
const maxCells = 4_000_000

// diffLines returns the changes that make other of base, in order, or false if
// the texts are too long to compare. A line changed in place is a change of its
// own, and so is a ticked one among others, so that as little as can be meets
// the changes of somebody else.
func diffLines(base, other []string) ([]hunk, bool) {
	// Once for each line, as the table compares each with each.
	was, is := eachUnticked(base), eachUnticked(other)
	same := func(i, j int) bool { return was[i] == is[j] }
	start := 0
	for start < len(base) && start < len(other) && same(start, start) {
		start++
	}
	endBase, endOther := len(base), len(other)
	for endBase > start && endOther > start && same(endBase-1, endOther-1) {
		endBase--
		endOther--
	}

	// common[i][j] is how many lines base[start+i:endBase] and
	// other[start+j:endOther] have in common, in order.
	rows, columns := endBase-start, endOther-start
	if (rows+1)*(columns+1) > maxCells {
		return nil, false
	}
	common := make([][]int32, rows+1)
	for i := range common {
		common[i] = make([]int32, columns+1)
	}
	for i := rows - 1; i >= 0; i-- {
		for j := columns - 1; j >= 0; j-- {
			if same(start+i, start+j) {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}

	var hunks []hunk
	// replace puts other[fromOther:toOther] in the place of base[from:to].
	replace := func(from, to, fromOther, toOther int) {
		if to-from != toOther-fromOther {
			hunks = append(hunks, hunk{from, to, other[fromOther:toOther]})
			return
		}
		for i := range to - from {
			if base[from+i] != other[fromOther+i] {
				hunks = append(hunks, hunk{from + i, from + i + 1, other[fromOther+i : fromOther+i+1]})
			}
		}
	}
	// Before the table, in it and after it. In it, what has no match since i and
	// j is replaced once the next match, or the end, is there.
	replace(0, start, 0, start)
	i, j := 0, 0
	for row, column := 0, 0; row < rows && column < columns; {
		switch {
		case same(start+row, start+column):
			replace(start+i, start+row, start+j, start+column)
			replace(start+row, start+row+1, start+column, start+column+1)
			row, column = row+1, column+1
			i, j = row, column
		case common[row+1][column] >= common[row][column+1]:
			row++
		default:
			column++
		}
	}
	replace(start+i, endBase, start+j, endOther)
	replace(endBase, len(base), endOther, len(other))
	return hunks, true
}
