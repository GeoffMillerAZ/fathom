### Added

- `fathom-lang delta` compares shell functions. Comments and layout do not count as a change, and a function that only moved is not listed. A function with a construct the reader does not follow reads `unread-shell-construct`. A name also defined in a form that is not read, such as a `( )` body, reads `unread-definition` and is never listed as added or removed. Top-level script code is not compared.
