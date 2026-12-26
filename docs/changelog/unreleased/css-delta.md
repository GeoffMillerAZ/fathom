### Added

- `fathom-lang delta` compares CSS rules, custom properties, keyframes blocks and Tailwind theme names. Comments and layout do not count as a change. A name with several rules is compared by their ordered list, and its entry counts the rules on each side in `rules`. A rule with a declaration the grammar cannot read, or a construct the reader cannot tokenise, reads `unread-css-construct`, and the other rules are compared. A Tailwind namespace reset reads `namespace-reset`. A decimal keyframe percentage is read. CSS symbols now carry node fingerprints and no byte fingerprint.
