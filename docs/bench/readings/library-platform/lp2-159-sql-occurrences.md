# LP2-159 SQL occurrences against the libpg_query scanner

Bar: identifier ranges equal to the scanner's in every file read, at 1.000, and at least 0.90 of files read, over at
least 300 files of three public projects. The test counts a file toward the read floor only when the scanner also
accepts it.

Result: met. 492 of 500 files were read (0.984). All 492 had equal ranges, 388362 ranges in all.

## Corpus

Every tracked `*.sql` file of each project at the pinned commit, with no sample.

| Project | License | Commit | Files |
|---|---|---|---|
| PostgREST/postgrest | MIT | 0b963dc10163a9c89d5bf3f55a5ce72fd28de8dc | 32 |
| hasura/graphql-engine | Apache-2.0 | 15af404206c3243d4cd88feec1783775ed8425e5 | 354 |
| supabase/supabase | Apache-2.0 | 63971ebcd2869a6f876dd502a2ca4e349fdbd781 | 114 |

## Oracle

`calibration/oracles/lang-library/lp2-159/scan.go` with `github.com/pganalyze/pg_query_go/v6` v6.2.5, in a scratch
module. An identifier is an `IDENT` token or an unreserved keyword. It blanks a leading byte order mark and each line
that starts with a backslash, as the reader passes over them.

```sh
FATHOM_LP2159_INPUT=rows.jsonl go test ./pkg/lang/view -run TestSQLOccurrencesAgreeWithScanner -v
```

The comparison covers the lexer's identifiers. Matching a name against them is covered by the fixtures.

## Files not read

| Reason | Files | Note |
|---|---|---|
| other-dialect | 4 | SQLite, MySQL and SQL Server files |
| unreadable | 3 | the scanner also refused two. The third has a psql command after a statement on one line |
| copy-data | 1 | COPY data lines are not SQL |

## Decisions

- Unreserved keywords are names. Reserved words, type or function name words and column name words are not names
  unquoted. A search for one lists its unquoted spellings as unknown with `keyword-word`.
- A line that starts with a backslash is passed over. The file is still read.
- A dotted name matches identifiers joined by dots. A dollar quoted body that holds every part of it reads unknown
  at each place of the last part.
- A `[` that does not follow a value marks another dialect. So does a backquote. A SQL Server or MySQL file with
  neither is read as PostgreSQL.
