### Changed

- `fathom-lang deps`, `closure` and `affected` now follow `source` and `.` between `.sh` and `.bash` scripts. A literal path under the script's own directory is an edge and the file reads complete. A path through the working directory, a variable or `eval` leaves the file incomplete. `deps` for `bash` reads partial.
