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
// one added all that the other did. Where both changed the same line, that of
// content stays with overwrite. Without it Merge returns an Error of kind
// Conflict, and the note stays as it was. It reports whether that makes a new
// revision.
func (n *Note) Merge(base, content string, overwrite bool, now time.Time) (changed bool, err error) {
	// As the note was cleaned when it was saved, so that the lines around the
	// text are not taken for a change.
	if base, err = cleanContent(base); err != nil {
		return false, err
	}
	if content, err = cleanContent(content); err != nil {
		return false, err
	}
	merged, ok := mergeLines(base, n.Content, content, overwrite)
	if !ok {
		return false, Errorf(Conflict, "the note was changed meanwhile, in the same place as the edit")
	}
	return n.Edit(merged, now)
}

// Rebase makes the revision that an edit of the text base to content makes of the
// note as it is by now, which others have changed meanwhile. It is Merge with
// overwrite, for texts that are kept already, and so are not cleaned again. It
// reports whether that makes a new revision.
func (n *Note) Rebase(base, content string, now time.Time) bool {
	merged, _ := mergeLines(base, n.Content, content, true)
	// Each can have taken out what the other left.
	return trimBlankLines(merged) != "" && n.editContent(merged, now)
}

// toDo matches a line with a box: what is before the mark, the mark and the rest.
var toDo = regexp.MustCompile(`^([\s>]*(?:[-*+]|\d+[.)])\s+\[)([ xX])(\]\s.*)$`)

// withMark returns the line with the mark in its box, or as it is if it has none.
func withMark(line, mark string) string { return toDo.ReplaceAllString(line, "${1}"+mark+"${3}") }

// unticked returns the line with its box empty, to tell whether two lines
// differ in more than that.
func unticked(line string) string { return withMark(line, " ") }

// listStart matches what a line of a list has before its words.
var listStart = regexp.MustCompile(`^[\s>]*(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s+)?`)

func wordsOf(line string) string { return listStart.ReplaceAllString(line, "") }

// hunk says that an edit puts lines in the place of base[from:to]. That is one
// line, which is changed or taken out, or none, where lines are added.
type hunk struct {
	from, to int
	lines    []string
}

// meets reports whether both change the same line, or add at the same place.
func (h hunk) meets(other hunk) bool {
	return h.from == other.from && h.to == other.to
}

// mergeLines returns base with the changes that first and second make to it. Where
// they clash second stays with overwrite, all of it if the texts are too long to
// compare, and without it mergeLines returns false.
func mergeLines(base, first, second string, overwrite bool) (string, bool) {
	switch {
	case first == second, second == base:
		return first, true
	case first == base:
		return second, true
	}
	lines := strings.Split(base, "\n")
	ours, ok := diffLines(lines, strings.Split(first, "\n"))
	if !ok {
		return second, overwrite
	}
	theirs, ok := diffLines(lines, strings.Split(second, "\n"))
	if !ok {
		return second, overwrite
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
			if !ok && !overwrite {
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

// join returns the one change that two at the same place come to, or b and false
// if they clash.
func join(base []string, a, b hunk) (hunk, bool) {
	if slices.Equal(a.lines, b.lines) {
		return a, true
	}
	if a.from == a.to {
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
	if len(a.lines) == 0 || len(b.lines) == 0 {
		return b, false
	}
	onlyTicks := func(h hunk) bool { return unticked(h.lines[0]) == unticked(base[h.from]) }
	tick, text := b, a
	if !onlyTicks(tick) {
		tick, text = a, b
	}
	mark := toDo.FindStringSubmatch(tick.lines[0])
	// Another to-do in its place was not done.
	if !onlyTicks(tick) || mark == nil || !toDo.MatchString(text.lines[0]) || likeness(wordsOf(base[a.from]), wordsOf(text.lines[0])) == 0 {
		return b, false
	}
	text.lines = []string{withMark(text.lines[0], mark[2])}
	return text, true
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

func each(lines []string, of func(string) string) []string {
	result := make([]string, len(lines))
	for i, line := range lines {
		result[i] = of(line)
	}
	return result
}

// maxCells limits a table that compares each line of one text with each of
// another, and maxSteps what is compared without one table for all.
const (
	maxCells = 4_000_000
	maxSteps = 100_000_000
)

// diffLines returns the changes that make other of base, in order, or false if
// the texts are too long to compare. Each line that is changed or taken out is a
// change of its own, so that as little as can be meets the changes of somebody
// else.
func diffLines(base, other []string) ([]hunk, bool) {
	// Once for each line, as the table compares each with each.
	was, is := each(base, unticked), each(other, unticked)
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
	if (endBase-start)*(endOther-start) > maxSteps {
		return nil, false
	}

	var hunks []hunk
	// replace puts other[fromOther:toOther] in the place of base[from:to].
	replace := func(from, to, fromOther, toOther int) {
		// What is between two pairs is only in one of the texts.
		upTo := func(i, j int) {
			if fromOther < j {
				hunks = append(hunks, hunk{from, from, other[fromOther:j]})
			}
			for ; from < i; from++ {
				hunks = append(hunks, hunk{from, from + 1, nil})
			}
		}
		firstBase, firstOther := from, fromOther
		for _, pair := range pairLines(was[from:to], is[fromOther:toOther]) {
			i, j := firstBase+pair[0], firstOther+pair[1]
			upTo(i, j)
			if base[i] != other[j] {
				hunks = append(hunks, hunk{i, i + 1, other[j : j+1]})
			}
			from, fromOther = i+1, j+1
		}
		upTo(to, toOther)
	}
	// Before what differs, in it and after it. In it, what is between two lines
	// that both have is replaced.
	replace(0, start, 0, start)
	i, j := 0, 0
	for _, pair := range commonLines(numbered(was[start:endBase], is[start:endOther])) {
		replace(start+i, start+pair[0], start+j, start+pair[1])
		i, j = pair[0]+1, pair[1]+1
		replace(start+i-1, start+i, start+j-1, start+j)
	}
	replace(start+i, endBase, start+j, endOther)
	replace(endBase, len(base), endOther, len(other))
	return hunks, true
}

// numbered gives each line a number, the same for the same line, which takes less
// time to compare.
func numbered(base, other []string) (was, is []int) {
	numbers := map[string]int{}
	of := func(lines []string) []int {
		all := make([]int, len(lines))
		for i, line := range lines {
			if _, found := numbers[line]; !found {
				numbers[line] = len(numbers)
			}
			all[i] = numbers[line]
		}
		return all
	}
	return of(base), of(other)
}

// commonLines tells where the lines are that two texts have in common, in order:
// as many as can be.
func commonLines(base, other []int) [][2]int {
	if len(base) > 1 && (len(base)+1)*(len(other)+1) > maxCells {
		// In two parts, which need no table to find where to divide the other text:
		// where the halves of base have most in common with what is before and after.
		middle, at, most := len(base)/2, 0, -1
		before := countCommon(base[:middle], other)
		after := countCommon(reversed(base[middle:]), reversed(other))
		for j := range before {
			if both := before[j] + after[len(other)-j]; both > most {
				at, most = j, both
			}
		}
		pairs := commonLines(base[:middle], other[:at])
		for _, pair := range commonLines(base[middle:], other[at:]) {
			pairs = append(pairs, [2]int{middle + pair[0], at + pair[1]})
		}
		return pairs
	}

	// common[i][j] is how many lines base[i:] and other[j:] have in common.
	common := make([][]int32, len(base)+1)
	for i := range common {
		common[i] = make([]int32, len(other)+1)
	}
	for i := len(base) - 1; i >= 0; i-- {
		for j := len(other) - 1; j >= 0; j-- {
			if base[i] == other[j] {
				common[i][j] = common[i+1][j+1] + 1
			} else {
				common[i][j] = max(common[i+1][j], common[i][j+1])
			}
		}
	}
	var pairs [][2]int
	for i, j := 0, 0; i < len(base) && j < len(other); {
		switch {
		case base[i] == other[j]:
			pairs = append(pairs, [2]int{i, j})
			i, j = i+1, j+1
		case common[i+1][j] >= common[i][j+1]:
			i++
		default:
			j++
		}
	}
	return pairs
}

// countCommon returns how many lines base and other[:j] have in common, in order,
// for each j.
func countCommon(base, other []int) []int {
	counts, next := make([]int, len(other)+1), make([]int, len(other)+1)
	for _, line := range base {
		for j, with := range other {
			if line == with {
				next[j+1] = counts[j] + 1
			} else {
				next[j+1] = max(counts[j+1], next[j])
			}
		}
		counts, next = next, counts
	}
	return counts
}

func reversed(lines []int) []int {
	lines = slices.Clone(lines)
	slices.Reverse(lines)
	return lines
}

// pairLines tells which line of other each line of base has become, in order. In
// as many lines each has become the one in its place. Otherwise the pairs are as
// alike as can be, and a line that is like none has no pair.
func pairLines(base, other []string) [][2]int {
	var pairs [][2]int
	if len(base) == len(other) {
		for i := range base {
			pairs = append(pairs, [2]int{i, i})
		}
		return pairs
	}
	if (len(base)+1)*(len(other)+1) > maxCells {
		return nil
	}

	was, is := each(base, wordsOf), each(other, wordsOf)
	// best[i][j] is how alike the pairs of base[i:] and other[j:] can be.
	best := make([][]int32, len(base)+1)
	for i := range best {
		best[i] = make([]int32, len(other)+1)
	}
	for i := len(base) - 1; i >= 0; i-- {
		for j := len(other) - 1; j >= 0; j-- {
			best[i][j] = max(best[i+1][j], best[i][j+1], best[i+1][j+1]+likeness(was[i], is[j]))
		}
	}
	for i, j := 0, 0; i < len(base) && j < len(other); {
		switch best[i][j] {
		case best[i+1][j]:
			i++
		case best[i][j+1]:
			j++
		default:
			pairs = append(pairs, [2]int{i, j})
			i, j = i+1, j+1
		}
	}
	return pairs
}

// likeness is how many bytes two lines have in common at their ends, or 0 if
// that is less than half of the shorter one: then they are different lines.
func likeness(a, b string) int32 {
	shorter := min(len(a), len(b))
	start := 0
	for start < shorter && a[start] == b[start] {
		start++
	}
	end := 0
	for end < shorter-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	if 2*(start+end) < shorter {
		return 0
	}
	return int32(start + end)
}
