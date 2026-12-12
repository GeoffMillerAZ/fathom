# LX-40d reread: Python MISS and Go default closures empty

All 98 complete Go default closures were empty on both sides. Go met bar 3 on direct arcs only (M3). The reread in section 8 uses the admitted Go reader. Python retains its script-context MISS. TypeScript remains unproven for want of supply. JavaScript meets the nonempty minimum. The original reading follows.

Bar (F33-R2, F28-R4): every tree-complete closure equals the pinned native tree-file closure, per language, with no residue. TypeScript PASS (34 of 34 equal). JavaScript PASS (130 of 130). Python MISS: 126 of 148 graded closures are equal and 22 are unequal (all fastapi), every one by library-only items only (28 items, native-only 0). All 28 are an ancestor package initializer of the seed that the library reaches only through LX-56's implied arcs, on a seed the native instrument runs with no package context, so its native closure is empty (class `init-no-native-package`, section 2). With LX-56 on the base, the 1,070 native-only items of the earlier reading are gone: neither flag now omits a native item. Go unproven: the population is empty (every Go file carries its own `unmeasured-reader` under the no-trust setup, as in LX-40). The table was not tuned to hide the Python result.

## 1. What was measured

Instrument: the LX-40 instrument, unchanged in its selection, truth and projection (reading [`lx-40-graph-views.md`](lx-40-graph-views.md), preregistration [`lx-40-graph-views-preregistration.md`](lx-40-graph-views-preregistration.md)). Same 13 subjects of the development pool, same frozen native truth files (digests in section 9 of the LX-40 reading) and the same manifest (byte-equal to the LAND-92 copy, SHA-256 `561c677fa19d8a1b2326d29f6b2ca7287bdc6dc50d3e9f9a094e5206b722c67d`). Corpora are the pinned clean checkouts the LX-40 reading used. Nothing was refetched.

One instrument change, additive: `cmd/fathom-lang/closure_native_test.go` now writes, per selected file, the library's own `tree_complete` (`treeComplete` of the closure's stoppers, the function the verbs use) and each stopper's `class` (`stopperClass`). Every other field is computed as before. The ten TypeScript, JavaScript and Go `compare/` files are byte-identical, in both populations, to this reading's first runs on base `acbf05cc8` (main at LAND-108). There, with the two new fields removed, fp-ts, rxjs, react-bootstrap, headlessui, eslint and openlayers equal the LAND-92 archive file for file. webpack differs in 592 of 746 files because LX-58 recoded its 28 JSON leaves (they carry `unmeasured-reader` alone, LX-40 r4 K384). cobra, cli and prometheus differ in 17, 699 and 549 files through Go reader changes since LAND-92. The three Python files moved with LX-56. With the two new fields and the stopper codes left out, every fastapi, flask and attrs file has the same closure, library-only and native-only items and `closure_complete` as the LX-56 replay of the LX-40 instrument (LX-56 reading F7, compare digests fastapi `d8f9e15fddaffad0`, flask `4fca64cbc465b8a8`, attrs `7bbe8fa5bac8cebc`). Only the stopper codes differ, because that replay predates LX-62, which replaced unresolved import placeholders with `outside-tree`.

Grader: `calibration/oracles/lx-closure/lx40d_tree.py`. Tree items are the instrument's projection (tracked files; Go: in-module package directories plus embed files); native items are already tracked tree files. Equality is exact: an item on either side only is an inequality, with no residue class. Files without native truth (instrument RC6) are counted, not graded. It fails (exit 1) unless every complete closure is tree-complete and `tree_complete` is true exactly when every recorded stopper is `cannot`; both held on every file. Two Python diagnostics carry no bar. Native-only items that are an ancestor `__init__.py` of the seed or in such an initializer's native closure (the LX-56 effect) are counted. Library-only items are classed `init-no-native-package` when the item is an ancestor `__init__.py` of the seed, every arc into it is implied (`import`, line 0, no operand) and the native instrument runs the seed with no package context: no pinned root (`calibration/oracles/deps-python/pins.json`) from which every parent directory of the seed holds an `__init__.py` (the rule of `lx40_closure_native.py`). Any other library-only item stays unclassified.

Tree under test: branch `lx/LX-40d` on base `f3c6503a6` (main, carrying LX-56 at LAND-110), with commit 1 (`complete_kinds` consumption) and commit 2 (`tree_complete` and the stopper `class` from the stop table, `outside-tree` classed `cannot` for them alone, K401 kept as a tree-only refusal). The branch was rebased from `acbf05cc8` without conflict. Every number below is from runs on the rebased tree. The earlier reading on `acbf05cc8` is kept as the before column of section 2. Keeping the scalar direction of `outside-tree` (section 4) moves no forward number: rerun on the corrected commit 2, all 26 `compare/` files (13 subjects, both populations) are byte-identical to the runs below and the grader output digest is unchanged.

An integration replay of the final scalar and tree changes on LAND-128 reproduced all 26 comparison files and the grader output byte for byte. The harness digest below identifies that source.

Populations: default kinds (`import`, `embed`, `build-input`, F33-R3) and import+embed (`FATHOM_LX40_DEPS_KINDS=embed,import`). Forward closures, unbounded, no trust, as in LX-40.

## 2. Tree-complete share (first) and equality, per language and subject

Default kinds. Import+embed gives the same numbers in every cell for Python, TypeScript, JavaScript and Go (its `compare/` files equal the default ones apart from `deps_kinds` in every Python, TypeScript and JavaScript subject but webpack, where 592 files differ by the 28 JSON stoppers import+embed no longer has, see section 3; in Go 35, 547 and 543 files differ because the default also follows `build-input`, and every Go closure is stopped either way).

| Language | Subject | Selected | Tree-complete | Closure-complete | Tree-only gain | Graded | Equal | Unequal | No truth |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Python | fastapi | 1,175 | 143 (12.2%) | 107 | 36 | 143 | 121 | 22 | 0 |
| Python | flask | 83 | 2 (2.4%) | 1 | 1 | 2 | 2 | 0 | 0 |
| Python | attrs | 56 | 3 (5.4%) | 2 | 1 | 3 | 3 | 0 | 0 |
| Python | all | 1,314 | 148 (11.3%) | 110 (8.4%) | 38 | 148 | 126 | 22 | 0 |
| TypeScript | rxjs | 586 | 34 (5.8%) | 34 | 0 | 34 | 34 | 0 | 0 |
| TypeScript | fp-ts, react-bootstrap, headlessui | 638 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| TypeScript | all | 1,224 | 34 (2.8%) | 34 (2.8%) | 0 | 34 | 34 | 0 | 0 |
| JavaScript | eslint | 389 | 46 (11.8%) | 46 | 0 | 46 | 46 | 0 | 0 |
| JavaScript | openlayers | 373 | 84 (22.5%) | 84 | 0 | 84 | 84 | 0 | 0 |
| JavaScript | webpack | 746 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| JavaScript | all | 1,508 | 130 (8.6%) | 130 (8.6%) | 0 | 130 | 130 | 0 | 0 |
| Go | cobra, cli, prometheus | 1,391 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

Measured on the exact stack (base `f3c6503a6` with commits 1 and 2), Python: 148 of 1,314 closures tree-complete, 110 of them closure-complete and 38 tree-complete only; grading 126 of 148 equal, 22 unequal (MISS).

The historical F33 count is a different number and is kept apart (F75). F33 (recorded 2026-12-02 in `docs/design/library-use-cases.md`, from the F30-R3 note of the same day) gave Python 116 to 176 of 1,314 as an observed complete share and a counterfactual upper bound over import and embed arcs. Its assumptions: the base before LX-56 (no implied initializer arcs) and before LX-62 (no `outside-tree` emitter), with the 2,317 of 3,081 `missing-config` records whose tree-file absence pinned CPython 3.13.17 confirmed counted as unable to name a tree file, every other unknown and the import/embed frontier kept. It is a projection, not a reading of this code, and this reading does not regrade it.

Python before and after LX-56, both measured with the LX-40d commits on each base (both populations alike; TypeScript, JavaScript and Go did not move). The 176 of the first column is a measurement on base `acbf05cc8` and equals the F33 upper bound only by count:

| Python | Base `acbf05cc8` | Base `f3c6503a6` |
|---|---:|---:|
| Tree-complete | 176 | 148 |
| Closure-complete | 116 | 110 |
| Tree-only gain | 60 | 38 |
| Graded | 175 | 148 |
| Equal | 81 | 126 |
| Unequal | 94 (fastapi 90, attrs 4) | 22 (fastapi 22) |
| Native-only items | 1,070 | 0 |
| Library-only items | 0 | 28 |

The tree-only gain is Python's alone: 38 closures (fastapi 36, attrs 1, flask 1) whose every stopper carries `outside-tree` and nothing else. TypeScript, JavaScript and Go gain nothing: the only other `cannot` code, `order-unmodelled`, is not on a deps graph, and every stopper in those languages carries a `may` code (`unsupported-construct`, `unresolved-alias`, `external-unpinned`, `parse-error`, `directory-dependency`, `unmeasured-reader`).

What LX-56 moved, per file. No file became tree-complete. 28 files left the set (6 closure-complete, matching LX-56's 116 to 110, and 22 tree-only gains; fastapi 22, attrs 3, flask 3, one of them flask's file without native truth). Each keeps its own stop codes and now walks into its parent package initializers, whose closures reach `may` stoppers (in fastapi the first are in `fastapi/_compat`, in attrs and flask the package initializer `src/attr/__init__.py` or `src/flask/__init__.py` is one). Of the 94 earlier unequal closures, 69 are now equal and 25 left the set. Of the 81 earlier equal ones, 57 stay equal, 2 left the set (the flask test apps `tests/test_apps/blueprintapp/apps/__init__.py` and `tests/test_apps/cliapp/inner1/inner2/__init__.py`, LX-56's flask 3 to 1) and 22 became unequal.

Python inequality. The 22 unequal closures are 14 closure-complete ones (5 under `docs_src/app_testing/`, 9 under `docs_src/bigger_applications/`, 20 items: exactly the 20 RC5 items in 14 files of LX-56's M4 residue) and 8 tree-only gains (`docs_src/settings/*/config.py` and `config_pv1.py`, 8 items). None misses a native item. Each of the 28 library-only items is an ancestor `__init__.py` of the seed, reached only by implied arcs, and in every case the native truth is empty: `docs_src/` holds no `__init__.py`, so from fastapi's one pinned root (`.`) the instrument runs the seed as `__main__` with no package context and never runs a parent initializer. The library decides the package root from the initializer chain alone (LX-56), so `docs_src/app_testing/app_b/__init__.py` is `app_testing.app_b` and loads `docs_src/app_testing/__init__.py`. The grader classes all 28 `init-no-native-package` with no item left unclassified. The preregistered LX-40 classifier (`classify_file` of `lx40_classify.py`, M4 context) classes the same 28 RC5. Under the exact-equality bar neither class is admitted, so Python stays MISS. Whether `init-no-native-package` is an instrument limit the bar should admit is a ruling, not a number this reading can move.

## 3. The webpack case (F31-R4)

LX-58 reports 38 `require` sites in the selected webpack files that resolve to 28 tracked JSON files (confirmed by pinned Node in that reading; the site count was not recounted here). On the harness with `FATHOM_LX40_DEPS_KINDS=import`:

| webpack, import only | Closures stopped by a JSON node | Distinct JSON stoppers | Closure-complete |
|---|---:|---:|---:|
| Before commit 1 (adapter and instrument at `f3c6503a6`, a detached worktree of the base) | 592 of 746 | 28 (`unmeasured-reader`, 16,414 stopper occurrences) | 0 |
| After (this tree) | 0 | 0 | 0 |

Both `compare/` files are byte-identical to the before and after runs on `acbf05cc8`. The 28 JSON targets stop no import closure (nor any import+embed closure). Default kinds still stop 592 closures at the same 28 files, because the JSON reader does not certify `build-input`. No webpack closure reads complete either way: 115 are stopped by `unsupported-construct` alone and the rest by combinations of `unsupported-construct`, `unresolved-alias` and `dynamic-import`, so the commit moves no webpack share.

## 4. Reverse direction

The instrument measures forward closures only, so the bar is read forward. The scalar reverse and cycle answers are unchanged from commit 1: the class of `outside-tree` (`cannot`, F40-R4) reaches only `tree_complete` and each stopper's `class`, while `complete`, the stoppers and each stop's `inward` flag keep the direction commit 1 gave every code (F28-R3, F33-R2). So a reverse closure or a cycle search stopped only by `outside-tree` reads `complete: false` with that stopper, as before, and `tree_complete: true`. `TestGraphVerbsOutsideTreeScalarEqualsCommitOne` pins commit 1's scalar output for forward, reverse (bounded and unbounded), cycle and path answers over the `outside-tree` fixture. `TestTreeCompleteInvariantsOnRandomGraphs` checks on 2,000 seeded graphs at depths 0 to 3 that every view's `complete` and stoppers equal those under commit 1's frozen directions, and that `tree_complete` follows the class alone. `TestTreeCompleteBoundedReverseF59` keeps the F59-R2 bounded controls: a `may` stop on an inside node at distance two blocks both flags, an `outside-tree` stop there blocks `complete` (the same stopper as commit 1) but not `tree_complete`, and a `may` stop at distance one blocks neither.

## 5. Limits

- Go stays unmeasured: under the preregistered no-trust setup every Go file carries `unmeasured-reader`. The Go reader's admission decides when this can be read.
- `external-unpinned` stays `may` (not every emitter proves absence), so the F28 assumptions (a) to (c) are not applied here; their counts are in lane cap's F28 note and F33-R1.
- The Python residue rests on the native instrument's package model: it gives a seed package context only from a pinned root through an unbroken `__init__.py` chain. The 28 items are what LX-56 adds where that chain breaks above the package. This reading does not change the instrument or admit the class. Package-context truth for those seeds, if needed, is a separately preregistered reading (F75-R3); the instrument is not edited and the LX-56 implied arcs stay as they are. LX-R40 (registered under F75-R5) would let the scalar reverse closure use the cannot class of `outside-tree`; its trigger is this interface on main and that Python reading with package-context truth read.

## 6. Reproduction

From the repository root, with the lane environment sourced, the LX-40 corpora, truth and manifest in place (section 8 of the LX-40 reading), and `WORK` a work directory holding a copy of that manifest:

1. `FATHOM_LX40_NATIVE=WORK go test -p 2 -count=1 -timeout 50m ./cmd/fathom-lang -run TestClosureNativeAgreement` (default kinds; 106.5 s), and with `FATHOM_LX40_DEPS_KINDS=embed,import` into a second work directory (105.5 s).
2. The webpack case: the same with `FATHOM_LX40_ONLY=webpack FATHOM_LX40_DEPS_KINDS=import`, once in a detached worktree of `f3c6503a6` and once on this tree.
3. `python3.13 -I -B -S calibration/oracles/lx-closure/lx40d_tree.py default=WORK1 importembed=WORK2 > tree.json` (exit 0: no consistency failure).

Every Go invocation ran through the lane lock, one at a time, with `-p 2` and without `-race`, as in the LX-40 reruns.

## 7. Digests

| Artifact | SHA-256 |
|---|---|
| `calibration/oracles/lx-closure/lx40d_tree.py` | `2041cc282d97d168e8408d551a9be6b1ba0f164b435877bc5746cfd5208aa01b` |
| `cmd/fathom-lang/closure_native_test.go` | `32e270c919af7c4a7e81e0868a3bbeaf43c8336a2d9bfaaabb83ba84fc9a5e84` |
| `calibration/oracles/deps-python/pins.json` (read by the grader) | `0372b1c81ca2cb3c868ceb5c1dc5ea6a7e558610f5444c7b38c754cb475797be` |
| grader output `tree.json` (both populations) | `98740d1d85ff7be4d2777e0cf9154e6fa31a4db9326d69db8194f92eeba830cc` |
| manifest (equals the LAND-92 copy) | `561c677fa19d8a1b2326d29f6b2ca7287bdc6dc50d3e9f9a094e5206b722c67d` |

`compare/` files, first 16 hex. Default kinds: fastapi `e155c1bbc077dd20`, flask `abf358cdde65742a`, attrs `65fe36969c788155`, fp-ts `c40503224344e8d4`, rxjs `8c76781f655385fd`, react-bootstrap `cf44178f1d01c9bb`, headlessui `41a51546e44af593`, eslint `e5240c46b37786d5`, openlayers `4271b3c2bbe8d7e7`, webpack `deac278e494baf0d`, cobra `d7914882db5d72b5`, cli `202f3f7a783c21f1`, prometheus `b32a083c94aaaaab`. Import+embed: fastapi `0347490def3a4df6`, flask `54ff473955a33b01`, attrs `55f2168b038ff3aa`, fp-ts `4472d60186298858`, rxjs `8cc89e16faa9b6b2`, react-bootstrap `13f818dbe9523790`, headlessui `0b19c47b3de0bf38`, eslint `df6da1f65ee066c2`, openlayers `671943c592ec01a7`, webpack `9ba21a421f217a9b`, cobra `b09d1504c4dfbbe0`, cli `8cbfa4c7030a84a6`, prometheus `ca0d4a651c3027e8`. webpack import only: before `eac768dca7191995`, after `ec30beab4b8928b4`. On base `acbf05cc8` the Python digests were, default: fastapi `3891c57f2691c9ff`, flask `9c3468186a493271`, attrs `b0c05a7d0f190f07`; import+embed: fastapi `d916066edf48cafb`, flask `5fa4d0a7e6fb8185`, attrs `a5709fb14dc45d64`, and the grader output `ae35daef75268fc50ab6447d26064e3f79aa0ec04e4f12e5c0869f5d55023b72`.

## 8. Reread with the admitted Go reader

**Python MISS; Go unproven on this harness.** The default Go population contains 98 equal empty closures and no nonempty closures. A reached Go package directory stops the harness at `directory-dependency`. The TypeScript reread is unproven under the new minimum of 30; JavaScript passes.

Measured on `26521f2cda23fc5a679f84b5d7c2329438829c47`, tree `a08597c9c5d8456c7915f248e1c9a4862d5c120b` using the LX-40 reread inputs. The original ten non-Go truth hashes match. F191 accepted the rebuilt Go truth at 1,340 truth-bearing files, 51 gaps and 29,418 items. Raw and normalized truth digests matched the G3 receipts again before this grader ran. The default-kinds comparison is the G3 output. The import+embed comparison is a separate harness run on the same inputs. The unchanged grader `lx40d_tree.py` (`2041cc282d97d168e8408d551a9be6b1ba0f164b435877bc5746cfd5208aa01b`) found zero consistency failures.

| Population | Language | Tree-complete | Graded | Equal | Unequal | Nonempty | Verdict |
| --- | --- | ---: | ---: | ---: | ---: | ---: | --- |
| default | Python | 148 | 148 | 126 | 22 | 91 | MISS |
| default | TypeScript | 34 | 34 | 34 | 0 | 12 | Unproven |
| default | JavaScript | 130 | 130 | 130 | 0 | 46 | PASS |
| default | Go | 98 | 98 | 98 | 0 | 0 | Unproven |
| importembed | Python | 148 | 148 | 126 | 22 | 91 | MISS |
| importembed | TypeScript | 34 | 34 | 34 | 0 | 12 | Unproven |
| importembed | JavaScript | 130 | 130 | 130 | 0 | 46 | PASS |
| importembed | Go | 320 | 309 | 138 | 171 | 172 | Harness graph, not graded |

The ten non-Go compares match the archived section 7 hashes on each population. Python retains 126 equal and 22 unequal of 148 on both populations. All 28 differing items are library-only ancestor initializers under `init-no-native-package`; there are no native-only items. This is the pinned script-context result from F75-R3. TypeScript retains 34 exact closures, of which 22 are empty on both sides. The 12 nonempty closures miss the new minimum. JavaScript retains 130 exact closures, with 46 nonempty and 84 empty.

Go previously had zero tree-complete closures in section 2 because the reader was unmeasured. The admitted reader and the internal-test and target-stop changes detailed in LX-40 section 15 produce 98 default-kinds leaves. Twelve of them are among the F191 added truth rows. None of the 98 has a library or native item. The default scope follows import, embed and build-input and this harness never expands package directories. The import+embed Go numbers are the harness graph only. LX-40b and LX-73f measure the product expansion; whether their evidence discharges Go for this row is reserved to the architect.

### Default Go stoppers

Count each code once per selected closure. A directory alone stops 881 of 1,391 closures, 588 in CLI and 293 in Prometheus.

| Stop code | CLI | Cobra | Prometheus | Pooled |
| --- | ---: | ---: | ---: | ---: |
| `directory-dependency` | 680 | 0 | 492 | 1,172 |
| `unsupported-construct` | 98 | 26 | 209 | 333 |
| `external-unpinned` | 0 | 35 | 154 | 189 |
| `unresolved-alias` | 29 | 11 | 61 | 101 |
| `unmeasured-reader` | 22 | 0 | 0 | 22 |
| `unbounded-glob` | 0 | 0 | 4 | 4 |

### Reproduction and digests

Use the G3 default work directory. For the other population, copy its manifest and run `FATHOM_LX40_NATIVE=WORK FATHOM_LX40_DEPS_KINDS=embed,import go test -p 2 -count=1 -timeout 50m ./cmd/fathom-lang -run '^TestClosureNativeAgreement$'` with no trust flag. Grade with `python3.13 -I -B -S calibration/oracles/lx-closure/lx40d_tree.py default=DEFAULT importembed=WORK`. Use the LX-40 reread population counter for nonempty and empty-equal counts.

Both-population grader SHA-256 `46c5c2b94fab300699e421166cef3497bbe2bbcc91580aed847c4d3846242f1f`. Harness SHA-256 `32e270c919af7c4a7e81e0868a3bbeaf43c8336a2d9bfaaabb83ba84fc9a5e84`.

| Subject | Current default compare SHA-256 prefix | Current import+embed compare SHA-256 prefix |
| --- | --- | --- |
| fastapi | `e155c1bbc077dd20` | `0347490def3a4df6` |
| flask | `abf358cdde65742a` | `54ff473955a33b01` |
| attrs | `65fe36969c788155` | `55f2168b038ff3aa` |
| fp-ts | `c40503224344e8d4` | `4472d60186298858` |
| rxjs | `8c76781f655385fd` | `8cc89e16faa9b6b2` |
| react-bootstrap | `cf44178f1d01c9bb` | `13f818dbe9523790` |
| headlessui | `41a51546e44af593` | `0b19c47b3de0bf38` |
| eslint | `e5240c46b37786d5` | `df6da1f65ee066c2` |
| openlayers | `4271b3c2bbe8d7e7` | `671943c592ec01a7` |
| webpack | `deac278e494baf0d` | `9ba21a421f217a9b` |
| cobra | `ffafd21a889f3a3c` | `9a4ad26e74f3b04b` |
| cli | `2b17e6b95ce34053` | `7d5d106450f47b44` |
| prometheus | `3c517b2d09115088` | `8fb53191854b832a` |

## F218 disposition of the forward reread

JavaScript meets the forward default-kinds line. All 130 tree-complete
closures with truth were equal. The G4 comparison files give this split:

| Subject | Nonempty | Empty | Total |
| --- | ---: | ---: | ---: |
| eslint | 13 | 33 | 46 |
| openlayers | 33 | 51 | 84 |
| webpack | 0 | 0 | 0 |
| Pooled | 46 | 84 | 130 |

The RS-4b minimum of 30 was fixed with the pooled 46 already known. The
per-subject counts use the comparison files bound by the default digests in
section 8, counting tree-complete rows with truth and a nonempty item set
on either side.

Go meets forward import and optional embed for unconditional in-module
package seeds, with test files excluded, in the ten configurations of
[LX-40b](lx-40b-go-package-closures.md). File seeds follow by composition
and were not graded alone. The first holdout was inconclusive at 18 of
20 seeds with no mismatch. The separately ordered second cohort passed
with 28 seeds against a minimum of 20 and no mismatch. On the default
population Go stays unproven because all 98 tree-complete closures were
empty. LX-73f grades an opt-in query and does not discharge this default
line. Test seeds and arcs out of embed targets remain open. LX-40g owns
the other default kinds, LX-40f conditional directories and LX-40e reverse.

TypeScript remains unproven at 12 nonempty of 34 equal forward closures.
Python remains unproven under package-context truth at 148 of 148 equal
development rows with a short confirmation cohort. Its earlier
script-context MISS remains 126 of 148 equal. LX-40d stays open.

## Subsequent Python package-context reading

F201 records the [package-context reading](lx-40d-python-package-context.md)
as unproven. Both development populations matched 148 of 148 rows. The
confirmation registry supplied one eligible subject against two required.
The script-context MISS above stays the record of that witness.

## Subsequent TypeScript supply check

**TypeScript remains unproven for want of supply.** All 98 complete Go default closures were empty on both sides. Go met bar 3 on direct arcs only (M3).

The default-kinds fp-ts rehearsal matched the archived `closure_complete`,
`tree_complete` and `lib_items` fields on all 204 selected rows. It used the
same product commit as section 8 and a stub that supplies the selected paths
with empty native files and gaps. The archive SHA-256 is
`c40503224344e8d4f63ebe50ddd0ad16bfc8b736339a5cb5c2670d52bbf4465c`.
The equality receipt SHA-256 is
`a9c55ca7fdfc9b7aff56953ec80f977e9bac8edc6031af0d043693f95eda323d`.

One TypeORM count used the same stub method and the default kinds without
trust. The selected 516 regular TypeScript files come from `src/`. Three
previous TypeScript subjects also included test prefixes. The configured
tag object `6c880a342d52ee1bcbebf07e80f2a8920d5cf3e1` peels to
`4c91616c3139bddccd95ee61494ab417a3fabe32`. The stub SHA-256 is
`6ab94586898096bc23fcf57bb85ba18a5bf3a21961640a3721ef487e4f03f22e`.

Both U1 (closure-complete rows with library items) and U2 (tree-complete rows
with library items) were zero. Twelve archived nonempty matches plus zero
possible additional matches fall short of 30. TypeORM did not enter the
native grading population.

The counter SHA-256 was fixed before both runs at
`93d97d3543119830d848ddd6ef1ccc3c942a02b111007eb3c5642db69d55936b`.
The TypeORM aggregate SHA-256 is
`1740d9e702a53ab6f60f36aa6818c2d33b43958508fc16a9d4962973cbd16dfa`.
