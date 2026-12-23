### Added

- `fathom-lang gitlab [PATH]` reads one GitLab CI pipeline: its include, extends, needs, dependencies, `!reference` and trigger links, and the variable names each job writes. No value is printed and nothing is fetched; a remote, project, template or component include reads `unknown` with a reason.
