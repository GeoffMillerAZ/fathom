LP2-75b verdict: PASS

# LP2-75b: what runs on open, against native readers

Bar: at least 100 devcontainer files, 200 native lifecycle entries with 20 of them `initializeCommand`, 40 folder-open
tasks and 40 hook entries. Entries, events and counts are equal in both directions, and a file the native tool refuses
reads unknown.

Grade: `calibration/oracles/lang-library/lp2-75b/oracle.py`. Lifecycle entries come from `read-configuration` of
`@devcontainers/cli` 0.93.0 with a Docker stub. Lines come from jsonc-parser 3.3.1. `pins.json` holds the repository
pins. The grade fetches only the graded files into an empty directory and runs none of them.

| Measure | Count |
|---|---|
| Repositories with a file | 249 |
| Devcontainer files read, unknown | 229, 1 |
| Lifecycle entries | 436 |
| Of them `initializeCommand` | 78 |
| Devcontainer files with inherited unknown | 226 |
| Task files read | 74 |
| Folder-open tasks | 69 (4 with `dependsOn`) |
| Settings files read, unknown | 57, 1 |
| Hook entries | 287 (2 handlers that are not commands) |

No difference in either direction on file status, line, event, command count or host and container. A rerun gave the
same bytes. Output SHA-256 over all repositories:
`5d98f0dd18a96b88a91fb0c1a2709ae3000ec7a6d89ea23fb3040c5c14e0e6b0`.

## Limits of the comparison

- The devcontainer CLI reads past syntax errors. A file that jsonc-parser reports errors for counts as refused.
- A file with a duplicate key reads unknown here, and the native readers keep the last value.
- No native reader takes folder-open tasks or hooks from a file. The grade reads them a second time in Python. The same
  author wrote both readings, so this does not show that either matches what VS Code or Claude Code runs.
- Inherited unknown, `dependsOn`, `disableAllHooks` and unknown reasons are not compared. No corpus file set
  `disableAllHooks`. The test tree holds one.
- Key names were not checked against the VS Code or Claude Code documentation.
- The corpus came from GitHub code search for these keys. It is not a random sample.
- Only files at the repository root and one folder under `.devcontainer` are read.

## Secrets

`TestSeededSecretsInAgentConfig` plants secrets in commands, task labels and arguments, matchers, object keys and hook
event names. None is printed.
