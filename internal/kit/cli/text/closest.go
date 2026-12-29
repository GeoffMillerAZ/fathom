// Copied from app-kit. Return a fix with: slipstock back app-kit

package text

import "github.com/geoffmilleraz/fathom/internal/kit/internal/words"

// Closest finds the name that a person who typed something else probably meant.
// Letter case does not count. at is its place in names, or -1 when there are none.
//
// near reports whether it is close enough to suggest on its own, when what was
// typed may not be meant as any of the names. A command that knows that one of them
// was meant, such as the value of a flag, can offer names[at] either way.
func Closest(typed string, names []string) (at int, near bool) { return words.Closest(typed, names) }
