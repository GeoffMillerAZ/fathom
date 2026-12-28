// Copied from app-kit. Return a fix with: slipstock back app-kit

package words

import (
	"strings"
	"unicode/utf8"
)

// Closest finds the name that somebody who typed something else probably meant, and whether it is near
// enough to suggest it alone. at is -1 when there are no names.
func Closest(typed string, names []string) (at int, near bool) {
	typed = strings.ToLower(typed)
	length := utf8.RuneCountInString(typed)
	at, best := -1, int(^uint(0)>>1)
	for i, name := range names {
		name = strings.ToLower(name)
		if length > 1 && strings.HasPrefix(name, typed) {
			return i, true
		}
		if d := distance([]rune(typed), []rune(name)); d < best {
			at, best = i, d
		}
	}
	return at, at >= 0 && best <= max(1, min(2, length/2))
}
