// Copied from app-kit. Return a fix with: slipstock back app-kit

package evidence

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/verdict"
)

// Sources looks whether the sources of evidence still say what was quoted from them. Package quotes makes one from a folder
// or from a function that reads.
type Sources interface {
	// Can reports whether this piece quotes a source that is known here.
	Can(Piece) bool
	// Look reads the sources of the pieces that it can, or of the one with the ID only, and says of each what its source
	// says now, by the ID of the piece.
	Look(ctx context.Context, all []Piece, only string) map[string]Look
}

// Mark returns the pieces with a note on which of them can be compared with their source. Without it a page would say
// "nobody can check it" about a quote and offer to check it. s is nil in an app that has no sources, and then none can.
func Mark(s Sources, all []Piece) []Piece {
	if s == nil && !slices.ContainsFunc(all, func(p Piece) bool { return p.here }) {
		return all
	}
	all = slices.Clone(all)
	for i := range all {
		all[i].here = s != nil && s.Can(all[i])
	}
	return all
}

// Named returns the pieces with an ID of its own for each. What is said about a piece goes by its ID, so with a repeated one
// a page would show the answer about one piece at another. Such a one gets a number behind it.
func Named(all []Piece) []Piece {
	taken := func(until int, id string) bool {
		return id == "" || slices.ContainsFunc(all[:until], func(p Piece) bool { return p.ID == id })
	}
	cloned := false
	for i := range all {
		if !taken(i, all[i].ID) {
			continue
		}
		if !cloned {
			all, cloned = slices.Clone(all), true
		}
		// One without an ID is called by its place among them.
		for n, id := i+1, all[i].ID; ; n++ {
			next := strconv.Itoa(n)
			if id != "" {
				next = id + "-" + strconv.Itoa(n-i+1)
			}
			if !slices.ContainsFunc(all, func(p Piece) bool { return p.ID == next }) {
				all[i].ID = next
				break
			}
		}
	}
	return all
}

// Found is what came of looking at a source again.
type Found string

const (
	FoundSame    Found = "same"    // It still says the quoted words.
	FoundChanged Found = "changed" // It says something like them, and not the same.
	FoundNothing Found = "nothing" // It says nothing like them.
	FoundGone    Found = "gone"    // The source itself is not there any more.
	FoundUnread  Found = "unread"  // It could not be read, so nobody knows.
)

// Look is what a source said when somebody looked at it again. What was quoted stays as it was. What stands there now is
// never a part of the evidence.
type Look struct {
	Found Found     `json:"found"`
	At    time.Time `json:"at"`
	Place string    `json:"place,omitempty"` // where it stands now: "line 52"
	Was   string    `json:"was,omitempty"`   // where it stood, when that is another place
	Now   []Words   `json:"now,omitempty"`   // what stands there now, when it changed or when the quote left something out
	Err   error     `json:"-"`
}

// Words are some words of a source as it is now.
type Words struct {
	Text string `json:"text"`
	Is   string `json:"is,omitempty"` // New, Old, Between, or "" for what stands in both
}

const (
	New     = "new"     // It stands there only now.
	Old     = "old"     // It was quoted and does not stand there any more.
	Between = "between" // It stands in the place of a "…", where the quote left something out.
)

// ErrPrivate stands on a page in the place of an error that only the owner of the app may read.
var ErrPrivate = errors.New("the log of the app has the details")

// Gaps reports whether something stands in the place of a "…" now. The quoted words are still there, and only a person can
// say whether they still mean the same.
func (l Look) Gaps() bool {
	return l.Found == FoundSame && slices.ContainsFunc(l.Now, func(w Words) bool { return w.Is == Between })
}

// Changed reports whether the source does not say the words any more. It is false when nobody could read it.
func (l Look) Changed() bool {
	return l.Found == FoundChanged || l.Found == FoundNothing || l.Found == FoundGone
}

// Verdict is the look as an answer: the same words pass, other words warn, and what could not be read is not known. Neither
// is it known when something stands in the place of a "…", as in "Refunds are … allowed" where a "not" may stand now. It
// says nothing on whether the claim is right, because a source can say something else for a good reason.
func (l Look) Verdict() verdict.Verdict {
	v := verdict.Verdict{State: verdict.Warn, Detail: l.Says(), At: l.At, GoodUntil: verdict.Always}
	if l.Gaps() {
		v.State = verdict.Unknown
	} else if l.Found == FoundSame {
		v.State = verdict.Pass
	} else if !l.Changed() {
		v.State = verdict.Unknown
	}
	return v
}

// Says is what came of it, in a sentence.
func (l Look) Says() string {
	at := ""
	if l.Place != "" {
		at = ", at " + l.Place
	}
	switch l.Found {
	case FoundSame:
		says := "The source still says this, word for word" + at + "."
		if l.Gaps() {
			says = "The source still has these words" + at + ". Read what stands between them now."
		}
		if l.Was != "" {
			says += " It was at " + l.Was + "."
		}
		return says
	case FoundChanged:
		return "The source says something else now" + at + "."
	case FoundNothing:
		return "These words are not in the source any more, and nothing there is like them."
	case FoundGone:
		return "The source is not there any more."
	}
	if l.Err == nil {
		return "The source could not be read."
	} else if errors.Is(l.Err, ErrPrivate) {
		return "The source could not be read. The app's log has the details."
	}
	return "The source could not be read: " + strings.TrimSuffix(l.Err.Error(), ".") + "."
}

// Legend explains how the kinds of words in Now are marked, given how each is drawn.
func (l Look) Legend(fresh, old, between string) string {
	has := func(is string) bool { return slices.ContainsFunc(l.Now, func(w Words) bool { return w.Is == is }) }
	var says []string
	switch {
	case has(New) && has(Old):
		says = append(says, fresh+" is new, and "+old+" is what was quoted.")
	case has(New):
		says = append(says, fresh+" is new.")
	case has(Old):
		says = append(says, "What is "+old+" was quoted.")
	}
	if has(Between) {
		says = append(says, "What stands "+between+" is in the place of the \u201c…\u201d now.")
	}
	return strings.Join(append(says, "The evidence stays as it was."), " ")
}
