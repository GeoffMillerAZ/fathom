### Added

- `fathom-lang deps -build-context DIR DOCKERFILE` (provisional) reads a nested Dockerfile's local `COPY`, `ADD` and bind-mount sources against the context you name, with the ignore file that applied. `deps.ReadBuildContext` is the same read in Go. The default `deps` answer is unchanged.
