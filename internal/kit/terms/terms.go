// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package terms holds the words that a project uses in its own way, with what each one means. A
// project writes them once. Then they explain themselves wherever they stand in a text, on one page
// and in a command.
//
//	words, err := terms.New(
//		terms.Term{Word: "Settlement", Also: []string{"settled"}, Means: "The bank has moved the money, so the payment cannot be taken back."},
//	)
//
// Nothing is guessed. A text shows a term only where it has one of the declared spellings as a whole word.
package terms

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Term is one word, or a few that belong together, and what it means.
type Term struct {
	Word  string   // as it is written in a list: "Settlement"
	Also  []string // the other spellings that a text uses: "settlements", "settled"
	Means string   // one or two sentences
	More  string   // an address with more about it, or nothing
}

// List is a checked set of terms. A nil List has none, and marks nothing.
type List struct {
	terms []Term
	first map[rune][]spelling // by the first letter in lower case, the longest first
}

type spelling struct {
	text  string
	lower string
	exact bool // it has capitals after its first letter, such as "SEPA", so "sepa" is another word
	term  int
}

// New checks the terms and puts them in the order of the alphabet. Each needs a meaning, and no
// spelling may stand for two of them.
func New(all ...Term) (*List, error) {
	l := &List{terms: slices.Clone(all), first: map[rune][]spelling{}}
	slices.SortStableFunc(l.terms, func(a, b Term) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Word), strings.ToLower(b.Word)), strings.Compare(a.Word, b.Word))
	})
	var problems []error
	bad := func(format string, a ...any) { problems = append(problems, fmt.Errorf(format, a...)) }
	taken := map[string]string{}
	for i, t := range l.terms {
		if strings.TrimSpace(t.Means) == "" {
			bad("the term %q says nothing about what it means", t.Word)
		}
		for _, s := range append([]string{t.Word}, t.Also...) {
			if s != strings.Join(strings.Fields(s), " ") || s == "" {
				bad("the term %q has the spelling %q, which is empty or has space at its ends", t.Word, s)
				continue
			}
			x := spelling{text: s, lower: strings.ToLower(s), exact: capitals(s), term: i}
			key := x.lower
			if x.exact {
				key = s
			}
			if other, ok := taken[key]; ok {
				if other != t.Word {
					bad("%q stands for %q and for %q", s, other, t.Word)
				} else {
					bad("the term %q has the spelling %q twice", t.Word, s)
				}
				continue
			}
			taken[key] = t.Word
			r, _ := utf8.DecodeRuneInString(x.lower)
			l.first[r] = append(l.first[r], x)
		}
	}
	for _, all := range l.first {
		slices.SortStableFunc(all, func(a, b spelling) int { return cmp.Compare(len(b.text), len(a.text)) })
	}
	return l, errors.Join(problems...)
}

// Must is New for terms that are written in the program. It panics when one is wrong.
func Must(all ...Term) *List {
	l, err := New(all...)
	if err != nil {
		panic(err)
	}
	return l
}

func capitals(s string) bool {
	for i, r := range s {
		if i > 0 && unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

// All are the terms in the order of the alphabet.
func (l *List) All() []Term {
	if l == nil {
		return nil
	}
	return slices.Clone(l.terms)
}

// Span is a place in a text where a term stands.
type Span struct {
	From, To int // in bytes
	Term     Term
}

// Find gives the places in a text where a term stands for the first time, in order. It leaves out the
// terms that seen has, and adds those that it finds. A nil seen starts anew.
func (l *List) Find(text string, seen map[string]bool) (out []Span) {
	if l == nil || len(l.terms) == 0 {
		return nil
	}
	if seen == nil {
		seen = map[string]bool{}
	}
	before := ' '
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		if joined(before, r) {
			before = r
			i += size
			continue
		}
		if s, long := l.at(text[i:]); long > 0 {
			if t := l.terms[s.term]; !seen[t.Word] && !address(text, i, i+long) {
				seen[t.Word] = true
				out = append(out, Span{i, i + long, t})
			}
			before, _ = utf8.DecodeLastRuneInString(text[:i+long])
			i += long
			continue
		}
		before = r
		i += size
	}
	return out
}

// at is the longest spelling with which a text begins, and how many bytes of the text it takes.
func (l *List) at(text string) (spelling, int) {
	r, _ := utf8.DecodeRuneInString(text)
	for _, s := range l.first[unicode.ToLower(r)] {
		n := match(text, s)
		if n == 0 {
			continue
		}
		last, _ := utf8.DecodeLastRuneInString(text[:n])
		if next, _ := utf8.DecodeRuneInString(text[n:]); n < len(text) && joined(last, next) {
			continue // it goes on, so it is another word
		}
		return s, n
	}
	return spelling{}, 0
}

// match compares letter by letter, because a letter can take another number of bytes in lower case.
func match(text string, s spelling) int {
	want, n := s.lower, 0
	if s.exact {
		want = s.text
	}
	for _, w := range want {
		r, size := utf8.DecodeRuneInString(text[n:])
		if size == 0 {
			return 0
		}
		if w == ' ' && unicode.IsSpace(r) { // a text may break its line there
			n += size
			continue
		}
		if !s.exact {
			r = unicode.ToLower(r)
		}
		if r != w {
			return 0
		}
		n += size
	}
	return n
}

// joined reports whether two letters are in the same word. Some languages write no space between words.
func joined(a, b rune) bool {
	return part(a) && part(b) && !unicode.In(a, unspaced...) && !unicode.In(b, unspaced...)
}

var unspaced = []*unicode.RangeTable{unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar}

// address reports whether a stretch of a text is a piece of an address, a path or a file name,
// such as "refund" in "shop.example/refund/list".
func address(text string, from, to int) bool {
	before, size := utf8.DecodeLastRuneInString(text[:from])
	after, long := utf8.DecodeRuneInString(text[to:])
	if first, _ := utf8.DecodeRuneInString(text[from:]); from > 0 && part(before) && !part(first) {
		return true // ".env" in "prod.env"
	}
	if from > 0 && before == '.' {
		before, _ = utf8.DecodeLastRuneInString(text[:from-size])
		return part(before)
	}
	if to < len(text) && after == '.' {
		after, _ = utf8.DecodeRuneInString(text[to+long:])
		return to+long < len(text) && part(after)
	}
	return from > 0 && strings.ContainsRune("/@", before) || to < len(text) && strings.ContainsRune("/@", after)
}

// part reports whether a letter belongs to a word, so that "PAY" is not found in "PAY-2" or "repay".
func part(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.M, r) || r == '_' || r == '-' || r == '\u2011'
}

// Explain finds a term by any of its spellings, whatever its capitals.
func (l *List) Explain(word string) (Term, bool) {
	if l == nil {
		return Term{}, false
	}
	word = strings.Join(strings.Fields(word), " ")
	for _, fold := range []bool{false, true} {
		for _, t := range l.terms {
			for _, s := range append([]string{t.Word}, t.Also...) {
				if s == word || fold && strings.EqualFold(s, word) {
					return t, true
				}
			}
		}
	}
	return Term{}, false
}
