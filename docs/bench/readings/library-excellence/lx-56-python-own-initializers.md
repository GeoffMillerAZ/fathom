# LX-56 Python closure-complete fell from 116 to 110 of 1,314. DEP-M2 stays at 223 complete with oracle truth and zero incomparable. F64 confirms the three allowed membership transitions on the installed LX-62 base.

Date: 2026-12-02. Reading only. LX-40 instrument unchanged; DEP-M2 scorer changed (Method 5).

## Method

1. Scratch tree: `lx/LX-40` with the LX-56 commit (67e558686, one commit on `a298e0b52`) applied uncommitted (`cherry-pick -n`). The LX-40 instrument files are byte-identical to the LX-40 reading (digests below). Python subjects only (fastapi, flask, attrs), frozen native truth from the LX-40 verdict run, same pinned corpora.
2. Default kinds: `FATHOM_LX40_NATIVE=WORK FATHOM_LX40_ONLY=NAME go test ./cmd/fathom-lang -run TestClosureNativeAgreement -count=1`, then `python3.13 -I -B -S calibration/oracles/lx-closure/lx40_classify.py WORK`.
3. M5 (post-hoc, outside the verdict): same with `FATHOM_LX40_DEPS_KINDS=import,embed`. Python results are identical to the default run (no Python closure crosses a `config-ref` or `build-input` arc).
4. Before: the LX-40 verdict run (`results-main.json`) and M5 run (`m5/results-m5.json`).
5. Regrade: DEP-M2 commands unchanged (`dep-m2.md` Reproduce, pinned `python3.13`), once on `a298e0b52` (before) and once with LX-56 (after). The scorer (`depbench.Score`) now leaves `implied` edges out of B2 pairing and the B4 comparable and extra counts. Pairing and B4 comparable/extra counts use written operands only, as boundaries do (F23-R1): DEP-M2 grades direct operands, and the LX-40 closure grades implied edges. The edge and evidence census still includes implied edges, so the pooled unknown share falls from 4,069/10,403 (39.1%) to 4,072/11,510 (35.4%) only because 1,104 implied edges were added, with no reader gain. A unit test pins this (`TestScoreIgnoresImpliedEdges`). The change repairs neither baseline gap below.

| Instrument file | SHA-256 |
|---|---|
| `cmd/fathom-lang/closure_native_test.go` | `2fee144637c1092ba76ef2a46390dc446d3dbadfb391d9da3012905d10f435f1` |
| `calibration/oracles/lx-closure/lx40_classify.py` | `3976c13133ae43f8d5e84257b6353bc8b16288ebcb6ce60bf29aa20f2d806753` |
| `calibration/oracles/lx-closure/lx40_closure_native.py` | `4eee4fba88774a47e43b825bd89c90dbaa27e4f7cf32fab053e60f49f9590b8a` |
| `calibration/oracles/lx-closure/lx40_closure_ts.cjs` | `45516a01a72195f99601ad71d9a382f1ad6921255cd85beb30a46006280c8e1e` |
| `calibration/oracles/lx-closure/test_lx40_classify.py` | `166b9f256d7118ddd67b97a3315947159681b2a59219ba287201624844033cd2` |
| `calibration/oracles/lx-closure/lx40_m5_tallies.py` | `4d5269853c54db90bc36807441cbf458cea0bda87680b63366e9bc20a8f2edfc` |
| `calibration/oracles/lx-closure/test_lx40_native.py` | `23351c6a85f02f623ae6fa0a51b545ab4c6343d8bf964dba789c2c6543c632a8` |

## M3 (closure-complete files subset-compared; read complete files)

Read complete files are unchanged (223). M3 misses were 0 and stay 0.

| Subject | Read complete | Exact (before / after) | With residue (before / after) | Residue after | Misses (before / after) |
|---|---:|---:|---:|---|---:|
| fastapi | 216 | 216 / 193 | 0 / 23 | RC5 42 | 0 / 0 |
| flask | 3 | 3 / 1 | 0 / 2 | RC5 3, RC7 44 | 0 / 0 |
| attrs | 4 | 4 / 4 | 0 / 0 | none | 0 / 0 |
| Python | 223 | 223 / 198 | 0 / 25 | RC5 45, RC7 44 | 0 / 0 |

Exact falls because the library closure now carries 89 items the native truth does not hold (library-only, all classified as residue RC5 or RC7). The native instrument runs a seed whose initializer chain reaches no pinned root as `__main__`, with no package context, so for example `docs_src/app_testing/*` has native truth of 0 items. LX-56 decides the package root from the initializer chain alone. The two Flask test-app initializers reach 44 Flask framework files (RC7) through a bare `flask` import in their parent initializer. That is an over-approximation that holds under that test's import path, not a native fact. The classifier's library-side RC5 rule admits any ancestor initializer of the seed by construction, so M3 cannot fail on an implied edge itself: the 0 misses is partly structural. Unclassified items: 0 before, 0 after.

## M4 (closure-complete files)

| Subject | Closure complete (before / after) | Equal | Residue files | Miss files | Unclassified items | Native-only items |
|---|---|---:|---:|---:|---:|---:|
| fastapi | 110 / 107 | 41 / 93 | 66 / 14 | 3 / 0 | 107 / 0 | 143 / 0 |
| flask | 3 / 1 | 3 / 1 | 0 / 0 | 0 / 0 | 0 / 0 | 0 / 0 |
| attrs | 3 / 2 | 2 / 2 | 0 / 0 | 1 / 0 | 8 / 0 | 1 / 0 |
| Python | 116 / 110 | 46 / 96 | 66 / 14 | 4 / 0 | 115 / 0 | 144 / 0 |

Residue after: RC5 20 items in 14 files. Closure-complete share: 116 of 1,314 (8.83%) before, 110 of 1,314 (8.37%) after. The six files that left the closure-complete set now reach a stopper through their own parent initializer, which is correct for the closure of a file inside its own package.

Witness files (library items equal to native items, no library-only or native-only items, read complete, closure no longer complete because the parent initializer's closure carries stoppers):

| File | Native items | Library items | Native-only | Closure complete |
|---|---:|---:|---:|---|
| `src/attr/_config.py` (attrs) | 9 | 9 | 0 | no |
| `fastapi/dependencies/__init__.py` | 41 | 41 | 0 | no |
| `fastapi/openapi/__init__.py` | 41 | 41 | 0 | no |
| `fastapi/openapi/constants.py` | 41 | 41 | 0 | no |

M4 is no longer vacuous for Python: 80 FastAPI closure-complete files now have non-empty library closures, 66 of them equal to native. The largest closure holds only 2 items, so the evidence is small.

M5 (import and embed arcs only, post-hoc): Python identical to the default run on every figure above.

## Historical DEP-M2 regrade before LX-60 (Python direct edges, pinned `python3.13`)

The grade files are the same 1,314 Python files. Before is `a298e0b52` run today with the DEP-M2 commands.

| Subject | Files | Complete (before / after) | With oracle truth | Without truth | Edges (before / after) | `missing-config` (before / after) | B2 inconclusive (before / after) | B1 | B2 | B3 |
|---|---:|---:|---:|---:|---:|---:|---:|---|---|---|
| FastAPI | 1,175 | 216 / 216 | 114 | 102 | 4,817 / 5,828 | 2,132 / 2,132 | 0 / 0 | false / false | false / false | pass / pass |
| Flask | 83 | 3 / 3 | 3 | 0 | 1,068 / 1,111 | 681 / 684 | 0 / 0 | pass / pass | pass / pass | pass / pass |
| attrs | 56 | 4 / 4 | 4 | 0 | 449 / 499 | 268 / 268 | 0 / 0 | pass / pass | pass / pass | pass / pass |
| Pooled | 1,314 | 223 / 223 | 121 | 102 | 6,334 / 7,438 | 3,081 / 3,084 | 0 / 0 | false / false | false / false | pass / pass |

B4 (before / after, after with implied edges left out): comparable local edges 131 / 131, extra 0 / 0 (FastAPI 95, Flask 12, attrs 24 both times). Pooled unknowns 4,069 / 4,072 and evidence 10,403 / 11,510 (implied edges add 1,104 edges, Flask adds 3 unknowns). Without the scorer rule, B2 was inconclusive for 162 implied edges (FastAPI 157, Flask 3, attrs 2) and Flask and attrs B2 failed.

Complete share (all files): 223 of 1,314 (16.97%) before and after. With oracle truth: 121 of 1,314 (9.21%) before and after. LX-56 causes no drop in complete share. Missing 0, wrong 0, extra 0 before and after.

Findings:

1. F1 No drop from LX-56. Complete count is 223 in both runs, per subject FastAPI 216, Flask 3, attrs 4.
2. F2 Pre-existing, not LX-56. FastAPI has 102 complete files with no oracle truth, so B1 and B2 (which need truth for every complete file) are false on `a298e0b52` and after. Cause: `62c07131c` (declarative from-list resolution) raised FastAPI complete files without regrading DEP-M2. Those 102 were admitted on the separate COV instrument (`TestCOVPythonFromListDevelopment`, "all 102 gains graded, B1/B2/B3 pass"). `dep-m2.md` predates it, so its B4 baseline moved too (pooled `dynamic-import` 1,490 to 988, unknowns 4,571 to 4,069, evidence 10,905 to 10,403; FastAPI `dynamic-import` 1,159 to 657, unknowns 3,291 to 2,789). The capability evidence on this historical baseline records 121 with oracle truth.
3. F3 Fixed. The scorer ignores implied edges (see Method), so B2 inconclusive is 0 again and Flask and attrs B1-B3 pass as before.
4. F4 New `missing-config` causes, counts only. 3 unknowns in 3 Flask files: a subpackage directory with no `__init__.py` under a package (`src/flask/sansio`). FastAPI 0, attrs 0. No tests-directory or scripts-beside-package cause appears. Implied edges added: FastAPI 1,011, Flask 43, attrs 50.
5. F5 COV proof was withheld on the historical baseline. `TestCOVPythonFromListDevelopment` is opt-in. Its dispatch pin for `cov_python_pyright.py` was already stale on `a298e0b52` (since `e6266dd5d`), and the integrator confirmed a driver digest mismatch (F27-R3): the COV test pins the reviewed driver content at `174b7652f` (SHA-256 `a8366f24b2b86ef0cde923cb0bdef1c09442f1eef958508791eb30f93607bd77`), the driver first drifted at `b7e83fdb1` (`d7a027197b810dd43673e1daca10ba14666533126b8b56fe338260ff5c5d316e`), and from `e6266dd5d` through this base it hashes `fdd36dc403711bd761088bf5008ae48446d24275fbde184be6a6420ffcf016a1`. I ran the proof with the earlier pinned file in scratch and restored the tracked file. That scratch run gave B1/B2/B3 pass, 102 gained, 0 lost, 0 ungraded and `changed-evidence=3`, an old-rule count with no file list. Replaying the new comparison on those scratch observations (`cov2`) against the frozen baseline gives counted 3 (the 3 Flask files of F4 and F6), altered 0. The scratch run was development evidence. LX-60 restored the reviewed pin, and the independent rerun below uses that pin.
   The rule gains exactly one allowed and counted transition (F27-R2): a new package-membership unknown (the `missing-config` LX-56 emits for an undecidable package root, no operand, line 0) on a file that was already incomplete and that native truth confirmed. The frozen observations stay. Controls that need no frozen corpus: the same change on a formerly complete file fails and lists the file, and any change to written-edge evidence fails (`TestCOVPythonMembershipOnCompleteFileFails`, `TestCOVPythonWrittenEdgeChangeFails`).
6. F6 Native confirmation of the three counted Flask files (`src/flask/sansio/app.py`, `blueprints.py`, `scaffold.py`). Frozen LX-40 native truth (`truth/flask.json`): 14 Flask files have native results (not gaps): 12 with empty closures and two nonempty witnesses, `src/flask/logging.py` and `tests/test_logging.py`. 69 are gaps (62 `native-gap:unresolved-relative-import`, 7 `native-failure:ImportError`). Each witness closure contains all three files and `src/flask/__init__.py` (0 exceptions): the interpreter loaded them as members of `flask` beneath its initializer. The three files are themselves `native-failure:ImportError` gaps with 0 items: `src/flask/__init__.py` is a regular initializer, `src/flask/sansio/` holds 3 modules and a README and no `__init__.py`, and the native seed needs every parent directory to hold one, so it falls back to `__main__` with no package context. They are package members whose root the reader cannot decide from initializers alone, and no native result contradicts it. 3 of 83 Flask files, 3 of the 7 Flask `native-failure:ImportError` gaps. All three were incomplete in the baseline (complete: 0 of 3).

7. F7 Hardening after review (F19-R2, F23-R1). The reader now treats an initializer that lists as regular but denies open, or that is a special file, as an undecided package root (line-zero `missing-config`, no implied edges, not complete), without opening a special file. A top-level package named like an interpreter module (the `pythonRuntimeModule` boundary, checked on the topmost package directory wherever it sits, so `src/sys/m.py` is undecided as `import sys.m` is in CPython 3.13 with `PYTHONPATH=src`; a regular nested `p/sys` stays decided) also leaves the root undecided, as for written imports. A resolver or declared edge can no longer mark an edge implied, an `__init__.py` entry that is a directory is a namespace (not special), and boundaries treat an implied record with an operand, a line or a target that is no ancestor `__init__.py` (including a root initializer, a self edge or a non-Python file) as unverified. No frozen LX-40 Python subject changes: fastapi, flask and attrs hold no special or unreadable `__init__.py` (checked with `find -type p/s`, `! -type f` and `! -perm -u+r` over all three trees), their top-level packages are `fastapi`, `tests` and `typing_tests` (none a runtime name; flask uses `src/flask`), and they run no resolver. The numbers above are unchanged. The final code was replayed on the unchanged LX-40 instrument at base `9547f796b`: `compare/` and `unknowns/` are byte-identical to this reading's run for fastapi, flask and attrs. First 16 hex of SHA-256, compare: fastapi `d8f9e15fddaffad0`, flask `4fca64cbc465b8a8`, attrs `7bbe8fa5bac8cebc`. Unknowns: fastapi `aafaf1093b929015`, flask `d5f4bf567c74fbcc`, attrs `9a7ffd58513a5902`.

Artifacts (scratch, ignored): `workspace/lx56/main`, `workspace/lx56/m5` (compare and results), `workspace/lx56/dep-m2/reading.log` (before the scorer rule), `reading-fix.log` (after) and `reading-base.log`, `workspace/lx56/cov2` (COV run), `workspace/lx56r2/main` (the LX-40 replay of the final code, run by the fix writer).


## Earlier independent F27 rerun before LX-62

The public LX-60 commit was `ea515cd8ea8954c1902034f3d81394231e5975a2`. The integrator ran the public
development instruments under race on `14daad03e1a6de862c509c9363d3968d30147da3` before and
`4baba0b8ce7849f21e71b9c22954f11d64992b4b` after. The actual driver blob on all three commits hashes
to the reviewed SHA-256 `fdd36dc403711bd761088bf5008ae48446d24275fbde184be6a6420ffcf016a1`.

| Measure | Before LX-56 | After LX-56 |
|---|---:|---:|
| DEP-M2 complete files with oracle truth | 223 of 1,314 | 223 of 1,314 |
| DEP-M2 complete files without oracle truth | 0 | 0 |
| Complete FastAPI files with oracle truth | 216 of 1,175 | 216 of 1,175 |
| Missing, wrong or extra written complete edges | 0 | 0 |
| COV closure-complete files | 116 of 1,314 | 110 of 1,314 |
| COV changed written edges, losses and ungraded gains | 0 | 0 |
| COV permitted membership unknowns | 0 | 3 |

DEP-M2 B1 to B3 pass in both runs. COV grades all 102 gains against the frozen observations and
counts only the three native-confirmed Flask files listed above. The controls for a formerly
complete file and a written-edge change both reject those mutations. Before and after COV
summary digests are `e5f887d6bba91a623988c61d6fcc3d38af48f38c4648a283ecdb8a5556b88879` and
`86877a6e922cbabdfc882194902eb1997b063579c173141181d3aad8e4aa5027`. The LX-40 Python view debt
stays on its separate reread.

## Integrated F64 comparison after LX-62

The before-side moved because LX-62 replaces unresolved import placeholders with `outside-tree` facts. The current reference is the exact parent `a1d6ca59cbffc210c88cb38f134d0704f80c68bb`. The LX-56 implementation read is `a18fd7315625a0049079339589780f74b0f4d5b2`. The original frozen observations and the archived pre-LX-62 F27 observations remain intact. The three corpus pins, reviewed Pyright driver, native truth and F27 evidence checks remain in force. The [source-bound reference and receipt digests](lx-56-f64-reference.json) name both comparisons.

1. The archived F27 before-side at `14daad03e1a6de862c509c9363d3968d30147da3` already includes the LX-60 correction. It is the frozen pre-LX-62 evidence for the first comparison. The primary, repeat and relocated views each contain 1,314 files. Each has exactly 2,317 builtin unresolved placeholders in 909 files replaced by same-file, same-line `outside-tree` records for the same top-level name. Every remaining edge and unknown, the complete-file identities and the pinned truth agree. An omitted replacement fails the reconciliation. The older historical baseline in the preceding section still records the original 102 graded gains.
2. The exact LX-62 parent and LX-56 implementation have the same 223 complete files and the same written edges in every view. LX-56 adds 1,104 ancestor initializer edges in 628 files. The unchanged F27 comparison counts only the three native-confirmed Flask cases in `flask/src/flask/sansio/app.py`, `blueprints.py` and `scaffold.py`, all incomplete on both sides. Its two existing controls reject a formerly complete file with a new membership unknown and a changed written edge. Closure-complete reads 116 to 110. DEP-M2 B1 to B3 pass on both sides with identical primary and relocated oracle data.

LX-56 verdict: PASS on the earlier M3 and M4 reading and four native witnesses, with the integrated COV comparison independently verified under F64.
