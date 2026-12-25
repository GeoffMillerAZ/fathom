### Changed

- `fathom-lang closure -kinds order` can read `complete: true` for a GitHub Actions job or a Compose service. It stays incomplete for a computed or dangling `needs` or `depends_on` name, an undeclared symbol and a joined Compose file. Go callers use `compose.Graph.OrderClosure`.
