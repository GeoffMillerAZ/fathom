LP2-93 verdict: FAIL

# LP2-93: read SQL with PostgreSQL's own grammar

**Not merged.** The work is saved as patches on issue #449. Two of the three clauses of the bar were not met on 2026-12-24, and nothing was measured against a server.

| Clause of the bar | State |
|---|---|
| The notices of every embedded part are in `THIRD-PARTY-LICENSES.txt` | Not met. The parts were not listed or checked. |
| `check` agrees with a PostgreSQL 17 server on at least 0.98 of the statements | Not measured. No server was started. |
| The reader stays opt-in, so the package budget holds | Met in the patches, as `pkg/lang/postgres`. |

## What the patches do

The author's own numbers, not graded by anything independent:

- `check` reads eight public repositories with the grammar of libpg_query for PostgreSQL 17. Four false alarms are known: two on PostgreSQL 18 syntax and two on `\gset` in the middle of a line.
- `fingerprint` gives a value to 372 of 375 tables, 63 of 63 views, 60 of 60 indexes, 14 of 14 types and 272 of 416 functions.
- Which tables a statement reads and changes is new. A statement that does not say reads unknown.

## Why it waits

- `github.com/wasilibs/go-pgquery` has no tagged release. The patches pin a commit of 2026-12-22.
- It embeds PostgreSQL and libpg_query code as WebAssembly, adds about 2.5 MB to the binary and about 1.5 s to the first SQL file.
- It raises `google.golang.org/protobuf` and `golang.org/x/sys` for the whole module.
- It reads PostgreSQL only. Files of another dialect read as errors.

## Revisit when

- the dependency tags a release, or
- a user of the library needs to know which tables a PostgreSQL migration reads or changes, and the current reader cannot say.

Then list the notices first, and grade `check` on a throwaway server without a network, because running the files executes them.

## What this found in the shipped reader

A function that returns a named type also gives a symbol named after that type. Some functions give no symbol, and procedures never do. That is LP2-136 and does not need this grammar in the product.
