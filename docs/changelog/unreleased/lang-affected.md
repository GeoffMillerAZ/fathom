### Added

- `fathom-lang affected` prints what a set of changed files may reach: an exact `core`, a wider set from unread files and the files that caused it, with tests marked (provisional). It follows Go written imports and pytest `conftest.py` files.
- `affected -observed` and `-declared` say what tests read while running, `-go-config` limits the Go answer to one build and `reached` marks widened files that a read arc supports. A test folder with no complete record is a stopper.
- `affected -keys` prints one input key per Go test package and lists what it could not read. `affected -brief` and `review -brief` give short answers (provisional).
