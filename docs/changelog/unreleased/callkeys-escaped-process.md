### Fixed

- `fathom-lang callkeys -table env` now reports an `unresolved` site when `process`, `globalThis.process` or Python's `os` passes into a binding, parameter default or value that the reader does not follow. It also reports one when a pattern takes `env` from `process` into a name it does not follow. Before this fix such a file could give no site and no skip although it read the environment.
