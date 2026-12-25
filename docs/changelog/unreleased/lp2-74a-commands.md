### Added

- `fathom-lang commands` (provisional) lists the commands declared by `package.json` scripts, Taskfiles and Makefiles, with the directory each runs in and whether it can be called from outside. It prints no command text. It expands literal Make variables in target and `.PHONY` names and marks a file under a `vendor` directory as `vendored`.
