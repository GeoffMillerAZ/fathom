### Added

- LP2-4: every `fathom-lang keys` entry carries a value `domain` and an `absent` meaning, so the catalog digest changes. `fathom-lang keys -check FILE` (provisional) validates a stored facts output. `pkg/lang/coverage.ValidateFacts` does the same. Its `unchecked` list names what the stored read passed over.
