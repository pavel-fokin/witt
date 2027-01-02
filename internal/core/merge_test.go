package core

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestMerge(t *testing.T) {
	const list = "Shopping\n\n- [ ] milk\n- [ ] bread\n- [ ] eggs"
	for name, c := range map[string]struct{ base, saved, mine, want string }{
		"ticks of different to-dos": {list,
			"Shopping\n\n- [x] milk\n- [ ] bread\n- [ ] eggs", "Shopping\n\n- [ ] milk\n- [x] bread\n- [ ] eggs",
			"Shopping\n\n- [x] milk\n- [x] bread\n- [ ] eggs"},
		"ticks that overlap": {list,
			"Shopping\n\n- [x] milk\n- [x] bread\n- [ ] eggs", "Shopping\n\n- [ ] milk\n- [x] bread\n- [x] eggs",
			"Shopping\n\n- [x] milk\n- [x] bread\n- [x] eggs"},
		"both add at the end": {list, list + "\n- [ ] cheese", list + "\n- [ ] tea\n- [ ] salt",
			list + "\n- [ ] cheese\n- [ ] tea\n- [ ] salt"},
		"both add the same": {list, list + "\n- [ ] tea", list + "\n- [ ] tea", list + "\n- [ ] tea"},
		"one adds what the other did, and more": {list, list + "\n- [ ] salt\n- [ ] tea\n- [ ] jam", list + "\n- [ ] tea",
			list + "\n- [ ] salt\n- [ ] tea\n- [ ] jam"},
		"and the other way round for what is added": {list, list + "\n- [ ] tea", list + "\n- [ ] tea\n- [ ] jam",
			list + "\n- [ ] tea\n- [ ] jam"},
		"one ticks the last and adds, the other ticks it too": {list,
			"Shopping\n\n- [ ] milk\n- [ ] bread\n- [x] eggs\n- [ ] tea", "Shopping\n\n- [ ] milk\n- [ ] bread\n- [x] eggs",
			"Shopping\n\n- [ ] milk\n- [ ] bread\n- [x] eggs\n- [ ] tea"},
		"one ticks and the other writes the to-do anew": {list,
			"Shopping\n\n- [ ] milk, two\n- [ ] bread\n- [ ] eggs", "Shopping\n\n- [x] milk\n- [ ] bread\n- [ ] eggs",
			"Shopping\n\n- [x] milk, two\n- [ ] bread\n- [ ] eggs"},
		"and the other way round": {list,
			"Shopping\n\n- [x] milk\n- [ ] bread\n- [ ] eggs", "Shopping\n\n- [ ] milk, two\n- [ ] bread\n- [ ] eggs",
			"Shopping\n\n- [x] milk, two\n- [ ] bread\n- [ ] eggs"},
		"a to-do added above the one that is ticked": {list,
			"Shopping\n\n- [ ] tea\n- [ ] milk\n- [ ] bread\n- [ ] eggs", "Shopping\n\n- [x] milk\n- [ ] bread\n- [ ] eggs",
			"Shopping\n\n- [ ] tea\n- [x] milk\n- [ ] bread\n- [ ] eggs"},
		"one of two alike is ticked":                         {"- [ ] egg\n- [ ] egg", "- [ ] egg\n- [x] egg", "- [x] egg\n- [ ] egg", "- [x] egg\n- [x] egg"},
		"different paragraphs":                               {"one\n\ntwo\n\nthree", "ONE\n\ntwo\n\nthree", "one\n\ntwo\n\nTHREE", "ONE\n\ntwo\n\nTHREE"},
		"lines side by side":                                 {"one\ntwo", "ONE\ntwo", "one\nTWO", "ONE\nTWO"},
		"one takes a line out and the other changes another": {"one\ntwo\nthree", "one\nthree", "one\ntwo\nTHREE", "one\nTHREE"},
		"blank lines around are no change":                   {"one\ntwo", "ONE\ntwo", "\none\nTWO\n\n", "ONE\nTWO"},
		"nothing was saved meanwhile":                        {"one", "one", "two", "two"},
		"nothing is changed":                                 {"one", "two", "one", "two"},
		"the same line":                                      {"price 100", "price 90", "price 95", ""},
		"a line that is gone":                                {"one\ntwo", "one", "one\nTWO", ""},
		"a to-do that is gone":                               {list, "Shopping\n\n- [ ] bread\n- [ ] eggs", "Shopping\n\n- [x] milk\n- [ ] bread\n- [ ] eggs", ""},
		"a tick of a to-do with another in its place":        {"- [ ] milk", "- [ ] tea", "- [x] milk", ""},
		"a tick of a to-do with others in its place":         {"- [ ] milk\n- [ ] bread", "- [ ] call Ivan", "- [x] milk\n- [ ] bread", ""},
		"a tick of a line that is no to-do any more":         {"- [ ] milk", "milk is at home", "- [x] milk", ""},
	} {
		t.Run(name, func(t *testing.T) {
			now := time.Now()
			note, err := NewNote(uuid.New(), c.saved, now)
			if err != nil {
				t.Fatal(err)
			}
			changed, err := note.Merge(c.base, c.mine, false, now)
			if c.want == "" {
				if e, ok := errors.AsType[Error](err); !ok || e.Kind != Conflict {
					t.Errorf("error = %v, want a conflict", err)
				}
				if note.Content != c.saved || note.Revision != 1 {
					t.Errorf("the note is now %q at revision %d", note.Content, note.Revision)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if note.Content != c.want || changed != (c.want != c.saved) {
				t.Errorf("merged = %q, changed %v, want %q", note.Content, changed, c.want)
			}
		})
	}
}

func TestTheLastEditOfALineStays(t *testing.T) {
	const flat = "Flat\n\nprice 100"
	for name, c := range map[string]struct{ base, saved, mine, want string }{
		"the same line":                         {flat, "Flat\n\nprice 90", "Flat\n\nprice 95", "Flat\n\nprice 95"},
		"and a line added after it":             {flat, "Flat\n\nprice 90\ncall Ivan", "Flat\n\nprice 95", "Flat\n\nprice 95\ncall Ivan"},
		"and a line added before it":            {flat, "Flat\n\ncall Ivan\nprice 90", "Flat\n\nprice 95", "Flat\n\ncall Ivan\nprice 95"},
		"and both add a line":                   {flat, "Flat\n\nprice 90\ncall Ivan", "Flat\n\nprice 95\nSaturday", "Flat\n\nprice 95\ncall Ivan\nSaturday"},
		"one of the lines that are gone":        {"one\ntwo\nthree\nfour", "four", "one\nTWO\nthree\nfour", "TWO\nfour"},
		"a line that the last one takes out":    {"one\ntwo\nthree", "ONE\nTWO\nthree", "one\nthree", "ONE\nthree"},
		"all that the last one takes out":       {"one\ntwo\nthree\nfour", "one\ntwo\nthree\nFOUR", "one", "one"},
		"a new line in the place of those gone": {"one\ntwo", "zzz", "ONE\ntwo", "zzz\nONE"},
		"a save repeated after a change of it":  {"T\n\nplan", "T\n\nfirst\nsecond plan", "T\n\nfirst\nsecond", "T\n\nfirst\nsecond"},
		"a tick of it and another text for it":  {"- [ ] milk", "- [x] milk", "- [ ] oat milk", "- [x] oat milk"},
	} {
		t.Run(name, func(t *testing.T) {
			if got, ok := mergeLines(c.base, c.saved, c.mine, true); !ok || got != c.want {
				t.Errorf("merged = %q, %v, want %q", got, ok, c.want)
			}
		})
	}
}

// Whatever two edits are, each alone gives its own text, and a diff makes one
// text of the other.
func TestMergeOfRandomTexts(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	words := []string{"a", "b", "- [ ] c", "- [x] c", "", "d"}
	text := func() []string {
		lines := make([]string, 1+random.IntN(8))
		for i := range lines {
			lines[i] = words[random.IntN(len(words))]
		}
		return lines
	}
	for range 20_000 {
		base, other := text(), text()
		hunks, ok := diffLines(base, other)
		if !ok {
			t.Fatal("too long")
		}
		var made []string
		at := 0
		for _, h := range hunks {
			if h.from < at || h.to < h.from {
				t.Fatalf("hunks of %q to %q are out of order: %v", base, other, hunks)
			}
			made = append(append(made, base[at:h.from]...), h.lines...)
			at = h.to
		}
		if made = append(made, base[at:]...); !slices.Equal(made, other) {
			t.Fatalf("diff of %q to %q makes %q: %v", base, other, made, hunks)
		}
		was, is := strings.Join(base, "\n"), strings.Join(other, "\n")
		for _, pair := range [][2]string{{was, is}, {is, was}, {is, is}} {
			if got, ok := mergeLines(was, pair[0], pair[1], false); !ok || got != is {
				t.Fatalf("merge of %q and %q from %q = %q, %v", pair[0], pair[1], was, got, ok)
			}
		}
	}
}

func TestMergeOfTextsTooLongToCompareIsAConflict(t *testing.T) {
	long := func(word string) string {
		lines := make([]string, 11_000)
		for i := range lines {
			lines[i] = fmt.Sprint(word, i)
		}
		return strings.Join(lines, "\n")
	}
	if _, ok := mergeLines(long("a"), long("b"), long("c"), false); ok {
		t.Error("merged")
	}
	if got, ok := mergeLines(long("a"), long("b"), long("c"), true); !ok || got != long("c") {
		t.Error("the last one does not stay")
	}
	// A long text with a few changes is not too long.
	text := long("a")
	first, second := strings.Replace(text, "a1\n", "one\n", 1), strings.Replace(text, "a10998\n", "two\n", 1)
	got, ok := mergeLines(text, first, second, false)
	if want := strings.Replace(first, "a10998\n", "two\n", 1); !ok || got != want {
		t.Error("a long text with two changes does not merge")
	}
	// Nor is one that is changed at both ends, whatever lines it has.
	for name, line := range map[string]func(i int) string{
		"different": func(i int) string { return fmt.Sprint("a", i) },
		"few":       func(i int) string { return fmt.Sprint("a", i%3) },
		"the same":  func(int) string { return "a" },
	} {
		lines := make([]string, 3000)
		for i := range lines {
			lines[i] = line(i)
		}
		with := func(changes map[int]string) string {
			changed := slices.Clone(lines)
			for i, text := range changes {
				changed[i] = text
			}
			return strings.Join(changed, "\n")
		}
		got, ok := mergeLines(with(nil), with(map[int]string{0: "one\nmore", 2999: "two"}), with(map[int]string{1000: "mine", 2000: "here"}), false)
		want := with(map[int]string{0: "one\nmore", 1000: "mine", 2000: "here", 2999: "two"})
		// Which of the same lines one has changed cannot be told.
		if name == "the same" {
			sorted := func(text string) string { return strings.Join(slices.Sorted(strings.SplitSeq(text, "\n")), "\n") }
			got, want = sorted(got), sorted(want)
		}
		if !ok || got != want {
			t.Errorf("%s lines do not merge", name)
		}
	}
}

// In parts, as many lines are found as at once.
func TestCommonLinesOfLongTexts(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	for range 5 {
		text := func() []int {
			lines := make([]int, 2500+random.IntN(500))
			for i := range lines {
				lines[i] = random.IntN(50)
			}
			return lines
		}
		base, other := text(), text()
		pairs := commonLines(base, other)
		for n, pair := range pairs {
			if base[pair[0]] != other[pair[1]] || n > 0 && (pair[0] <= pairs[n-1][0] || pair[1] <= pairs[n-1][1]) {
				t.Fatalf("pair %d = %v after %v", n, pair, pairs[max(n-1, 0)])
			}
		}
		if want := countCommon(base, other)[len(other)]; len(pairs) != want {
			t.Errorf("%d lines in common, want %d", len(pairs), want)
		}
	}
}
