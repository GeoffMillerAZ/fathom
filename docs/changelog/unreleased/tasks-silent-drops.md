### Fixed

- `fathom-lang tasks` (provisional) lists a tested function under `left_out` where every file of its folder is build-constrained. It listed it nowhere.
- `tasks` leaves out a function of a file with a dot import, reason `import-name-unknown`. It offered the function as a task with no import to remove, so the masked file did not compile.
