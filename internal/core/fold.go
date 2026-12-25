package core

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

// plainLetters has, before each colon, a letter without a mark and, after it,
// the same letter with one. Letters that a language counts as others, such as
// the Russian й, are left out.
const plainLetters = `
a:àáâãäåāăąǎǟǡǻȁȃȧḁạảấầẩẫậắằẳẵặ b:ḃḅḇ c:çćĉċčḉ d:ďḋḍḏḑḓđ
e:èéêëēĕėęěȅȇȩḕḗḙḛḝẹẻẽếềểễệ f:ḟ g:ĝğġģǧǵḡ h:ĥȟḣḥḧḩḫẖ
i:ìíîïĩīĭįǐȉȋḭḯỉịı j:ĵǰ k:ķǩḱḳḵ l:ĺļľḷḹḻḽł m:ḿṁṃ n:ñńņňǹṅṇṉṋ
o:òóôõöōŏőơǒǫǭȍȏȫȭȯȱṍṏṑṓọỏốồổỗộớờởỡợøǿ p:ṕṗ r:ŕŗřȑȓṙṛṝṟ
s:śŝşšșṡṣṥṧṩſ t:ţťțṫṭṯṱẗ u:ùúûüũūŭůűųưǔǖǘǚǜȕȗṳṵṷṹṻụủứừửữự v:ṽṿ
w:ŵẁẃẅẇẉẘ x:ẋẍ y:ýÿŷȳẏẙỳỵỷỹ z:źżžẑẓẕ
α:ά β:ϐ ε:έϵ η:ή θ:ϑ ι:ίϊΐ κ:ϰ μ:µ ο:ό π:ϖ ρ:ϱ σ:ς υ:ύϋΰ φ:ϕ ω:ώ е:ёѐ и:ѝ
':’‘‛ʼ′` + "`" + ` ":“”„‟″«» -:‐‑‒–—―−`

var plain = func() map[rune]rune {
	letters := map[rune]rune{}
	for _, group := range strings.Fields(plainLetters) {
		to, size := utf8.DecodeRuneInString(group)
		for _, from := range group[size+1:] {
			letters[from] = to
		}
	}
	return letters
}()

// fold returns the text in the form in which texts are compared: without the
// case of letters and the marks on them, and with one kind of quotes, dashes
// and spaces. The breve of a й that is written as two characters stays a part
// of it.
func fold(text string) string {
	folded, _ := foldWithPlaces(text)
	return folded
}

// foldWithPlaces also returns, for each byte of the folded text and for its
// end, where it is in the text.
func foldWithPlaces(text string) (string, []int) {
	folded := make([]byte, 0, len(text))
	places := make([]int, 0, len(text)+1)
	for at, r := range text {
		if r == '\u0306' && bytes.HasSuffix(folded, []byte("и")) {
			folded, r = folded[:len(folded)-len("и")], 'й'
			at, places = places[len(folded)], places[:len(folded)]
		}
		if '\u0300' <= r && r <= '\u036f' {
			continue
		}
		r = unicode.ToLower(r)
		if to, ok := plain[r]; ok {
			r = to
		} else if r != '\n' && unicode.IsSpace(r) {
			r = ' '
		}
		folded = utf8.AppendRune(folded, r)
		for len(places) < len(folded) {
			places = append(places, at)
		}
	}
	return string(folded), append(places, len(text))
}
