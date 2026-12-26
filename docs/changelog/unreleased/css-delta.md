### Added

- `fathom-lang delta` compares CSS rules and custom properties. Comments and layout do not count as a change. A name written twice in one file is counted and not compared. A rule with a construct the reader cannot tokenise reads `unread-css-construct`. CSS symbols now carry node fingerprints and no byte fingerprint.
