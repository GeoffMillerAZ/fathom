### Fixed

- The `tests` section of `fathom-lang review` no longer counts `err.Error()` or `fmt.Errorf` as an assertion, so it reports a test weakened that way. It no longer reads a decoder's `Skip` whose result is used as a skipped test.
