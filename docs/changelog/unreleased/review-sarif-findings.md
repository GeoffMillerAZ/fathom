### Fixed

- `fathom-lang review -sarif` (provisional) now carries the hazards and test findings of the JSON report: widened permissions, weakened pins, and removed, skipped or weakened Go tests as warnings, and what was not decided as `open` results. Before this a change that only widened a token or skipped a test printed no warning.
