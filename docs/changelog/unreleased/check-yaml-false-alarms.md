### Fixed

- `fathom-lang check` (provisional) no longer reports a syntax error in an OpenAPI, Ansible or GitLab CI file for `\/` in a double quoted string or `?` inside a flow list or mapping. No facts are read from such a file, so it reads incomplete. An OpenAPI `.json` file is now checked as JSON.
