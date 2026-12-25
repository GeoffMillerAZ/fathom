### Fixed

- `links -broken` reads Markdown link destinations with backslash escapes and character references decoded, so `[x](#a\_b)` names the anchor `a_b` and a generated README no longer fails the check. Re-extract previously indexed Markdown files.
