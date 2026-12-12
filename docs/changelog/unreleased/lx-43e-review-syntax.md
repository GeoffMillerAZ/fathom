### Added

- `fathom-lang review` reports a new syntax error for Go and JavaScript: the always-present `syntax` section lists each changed or added file whose new side has a syntax error by the `check` verb that its old side did not, and `properties.new_syntax_error` reads `yes` when the list is not empty (otherwise `unknown`, never `no`). A failed or abandoned second reading of a listed side is reported in `header.failures` with source `syntax` and leaves the file unlisted. Python and every other dialect are not listed.
