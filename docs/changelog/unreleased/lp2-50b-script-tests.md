### Added

- `fathom-lang review` (provisional) reads TypeScript and JavaScript test conservation in its `tests` section: `test` and `it` calls that were removed or renamed, added skips and dropped `expect` chains. These entries have an empty name. New unknown reasons are `title-computed`, `title-repeated`, `binding-unread`, `declared-elsewhere`, `declared-conditionally` and `callback-unread`.
