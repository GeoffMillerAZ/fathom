### Fixed

- Library capability reasons for record agreement no longer call compared files uncompared: they state files without exact agreement (selected minus matched) split into native parser rejections, outside dialect dispatch and compared files with a mismatch, and generation fails if that split would be negative (A8).
- The `Symbol.Key` doc comment and the `extract -rows` notes no longer claim a key is unique within a file: two Go `init` functions share one, and only usually does the reference line tell their references apart (A10).
- `fathom-lang pathfilters` no longer lists a path filter pattern as unused when a symlink in the checkout matches it (A11).
- `fathom-lang boundaries` discovery no longer drops files whose names fall outside the path grammar (non-ASCII letters, apostrophes): each is kept unread without matching it against rule globs, so a rule that would otherwise read clean reads unverified with a finding that names their count, and a rule with a readable violation still reads violated (A21).
