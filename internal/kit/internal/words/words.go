// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package words finds text by what a person types. Every search of the kit uses it,
// so a list, the search box and a command agree on what matches.
//
// A typed word matches the beginning of a word, in the singular or the plural, so
// "pie" does not find "copies" and "incidents" finds "incident". A word with a digit
// matches anywhere, because people know a number by its end. Small words such as "my"
// and "of" are left out unless nothing else was typed.
package words

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Query is what a person typed, ready to compare. The zero Query matches everything.
type Query struct {
	whole string
	words []word
}

type word struct {
	forms    []string // as typed, then in the singular or plural
	anywhere bool
}

// Text is something to look in. Weight says how much a match there counts, so that a
// name goes before a remark.
type Text struct {
	In     string
	Weight int
}

var small = strings.Fields("a an and are at be by can do does for from has have how i in is it me my of on or our that the their this to was we what when where which who with you your")

// Parse reads what a person typed.
func Parse(typed string) Query {
	var all, telling []string
	for _, w := range strings.Fields(strings.ToLower(typed)) {
		if trimmed := strings.TrimRight(w, ",;:!?\"”’'"); trimmed != "" {
			w = trimmed
		}
		if all = append(all, w); !slices.Contains(small, w) {
			telling = append(telling, w)
		}
	}
	if len(telling) == 0 {
		telling = all
	}
	q := Query{whole: strings.Join(all, " ")}
	for _, w := range telling {
		q.words = append(q.words, word{forms: forms(w), anywhere: strings.ContainsFunc(w, func(r rune) bool {
			// A digit, or a script that does not put spaces between its words.
			return unicode.IsDigit(r) || unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar)
		})})
	}
	return q
}

// Empty reports whether nothing was typed.
func (q Query) Empty() bool { return len(q.words) == 0 }

// forms are the word as typed and its other number: "copies" and "copy".
func forms(w string) []string {
	list := []string{w}
	if len(w) < 4 || strings.ContainsFunc(w, func(r rune) bool { return r < 'a' || r > 'z' }) {
		return list
	}
	switch cut := w[:len(w)-1]; {
	case strings.HasSuffix(w, "ies"):
		return append(list, w[:len(w)-3]+"y")
	case strings.HasSuffix(w, "sses"), strings.HasSuffix(w, "xes"), strings.HasSuffix(w, "ches"), strings.HasSuffix(w, "shes"):
		return append(list, w[:len(w)-2])
	case strings.HasSuffix(w, "s") && !strings.ContainsAny(w[len(w)-2:len(w)-1], "siu"):
		return append(list, cut)
	case strings.HasSuffix(w, "y") && !strings.ContainsAny(w[len(w)-2:len(w)-1], "aeiou"):
		return append(list, cut+"ies")
	}
	return list
}

// Score says how well the texts answer the query. ok is false when a word is in none
// of them. A text that is exactly the query wins over everything else.
func (q Query) Score(texts ...Text) (score int, ok bool) {
	texts = folded(texts, q.concerns)
	for i, w := range q.words {
		best := 0
		for _, t := range texts {
			if at := w.in(t.In); at > 0 {
				best = max(best, at*t.Weight)
			}
			if i == 0 && strings.TrimSpace(t.In) == q.whole {
				score += 100 * t.Weight
			}
		}
		if best == 0 {
			return 0, false
		}
		score += best
	}
	return score, true
}

// Could is false when a word is surely in none of the texts. It is much quicker than Score, which most
// records of a long list then need not be asked for.
func (q Query) Could(texts ...Text) bool {
	for _, w := range q.words {
		if !slices.ContainsFunc(texts, func(t Text) bool {
			return slices.ContainsFunc(w.forms, func(form string) bool { return couldHold(t.In, form) })
		}) {
			return false
		}
	}
	return true
}

// couldHold looks for a form, which is in lower case, in a text of any case. Text that is not plain
// ASCII always could, because lower case is not one byte for another there.
func couldHold(text, form string) bool {
	first := form[0]
	upper := first
	if 'a' <= first && first <= 'z' {
		upper -= 'a' - 'A'
	}
	for i := 0; i < len(text); i++ {
		b := text[i]
		if b >= utf8.RuneSelf {
			return true
		}
		if (b == first || b == upper) && i+len(form) <= len(text) {
			n := 1
			for n < len(form) {
				c := text[i+n]
				if 'A' <= c && c <= 'Z' {
					c += 'a' - 'A'
				}
				if c != form[n] {
					break
				}
				n++
			}
			if n == len(form) {
				return true
			}
		}
	}
	return false
}

// Near says how much of the query the texts answer when they do not answer all of it.
// A word that differs in a letter or two counts a little. Zero is nothing in common.
func (q Query) Near(texts ...Text) (score int) {
	texts = folded(texts, func(string) bool { return true })
	for _, w := range q.words {
		best := 0
		for _, t := range texts {
			if at := w.in(t.In); at > 0 {
				best = max(best, 4*at*t.Weight)
			} else if best == 0 && slices.ContainsFunc(strings.FieldsFunc(t.In, apart), w.resembles) {
				best = t.Weight
			}
		}
		score += best
	}
	return score
}

// in is 0 when the word is not in the text, 1 for the beginning of a word and 2 for
// a whole one.
func (w word) in(text string) int {
	found := 0
	for _, form := range w.forms {
		for at := 0; at < len(text); {
			i := strings.Index(text[at:], form)
			if i < 0 {
				break
			}
			from, to := at+i, at+i+len(form)
			before, _ := utf8.DecodeLastRuneInString(text[:from])
			first, _ := utf8.DecodeRuneInString(form)
			if from == 0 || apart(before) || apart(first) || w.anywhere {
				found = max(found, 1)
				if after, _ := utf8.DecodeRuneInString(text[to:]); to == len(text) || apart(after) {
					return 2
				}
			}
			_, size := utf8.DecodeRuneInString(text[from:])
			at = from + size
		}
	}
	return found
}

func apart(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }

// concerns is false for a text that surely holds none of the words.
func (q Query) concerns(text string) bool {
	return slices.ContainsFunc(q.words, func(w word) bool {
		return slices.ContainsFunc(w.forms, func(form string) bool { return couldHold(text, form) })
	})
}

func folded(texts []Text, wanted func(string) bool) []Text {
	var out []Text
	for _, t := range texts {
		if t.In != "" && wanted(t.In) {
			out = append(out, Text{fold(t.In), t.Weight})
		}
	}
	return out
}

// fold is the text in lower case. The later parts of a name such as "TimeoutError"
// follow it, because each is a word that someone may type.
func fold(s string) string {
	var tails strings.Builder
	was := ' '
	for i, r := range s {
		if unicode.IsUpper(r) && unicode.IsLower(was) {
			end := strings.IndexFunc(s[i:], apart)
			if end < 0 {
				end = len(s) - i
			}
			tails.WriteString("\n" + strings.ToLower(s[i:i+end]))
		}
		was = r
	}
	return strings.ToLower(s) + tails.String()
}

// resembles reports whether a word of the text is this one with a typing mistake.
func (w word) resembles(other string) bool {
	typed, name := []rune(w.forms[0]), []rune(other)
	if len(typed) < 4 {
		return false
	}
	allowed := 1
	if len(typed) > 7 {
		allowed = 2
	}
	if len(name) > len(typed)+allowed { // it may still be being typed
		name = name[:len(typed)]
	}
	return distance(typed, name) <= allowed
}

// distance is how many letters must be added, removed, changed or swapped with the
// next.
func distance(a, b []rune) int {
	before, last, row := []int(nil), make([]int, len(b)+1), make([]int, len(b)+1)
	for i := range last {
		last[i] = i
	}
	for i := range a {
		row[0] = i + 1
		for j := range b {
			cost := last[j]
			if a[i] != b[j] {
				cost++
			}
			row[j+1] = min(last[j+1]+1, row[j]+1, cost)
			if i > 0 && j > 0 && a[i] == b[j-1] && a[i-1] == b[j] {
				row[j+1] = min(row[j+1], before[j-1]+1)
			}
		}
		before, last, row = last, row, make([]int, len(b)+1)
	}
	return last[len(b)]
}
