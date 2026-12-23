### Added

- `fathom-lang tasks` (provisional) lists the Go functions whose name a test of the same package uses, with the byte range of each body, the names of those tests and the imports only that body uses, with the `tasks` schema. Nothing is written, and a use in a test does not prove that the test checks the function. `change.ListMaskTasks` returns the same answer.
