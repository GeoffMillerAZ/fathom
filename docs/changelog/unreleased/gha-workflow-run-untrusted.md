### Fixed

- `gha.script.expression` no longer reads the branch name, commit message, commit author, title or fork repository fields of a `workflow_run` event as `trusted`. The author of the triggering run writes them.
