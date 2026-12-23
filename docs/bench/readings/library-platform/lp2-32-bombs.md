LP2-32 verdict: FAIL

# LP2-32: the supervised child on parser bombs

Bar: every bomb ends Incomplete within the deadline and memory cap with no parent crash.

Test: `TestParserBomb` in `cmd/fathom-lang/parserbomb_test.go`. It generates every bomb and reads each one with
`-deadline 5s -max-memory 512MiB`, followed by a small Go file. `balanced.js` is read with `-deadline 1s`.

## Bombs that miss the bar

| Bomb | Content | Reads as |
|---|---|---|
| `line.go` | one 20 MB line | skipped `oversize`, not Incomplete |
| `longline.py` | 1,000,000 open brackets on one line | skipped `generated`, not Incomplete |
| `alias.yaml` | YAML alias storm, no dialect owns the path | skipped `unclassified`, not Incomplete |
| `manifest.yaml` | YAML alias storm in a Kubernetes manifest | read as `kubernetes`, not Incomplete, 1 symbol and 4 facts |

The first three are skips with a named reason. The file is not parsed and no facts are returned. The last is a
complete read of a file that holds an alias storm. Whether its facts are complete was not checked.

## Bombs that meet the bar

| Bomb | Ends on |
|---|---|
| `deep.go` | the parser's nesting limit |
| `deep.java`, `deep.c`, `deep.cpp`, `deep.cs`, `deep.py`, `deep.js`, `deep.ts`, `deep.rs` | the grammar module's 64 MiB memory limit |
| `balanced.js`, a balanced array 10,000 deep in 40-bracket lines | the read deadline |
| `.github/workflows/alias.yml` | the YAML alias expansion limit |

Each deep file is just under the 2 MiB file limit and uses short lines. A nesting bomb on one long line is skipped
as `generated` before any parser sees it (`longline.py` above).

## What held for every bomb

The parent did not crash, the next file read in full, and each batch ended in time.

## Not proven

No bomb reached the child's memory cap. The fault tests in `supervise_test.go` cover that path, and the parent's
kill of a hung child, with injected faults.
