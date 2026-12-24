package lang

import "time"

// TreeBounds limits one read of a whole tree. Provisional.
type TreeBounds struct {
	// Entries is the most directory entries listed.
	Entries int
	// Files is the most files read.
	Files int
	// Bytes is the most file bytes read in total.
	Bytes int64
	// Deadline is how long the read may take.
	Deadline time.Duration
}

// DefaultTreeBounds is what a tree read takes when the caller sets no limit.
// Provisional.
func DefaultTreeBounds() TreeBounds {
	return TreeBounds{Entries: 200000, Files: 65536, Bytes: 512 << 20, Deadline: 10 * time.Minute}
}
