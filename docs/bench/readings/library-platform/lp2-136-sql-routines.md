# LP2-136: SQL functions and procedures

Read on 2026-12-24. Test: `TestSQLRoutinesAgreeWithPostgresParser`.

## Oracle

libpg_query for PostgreSQL 17 through `pg_query_go` v6.2.5, in
`calibration/oracles/lang-library/lp2-136`. It only parses. No SQL ran and no server started.
The record is one JSON file per project in `record/`. It holds each graded file's path, the first
16 hex digits of its SHA-256 and its routines as `name:line`.

## Corpus and rule

Five public projects at the commits in `subjects.json`. Every `.sql` file of each.
A file is graded when libpg_query parses it whole. No sampling.

## Result

| Project | `.sql` files | Graded | Native | Printed | Found | Unknown |
|---|---|---|---|---|---|---|
| timescaledb | 694 | 260 | 211 | 211 | 211 | 0 |
| pgtap | 56 | 14 | 396 | 396 | 396 | 0 |
| postgrest | 32 | 18 | 272 | 272 | 272 | 0 |
| postgres | 861 | 348 | 819 | 819 | 819 | 0 |
| pg_partman | 242 | 30 | 73 | 73 | 73 | 0 |
| total | 1885 | 670 | 1771 | 1771 | 1771 | 0 |

Native procedures: 82 (17, 0, 1, 64, 0). Every printed routine is native with the same name
and first line. No type name is printed as a symbol (checked: void, bool, boolean, integer,
bigint, setof).

## To run

Fetch each project at its commit into `DIR/<name>`, then:

    LP2136_CORPUS=DIR go test ./internal/extractor -run TestSQLRoutinesAgreeWithPostgresParser -v

Without `LP2136_CORPUS` only the hand-written fixture is read.

## Not proven

- The 1215 files libpg_query does not parse whole are not graded. Many use psql commands
  or hold errors on purpose.
- MySQL, T-SQL and Oracle routines have unit cases only. No oracle read them.
- A routine inside a string or a `DO` block is out of scope.
