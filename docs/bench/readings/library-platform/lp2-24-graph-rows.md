# LP2-24: closure rows and recursive SQL recipes

`closure -rows` prints header, node, arc, stopper and coverage rows. `compose.WriteGraphRows` writes them.

## Run

`go test ./cmd/fathom-lang -run TestRecipe` over the corpus: the three graph fixtures under `cmd/fathom-lang/testdata` and the cookbook tree. Every file is a seed, forward and reverse.

- SQLite (the pinned `modernc.org/sqlite`): the closure and reverse recipes return the node ids of the `closure` verb. The path recipe holds every step of the `paths` verb at the same length.
- DuckDB: did not run. It is not installed on the machine that took this reading.
- A seeded negative recipe without the coverage join fails the check in `TestRecipeNegativeJoinsCoverage`.

## Limits

- The corpus is the test fixtures. No pinned external corpus subject ran.
- The negative check reads the SQL text of the cookbook graph recipes. It does not parse SQL.
- A stop code outside the coverage code set, such as `directory-dependency`, reads `unvouched`.
