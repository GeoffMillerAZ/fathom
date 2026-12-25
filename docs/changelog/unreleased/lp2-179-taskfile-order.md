### Changed

- `fathom-lang closure -kinds order` draws order arcs from Taskfile `deps` and can read `complete: true` for a task. It stays incomplete for a templated or dangling name, a `task:` call, a merge key, a computed `for` loop and a Taskfile joined by `includes`.
