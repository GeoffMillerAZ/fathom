### Added

- The standalone language reader and `fathom-lang extract` include recorded Go and tree-sitter reference occurrences in `lines`. The first occurrence also supplies `line`. Distinct occurrences on the same line are counted separately. Unnamed callable sites use the invocation line. Malformed recovered references keep their edge and omit the location when the engine cannot establish one.
