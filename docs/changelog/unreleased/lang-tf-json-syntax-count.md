### Fixed

- `fathom-lang resources` no longer counts a syntax error for a `.tf.json` file that is valid JSON. The file is still listed as unread with `unsupported-form`. An `_override.tf.json` file the reader cannot use still counts one.
