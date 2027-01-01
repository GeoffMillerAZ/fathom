# LP2-24: closure rows and recursive SQL recipes

`closure -rows` prints header, node, arc, stopper and coverage rows. `compose.WriteGraphRows` writes them.

## Replay on 2027-01-01

Run `go test -race -count=1 -v ./cmd/fathom-lang -run '^Test(Recipe.*|PathsReach|PathsCoverageOnly)$'`
with DuckDB on PATH. The corpus uses every file in the three graph fixtures and the cookbook tree as a seed in both directions.

| Engine | Not reached | Unknown | Paths |
|---|---:|---:|---:|
| modernc.org/sqlite v1.52.0 | 12 | 64 | 11 |
| DuckDB v1.4.4 (Andium) 6ddac802ff | 12 | 64 | 11 |

Both engines returned the node IDs of the corresponding `closure` walk. Each path included
the verb's steps at the same length. A unique two-hop path beside a branch returned
exactly the three expected rows. A skipped symlink used as a forward seed or encountered
in the reverse scan produced a `not-read` stopper, `unvouched` coverage and an `unknown`
answer for an absent file.

The [Darwin arm64 DuckDB CLI](https://github.com/duckdb/duckdb/releases/tag/v1.4.4)
came from `duckdb_cli-osx-arm64.gz` with SHA-256
`9a877f59c7de79a883c1b0718613ee3e46b8ba950ebff711f03bf7325af16599`.
Only the matching CLI version and source revision count toward this reading.

`TestRecipeNegativeJoinsCoverage` rejects a zero-count absence claim, a query that
only displays the coverage state and a guard on a different table alias. The cookbook
guard requires the joined coverage row to be vouched before answering in the negative.

For LP2-27, a README also gives an `unsupported-construct` stop. `TestPathsCoverageOnly`
isolates the coverage rule on two fully read TypeScript files. With imports alone the
answer is `no`. Adding `embed` leaves the graph complete with zero graph stoppers
but changes the answer to `unknown` solely because embed coverage is unvouched.

## Limits

- The corpus is the test fixtures. No pinned external corpus subject ran.
- The negative check reads the SQL text of the cookbook graph recipes. It does not parse SQL.
- A stop code outside the coverage code set, such as `directory-dependency`, reads `unvouched`.
