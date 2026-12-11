### Added

- `view.UnfitSyntax` reports whether a Result is a read of TypeScript, TSX or JavaScript whose grammar could not fit part of the file (`SyntaxErrorCount` above zero), the condition under which the view states no innermost symbol and no absence (LX-53b).
- `fathom-lang find` gains the summary field `unfit`: each such file the search read and its `-dialect` filter admits, with reason `unfit-syntax`, whatever `-max` cut, omitted when empty (LX-53b).
