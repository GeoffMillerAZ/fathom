### Fixed

- A Compose `image` that a merge key brings in is listed with an unknown value. A change to it no longer reads as known and unchanged.
- A Python function that `globals()` or `setattr` may rebind reads `rebound` instead of a definite parameter change.
- `fathom-lang delta` reports `unread-definition` for a shell function it cannot read on either side, such as one with a `( )` body.
- A line break inside a shell array literal no longer reads as a change to the function.
- A variable written in an option word, as in `printf -vNAME`, is listed as an occurrence.
- A signature no longer holds comment text.
