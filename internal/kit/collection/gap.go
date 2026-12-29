// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import "time"

// Gap is a stretch of time that the records cannot speak of, such as the months before a log began.
// Pictures show it as not recorded, because an empty place would say that nothing happened. A
// comparison does not count it as nothing either.
type Gap struct {
	From, To time.Time // To is not included. The zero time leaves that side open
	Field    string    // a category, when only some records are missing: "area"
	Value    string    // and its value: "Search"
	Why      string    // "The log began in May", for a person
}

// gaps leaves out what the declaration cannot mean, and says so.
func (c *Collection[T]) gaps() (out []Gap, ps []Problem) {
	if c.cfg.Gaps == nil {
		return nil, nil
	}
	for _, g := range c.cfg.Gaps() {
		f, _, ok := c.schema.Field(g.Field)
		switch {
		case !g.From.IsZero() && !g.To.IsZero() && !g.To.After(g.From):
			ps = append(ps, Problem{Message: "A stretch without records ends before it begins, so it is not shown."})
		case g.Field != "" && (!ok || f.Kind != KindCategory), g.Field == "" && g.Value != "":
			ps = append(ps, Problem{Message: "A stretch without records names the field " + g.Field + ", which is no category here, so it is not shown."})
		default:
			out = append(out, g)
		}
	}
	return out, ps
}
