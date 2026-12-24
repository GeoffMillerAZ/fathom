### Fixed

- `fathom-lang check` reads bash syntax from its own reading of the command grammar, so its verdict follows `bash -n` of bash 5. Empty bodies and lone reserved words now read as errors, and valid forms such as `x=$()` read clean. A script it cannot decide reads `checked: false`, never clean.
