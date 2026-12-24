### Added

- `fathom-lang treedelta -symbols` (provisional) traces Go and Python symbols that moved between files by equal tokens, and reads any other symbol gone from its file as unknown with a reason (`view.TraceRenamedSymbols`). A `.pyi` stub is never a holder.
