### Added

- `fathom-lang delta` and `fathom-lang review` list the Kotlin declarations a change added, removed or changed (provisional). A change to the package or the imports lists every declaration of the file as changed, and so can a reformat. A file with a syntax error is not compared, and `review` also lists each Kotlin file as `absence-unmeasured`. A new `fingerprint_withheld` value, `untiled-bytes`, marks a declaration with bytes the grammar leaves unread.
