### Added

- `fathom-lang extract -result-cache DIR` (provisional) keeps each complete result under `DIR` and returns it when the same reader reads the same bytes at the same path beside the same siblings. It is off by default. A build that names no released version keeps nothing. Go callers use `lang.OpenResultCache`.
