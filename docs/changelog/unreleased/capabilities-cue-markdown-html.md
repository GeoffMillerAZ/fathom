### Changed

- `fathom-lang capabilities` now reads `span` proven for CUE, Markdown and HTML, so `at` and `window` read proven for them. CUE `occurrences` reads proven and CUE `delta` reads partial. HTML now has capability cells, and its `occurrences` view reads unmeasured. Because HTML has a proven span and no structural fingerprint, its symbols now carry `byte_fingerprint` or a reason it was withheld.
