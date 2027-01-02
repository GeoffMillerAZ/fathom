LX-49 verdict: MISS

MISS. Q1 to Q7 still need the T109-R6 design ruling and the graph comparisons.
The no-test query and lower-bound proofs also remain open. The Q8 to Q14
measurements below cover only the named exports and fixed labels. LX-40
and LX-54 remain open. No new holdout was run.

# LX-49 relationship rows and the SQL kit

## 1. Count before build (C1 to C6)

C1 to C5 retain the original pre-build count from main `3796c709`. C6 is the RS-5 recount from main
`26521f2cda23fc5a679f84b5d7c2329438829c47`. It used `fathom-lang deps` with default flags and no
`-trust-unmeasured` over the same 14 pinned Go, Python and TypeScript subjects, every tracked `.go`,
`.py`/`.pyi` and `.ts`/`.tsx`/`.mts`/`.cts` file, and the same corpus manifests. All 13,501 files had one
extract and deps result; extract reported zero errors and zero skips. C1 and C2 remain JSON proxies (B7
checks them against the built positions).

- C1 binding: references (no `strategy`, not `docker.base_image`) whose `to` equals one or more same-file
  symbols' `key` or `name`; numerator: exactly one symbol. The numerator equals the count with a
  non-empty `to_key` in every subject.
- C2 caller: references with a non-empty `from`. Go, Python and TypeScript are code dialects (no
  `DocResult`), so the caller is its node and all bind (E2b). The key-unique share is the share a
  join on `from` = `key` would get right: R1's size.
- C3 span: symbols with `end_line >= line > 0`.
- C4: files with a repeated `(path, key)`, over files read.
- C5: files with `incomplete` false and no skip. A reader report, not completeness.
- C6: deps files with `complete`. Five TypeScript paths (`[...slug]`, `(doc)`) are refused by `deps`
  as input and count as not complete.

| subject | files read | C1 binding | C2 caller | C3 span | C4 dup-key files | C5 no failure, no skip | C6 deps complete |
|---|---|---|---|---|---|---|---|
| go/cli | 737 | 1791/1791 = 100.0% | 33202/33202 = 100.0% (key-unique 33202/33202 = 100.0%) | 9158/9158 = 100.0% | 0/737 = 0.0% | 737/737 = 100.0% | 687/737 = 93.2% |
| go/cobra | 36 | 455/455 = 100.0% | 3165/3165 = 100.0% (key-unique 3165/3165 = 100.0%) | 775/775 = 100.0% | 0/36 = 0.0% | 36/36 = 100.0% | 0/36 = 0.0% |
| go/prometheus | 618 | 3000/3000 = 100.0% | 58724/58724 = 100.0% (key-unique 58712/58724 = 100.0%) | 15833/15833 = 100.0% | 4/618 = 0.6% | 618/618 = 100.0% | 417/618 = 67.5% |
| python/django | 2820 | 3179/3869 = 82.2% | 126655/126655 = 100.0% (key-unique 124386/126655 = 98.2%) | 61735/61735 = 100.0% | 290/2820 = 10.3% | 2820/2820 = 100.0% | 776/2820 = 27.5% |
| python/fastapi | 1175 | 595/611 = 97.4% | 10910/10910 = 100.0% (key-unique 10726/10910 = 98.3%) | 9705/9705 = 100.0% | 44/1175 = 3.7% | 1175/1175 = 100.0% | 216/1175 = 18.4% |
| python/flask | 83 | 102/113 = 90.3% | 3290/3290 = 100.0% (key-unique 2884/3290 = 87.7%) | 2009/2009 = 100.0% | 25/83 = 30.1% | 83/83 = 100.0% | 3/83 = 3.6% |
| typescript/blueprint | 979 | 2654/2842 = 93.4% | 30836/30836 = 100.0% (key-unique 30610/30836 = 99.3%) | 12523/12523 = 100.0% | 38/979 = 3.9% | 979/979 = 100.0% | 3/979 = 0.3% |
| typescript/fp-ts | 271 | 1426/1694 = 84.2% | 16202/16202 = 100.0% (key-unique 15048/16202 = 92.9%) | 9676/9676 = 100.0% | 91/271 = 33.6% | 271/271 = 100.0% | 0/271 = 0.0% |
| typescript/headlessui | 364 | 1168/1327 = 88.0% | 17316/17316 = 100.0% (key-unique 16175/17316 = 93.4%) | 4303/4303 = 100.0% | 27/364 = 7.4% | 364/364 = 100.0% | 3/364 = 0.8% |
| typescript/nest | 1673 | 456/490 = 93.1% | 31668/31668 = 100.0% (key-unique 31148/31668 = 98.4%) | 15695/15695 = 100.0% | 63/1673 = 3.8% | 1673/1673 = 100.0% | 501/1673 = 29.9% |
| typescript/react-bootstrap | 266 | 101/103 = 98.1% | 6509/6509 = 100.0% (key-unique 6479/6509 = 99.5%) | 2078/2078 = 100.0% | 2/266 = 0.8% | 266/266 = 100.0% | 0/266 = 0.0% |
| typescript/rxjs | 759 | 555/592 = 93.8% | 40019/40019 = 100.0% (key-unique 38914/40019 = 97.2%) | 8824/8824 = 100.0% | 126/759 = 16.6% | 759/759 = 100.0% | 265/759 = 34.9% |
| typescript/typeorm | 3316 | 336/345 = 97.4% | 54457/54457 = 100.0% (key-unique 53729/54457 = 98.7%) | 23890/23890 = 100.0% | 61/3316 = 1.8% | 3316/3316 = 100.0% | 1/3316 = 0.0% |
| typescript/zod | 404 | 678/761 = 89.1% | 20363/20363 = 100.0% (key-unique 18704/20363 = 91.9%) | 7767/7767 = 100.0% | 67/404 = 16.6% | 404/404 = 100.0% | 0/404 = 0.0% |
| **go** | 1391 | 5246/5246 = 100.0% | 95091/95091 = 100.0% (key-unique 95079/95091 = 100.0%) | 25766/25766 = 100.0% | 4/1391 = 0.3% | 1391/1391 = 100.0% | 1104/1391 = 79.4% |
| **python** | 4078 | 3876/4593 = 84.4% | 140855/140855 = 100.0% (key-unique 137996/140855 = 98.0%) | 73449/73449 = 100.0% | 359/4078 = 8.8% | 4078/4078 = 100.0% | 995/4078 = 24.4% |
| **typescript** | 8032 | 7374/8154 = 90.4% | 217370/217370 = 100.0% (key-unique 210807/217370 = 97.0%) | 84756/84756 = 100.0% | 475/8032 = 5.9% | 8032/8032 = 100.0% | 773/8032 = 9.6% |

Totals: Go 1,391 files, 95,091 references, 8 symbols in 4 files share a key; Python 4,078 files,
140,855 references, 6,672 same-key symbols; TypeScript 8,032 files, 217,370 references, 5,144 same-key
symbols. On the recount instrument, Go's C6 is 1,104/1,391; the first reading's Go count was zero.

C6 recount: 2,872 / 13,501 = 21.2725% (21.3%), above the fixed pooled 20% floor. Language shares are
Go 1,104/1,391 (79.4%), Python 995/4,078 (24.4%) and TypeScript 773/8,032 (9.6%). The floor is pooled;
the per-language shares are descriptive and do not gate it. The population includes the three registered
coverage holdouts (Django, Nest and Zod; 4,897 files), as fixed before F197 identified their overlap.

Python C6 decreased by 19, from 1,014/4,078 (24.9%) to 995/4,078 (24.4%). All 19 net decrease is in
Django (795 to 776); FastAPI remains 216 and Flask remains 3. This subject-level shift is the observed
cause of the aggregate Python decrease. The prior reading has no file-level Python receipt, so the
particular 19 paths and their individual causes cannot be attributed.

### Decision at the floor (T109-R1)

- Q9 (C1 84.4 % to 100 %), Q10 (C2 100 %), Q11 (C3 100 %): above the floor. Built in this lane.
- Q8, Q12, Q13 read rows only, have no gating count, and C5 sets their baseline (100 % on every
  subject). Built in this lane.
- Q1 to Q7 clear the fixed pooled C6 floor: 21.3%. They are not built yet. Under T109-R6, the lane
  submits their design addendum for an architect ruling before any build. The LX-49 plan row remains
  open on LX-40 and LX-54; those prerequisites do not hold this query slice back. E6 rules b to e
  apply only to Q1 to Q7 and are specified in that addendum.
- C7 and C8 (fileclass, fingerprints) are outside this C1-C6 count and remain separate measurements.

## 2. What was built (Q8 to Q14)

- E1, E2: `lang.Result.Joins` (not in the JSON document) holds, per reference, unresolved reference and fact, the
  position in the sorted symbols it joins to, -1 for none. fill records each element's origin (the node for a call,
  the entity name for a document entry); `sort` keeps the stable sort's permutation (`stableWithPerm`, the same
  order `sort.SliceStable` gives); `setJoins` maps them after the sort. `to_i` is the one symbol whose key or name
  is `to` when `to_key` is set. A code reference's `from_i` is its node's symbol, never null. A document entry's
  `from_i` and `entity_i` are null unless its name matches one symbol. A native (pack) extractor's elements join
  the one symbol with their key, null when several share it. The supervised child carries Joins on its wire, so
  supervised and in-process rows are byte-equal (the rows golden test checks it).
- D3: rows version 2. Reference rows add `to_i`, `from_i`; unresolved rows `from_i`; fact rows `entity_i`; a new
  `site` row per entry of a reference's `lines` (or one at its `line`, null when 0). Schema and goldens regenerated.
- E3, E4, E5, E8, D5: `fathom-lang rows [-engine sqlite|duckdb] [-file PATH]` prints the kit from one Go table
  definition (`kitTables`): the load, a view per row kind (a zero `line`/`end_line` loads as NULL; `incomplete`
  loads as `reader_failed`) and the query views. Only positions bind a reference. An unbound target matching a name or key marks uncertainty. `TestSQLKitMatchesRowsSchema` holds the
  definition to `rows.schema.json` with no engine.
- E6: `lower_bound` on every answer row. Rule a (reader failure, skip, no result) over the answer's scope; rule f
  for Q9; Q10 adds a reference with an unknown source in the file; Q11 adds any unknown span in the export. A file
  absent from the export is outside every scope: the kit cannot see it without E9's skip rows.
- E7: Q8's column is `match`, the target text as the dialect writes it.

- Q14 groups token-identical Go bodies with at least 50 normalized tokens.
  [LX-49a](lx-49a-go-identical-bodies.md) records the independent scanner check.

The separate dependency rows v2 producer carries tree skips under T110-R6
and T112-R6. The SQL kit still lacks the dependency queries that consume
them. Q1 to Q7 and E6 rules b to e await the T109 design ruling. LX-44
provides file classification, with the no-test query still outstanding.

## 3. Bars

| Bar | Minimum | Result |
|---|---|---|
| B1 join rule | 10,000 trees, at least 1,000 per category | PASS: 10,000 generated Go trees, 90,050 references (20,484 bound); repeated keys 8,049 trees, cross-file calls 4,613, ambiguous names 5,034, skipped or unread files 6,595; 0 mismatches (`TestRowsJoinRuleGenerated`). Expected values come from the exported rows: `to_i` by the E2 rule, `from_i` as the same-key symbol whose span holds the reference's line (generated functions never nest). Go only. |
| B2 query labels | 5 positives, 5 negatives, 3 lower-bound cases per query | PARTIAL: `TestSQLKitQueriesLabelled`, `TestSQLKitLowerBounds`, `TestSQLKitZeroIsNull`. The first run disagreed on one label, a label error (Go writes a callee with no definition in the calling file bare, `helper`, not `a.helper`); after the correction, 0 disagreements. Q8: 6 positives, 5 empty negatives, 1 lower-bound case. Q9 and Q10: 7 labelled symbols each, Q9 with 2 lower-bound cases. Q11: 7 spans, 1 lower-bound case. Q12: no positive (Go has no unresolved references), 1 lower-bound check. Q13: 2 positives, 2 negatives. Under the per-query minimum for Q8, Q11, Q12 and Q13. |
| B3 engine runs | 2 runs per shipped query, expected answer at least 5 rows | Q8 to Q14 met the row floor on both pinned engines twice. See the engine replay below. |
| B4 closure and cycles | equal the LX-40 views | MISS. The LP2-24 graph recipes have a separate replay. The kit has no Q1 to Q7 views to compare. |
| B5 same-key symbols | 5 fixtures across dialects | PASS: `TestJoinsSameKeySymbols`, 5 fixtures: two Go `init` pairs, Python `@overload` and one-line redefinitions, TypeScript overload declarations. Each pair is distinct positions, no `to_i` binds either, each call from a same-key caller joins its own caller. |
| B6 lower bounds | 50 generated cases per rule a to f | MISS. Rules a and f have 50 generated cases each on both engines, plus 50 clean controls. Rules b to e still need the dependency queries. |
| B7 count proxies | C1 and C2 equal the built values on the full pinned sets | PASS: over the same 13,501 files, read again through the supervised `extract -rows`, built `to_i` counts equal C1 (Go 5,246, Python 3,876, TypeScript 7,374) and built `from_i` counts equal C2 (95,091, 140,855, 217,370). On every reference `to_i` is null exactly when `to_key` is empty, `to_i` names a symbol whose key is `to_key`, and `from_i` names a symbol whose key is `from`: 0 mismatches in 453,316 references. |

## 4. Decisions applied

- D1: post-sort reader positions, null on ambiguity (E2).
- D2: Q1 to Q7 load the deps document, amending the plan row's HLP-15 need. T109-R1 meets the pooled floor;
  the queries remain unbuilt pending the architect's ruling on the T109 design addendum.
- D3: rows version 2 with `to_i`, `from_i`, `entity_i` and one `site` row per site. Tree skip rows belong to the separate dependency export.
- D4: DuckDB runs use an external pinned CLI. See the replay below.
- D5: a new `rows` verb that prints DDL and loads and reads no files. LU-D7 names `rows -ddl`; the proposed amendment
  is in the pull request body, not in a decision record.
- Rulings: every kit join is on positions; key multiplicity never enters a join. Q14 uses positions even when keys repeat.

## Engine replay, 2027-01-01

The tests ran on Darwin arm64 with Go 1.27.3, SQLite 3.53.2
(`modernc.org/sqlite` v1.52.0) and an external
[DuckDB CLI v1.4.4](https://github.com/duckdb/duckdb/releases/tag/v1.4.4)
(`Andium`, `6ddac802ff`). SHA-256 for `duckdb_cli-osx-arm64.gz` was
`9a877f59c7de79a883c1b0718613ee3e46b8ba950ebff711f03bf7325af16599`.
The decompressed executable had SHA-256
`434ce396d5bf992a30f3f90d74d684ba47180ee7498802f56ebddb30c9725320`.
The CLI runs the printed load and views in a fresh database. SQLite
uses the same views over lines inserted through the pinned driver.

`TestSQLKitCorpusSQLite` and `TestSQLKitCorpusDuckDB` each ran twice on
the Cobra development pin with `FATHOM_LX49_ROWS` set to the full 36-file
Go export. All four runs matched
the Go computation for Q8 (176 rows) and Q9, Q10 and Q11 (775 each).

`TestSQLKitUnresolvedAndStatus` used supervised extraction on labelled
MSBuild projects and a malformed Bazel file, plus a binary and a missing
file. Both engines twice returned all five expected Q12 reasons, including
two wildcard occurrences, and all seven expected Q13 file statuses.
Five clean files stayed out. These are fixed source labels.

`TestSQLKitQ14Corpus` reads a complete Go export from
`FATHOM_LX49_GO_ROWS`. The inputs were supervised `extract -rows` on every
tracked Go file at two [development pins](lx-54-fingerprints.md#count-before-build).
The CLI project had 737 files, 11 groups and 24 members. Prometheus
had 618 files, 37 groups and 113 members. The matching Go grouping
uses the emitted fingerprints and token counts. Each repository is
grouped separately. On both engines, both runs matched all seven output columns for all 137 members.
It does not repeat the independent LX-49a scanner study.

`TestSQLKitQ14IdenticalGoBodies` checks the 49 and 50 token boundary,
repeated keys, verbatim reloads, conflicting positions, non-Go files,
incomplete reads and missing, invalid or overflowing counts on both engines.
A missing or differently versioned DuckDB CLI skips that half of the tests.

### Fan-in and fan-out

In the original SQLite plan each of Q9 and Q10 had four correlated
subqueries. In a race-enabled replay on Cobra, the first Q9 result had
not returned after 609 seconds when the run was stopped. This is a
censored timing. The revised views group references and site counts
by position before joining symbols. `TestSQLKitFanPlan` found zero
correlated subqueries. The two full Q8 to Q11 test runs with the race
detector, including load and Go comparison, took 10.46 and 9.40 seconds
on SQLite and 0.98 and 0.91 seconds on DuckDB. These are local timings.

`TestSQLKitGeneratedLowerBounds` checked 50 generated incomplete files
(rule a), 50 ambiguous targets (rule f) and 50 clean controls on each
engine. The files share names across paths. Repeated unbound references
can match the name, the key or both. The test checks positions, bound
and unbound counts, site totals and both lower bounds. The fixed
`TestSQLKitLowerBounds` cases separately cover skips and missing files.
