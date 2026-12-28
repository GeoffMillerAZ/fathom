// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import "time"

// Ending is what is known about the end of a record that lasts. A timeline draws each in its own
// way, because an end that nobody recorded is not one that happened.
type Ending uint8

const (
	Ended    Ending = iota // at End, or at once when End is not after Start
	Going                  // not over yet, as far as the records reach
	LastSeen               // nobody recorded the end. End is when it was last seen to go on, if ever
)

// Lasts reports whether a record is more than a moment.
func (r Row) Lasts() bool { return r.Ending != Ended || r.End.After(r.Start) }

// Lasted says how long a record took, or what is known of it: "47 min", "still going",
// "47 min or more", "end not known". It is empty for a moment.
func (r Row) Lasted() string {
	switch {
	case r.Start.IsZero():
		return ""
	case r.Ending == Going:
		return "still going"
	case r.Ending == LastSeen && r.End.After(r.Start):
		return Span(r.End.Sub(r.Start)) + " or more"
	case r.Ending == LastSeen:
		return "end not known"
	case r.End.After(r.Start):
		return Span(r.End.Sub(r.Start))
	}
	return ""
}

// now is the last moment that the records can speak of.
func (c *Collection[T]) now() time.Time {
	if c.cfg.Now != nil {
		return c.cfg.Now()
	}
	if c.cfg.Zone != nil {
		return time.Now().In(c.cfg.Zone)
	}
	return time.Now()
}
