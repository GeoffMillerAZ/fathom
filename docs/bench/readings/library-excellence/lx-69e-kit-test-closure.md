LX-69e verdict: PASS

# LX-69e agentic-kit test closure

F108 and F108a narrow the agentic-kit mirror on base `fbad1de0f`.
The real closure drops the original 49 trial paths and the three
CUE descendants that the projected trial missed. The mirror changes
from 245 to 193 entries. All 171 independent proofs remain.

## Computed closure

| Bar | Reading |
|---|---|
| B1 | Stock `sync-vendor.sh agentic-kit` on the existing vendor pin removes exactly 52 regular files from the tracked mirror and rewrites `third_party/agentic-kit.keep`. The pin, other mirror contents and app-kit are unchanged. |
| B2 | The computed 192-path keep list passes `--check`, including mirror build and vet. Reverse-rewritten vendor comparison passes against the pinned upstream commit. |
| B3 | The real reasons drive `needs -check -written`: 192 regular files, one symlink, 171 proven, 21 declared and unproven, zero absent and unexplained. The 21 include five Go files. |
| B4 | The shared selector finds exactly four retained conformance files. The shell fixture admits an aliased import and rejects comments, strings and an unrelated package's call. Both consumer conformance tests pass under race detection. |
| B5 | The shell fixture keeps independently cited testdata and omits test-only testdata. The absent include of a kept test's embed triggers a check failure that names the missing file. |
| B6 | `go mod tidy -diff` is empty. Both module files are byte-identical to the base. |
| B7 | Exact search for each of the 52 paths outside the mirrors returns no references. |
| B8 | The repository validation and all-plan strict gate qualify the delivery. |

The HK-3 inventory's assignment test cell points to the upstream file at
its recorded vendor pin. No written-path exception was added. Removing
that retention root drops the test's Go dependencies, its schema and
fixture, and the schema's three CUE descendants. The keep script still
closes over retained test imports and verifies their build and vet.

F108a suite comparison uses `go test -race -count=1 -json` on main
and the product tree. Exact named test and subtest event multisets agree
in both suites.

| Package | Run | Pass | Skip |
|---|---:|---:|---:|
| `internal/semantic` | 554 | 548 | 6 |
| `schema/labs` | 125 | 125 | 0 |

The consumer compiles 24 fewer mirrored kit test files. Counts by
kit-relative package are 17 in `foundations/decision`, three in its
`llm` adapter, one in `openai`, two in `typesafe`, and one in
`kits/assignment-kit`. The four conformance tests remain compiled.
The consumer executes none of the removed tests. HK-16 closes because
the removed core decision test carried that import-rewrite assumption.

The mirror is internal distribution content outside the compatibility
surface in `docs/intent/scope.md`. No changelog fragment is required.
