# LP2-104: safe answers of `delta -schema` on CUE

Command: `go test ./pkg/lang/cue -run TestDiffSchemaCUESafe -v`, with `cue` v0.17.1.

| Set | Size | Read safe |
|---|---|---|
| LP2-103 narrowing pairs and 2 `close()` pairs | 20 | 0 |
| Seeded widening pairs | 14 | 14 |
| Seeded mutations (PCG seed 2, 104) | 500 | 149 |

For each safe answer the test builds up to 200 distinct values that the old definition accepts and runs them
through the new one with the CUE API. It then runs `cue vet -c -d '#X'` on up to 6 of them against both files.
No safe answer rejected a value. LP2-103 pairs with imports are not sampled. The test also compares every pair of
its scalar expressions that has a `!=` against every one of its JSON atoms, which found that `Subsume` accepts other kinds through a `!=`.

Limits. The values are sampled, so this is a test and not a proof of the rules. Pattern constraints, struct
disjunctions and calls other than `close` are not read, so 3 of the 14 other LP2-103 pairs stay unknown.
