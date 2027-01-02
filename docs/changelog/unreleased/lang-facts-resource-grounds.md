### Fixed

- `fathom-lang facts` now distinguishes a resource read deadline, a byte limit and an unread input in coverage records. A canceled read counts as unread. None of these failures establishes that a resource is absent.
