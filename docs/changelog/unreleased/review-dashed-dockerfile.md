### Fixed

- `fathom-lang review` (provisional) no longer passes over a `Dockerfile-NAME` file in its hazards. Where it cannot read the file as a Dockerfile, `hazards.unknown` says so. `bisect` already read such a file.
