### Added

- `fathom-lang treedelta -symbols` (provisional) adds `symbols.renamed`: Go and Python symbols that changed their name inside one file while body, signature apart from the name, owner and context stayed equal (`view.TraceRenamedSymbols`). A body under 20 tokens reads unknown with `body-too-small`, and a declaration that uses its old or new name reads unknown with `names-itself`.
