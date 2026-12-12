LX-43e verdict: MISS (N43e-B1: Python 23 false yes of 424 reviewed)

# LX-43e review syntax reading

Admitted as delivered: Go, JavaScript.

`fathom-lang review` gains E3, the `syntax` section: a changed file whose old side counts no syntax error and
whose new side counts one, both decided and in the same dialect, and an added file with an error whose content
the old tree does not hold. `properties.new_syntax_error` reads `yes` when the list is not empty and `unknown`
otherwise, never `no` (N43e-D8). The note is `LX-NOTE-43e` (decisions N43e-D1 to D9) under rulings F180 and F183,
amended by F213 after a reading: the outcome rule for a false `yes` (R3) and N43e-D4 for Go (R5). Python is not
admitted, so the row stays open with its three-dialect text. Python enters by a ruling with its own reading of
N43e-B1. N43e-B6, a holdout, is owed and was not run.

Product: `197ae6223` (feat) on public main `2883be8eb`. Delivered binary: `fathom-lang` built from that tree with
go1.27.4, sha256 `30a059a9a1f1560f1459d3442f8403ad0afc40f471bf8762619f3e6ac7dbff20`.

## Count before build (N43e-B1 members)

Sealed at 2026-12-12T13:30:22Z before any review output existed, by
[`count.py`](../../../../calibration/oracles/lang-library/lx43e-review/count.py) (sha256 `440f1c62…dfff1`, unchanged
since) with the native tools and the `check` binary of public main `c219d4761`. The count was taken with Python
admitted (the note's list before F213-R3). F213-R1 keeps it as the figure of record: the reader, the `check` verb
and the grammars are unchanged between `c219d4761` and the delivery base `2883be8eb`.

| Dialect | LX-3 corpus | LX-43a pool | Members | Minimum |
|---|---:|---:|---:|---:|
| Python | 424 | 78 (31 added, 47 changed) | 502 | 200 |
| JavaScript | 686 | 1,172 (1,049 added, 123 changed) | 1,858 | 200 |

A member is a file whose new side is decided and accepted by the native tool (CPython 3.13.17 `ast.parse`, Node
v26.10.0 `--check` in the authored mode) and whose old side, if any, is decided and counts zero. A new side
byte-identical to an original LX-3a enrolled does not count.

## Bars

| Bar | Result |
|---|---|
| N43e-B1 Python | FAIL, so not admitted: the `check` binary counts an error on 23 of the 424 corpus members, each a file E3 would list with Python admitted (all duplicate-operator mutants of the fastapi pin, `x: T = v` read as `x: T == v`). For the 78 pool members the zero is derived from the check's counts and was not observed on a review build. As delivered E3 lists no Python file. |
| N43e-B1 JavaScript | PASS: 0 false yes. E3 lists none of the 1,858 members (686 corpus, 1,172 pool), each reviewed on the delivered binary. |
| N43e-B1g Go | By construction. The delivered binary was built with go1.27.4 and the native pin is Go 1.27.4 `go/parser` (lx-3-check.md), the same parser. `TestReviewSyntaxGoVerdictIsTheGoParser` pins that the Go count E3 reads equals `go/parser`'s error count with every error. |
| N43e-B2 | PASS: 0 differences on 6,526 pairs (484 pool, 6,042 corpus). Files of admitted dialects with an error count above zero on a decided side: Go 1,630 and JavaScript 1,354, each over the minimum of 100. From the pool alone: Go 0, JavaScript 0. |
| N43e-B3 | Reported, no line. Corpus pairs whose new side the native tool rejects that E3 lists: Go 1,630 of 1,630, JavaScript 1,354 of 1,362, Python 0 of 1,518 (not admitted). No pool file is listed, so no pool old side is graded. |
| F213-R6 c (Go) | 0: of the 1,630 listed Go files (all corpus; the pool lists none), none has a new side `go/parser` accepts. The 422 Go mutants `go/parser` accepts are all unlisted. |
| N43e-B4 | PASS: `TestReviewSyntaxFixtures` (cmd/fathom-lang) holds every fixture of the note, plus Go cases for R5 and a Python file (not admitted). |
| N43e-B5 | Owed to the receipt run of the full gate. |
| N43e-B6 | Owed, not run here (F213-R6 f). |

## B2 and B3 run

One run of [`compare.py`](../../../../calibration/oracles/lang-library/lx43e-review/compare.py) on 2026-12-12 from
15:20:52Z to 15:45:46Z, read by `aggregate.py`. Populations:

- The LX-43a pool, all 484 pairs (`pool.tsv`, sha256 `76ac10a3…0e22f6`), each pair materialized from bare clones
  with `git read-tree` and `git checkout-index`.
- The LX-3 corpus pairs of Go, Python and JavaScript: an original the native tool accepts as old and each of its
  mutants as new, regenerated at the LX-3a pins by `lx3-check/replay.py`. All 6,821 regenerated cases match the
  published per-case receipt (sha256 `be235274…5317ac`) in identity and digest. The native re-grades disagree with
  the receipt on 0 cases, Go included. This gives 2,052 Go, 1,942 Python and 2,048 JavaScript pairs. The eight
  mutants of the one JavaScript original the native tool rejects are not paired.

The instrument found 4,839 decided Go sides and 5,391 decided JavaScript sides (735 and 1,295 of them in the
pool). It left out no candidate file. 61 pool pairs hit a limit, each an oversize file, and none of those files
was a changed or added candidate. No second reading failed or was abandoned (`header.failures` with source
`syntax`: 0). `new_syntax_error` read `yes` exactly when the list was not empty on every pair (N43e-D8).

The eight rejected JavaScript mutants E3 leaves unlisted read clean on both sides in `check` (six at one pin and
two at another: token truncation, delimiter deletion and one operator duplication). They are misses of the check
itself, the detection LX-3 measures, and not differences: B2 compares E3 with the check.

## Round 2 (r1 FIX)

The foreman's review of `7fcae655e` found two defects, fixed on top of it without rewriting the reviewed
commits.

- F1, binding. E3 decided an added side by the delta's new hash while its verdict came from the bytes of a
  second file read. A side now counts only when the bytes its check read hash to the delta's identity for that
  side, for an added file and for both sides of a changed file, before the first verdict
  (`reviewBound` in `pkg/lang/view/review.go`). A side read as other bytes is withheld and reported in the
  header with source `syntax` and reason `source-not-delta`. `TestReviewSyntaxBindsToDelta` holds a stale
  added snapshot and a stale side of each kind of a changed file, and checks that every other section equals
  that of the same input with no E3 observation. `TestReviewSyntaxReadsAreBound` checks that a stable tree
  withholds nothing.
- F2, budget. The second readings ran before the dependency reads, under the same deadline, so a slow second
  reading could cost dependency rows (N43e-D6). They now run after every incumbent read
  (`cmd/fathom-lang/review.go`). `TestReviewSyntaxDeadlineStopsE3Alone` reaches the deadline as the second
  readings start: the dependency reads finish, every non-syntax section equals that of a run with time to
  spare, and E3 reports `time-limit` for the side in the header.

Each new control fails when its fix is reverted (logs with `-r2` names).

How the B2 evidence above applies. B1 is not counted again. B2 ran on materialized trees that nothing wrote to
during a review, so on every pair the bytes each side's check read are the bytes the delta hashed. Binding
withholds no side there, and it changes nothing else. The order of the second readings changes no observation
when the deadline is not reached, and no pair of the run hit a time limit (61 hit an oversize limit only). The
predicates the comparer applies (N43e-D4 as amended and N43e-D5) are unchanged, so the run's zero differences,
minimum and B3 shares stand for the corrected product without a rerun. The two new paths, a stale side and a
deadline at the second reading, cannot arise on a stable materialized tree, and they are covered by the
controls above, not by B2.

## Fixtures (N43e-B4)

Each fixture runs through the public command (`runReview`, the real supervised child). The fixtures that need an
incomplete, unobserved or failing second reading use the existing test seam of the second reading
(`injectSecondRead`) inside that child:

- Through the public command alone: a JavaScript original then its mutant, a mutant then its original, two
  mutants, an added clean file, an added file with an error, an added copy of a broken file, a moved file, a Java
  file with an error (not admitted), a TypeScript file with an error (withheld, `unknown`), a Python file with an
  error (not admitted), a file whose dialect differs between sides (a shebang from python3 to node), a Go
  original then its mutant and an added Go file with an error (the Go entries carry `go/parser`'s count).
- Through the seam: an old side that is incomplete (JavaScript, and Go counting zero: F213-R5 f, not listed), a
  side the check reads as `unobserved`, a second reading that fails (JavaScript, and Go on a counted side, each
  reported in `header.failures` with source `syntax`), and no second reading for a file off the list.

`TestReviewSyntaxCases` (pkg/lang/view) holds the decision table, `TestReviewSyntaxAdmittedIsPinned` pins the
admitted list `[go javascript]`, and `TestReviewAloneKeepsTheVerdict` pins the trimmed second-reading request.
The tests that pinned `unknown` follow N43e-D8: `review_test.go`, the cookbook test, and `review_oracle_test.go`,
which records the value (F213-R6 e).

Controls: six mutations of the product each fail the new tests and pass when reverted (the scoped suite).
Dropping the old-count-zero condition, the old-content check or dialect equality fails `TestReviewSyntaxCases`.
Admitting Python fails `TestReviewSyntaxAdmittedIsPinned`. Dropping the Go count clause of R5 fails four Go
fixtures and `TestReviewSyntaxGoVerdictIsTheGoParser`. Skipping the second reading fails five seam fixtures.

## Instrument

[`calibration/oracles/lang-library/lx43e-review`](../../../../calibration/oracles/lang-library/lx43e-review/README.md):

| File | sha256 |
|---|---|
| `count.py` | `440f1c6242f67f566c19bbadf02bb8243115da579cb3bc1a4b655c3dabd7fff1` (the sealed count's) |
| `compare.py` | `df31c34c019554b10277c4cff8fafeed9d6ca36b29c62ed947e532a8db38178e` (updated for F213-R5 and R6 a) |
| `aggregate.py` | `5e5f8379a5733e50e47f66d4a34155c5c27018d4e6866347c0829abfeb11799c` |
| `goparse/main.go` | `4ab949a9b629af3c420766dd1a4da2bbd04ef0d40d47cd90bc2ca7257bdaa8ad` |

The run's results file has sha256 `6bd3d58cf67a91e20aa4af5f7059b403b877959db3690547bdae18be487c2956` and
`aggregate.py`'s output `95c1a3de67bbb4cd674054639561c4f81bffb177894114c3f5f67695ae050f31`. Neither is committed.

## Finding against `check` (F213-R4)

For Python, `check` reports a syntax error, and `-strict` exits 1, on an annotation that compares a subscripted
name, such as `x: List[str] == []`, which CPython 3.13 accepts. T16 counts false alarms on accepted originals only.
The LX-43e count found 23 among 424 accepted mutants. Python's `check` cell stays `proven` under T16 as written.
Whether accepted mutants join that bar is the deferred row LX-3t.

## 2026-12-12 F226 disposition

The earlier strict-exit finding records the F213 behavior. F226 makes Python `check` partial. Python findings are advisory and do not fail `check -strict`. The admitted E3 dialects remain Go and JavaScript. [LX-3t reading](lx-3t-accepted-mutants.md)
