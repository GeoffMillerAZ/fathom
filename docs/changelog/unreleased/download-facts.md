### Fixed

- `fathom-lang` Bazel fetch facts no longer miss `new_git_repository`, or a download rule bound to another name by one top-level assignment.
- Dockerfile download facts read a `gpg2` or `gpgv2` check as a verification. A download piped into `source` or `.` no longer reads as not piped to a shell.
