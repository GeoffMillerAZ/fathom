### Added

- `fathom-lang links` checks Markdown heading anchors. A link with a fragment also gives an `anchor` link, which is `linked`, `missing` (`anchor-not-in-file`) or `unknown`. Its `key` is the fragment. Two more reasons are new: `not-markdown` and `line-anchor`. `links -broken` lists a missing anchor.
