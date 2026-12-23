### Added

- `fathom-lang bisect DIR...` (provisional) reads an ordered list of trees and prints each step where a workflow step or a base image changes between pinned and not pinned. A step it cannot read widens the answer to a window. The Go SDK equivalent is `change.FindFlips`.
