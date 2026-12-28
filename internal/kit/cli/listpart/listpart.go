// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package listpart is what a list in a terminal can write besides itself: a timeline, what a record is
// made of, and what it is connected to. Each comes from the package that writes it, as timelineview.List
// does, so a program has only those that it names.
package listpart

import (
	"io"
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/cli/text"
	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/evidence"
)

// Place is where in a list a part stands.
type Place string

const (
	Proof     Place = "proof"     // below an open record: what shows that it is so
	Timeline  Place = "timeline"  // the view of that name, which a list with times offers
	Inside    Place = "inside"    // below an open record: what its time went into
	Connected Place = "connected" // below an open record: the records around it
)

// Write writes a part. A nil one has nothing to write.
type Write func(io.Writer) error

// Part writes one of them.
type Part struct {
	Place Place
	Draw  func(Ask) Write
	// Answer is what is written instead of everything else when the question asks for just that, such as
	// the way from one record to another. It may be nil, and so may what it returns.
	Answer func(Ask) Write
	// Data is that answer for a program, or nil.
	Data func(collection.Result) any
}

// Ask is what a part is written from.
type Ask struct {
	Result  collection.Result // Selected is the open record
	Options text.Options
	// Markdown asks for a part of a Markdown document. Only Proof is asked for one.
	Markdown bool
	// Looks is what the sources of the open record's evidence say now, when somebody asked for that.
	Looks map[string]evidence.Look
	// Window writes a stretch of time as the command takes it, each flag with its value.
	Window func(from, to time.Time) []string
}

// Find is the part for a place.
func Find(parts []Part, place Place) (Part, bool) {
	for _, p := range parts {
		if p.Place == place && p.Draw != nil {
			return p, true
		}
	}
	return Part{}, false
}
