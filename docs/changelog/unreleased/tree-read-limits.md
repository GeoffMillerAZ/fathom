### Added

- `fathom-lang` verbs that read a whole tree take `-max-entries`, `-max-files`, `-max-bytes` and `-deadline` (provisional). The defaults do not change. An error for a read that a limit stopped names the reason, the flag and its value. Go callers use `lang.TreeBounds`, and `change.PlanPack` takes it as an optional last argument.
