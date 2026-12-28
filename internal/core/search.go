package core

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/kljensen/snowball/english"
	"github.com/kljensen/snowball/russian"
)

// Found is a note that a search has found.
type Found struct {
	Note
	// Excerpt is the piece of the text, under the title, that answers the query
	// best. It is "" if only the title does, or the note itself was asked for.
	Excerpt string
	// Matched are the words of the note that answer the query, as they are
	// written there, those of the excerpt first.
	Matched []string

	rank int
}

// How well a note answers a query, the best first.
const (
	isTheNote = iota // that the query names by its id
	isLinking        // to the note or the site that the query names
	inTitle          // has all the words
	asPhrase         // has the words as they stand in the query
	asTyped          // has all the words
	loosely          // has some only in another form or as a part of other words
	isNot
)

// Search returns the notes that answer the query, the best first and otherwise
// in the order given. Archived ones come after the others, but the note that the
// query names is always the first. An empty query finds all.
func Search(notes []Note, query string) []Found {
	asked := parseQuery(query)
	var all []Found
	for _, note := range notes {
		if found := asked.match(note); found.rank != isNot {
			all = append(all, found)
		}
	}
	slices.SortStableFunc(all, func(a, b Found) int {
		return cmp.Or(cmp.Compare(a.group(), b.group()), cmp.Compare(a.rank, b.rank))
	})
	return all
}

// group is what counts before the rank: the note itself, the notes in use, the
// archived ones.
func (f Found) group() int {
	switch {
	case f.rank == isTheNote:
		return 0
	case !f.Archived():
		return 1
	}
	return 2
}

// query is what a person looks for. All its texts are folded.
type query struct {
	id      string // of a note, or ""
	address string // a part of the address of a site, or ""
	phrase  string // more than one word as they were typed, or ""
	terms   []term // a note has to have them all
}

// term is one word of a query, or what stands there between spaces.
type term struct {
	text string
	stem string // "" if it has no other forms
}

var (
	noteLink  = regexp.MustCompile(`^(?:\[.*\]\()?` + noteAddress + `(` + shortIDPattern + `)\)?$`)
	notePage  = regexp.MustCompile(`^https?://[^\s/]+/notes/(` + shortIDPattern + `)(?:[/?#]\S*)?$`)
	siteLike  = regexp.MustCompile(`^(?:(?:https?://|mailto:|www\.)\S+|[^\s/@]+(?:@[^\s/@]+)?\.\p{L}{2,}(?::\d+)?(?:[/?#]\S*)?)$`)
	wordsOnly = regexp.MustCompile(`^\p{L}{4,}$`)
)

func parseQuery(text string) query {
	text = strings.TrimSpace(text)
	if match := noteLink.FindStringSubmatch(text); match != nil {
		return query{id: match[1], terms: []term{{text: match[1]}}}
	}
	if match := notePage.FindStringSubmatch(text); match != nil {
		// Another site can have such a page as well.
		return query{id: match[1], address: plainAddress(text), terms: []term{{text: match[1]}}}
	}
	// The start of an address, such as https://www., can have nothing of a site yet.
	if address := plainAddress(text); address != "" && siteLike.MatchString(text) {
		return query{address: address, terms: []term{{text: fold(address)}}}
	}

	var asked query
	if id := strings.ToLower(text); ValidShortID(id) {
		asked.id = id
	}
	// What is pasted can have the markup of a note.
	words := strings.Fields(strings.ReplaceAll(fold(show(text).withoutAddresses()), "\x00", " "))
	if len(words) == 0 {
		words = strings.Fields(fold(text))
	}
	hasLetters := func(word string) bool { return strings.ContainsFunc(word, isLetter) }
	some := slices.ContainsFunc(words, hasLetters)
	for _, word := range words {
		if some {
			word = trimMarks(word)
		}
		if some && !hasLetters(word) || slices.ContainsFunc(asked.terms, func(t term) bool { return t.text == word }) {
			continue
		}
		asked.terms = append(asked.terms, term{word, stemOf(word)})
	}
	if len(asked.terms) > 1 {
		asked.phrase = trimMarks(strings.Join(words, " "))
	}
	return asked
}

// trimMarks drops what stands around words in a sentence or in markdown.
func trimMarks(text string) string {
	const marks = `"'*_~()[]{}<>,;:!?…|\`
	return strings.TrimLeft(strings.TrimRight(text, marks+"."), marks)
}

// isLetter reports whether r is a part of words. web/src/find.ts has the same.
func isLetter(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// stemOf returns what the forms of a folded word share, in Russian and English,
// or "" for what has no other forms.
func stemOf(word string) string {
	if !wordsOnly.MatchString(word) {
		return ""
	}
	switch first, _ := utf8.DecodeRuneInString(word); {
	case unicode.Is(unicode.Cyrillic, first):
		return russian.Stem(word, false)
	case unicode.Is(unicode.Latin, first):
		return english.Stem(word, false)
	}
	return ""
}

// span is where a word that answers a term is in a folded text.
type span struct {
	start, end int
	term       int
	kind       int // asTyped, loosely or, for a term inside of a word, isNot
}

// find returns the words of the folded text that answer the term: those that
// start with it and its other forms or, if there are none, those with it inside.
func (t term) find(text string, number int) []span {
	var spans, inside []span
	var word span
	for at := range places(text, t.text) {
		if at+len(t.text) <= word.end {
			continue // in the same word
		}
		word = span{wordStart(text, at), wordEnd(text, at+len(t.text)), number, asTyped}
		if word.start < at {
			word.kind = isNot
			inside = append(inside, word)
			continue
		}
		if word.end > at+len(t.text) {
			word.kind = loosely
		}
		spans = append(spans, word)
	}
	if t.stem != "" {
		// The forms of a word start alike, and few words have to be stemmed so.
		start := string([]rune(t.text)[:3])
		for at := range places(text, start) {
			end := wordEnd(text, at+len(start))
			word := text[at:end]
			if wordStart(text, at) == at && !strings.HasPrefix(word, t.text) && stemOf(word) == t.stem {
				spans = append(spans, span{at, end, number, loosely})
			}
		}
	}
	if len(spans) == 0 {
		return inside
	}
	return spans
}

// places yields where the part is in the text.
func places(text, part string) func(func(int) bool) {
	return func(yield func(int) bool) {
		for from := 0; ; {
			at := strings.Index(text[from:], part)
			if at < 0 || !yield(from+at) {
				return
			}
			from += at + len(part)
		}
	}
}

// wordStart returns the start of the word that goes on at a place of the text,
// or the place itself.
func wordStart(text string, at int) int {
	if next, _ := utf8.DecodeRuneInString(text[at:]); !isLetter(next) {
		return at
	}
	for {
		before, size := utf8.DecodeLastRuneInString(text[:at])
		if size == 0 || !isLetter(before) {
			return at
		}
		at -= size
	}
}

// wordEnd returns the end of the word that goes on at a place of the text, or
// the place itself.
func wordEnd(text string, at int) int {
	if before, _ := utf8.DecodeLastRuneInString(text[:at]); !isLetter(before) {
		return at
	}
	for {
		next, size := utf8.DecodeRuneInString(text[at:])
		if size == 0 || !isLetter(next) {
			return at
		}
		at += size
	}
}

// match tells how well the note answers the query, and where.
func (q query) match(note Note) Found {
	found := Found{Note: note, rank: asTyped}
	if len(q.terms) == 0 {
		return found
	}
	if q.id == note.ShortID {
		found.rank = isTheNote
		return found
	}

	shown := show(note.Content)
	title := show(note.titleLine()).text
	// A title can look otherwise alone, as the first row of a table does.
	underTitle := 0
	if strings.HasPrefix(shown.text, title) {
		underTitle = len(title)
	}
	for _, link := range shown.links {
		if !q.leadsTo(link.address) {
			continue
		}
		found.rank = isLinking
		// A link can have no words, as one of an image.
		words := strings.ReplaceAll(shown.text[link.start:link.end], lineBreak, " ")
		if words = strings.TrimSpace(words); words != "" {
			found.Matched = []string{words}
			if link.start >= underTitle {
				found.Excerpt = excerpt(shown.text, link.start, link.end)
				break
			}
		}
	}
	if found.rank == isLinking {
		return found
	}

	text, origin := foldWithPlaces(shown.withoutAddresses())
	// The words of a phrase can be on two lines of a paragraph.
	text = strings.ReplaceAll(text, lineBreak, " ")
	var spans []span
	for i, term := range q.terms {
		words := term.find(text, i)
		if len(words) == 0 {
			return Found{rank: isNot}
		}
		if !slices.ContainsFunc(words, func(word span) bool { return word.kind == asTyped }) {
			found.rank = loosely
		}
		spans = append(spans, words...)
	}
	slices.SortFunc(spans, func(a, b span) int { return cmp.Compare(a.start, b.start) })

	underTitle = len(fold(shown.text[:underTitle]))
	phraseAt := -1
	if q.phrase != "" {
		for at := range places(text, q.phrase) {
			if wordStart(text, at) < at {
				continue
			}
			found.rank, phraseAt = asPhrase, at
			if at >= underTitle {
				break
			}
		}
	}
	if q.inTitle(fold(title)) {
		found.rank = inTitle
	}

	best := q.passage(text, spans, underTitle, phraseAt)
	if len(best) > 0 {
		found.Excerpt = excerpt(shown.text, origin[best[0].start], origin[best[len(best)-1].end])
	}
	// Enough to mark what is on screen, also for one letter.
	const most = 30
	for _, word := range slices.Concat(best, spans) {
		written := shown.text[origin[word.start]:origin[word.end]]
		if len(found.Matched) < most && !slices.Contains(found.Matched, written) {
			found.Matched = append(found.Matched, written)
		}
	}
	return found
}

// leadsTo reports whether an address is that of the note or site in the query.
func (q query) leadsTo(address string) bool {
	if q.id != "" && address == noteAddress+q.id {
		return true
	}
	if q.address == "" {
		return false
	}
	for address = plainAddress(address); !strings.HasPrefix(address, q.address); {
		// Without a subdomain, or the name of a mail address, it is the same site.
		end := strings.IndexAny(address, ".@/")
		if end < 0 || address[end] == '/' {
			return false
		}
		address = address[end+1:]
	}
	return true
}

// inTitle reports whether the title has all the terms, not inside of words.
func (q query) inTitle(title string) bool {
	return !slices.ContainsFunc(q.terms, func(t term) bool {
		words := t.find(title, 0)
		return len(words) == 0 || words[0].kind == isNot
	})
}

// passage returns the words, close to each other and in one block under the
// title, that answer the query best: the phrase or the most terms, first as they
// were typed. The spans are in the order of the text.
func (q query) passage(text string, spans []span, underTitle, phraseAt int) []span {
	if phraseAt >= underTitle {
		end := phraseAt + len(q.phrase)
		return slices.DeleteFunc(slices.Clone(spans), func(word span) bool { return word.start < phraseAt || word.start >= end })
	}

	const near = 140 // bytes, less than two lines on a phone
	var best []span
	bestScore := 0
	for i, first := range spans {
		if first.start < underTitle {
			continue
		}
		score, worth := 0, map[int]int{}
		for j, word := range spans[i:] {
			// The first word can be longer than that.
			if j > 0 && word.end-first.start > near || strings.Contains(text[first.start:word.start], "\n") {
				break
			}
			points := 2
			if word.kind == asTyped {
				points = 3
			}
			if points > worth[word.term] {
				score += points - worth[word.term]
				worth[word.term] = points
			}
			// A word that adds nothing is no reason to go on.
			if score > bestScore {
				best, bestScore = spans[i:i+j+1], score
			}
		}
	}
	return best
}

// excerpt returns the piece of a line of the text around a place, cut between
// words. If the place goes over some lines of a paragraph, they are as one.
func excerpt(text string, start, end int) string {
	const before, length = 24, 160 // characters
	lineStart := strings.LastIndexAny(text[:start], "\n"+lineBreak) + 1
	line := text[lineStart:]
	if lineEnd := strings.IndexByte(line, '\n'); lineEnd >= 0 {
		line = line[:lineEnd]
	}
	start, end = start-lineStart, min(end-lineStart, len(line))
	if lineEnd := strings.Index(line[end:], lineBreak); lineEnd >= 0 {
		line = line[:end+lineEnd]
	}
	line = strings.ReplaceAll(line, lineBreak, " ")

	from := start
	for range before {
		_, size := utf8.DecodeLastRuneInString(line[:from])
		from -= size
	}
	if from > 0 {
		if space := strings.IndexByte(line[from:start], ' '); space >= 0 {
			from += space + 1
		} else {
			from = start
		}
	}
	to := from
	for i := 0; i < length || to < end; i++ {
		_, size := utf8.DecodeRuneInString(line[to:])
		if size == 0 {
			break
		}
		to += size
	}
	if to < len(line) {
		if space := strings.LastIndexByte(line[end:to], ' '); space >= 0 {
			to = end + space
		}
	}

	piece := strings.TrimSpace(line[from:to])
	if from > 0 {
		piece = "…" + piece
	}
	if to < len(line) {
		piece += "…"
	}
	return piece
}
