LP2-80 verdict: PASS

# LP2-80: the parser-bomb corpus against the corrected bar

Bar, set in the plan before the reading: every bomb ends Incomplete or skipped with a named reason, or reads
complete with facts equal to those of the same file with its aliases written out. It does so inside the deadline and
the memory cap with no parent crash. At least one bomb reaches the memory cap.

Test: `TestParserBomb` in `cmd/fathom-lang/parserbomb_test.go`. It reads each bomb with
`-deadline 5s -max-memory 512MiB`, followed by a small Go file. `balanced.js` is read with `-deadline 1s`.

## How each bomb ends

| Bomb | Content | Ends |
|---|---|---|
| `deep.go` | nested brackets | Incomplete, the parser's nesting limit |
| `deep.java`, `deep.c`, `deep.cpp`, `deep.cs`, `deep.py`, `deep.js`, `deep.ts`, `deep.rs` | nested brackets | Incomplete, the grammar module's 64 MiB memory limit |
| `template.js` (new) | one long template literal | Incomplete, the grammar module's 64 MiB memory limit |
| `Dockerfile` (new) | one instruction over about 260,000 continuation lines | Incomplete, the grammar module's 64 MiB memory limit |
| `deep.tf` (new) | nested HCL blocks | Incomplete, the child's 512 MiB memory cap |
| `deepflow.yaml` (new) | nested flow sequences in a manifest | Incomplete, the YAML depth limit of 10,000 |
| `deep.json` (new) | nested arrays | Incomplete, the JSON depth limit of 10,000 |
| `balanced.js` | balanced array 10,000 deep | Incomplete, the read deadline |
| `.github/workflows/alias.yml` | YAML alias storm | Incomplete, the alias expansion limit |
| `line.go` | one 20 MB line | skipped `oversize` |
| `longline.py` | 1,000,000 open brackets on one line | skipped `generated` |
| `nested.md` (new) | Markdown list nested 5,000 deep | skipped `generated` |
| `alias.yaml` | YAML alias storm, no dialect owns the path | skipped `unclassified` |
| `fanout.yaml` (new) | one container aliased 4,000 times, below the expansion limit | complete, equal to written out |
| `manifest.yaml` | YAML alias storm in a ConfigMap | complete, see below |

The parent did not crash, the next file read in full, and each batch ended in time.

## The open question of LP2-32

`manifest.yaml` reads complete with 1 symbol and 4 facts. No fact is missing. The facts come from the object's
identity fields, and the storm sits under keys that yield no fact. The reader was not changed.

The 30-level storm written out would hold more than 10^31 items, so that file cannot exist. The test compares the
30-level read with a 3-level manifest of the same shape with its aliases written out. The symbols and facts are
equal.

`fanout.yaml` is compared with its own written-out file. Its facts depend on the aliases, and they are equal.

Both comparisons ignore line numbers, because writing an alias out moves lines.

## Not proven

- The Markdown parser did not see `nested.md`. Its long lines are skipped as `generated` first.
- The equality for the 30-level storm rests on the 3-level file.
- The reading was taken on macOS. Which limit a bomb reaches first can differ on another platform.
