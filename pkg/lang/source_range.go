package lang

import "github.com/geoffmilleraz/fathom/internal/core"

// SourceRange identifies an authored source range by zero-based byte offsets.
// Its line and UTF-8 byte column fields are one-based. The end is exclusive
// in both representations.
type SourceRange = core.SourceRange

// SourceIndex derives SourceRanges from the bytes of one file.
type SourceIndex = core.SourceIndex

// NewSourceIndex records the line boundaries in the supplied bytes. It
// counts bytes as authored, including a byte order mark, CRLF and invalid
// UTF-8. It retains only offsets.
func NewSourceIndex(source []byte) SourceIndex {
	return core.NewSourceIndex(source)
}
