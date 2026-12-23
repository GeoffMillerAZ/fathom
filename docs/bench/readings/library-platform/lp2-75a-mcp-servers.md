LP2-75a verdict: PASS

# LP2-75a: the MCP server listing against native parsers

Bar: at least 150 servers from at least 50 public repositories and three of the file kinds, with 60 package runners,
30 remote and 15 containers. Servers and classes are equal in both directions.

Grade: `calibration/oracles/lang-library/lp2-75a/oracle.py`. Entries come from jsonc-parser 3.3.1 and Python
`tomllib`. Package specs are classed by npm-package-arg 13.0.1 and packaging 25.0, and images by
distribution/reference 0.6.0. It ran with Python 3.13, Node 26.12.0 and Go 1.27.4. `pins.json` holds the repository
pins. The grade fetches them into an empty directory, writes every other path as an empty file and runs no fetched
file.

| Measure | Count |
|---|---|
| Repositories with a server | 105 |
| Files read | 147 |
| Servers | 338 |
| In `.mcp.json`, `.vscode/mcp.json`, `.cursor/mcp.json`, `.codex/config.toml` | 131, 99, 62, 46 |
| Process, remote, unknown transport | 258, 79, 1 |
| Started by a package runner | 131 (9 exact, 120 floating, 2 unknown) |
| Started by a container | 57 (0 exact, 55 floating, 2 unknown) |
| Started by a file in the tree | 14 (11 present, 2 missing, 1 unknown) |
| Started by another program | 52 |
| Start not read | 4 |

No difference in either direction on file status, server name, line, transport, start kind, runner, class, file
presence, or environment and header entries. A rerun gave the same bytes. Output SHA-256 over all repositories:
`8f4988a599c078d64dd56229effc47a712e61659ac048a167da10c935ccc533d`.

## What changed during the grade

The first run differed on two servers. A Python spec with `==` and a placeholder in place of a version read as
floating. packaging refuses it. The reader now reads it as unknown. The test tree holds such a spec.

## Limits of the comparison

- No native parser reads a runner command line. The grade reads flags, runners, files and transport a second time in
  Python. The same author wrote both readings, so this does not show that either matches what a runner does.
- The flag lists cover common flags. Another flag gives unknown.
- `tomllib` gives no positions. The grade finds a TOML line by matching the key in the text.
- Reasons for unknown are not compared.
- The corpus came from GitHub code search for these four paths, with more weight on containers, remote servers and
  package runners. It is not a random sample. The shares above say nothing about repositories at large.
- No corpus image was pinned by digest, so the exact image class is held by the test tree only.
- Only the four files at the repository root are read.

## Secrets

`TestSeededSecretsInAgentConfig` in `cmd/fathom-lang/secrets_test.go` plants secrets in arguments, URLs, values,
commands and names. None is printed. A name is withheld when it has the shape of a credential, such as a known token
prefix or a long mixed run. `CredentialKey` is not used for this, because it would withhold ordinary names such as
`GITHUB_TOKEN`. A secret with no such shape that is written as a server or variable name is printed.
