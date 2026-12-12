# LX-40 graph views reread: MISS with TypeScript unproven

The reread under F191 is in section 15. TypeScript has 12 nonempty default-kinds closure-complete files against a minimum of 30. The original reading missed on four Python files.

Verdict: MISS, reported as a miss (LX-D8). Python bar 3 fails because the library closure of a file omits what its parent package initializers import, yet reads complete. Recommended reader row: the Python deps reader emits edges from a module to each ancestor package `__init__.py` present in the tree. Go bar 3 is unproven (empty population under the no-trust setup). The numbers below are those of the exact graph as measured before the final composition (see Measurement trees): a dependency edge that resolves to a directory ends at the directory node and is not expanded (Addendum C, section 11). Python, TypeScript and JavaScript are unchanged by that scope change, byte for byte.

Measurement trees. Every baseline below was measured on the LX-40 development tree before the Go runtime import change (GOD-2a, `7d6cf73a2`) was in the stack's base and before the LX-40 fix round, so each Go count is pre-GOD-2a. GOD-2a resolves a trusted Go import of a toolchain package to a runtime target and changes the unknown that file carried (for example Cobra's `active_help.go:18` `fmt` import was `external-unpinned` in the archive). The Python, TypeScript and JavaScript baselines do not read Go. By baseline: the verdict run (sections 1 to 10) is the expanded-directory graph, every kind; the exact graph run (section 11) is the exact graph, every kind; the default run (section 12) is the exact graph with the F33-R3 default kinds. The fix round after the first review changed the graph adapter and engine: runtime import targets are now terminal nodes, a reached unknown at a depth frontier or a path endpoint prevents `complete`, a depth-bounded reverse closure treats an inside unknown that could pull an unreached node into the bound as a stopper, and order containment is built before any lookup. None of the archived runs is on that composition. The byte-equality receipts in sections 11.1 and 12.1 compare two runs of the same pre-GOD-2a tree. The frozen-cohort rerun on the LAND-73 base is section 13 (every-kind and default kinds, tree identity recorded there). Section 14 is the rerun on the candidate's own base (LAND-92, committed stack, no working-tree changes): closure-complete and read-complete counts, M3, M4 and M7 are unchanged and only Python and Go stop tallies moved. Every number in sections 1 to 12 keeps its pre-GOD-2a label and its archived tree.

Population: the verdict is computed on the preregistered every-kind population (all six deps kinds). The default kinds changed afterwards (import, embed, build-input, F33-R3); that population is reported in section 12 and does not change the verdict.

Closure-complete share (F17-R2, share of selected files whose forward deps closure reads complete, with the share of files read complete in brackets), development pool, untrusted: Python 116 of 1,314 files = 8.8% (223 = 17.0%), TypeScript 0 of 1,224 = 0% (250 = 20.4%), JavaScript 0 of 1,508 = 0% (448 = 29.7%), Go 0 of 1,391 = 0% (0 = 0%). Python's 116 are exactly the files with no in-repo dependency (every one has an empty library closure), so no Python closure with an edge reads complete. Go's 0 is built into the setup: under the preregistered no-trust configuration no Go file can read complete (every file carries its own `unmeasured-reader` stopper), so Go bar 3 was not testable here.

The [preregistration](lx-40-graph-views-preregistration.md) was written and hashed before any measurement. SHA-256 `6639abd39dc6db585eedc68b6722ab7cf5dd906136dd75f9fbc12e92493fcd0f`. Decision rules and residue classes are applied unchanged. Instrument amendments made after seeing numbers are recorded as Addendum A in the preregistration (SHA-256 of the file with the addendum `42c6efbd899a1abb4f30e5713ac1caad30bcb7cdcde00fdd943af8a8f7fb2cc1`; the original text above the addendum is unchanged) and disclosed in section 7. Addendum C (scope change to the exact graph, instrument unchanged) hashes the file to `06c1ffc17cca8a1cdfe283cebc4abec7bc05b21fd55d07ab280e34ab2820be6e`. Addendum D (default kinds changed under F33-R3, instrument unchanged) and its current digest are in section 12.6.

## 1. Instrument and seed

Engine: `pkg/depgraph` closure, SCC and shortest path, composed with the deps feeder by `cmd/fathom-lang` (`closure -kinds deps`, forward, unbounded, no trust). Harness: opt-in `TestClosureNativeAgreement` in `cmd/fathom-lang/closure_native_test.go` (gate `FATHOM_LX40_NATIVE`). It reads each tree once with limits no file reaches, takes the closure of every selected file, projects it to comparison items and writes `compare/NAME.json`. Native truth is frozen by `calibration/oracles/lx-closure/lx40_closure_native.py` and `lx40_closure_ts.cjs`. Classification and tallies: `lx40_classify.py`, 16 unit tests in `test_lx40_classify.py` and 2 in `test_lx40_native.py` (green).

Reference-graph seed: `rand.NewPCG(0x4C580040, i)` for graph i in 0..9,999.

Populations (development pool of the cov-census, holdout not touched). Selection digests (Go) and file counts (all) were re-checked against the pins files.

| Language | Subject | Commit | Selected files |
|---|---|---|---:|
| Python | fastapi | `864b569cf845` | 1,175 |
| Python | flask | `22d924701a6a` | 83 |
| Python | attrs | `c8bb9bfaa284` | 56 |
| TypeScript | fp-ts | `669cd3ed7cb5` | 204 |
| TypeScript | rxjs | `72bc92191ab9` | 586 |
| TypeScript | react-bootstrap | `8b1cb721001c` | 233 |
| TypeScript | headlessui | `d13526d02a2d` | 201 |
| JavaScript | eslint | `a438ec39512c` | 389 |
| JavaScript | openlayers | `88fc44564552` | 373 |
| JavaScript | webpack | `5a106753839f` | 746 |
| Go | cobra | `40b5bc1437a5` | 36 |
| Go | cli | `45ffa3c668f7` | 737 |
| Go | prometheus | `9ec59baffb54` | 618 |

Pinned tools, enforced by the truth script (it refuses to run on a mismatch): CPython 3.13.17 (modulefinder digest per `deps-python/pins.json`, run `-I -B -S`), Node v26.12.0, TypeScript 6.0.3 (compiler digest `569177652966bd528c319171c7dd22860dbf72bde116cbc4f644f1d02bb12e39`), Go go1.27.4 (executable digest per `cov_go_pins.json`; `GOENV=off GOPROXY=off GOFLAGS=-mod=readonly`, darwin arm64, CGO 0 primary and 1 witness, default module cache of the lane user, recorded in each Go truth file with the raw `go list` exit code, stderr digest and error-row count). Corpora were cloned from the pinned local caches. No network was used.

## 2. Naive agreement

`TestGraphViewsAgreeWithNaiveReference`: 10,000 of 10,000 seeded graphs agree (the test stops at the first difference, so a pass is 10,000/10,000). Per graph it compares forward and reverse closure for all kinds and a single kind at depth 0, 1 and 2 (sets, depths, arcs, Complete, DepthCut, stoppers), SCC, and 3 shortest paths. It passed at GOMAXPROCS 1 and 4.

Independence limits. The reference lives in the engine's package, uses its types and generator, and re-expresses the same closure and stopper rules written in the design (matrix fixpoint, Floyd-Warshall). It checks the engine against a second implementation of one specification. It does not check the specification, the adapter (node identity, the directory node, stop classes) or any reader. Those are covered by section 4 and by the adapter tests.

## 3. Unknown rule

`TestClosureThroughUnknownNeverComplete`, `TestReverseClosureStopsOnOutsideUnknown` and the CLI case `TestClosureThroughUnknownIsIncompleteCLI` pass at GOMAXPROCS 1 and 4. In the corpora the rule is visible directly: 1,198 of 1,314 Python closures are incomplete and every one lists a stopper.

## 4. Native agreement (bar 3)

Item sets compared: files (Python, TypeScript, JavaScript) or in-module package directories plus embed files (Go). The seed is excluded. RC6 counts files with no native truth: Python 94 (10 `native-failure:ImportError`: relative imports with no package context or a root that is not pinned; 84 `native-gap:unresolved-relative-import`: a tracked relative-import target that modulefinder dropped, Addendum A2), TypeScript 233 (react-bootstrap config chain is not wholly tracked), Go 64 (build-excluded or cgo attribution), JavaScript 0.

### Per language

| Language | Files | RC6 | Read complete | Closure complete | M3 files | Subset exact | Subset with residue | M3 misses | M4 files | Equal | Residue | M4 misses |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Python | 1,314 | 94 | 223 | 116 | 223 | 223 | 0 | 0 | 116 | 46 | 66 | 4 |
| TypeScript | 1,224 | 233 | 250 | 0 | 250 | 0 | 250 | 0 | 0 | 0 | 0 | 0 |
| JavaScript | 1,508 | 0 | 448 | 0 | 448 | 0 | 448 | 0 | 0 | 0 | 0 | 0 |
| Go | 1,391 | 64 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

M3 is the F17-R2 subset check over every file read complete (`FileDeps.Complete`) with native truth. M4 is equality over closure-complete files.

Non-vacuous evidence (library closure has at least one item; "shared" means at least one item also in the native closure):

| Language | M3 files | M3 with library items | M3 with shared items | M4 files | M4 with library items | M4 status |
|---|---:|---:|---:|---:|---:|---|
| Python | 223 | 107 (fastapi 106, attrs 1, flask 0) | 107 | 116 | 0 | equality holds only as empty = empty (46 of 46) |
| TypeScript | 250 | 250 | 228 | 0 | 0 | vacuous (fewer than 30 closure-complete files) |
| JavaScript | 448 | 448 | 364 | 0 | 0 | vacuous (fewer than 30 closure-complete files) |
| Go | 0 | 0 | 0 | 0 | 0 | M3 empty: bar 3 unproven, not passed |

For Python, 116 of the 223 M3 files have an empty library closure, so the subset check is trivially true for them, and M4 never tests agreement on a real closure: it tests only whether the parent-package effect exists (it does, below). Python closure-completeness occurs only on dependency-free files.

Which subjects carry the counts: Python M3 is fastapi 216, flask 3, attrs 4 (Addendum A2 moved no M3 or M4 file). TypeScript M3 is rxjs 250 (fp-ts, headlessui and react-bootstrap have none). JavaScript M3 is eslint 302 and openlayers 146 (webpack has none). Go has no file read complete in cobra, cli or prometheus (identical on the verdict graph and on the exact graph) because every Go file carries its own `unmeasured-reader` stopper (the deps reader is neither measured nor trusted under the preregistered no-trust setup, `pkg/lang/deps/result.go` `finish`), so the Go subset check is empty. The corpus is not the cause. Go bar 3 is unproven, not passed, and can be tested only once the Go reader is admitted as measured or trust is enabled. The decision rule "M3 misses = 0 and M4 unclassified = 0" is met trivially by an empty M3. Reading it as unproven is an interpretation by analogy with the M4 vacuity rule (Addendum A4).

### Residue

| Class | Python M3 | TypeScript M3 | JavaScript M3 | Go M3 | Python M4 library-only | Python M4 native-only |
|---|---:|---:|---:|---:|---:|---:|
| RC1 config-ref target | 0 | 500 | 906 | 0 | 0 | 0 |
| RC2 directory expansion | 0 | 0 | 0 | 0 | 0 | 0 |
| RC3 build constraint or cgo | 0 | 0 | 0 | 0 | 0 | 0 |
| RC4 TS ambient or type-only | 0 | 0 | 0 | 0 | 0 | 0 |
| RC5 Python parent `__init__` | 0 | 0 | 0 | 0 | 0 | 144 |
| RC7 external/local identity | 0 | 0 | 0 | 0 | 0 | 0 |
| RC8 guarded import | 0 | 0 | 0 | 0 | 0 | 0 |
| Unclassified (miss) | 0 | 0 | 0 | 0 | 0 | 115 |

TypeScript and JavaScript residue is two items per file: the nearest `tsconfig.json` or `jsconfig.json` and `package.json`, both reached by a config-ref arc that the native source-file list does not contain. Python M3 holds exactly: no file's library closure holds an item the native closure lacks.

### The Python M4 miss

Four closure-complete Python files have native-only items outside RC5 as preregistered: attrs `src/attr/_config.py` (8 items), fastapi `fastapi/dependencies/__init__.py` (36), `fastapi/openapi/__init__.py` (36) and `fastapi/openapi/constants.py` (35), 115 items in all. Native executes the parent package initializer (`__init__.py`) before the module, and the initializer's imports are in its closure. The library closure of these files does not follow edges of the parent initializer, yet it reads complete. RC5 as preregistered covers the initializer file only, not what it imports, so these are unclassified. Post-hoc sensitivity, not part of the verdict: all 115 items lie inside the native closure of an ancestor initializer (`lx40_classify.py WORK sensitivity`). Under a broader RC5 ("reached through a parent initializer") the Python M4 miss would be 0. The other 112 closure-complete files have either exact equality (46) or native-only parent initializers (66).

Why this is a library defect, not an RC5 scoping artifact: the library adds the ancestor initializers of an import target. Example: the library closure of `fastapi/security/base.py` (it imports `fastapi.openapi.models`) contains `fastapi/__init__.py` and so all of that initializer's closure (41 items, equal to native). It never adds the seed's own ancestors: `fastapi/openapi/constants.py` has an empty library closure that reads complete, while importing it runs `fastapi/__init__.py` (native: 41 items). The preregistered RC5 inheritance rule is defined over library arcs only, so native-only items have no inheritance path, and the strict reading stands.

Instrument history (Addendum A1): under v1 (parent initializers declared but not scanned) Python M3 had 3 miss files (36 items) and M4 had 0 miss files (RC5 132). v2 removed the M3 instrument failures and moved the miss to M4 (4 files, 115 items). Python missed under both instruments, for different reasons: v1 had three M3 miss files and zero M4 miss files, v2 has zero M3 miss files and four M4 miss files.

The finding is real either way: for Python, a library closure that reads complete can omit what importing the module executes through its parent packages.

### Supplementary S1 (diagnostic, not a bar)

Same classification over every file with truth, complete or not (`results-supp.json`): Go 1,327 files, 0 misses (residue RC1 2,654; the verdict graph also had RC2 3,075 and RC3 73, which arose only through directory expansion and no longer arise); TypeScript 991 files, 0 misses (RC1 1,995, RC4 6, RC7 419); JavaScript 1,508 files, 0 misses (RC1 2,561, RC7 586); Python 1,220 files, 0 misses (RC7 23). For Go on the verdict graph, RC2 was applied narrowly (arcs leaving a directory expansion), because reading the preregistered Go sentence as "any directory reached by import" would explain every Go item. On the exact graph no arc leaves a directory node, so RC2 and RC3 are empty.

Correction of an earlier draft: it reported 82 Python files with unclassified library-only items and called fastapi `docs_src/app_testing/app_b/test_main.py` (`from .main import app`, a relative import, in a directory with no `__init__.py`) "the only soundness-relevant disagreement". That was an instrument gap, not a library defect. Modulefinder cannot place the entry in a package, records the relative import in `badmodules` and omits the sibling. The library's sibling resolution is correct namespace-package semantics. All 118 unclassified arcs were relative imports (fastapi 54, flask 64). The truth script now marks such entries as native gaps (RC6, Addendum A2). Direction of the error: native under-reporting made M3 stricter and M4 looser, so it could not create a false pass. No library soundness disagreement was found in this run.

## 5. Stoppers ranked (F17-R3)

Closures stopped by each code, and closures the code alone stops (it is the only code over the closure's stoppers). Denominator is the selected files of the language. The Go rows are pre-GOD-2a (the archive predates the Go runtime import change; GOD-2a reclassifies unknowns such as `fmt` imports that the archive counts as `external-unpinned`) and are those of the exact graph (a closure ends at a directory node and reads no file in it); the verdict graph expanded directories and counted `external-unpinned` 1,386, `unresolved-alias` 258, `read-limit` 69 and `unbounded-glob` 36 (section 11). `directory-dependency` is class may on the exact graph.

| Language | Stop code | Closures stopped | Closures stopped by it alone |
|---|---|---:|---:|
| Python | `missing-config` | 1,198 | 78 |
| Python | `dynamic-import` | 1,120 | 0 |
| TypeScript | `unmeasured-reader` | 1,224 | 0 |
| TypeScript | `unsupported-construct` | 1,224 | 0 |
| TypeScript | `unresolved-alias` | 816 | 0 |
| TypeScript | `parse-error` | 233 | 0 |
| JavaScript | `unmeasured-reader` | 1,508 | 0 |
| JavaScript | `unsupported-construct` | 1,508 | 0 |
| JavaScript | `unresolved-alias` | 650 | 0 |
| JavaScript | `dynamic-import` | 594 | 0 |
| JavaScript | `external-unpinned` | 259 | 0 |
| Go | `unmeasured-reader` | 1,391 | 0 |
| Go | `unsupported-construct` | 1,391 | 0 |
| Go | `external-unpinned` | 1,380 | 0 |
| Go | `directory-dependency` | 1,171 | 0 |
| Go | `unresolved-alias` | 90 | 0 |
| Go | `unbounded-glob` | 4 | 0 |

`external-unpinned` and workspace packages (F18-R3). The JavaScript package resolver emits this code on an `npm:` edge without proving the package absent from the tree, so an import of a package declared inside the repository reads as external. The checked-in table therefore classes it as able to name a tree file. Method: harness-only rerun of the library side for each JavaScript and TypeScript subject (one whole-tree read, no trust). The specifier is the `Raw` of each `external-unpinned` unknown. A specifier matches when it equals a package name declared by a `package.json` inside the tree (excluding `node_modules`) or extends it with `/`. Only counts below are recorded. Resolver state: every JavaScript count here is on the resolver on main, which emits `external-unpinned` without a package-absence proof. PR 344 (not on main) requires package absence for JavaScript and emits a distinct refusal otherwise. When it lands, JavaScript `external-unpinned` counts in this section and the workspace control fixture change, and the class stays may until the full proof (LX-61) is rerun.

LX-61 landed after this measurement: the JavaScript package resolver now proves package absence and gives a same-tree workspace package a typed refusal (`unresolved-alias`) instead of `external-unpinned`. The JavaScript `external-unpinned` rows in this section, the F18-R3 table (677 unknowns, 13 matching) and the 21-closure gain note were measured on the resolver before LX-61 and are not re-measured. The verdict stands.

| Subject | Declared package names | `external-unpinned` unknowns | Matching a tree package | Distinct specifiers (matching) | Closures stopped by it (any stopper file matching) |
|---|---:|---:|---:|---:|---:|
| eslint (JS) | 14 | 534 | 8 | 104 (4) | 254 (0) |
| openlayers (JS) | 1 | 86 | 2 | 22 (1) | 5 (0) |
| webpack (JS) | 30 | 57 | 3 | 6 (1) | 0 (0) |
| JavaScript total | 45 | 677 | 13 | 132 (6) | 259 (0) |
| TypeScript total (context) | 13 | 37 | 0 | 13 (0) | 0 (0) |

In the development pool 13 of 677 JavaScript unknowns (1.9%) name a package declared in the same tree, in 13 files. None of those 13 files lies in the closure of a selected file that this code stops, so no closure's classification here depends on them. The class stays `may` because the resolver does not prove absence, not because of measured volume. No bar.

Where the stoppers come from differs by subject. For rxjs and eslint they come from the configuration files and manifests a closure reaches (`package.json`, `tsconfig.json`). For Go and for fp-ts, headlessui and webpack the seed itself is a stopper: every Go file carries its own `unmeasured-reader` (cobra 36 of 36, cli 737 of 737, prometheus 618 of 618) because the reader is not admitted as measured and the preregistration fixes no trust, and every file in fp-ts (204), headlessui (201) and webpack (746) carries its own `unsupported-construct`. So read-complete is 0 for those four TypeScript/JavaScript subjects and for Go by configuration of the seed, not by what the closure reaches. The codes always occur together, so no single code alone unlocks a TypeScript, JavaScript or Go closure. The levers are Go reader admission or measurement (or trust), and an admitted construct set for those three subjects. Python is the only language where one code (`missing-config`, 78 closures) alone stops closures.

## 6. Determinism

The engine has no workers until LX-4, so GOMAXPROCS 1 versus 4 plus input shuffling is the whole proof. The five depgraph tests above and `TestGraphVerbsDeterministicGOMAXPROCS`, `TestGraphVerbsGolden` pass at GOMAXPROCS 1 and 4. `TestGraphViewsByteEqualAcrossGOMAXPROCS` passes. The harness output for fastapi (`compare/fastapi.json`, 1,175 closures) is byte-identical at GOMAXPROCS 1 and 4: SHA-256 `2a9ce5c334c68ca711f002ccefc0e7fbb6caf3374ab5ab65f98b44d3cd9eb282`.

## 7. Limits disclosed

- **Python instrument amendments (Addendum A).** The preregistration said "stock modulefinder"; the instrument subclasses `find_module` (namespace fallback, stdlib block). v1 declared parent packages without scanning their initializers: 3 M3 miss files (36 items) and 0 M4 miss files (RC5 132). v2 scans them: 0 M3 misses, 4 M4 miss files (115 items). v3 adds the native gap for unresolved tracked relative imports: Python RC6 10 to 94, no M3 or M4 count moved. Python misses under v1 and v2. v1 and v2 artifacts are kept under `workspace/lx40/v1/` and `workspace/lx40/v2/`. No classification rule changed.
- **Python completeness is vacuous.** All 116 closure-complete files have empty library closures, and 116 of 223 M3 files have an empty library side (section 4).
- **Go and four TypeScript/JavaScript subjects are untestable under the setup.** See section 5. The Go bar can be tested only after Go reader admission as measured or trust.
- TypeScript and JavaScript M4 are vacuous (0 closure-complete files, fewer than 30), not a pass reason. They are not a reason for the MISS either.
- Python RC7 and RC5 apply as preregistered. RC5 for native-only items is checked in code against the proper-ancestor condition (all 144 native-only initializers satisfy it).
- Prometheus `go list -e` returns 164 package rows with `Error` (external packages absent from the offline module cache), exit 0. In-module directory projection is unaffected, and Go feeds only S1.
- Bar 3 for Go is unproven: no Go file reads complete, so M3 and M4 are empty. Any Go claim rests on S1 only.
- Go native is package-level, not file-level, projected to directories plus embed files. A file's own directory is excluded on both sides.
- TypeScript and JavaScript use the same pinned compiler. Programs share a parsed-source cache within a config group. Files outside a config's membership are explicit roots. react-bootstrap has no native truth.
- A directory import ends at the directory node. The graph does not expand it to the files directly in the directory (the expansion, `via_directory` and attributed reach move to LX-40b). The node carries `directory-dependency`, classed may: forward it hides the arcs to its files, reverse it may name any file under it. The stop is global: every Go reverse closure and every cycles run over a tree where some edge names a directory reads incomplete, whatever the seed, and a path search reads incomplete only when it reaches a directory node. The harness still projects every Go file to its directory, so a directory node and the files of an expansion map to the same comparison item.
- Python RC7 ("bare specifier") is broad: every absolute import counts. It explained nothing in M3.
- fp-ts, headlessui, react-bootstrap and webpack yield no file read complete, so TypeScript subset evidence is rxjs only and JavaScript is eslint and openlayers.
- The development pool only. The sealed holdout was not read.
- Files whose names the path filter rejects (commas, brackets) are skipped by the tree reader. None is a selected file; the harness fails if one is.

## 8. Reproduction

Prepare: clone each pinned subject from the local caches to a clean detached checkout under `workspace/lx40/corpora/NAME` (commit and selection checked against the pins files). Then, with the lane environment sourced:

0. Environment: the default Go module cache of the lane user must hold the pinned subjects' dependencies (`GOPROXY=off`); its path is recorded in each Go truth file. Pins are enforced by the script.
1. Truth, one command per subject: `python3.13 -I -B -S calibration/oracles/lx-closure/lx40_closure_native.py {py|go|ts} NAME workspace/lx40/corpora/NAME workspace/lx40/truth/NAME.json` (`LX40_TS_COMPILER` names the pinned `typescript.js`).
2. Manifest `workspace/lx40/manifest.json`: list of `{name, lang, root, truth}`.
3. Library: `FATHOM_LX40_NATIVE=workspace/lx40 FATHOM_LX40_DEPS_KINDS=build-input,config-ref,embed,exec,import,include go test ./cmd/fathom-lang -run TestClosureNativeAgreement -count=1 -timeout 30m` (`FATHOM_LX40_ONLY=NAME` for one subject). The verdict run names every kind explicitly: since Addendum D an unset `FATHOM_LX40_DEPS_KINDS` follows the default kinds (section 12).
4. Tally: `python3.13 calibration/oracles/lx-closure/lx40_classify.py workspace/lx40 > results-main.json`; add `supplementary` for S1 or `sensitivity` for the post-hoc check.
5. Gate tests: `go test ./pkg/depgraph -run 'TestGraphViewsAgreeWithNaiveReference|TestGraphViewsInputOrderInvariant|TestClosureThroughUnknownNeverComplete|TestReverseClosureStopsOnOutsideUnknown|TestGraphViewsByteEqualAcrossGOMAXPROCS' -count=1` with `GOMAXPROCS=1` and `4`, and `go test ./cmd/fathom-lang -run 'TestGraphVerbsDeterministicGOMAXPROCS|TestClosureThroughUnknownIsIncompleteCLI|TestGraphVerbsGolden' -count=1`.
6. Instrument unit tests: `python3.13 -I -B calibration/oracles/lx-closure/test_lx40_classify.py` and `test_lx40_native.py`.

## 9. Digests

| Artifact | SHA-256 |
|---|---|
| `lx-40-graph-views-preregistration.md` (with Addendum A) | `42c6efbd899a1abb4f30e5713ac1caad30bcb7cdcde00fdd943af8a8f7fb2cc1` |
| `lx-40-graph-views-preregistration.md` (original text, before Addendum A) | `6639abd39dc6db585eedc68b6722ab7cf5dd906136dd75f9fbc12e92493fcd0f` |
| `workspace/lx40/results-main.json` | `85c0a5f37ec57bb77a8a3c9ab487db82692663922c4dff030cb5e3b17f2bd91d` |
| `workspace/lx40/results-supp.json` | `593c9ed89b772da8f6cd162399d4158f56487c481f168ba5021f896ad959f6ff` |
| `calibration/oracles/lx-closure/lx40_classify.py` | `3976c13133ae43f8d5e84257b6353bc8b16288ebcb6ce60bf29aa20f2d806753` |
| `calibration/oracles/lx-closure/lx40_closure_native.py` | `4eee4fba88774a47e43b825bd89c90dbaa27e4f7cf32fab053e60f49f9590b8a` |
| `calibration/oracles/lx-closure/lx40_closure_ts.cjs` | `45516a01a72195f99601ad71d9a382f1ad6921255cd85beb30a46006280c8e1e` |
| `calibration/oracles/lx-closure/test_lx40_classify.py` | `166b9f256d7118ddd67b97a3315947159681b2a59219ba287201624844033cd2` |
| `calibration/oracles/lx-closure/test_lx40_native.py` | `23351c6a85f02f623ae6fa0a51b545ab4c6343d8bf964dba789c2c6543c632a8` |
| `cmd/fathom-lang/closure_native_test.go` | `7a348a4eec5bca0f45f6d8047c938f37c3294be5b22572ef53a48c2f86288572` |

Frozen native truth (first 16 hex of SHA-256): attrs `d26065435ac424fb`, flask `282f8b79390f003b`, fastapi `14861022a5c2e79f`, fp-ts `da37e9d87f52ca44`, rxjs `9307a6e6ed3139d9`, react-bootstrap `76302793b42e6916`, headlessui `bce7329d25f191c9`, eslint `43d8e3d4eca20510`, openlayers `b449d3aa9f46a433`, webpack `ee2e991f6aa25728`, cobra `99ed61f0d424d515`, cli `e1f696b93ec586fc`, prometheus `231280f19c4c1801` (Go files regenerated with pins enforced and raw `go list` records added; every earlier field is identical to the first run). Compare files: attrs `c33c1fc16f1a31de`, flask `9b7224d08892db00`, fastapi `2a9ce5c334c68ca7`, fp-ts `cc5e6860edd94a03`, rxjs `064e0f72c9b760e9`, react-bootstrap `e042faf8a77e09a7`, headlessui `a06d9adb76402213`, eslint `5e18ec9886f81efd`, openlayers `67865ca33fa46cb6`, webpack `1f56b8d284b97b15`, cobra `5b251d11d6b9df70`, cli `0fd1cd329a95cb9d`, prometheus `e83702c9fa1f9425`.

## 10. Addendum B: supplementary M5 and stop tallies (post-hoc, outside the verdict)

Written after the verdict, on architect ruling F19-R4 and F19-R5. No bar attaches to anything here and nothing above changes. The preregistration records this in its Addendum B (dated 2026-12-02; the file now hashes to `53dac59b759b4b8ee29d3fe0a5d00292088483d2202cd639e3f416cf1bf2ca52`, the Addendum A hash in the header is the file before this note).

Method. The same opt-in harness (`TestClosureNativeAgreement`) ran with `FATHOM_LX40_DEPS_KINDS=import,embed`, which passes `-deps-kinds import,embed` to the graph build (arcs of the other kinds, and the stops of nodes reached only through them, drop out). Same trees, same frozen native truth, same classifier under the pinned `python3.13 -I -B -S`, same residue classes. The harness also writes, per subject, the unknowns of every file read (`unknowns/NAME.json`: code, line, decidable-by, and the reader's `Raw`, an import specifier or file name, never file text). The every-kind run (then the default) was repeated on the changed harness: all 13 `compare/NAME.json` are equal to the verdict run apart from the new `deps_kinds` field. Labels in the tallies come from a fixed rule (`lx40_m5_tallies.py`). Source lines and configuration files were read only to choose a label and are not quoted.

### 10.1 M5: closure-complete share over import and embed arcs

Share of selected files whose forward closure reads complete. "Every kind" is the verdict population (the closure-complete share in the opening paragraphs). Read complete is the share of files whose own read is complete.

| Language | Subject | Selected | Read complete | Closure complete, every kind | Closure complete, import+embed (M5) |
|---|---|---:|---:|---:|---:|
| Python | fastapi | 1175 | 216 (18.4%) | 110 (9.4%) | 110 (9.4%) |
| Python | flask | 83 | 3 (3.6%) | 3 (3.6%) | 3 (3.6%) |
| Python | attrs | 56 | 4 (7.1%) | 3 (5.4%) | 3 (5.4%) |
| Python | all | 1314 | 223 (17.0%) | 116 (8.8%) | 116 (8.8%) |
| TypeScript | fp-ts | 204 | 0 (0.0%) | 0 (0.0%) | 0 (0.0%) |
| TypeScript | rxjs | 586 | 250 (42.7%) | 0 (0.0%) | 34 (5.8%) |
| TypeScript | react-bootstrap | 233 | 0 (0.0%) | 0 (0.0%) | 0 (0.0%) |
| TypeScript | headlessui | 201 | 0 (0.0%) | 0 (0.0%) | 0 (0.0%) |
| TypeScript | all | 1224 | 250 (20.4%) | 0 (0.0%) | 34 (2.8%) |
| JavaScript | eslint | 389 | 302 (77.6%) | 0 (0.0%) | 46 (11.8%) |
| JavaScript | openlayers | 373 | 146 (39.1%) | 0 (0.0%) | 84 (22.5%) |
| JavaScript | webpack | 746 | 0 (0.0%) | 0 (0.0%) | 0 (0.0%) |
| JavaScript | all | 1508 | 448 (29.7%) | 0 (0.0%) | 130 (8.6%) |
| Go | cobra | 36 | 0 (0.0%) | 0 (0.0%) | 0 (0.0%) |
| Go | cli | 737 | 0 (0.0%) | 0 (0.0%) | 0 (0.0%) |
| Go | prometheus | 618 | 0 (0.0%) | 0 (0.0%) | 0 (0.0%) |
| Go | all | 1391 | 0 (0.0%) | 0 (0.0%) | 0 (0.0%) |

Python and Go do not move: Python closures have no config-ref arcs and stop on `missing-config` and `dynamic-import`, Go closures stop on their own `unmeasured-reader` and `unsupported-construct`. Dropping config-ref arcs frees 34 of 1,224 TypeScript closures (all rxjs) and 130 of 1,508 JavaScript closures (eslint 46, openlayers 84). fp-ts, react-bootstrap, headlessui and webpack stay at 0.

### 10.2 M3 and M4 on that population

Same rules as section 4. M3 is every file read complete with native truth, M4 is equality over closure-complete files.

| Language | M3 files | M3 exact | M3 with residue | M3 misses | M4 files | M4 equal | M4 residue | M4 misses | M4 files with library items |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Python | 223 | 223 | 0 | 0 | 116 | 46 | 66 | 4 files, 115 items | 0 |
| TypeScript | 250 | 250 | 0 | 0 | 34 | 34 | 0 | 0 | 12 |
| JavaScript | 448 | 448 | 0 | 0 | 130 | 130 | 0 | 0 | 46 |
| Go | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

- Python is unchanged: the same four M4 miss files (RC5 144 native-only items, 115 unclassified).
- TypeScript and JavaScript: RC1 residue (the two config files per file in section 4) no longer arises, so every M3 file is exact (TypeScript 228 of 250 and JavaScript 364 of 448 have library items, all shared with native). M4 is now populated: 34 and 130 closure-complete files, all equal to native. Only 12 (rxjs) and 46 (eslint 13, openlayers 33) have a non-empty closure, and the largest closure holds 2, 10 and 7 items (rxjs, eslint, openlayers). The count rule of A4 (30 files) is met, the evidence is small.
- Go: M3 and M4 stay empty, bar 3 stays unproven.

### 10.3 Tally A: unsupported-construct and missing-config by construct or missing input

Per subject, top five labels. Closures stopped = selected files whose closure holds a stopper that carries the label. Files carrying = distinct stopper files carrying it. `no-reader:X` is a reached file with no deps reader, by name class (`unsupported-construct` is the code a file with no reader receives). `tsconfig-unprovable:T` is the project-level unknown with the configuration file as `Raw`, T names the settings that make the reader refuse the file.

Verdict population (every dependency kind), `unsupported-construct`. Go rows are those of the exact graph:

| Subject | Label | Closures stopped | Files carrying (stoppers) | Selected |
|---|---|---:|---:|---:|
| fastapi | none | 0 | 0 | 1175 |
| flask | none | 0 | 0 | 83 |
| attrs | none | 0 | 0 | 56 |
| fp-ts | `no-reader:package.json` | 204 | 1 | 204 |
| fp-ts | `no-reader:tsconfig*.json` | 204 | 1 | 204 |
| fp-ts | `tsconfig-unprovable:types` | 204 | 204 | 204 |
| fp-ts | `ambient-declaration` | 189 | 39 | 204 |
| rxjs | `no-reader:package.json` | 586 | 1 | 586 |
| rxjs | `no-reader:tsconfig*.json` | 586 | 3 | 586 |
| rxjs | `triple-slash-reference` | 226 | 2 | 586 |
| rxjs | `tsconfig-unprovable:extends+references` | 193 | 189 | 586 |
| react-bootstrap | `no-reader:package.json` | 233 | 1 | 233 |
| react-bootstrap | `no-reader:tsconfig*.json` | 233 | 2 | 233 |
| react-bootstrap | `tsconfig-unprovable:extends` | 233 | 233 | 233 |
| react-bootstrap | `automatic-jsx-runtime` | 206 | 199 | 233 |
| react-bootstrap | `other-loader-call` | 1 | 1 | 233 |
| headlessui | `no-reader:package.json` | 201 | 1 | 201 |
| headlessui | `no-reader:tsconfig*.json` | 201 | 1 | 201 |
| headlessui | `tsconfig-unprovable:importHelpers` | 201 | 201 | 201 |
| eslint | `no-reader:package.json` | 389 | 2 | 389 |
| eslint | `package-resolution-unsupported` | 316 | 1 | 389 |
| eslint | `jsdoc-import-tag` | 31 | 12 | 389 |
| eslint | `loader-call-shape` | 9 | 2 | 389 |
| openlayers | `no-reader:package.json` | 373 | 1 | 373 |
| openlayers | `no-reader:tsconfig*.json` | 373 | 1 | 373 |
| openlayers | `jsdoc-import-type` | 289 | 222 | 373 |
| openlayers | `no-reader:package-lock.json` | 279 | 1 | 373 |
| openlayers | `same-line-ambiguous-operands` | 279 | 30 | 373 |
| webpack | `no-reader:package.json` | 746 | 1 | 746 |
| webpack | `no-reader:tsconfig*.json` | 746 | 1 | 746 |
| webpack | `tsconfig-unprovable:types` | 746 | 786 | 746 |
| webpack | `jsdoc-import-tag` | 679 | 580 | 746 |
| webpack | `jsdoc-import-type` | 617 | 168 | 746 |
| cobra | `no-reader:go.mod` | 36 | 1 | 36 |
| cobra | `no-reader:go.sum` | 36 | 1 | 36 |
| cobra | `sibling-test-file` | 36 | 36 | 36 |
| cobra | `sibling-build-constraint-cgo-or-package-mismatch` | 26 | 26 | 36 |
| cobra | `native-companion-file` | 19 | 19 | 36 |
| cli | `no-reader:go.mod` | 737 | 1 | 737 |
| cli | `no-reader:go.sum` | 737 | 1 | 737 |
| cli | `sibling-test-file` | 708 | 684 | 737 |
| cli | `sibling-build-constraint-cgo-or-package-mismatch` | 515 | 382 | 737 |
| cli | `sibling-os-arch-file` | 509 | 376 | 737 |
| prometheus | `no-reader:go.mod` | 618 | 4 | 618 |
| prometheus | `no-reader:go.sum` | 618 | 4 | 618 |
| prometheus | `sibling-test-file` | 583 | 555 | 618 |
| prometheus | `sibling-build-constraint-cgo-or-package-mismatch` | 382 | 287 | 618 |
| prometheus | `native-companion-file` | 303 | 291 | 618 |

Verdict population, `missing-config` (only Python carries it, the missing input is a Python import path or package root that the reader cannot see):

| Subject | Label | Closures stopped | Files carrying (stoppers) | Selected |
|---|---|---:|---:|---:|
| fastapi | `third-party-no-python-path` | 1054 | 634 | 1175 |
| fastapi | `stdlib-module-no-python-path` | 1043 | 626 | 1175 |
| fastapi | `in-tree-package-no-python-path` | 997 | 97 | 1175 |
| fastapi | `relative-import-no-package-root` | 997 | 28 | 1175 |
| flask | `third-party-no-python-path` | 80 | 56 | 83 |
| flask | `stdlib-module-no-python-path` | 75 | 47 | 83 |
| flask | `relative-import-no-package-root` | 70 | 28 | 83 |
| flask | `in-tree-package-no-python-path` | 48 | 47 | 83 |
| attrs | `stdlib-module-no-python-path` | 53 | 31 | 56 |
| attrs | `third-party-no-python-path` | 51 | 25 | 56 |
| attrs | `relative-import-no-package-root` | 49 | 11 | 56 |
| attrs | `in-tree-package-no-python-path` | 39 | 37 | 56 |
| fp-ts | none | 0 | 0 | 204 |
| rxjs | none | 0 | 0 | 586 |
| react-bootstrap | none | 0 | 0 | 233 |
| headlessui | none | 0 | 0 | 201 |
| eslint | none | 0 | 0 | 389 |
| openlayers | none | 0 | 0 | 373 |
| webpack | none | 0 | 0 | 746 |
| cobra | none | 0 | 0 | 36 |
| cli | none | 0 | 0 | 737 |
| prometheus | none | 0 | 0 | 618 |

Import and embed population, `unsupported-construct` (TypeScript and JavaScript only; with config-ref arcs gone the `no-reader` rows for `package.json` and `tsconfig.json` disappear):

| Subject | Label | Closures stopped | Files carrying (stoppers) | Selected |
|---|---|---:|---:|---:|
| fp-ts | `tsconfig-unprovable:types` | 204 | 204 | 204 |
| fp-ts | `ambient-declaration` | 189 | 39 | 204 |
| rxjs | `triple-slash-reference` | 226 | 2 | 586 |
| rxjs | `tsconfig-unprovable:extends+references` | 193 | 189 | 586 |
| react-bootstrap | `tsconfig-unprovable:extends` | 233 | 233 | 233 |
| react-bootstrap | `automatic-jsx-runtime` | 206 | 199 | 233 |
| react-bootstrap | `other-loader-call` | 1 | 1 | 233 |
| headlessui | `tsconfig-unprovable:importHelpers` | 201 | 201 | 201 |
| eslint | `package-resolution-unsupported` | 316 | 1 | 389 |
| eslint | `jsdoc-import-tag` | 31 | 12 | 389 |
| eslint | `loader-call-shape` | 9 | 2 | 389 |
| openlayers | `jsdoc-import-type` | 289 | 222 | 373 |
| openlayers | `same-line-ambiguous-operands` | 279 | 30 | 373 |
| openlayers | `jsdoc-import-tag` | 2 | 1 | 373 |
| webpack | `tsconfig-unprovable:types` | 746 | 786 | 746 |
| webpack | `jsdoc-import-tag` | 679 | 580 | 746 |
| webpack | `jsdoc-import-type` | 617 | 168 | 746 |
| webpack | `no-reader:*.json` | 592 | 27 | 746 |
| webpack | `other-loader-call` | 589 | 2 | 746 |

Why fp-ts, headlessui and webpack carry `unsupported-construct` on every file: one project-level cause each. The deps reader marks a `tsconfig.json` unprovable (`pkg/lang/deps/tsjs_config.go`, `parseConfig`) when it sets any of several compiler options or uses `extends` or `references`, emits one `unsupported-construct` (line 0, the file name as `Raw`) on every file under it and turns every bare import into `unresolved-alias`. fp-ts and webpack: the root `tsconfig.json` sets `compilerOptions.types` to a non-empty list (204 of 204 and 746 of 746 selected files). headlessui: the package `tsconfig.json` files set `importHelpers` (201 of 201). react-bootstrap (`extends`, 233 of 233) and rxjs (`extends` with `references`, 193 of 586) carry the same mechanism. Whether each setting changes module resolution is not decided here.

### 10.4 Stop codes on the import and embed population

Same table as section 5, per TypeScript and JavaScript subject, top five codes.

| Language | Subject | Stop code | Closures stopped | Stopped by it alone | Selected |
|---|---|---|---:|---:|---:|
| TypeScript | fp-ts | `unsupported-construct` | 204 | 15 | 204 |
| TypeScript | fp-ts | `parse-error` | 189 | 0 | 204 |
| TypeScript | fp-ts | `unresolved-alias` | 81 | 0 | 204 |
| TypeScript | rxjs | `unsupported-construct` | 412 | 218 | 586 |
| TypeScript | rxjs | `unresolved-alias` | 334 | 139 | 586 |
| TypeScript | rxjs | `parse-error` | 2 | 0 | 586 |
| TypeScript | react-bootstrap | `unsupported-construct` | 233 | 4 | 233 |
| TypeScript | react-bootstrap | `unresolved-alias` | 229 | 0 | 233 |
| TypeScript | react-bootstrap | `parse-error` | 1 | 0 | 233 |
| TypeScript | headlessui | `unsupported-construct` | 201 | 29 | 201 |
| TypeScript | headlessui | `unresolved-alias` | 172 | 0 | 201 |
| TypeScript | headlessui | `parse-error` | 41 | 0 | 201 |
| JavaScript | eslint | `unsupported-construct` | 321 | 89 | 389 |
| JavaScript | eslint | `external-unpinned` | 254 | 21 | 389 |
| JavaScript | eslint | `unresolved-alias` | 19 | 0 | 389 |
| JavaScript | eslint | `dynamic-import` | 8 | 0 | 389 |
| JavaScript | openlayers | `unsupported-construct` | 289 | 284 | 373 |
| JavaScript | openlayers | `external-unpinned` | 5 | 0 | 373 |
| JavaScript | webpack | `unsupported-construct` | 746 | 115 | 746 |
| JavaScript | webpack | `unresolved-alias` | 631 | 0 | 746 |
| JavaScript | webpack | `unmeasured-reader` | 592 | 0 | 746 |
| JavaScript | webpack | `dynamic-import` | 586 | 0 | 746 |

### 10.5 Tally B: hub files per stop code

The three files that carry each stop code and stop the most closures (per language, subject-prefixed, counts over all selected files of the language). A hub is stopped-closure count, not a ranking of cause.

Verdict population (every dependency kind; Go rows are those of the exact graph):

| Language | Stop code | Hub file (subject: path) | Closures stopped | Of selected |
|---|---|---|---:|---:|
| Python | `missing-config` | `fastapi: fastapi/background.py` | 998 | 1314 |
| Python | `missing-config` | `fastapi: fastapi/concurrency.py` | 998 | 1314 |
| Python | `missing-config` | `fastapi: fastapi/exceptions.py` | 998 | 1314 |
| Python | `dynamic-import` | `fastapi: fastapi/types.py` | 998 | 1314 |
| Python | `dynamic-import` | `fastapi: fastapi/_compat/main.py` | 997 | 1314 |
| Python | `dynamic-import` | `fastapi: fastapi/_compat/shared.py` | 997 | 1314 |
| TypeScript | `unsupported-construct` | `rxjs: package.json` | 586 | 1224 |
| TypeScript | `unsupported-construct` | `rxjs: tsconfig.json` | 260 | 1224 |
| TypeScript | `unsupported-construct` | `react-bootstrap: package.json` | 233 | 1224 |
| TypeScript | `unresolved-alias` | `react-bootstrap: src/helpers.ts` | 195 | 1224 |
| TypeScript | `unresolved-alias` | `react-bootstrap: src/ThemeProvider.tsx` | 189 | 1224 |
| TypeScript | `unresolved-alias` | `rxjs: spec/helpers/observableMatcher.ts` | 147 | 1224 |
| TypeScript | `parse-error` | `fp-ts: src/Either.ts` | 189 | 1224 |
| TypeScript | `parse-error` | `fp-ts: src/Filterable.ts` | 189 | 1224 |
| TypeScript | `parse-error` | `fp-ts: src/FilterableWithIndex.ts` | 189 | 1224 |
| TypeScript | `unmeasured-reader` | `rxjs: package.json` | 586 | 1224 |
| TypeScript | `unmeasured-reader` | `rxjs: tsconfig.json` | 260 | 1224 |
| TypeScript | `unmeasured-reader` | `react-bootstrap: package.json` | 233 | 1224 |
| JavaScript | `unsupported-construct` | `webpack: package.json` | 746 | 1508 |
| JavaScript | `unsupported-construct` | `webpack: tsconfig.json` | 746 | 1508 |
| JavaScript | `unsupported-construct` | `webpack: lib/util/identifier.js` | 600 | 1508 |
| JavaScript | `unresolved-alias` | `webpack: lib/util/identifier.js` | 600 | 1508 |
| JavaScript | `unresolved-alias` | `webpack: lib/util/fs.js` | 593 | 1508 |
| JavaScript | `unresolved-alias` | `webpack: lib/Template.js` | 591 | 1508 |
| JavaScript | `unmeasured-reader` | `webpack: package.json` | 746 | 1508 |
| JavaScript | `unmeasured-reader` | `webpack: tsconfig.json` | 746 | 1508 |
| JavaScript | `unmeasured-reader` | `webpack: schemas/WebpackOptions.json` | 589 | 1508 |
| JavaScript | `dynamic-import` | `webpack: lib/ProgressPlugin.js` | 586 | 1508 |
| JavaScript | `dynamic-import` | `webpack: lib/WebpackOptionsApply.js` | 586 | 1508 |
| JavaScript | `dynamic-import` | `webpack: lib/css/cssMinify.js` | 586 | 1508 |
| JavaScript | `external-unpinned` | `eslint: lib/rules/utils/ast-utils.js` | 209 | 1508 |
| JavaScript | `external-unpinned` | `eslint: lib/linter/code-path-analysis/debug-helpers.js` | 26 | 1508 |
| JavaScript | `external-unpinned` | `eslint: lib/shared/traverser.js` | 21 | 1508 |
| Go | `unmeasured-reader` | `cli: go.mod` | 737 | 1391 |
| Go | `unmeasured-reader` | `cli: go.sum` | 737 | 1391 |
| Go | `unmeasured-reader` | `prometheus: go.mod` | 604 | 1391 |
| Go | `unsupported-construct` | `cli: go.mod` | 737 | 1391 |
| Go | `unsupported-construct` | `cli: go.sum` | 737 | 1391 |
| Go | `unsupported-construct` | `prometheus: go.mod` | 604 | 1391 |
| Go | `external-unpinned` | `prometheus: tsdb/block.go` | 39 | 1391 |
| Go | `external-unpinned` | `prometheus: tsdb/blockwriter.go` | 39 | 1391 |
| Go | `external-unpinned` | `prometheus: tsdb/compact.go` | 39 | 1391 |
| Go | `unresolved-alias` | `prometheus: cmd/promtool/main.go` | 20 | 1391 |
| Go | `unresolved-alias` | `prometheus: cmd/promtool/query.go` | 20 | 1391 |
| Go | `unresolved-alias` | `cli: pkg/cmd/extension/manager.go` | 11 | 1391 |
| Go | `unbounded-glob` | `prometheus: promql/promqltest/test.go` | 4 | 1391 |

Import and embed population:

| Language | Stop code | Hub file (subject: path) | Closures stopped | Of selected |
|---|---|---|---:|---:|
| Python | `missing-config` | `fastapi: fastapi/background.py` | 998 | 1314 |
| Python | `missing-config` | `fastapi: fastapi/concurrency.py` | 998 | 1314 |
| Python | `missing-config` | `fastapi: fastapi/exceptions.py` | 998 | 1314 |
| Python | `dynamic-import` | `fastapi: fastapi/types.py` | 998 | 1314 |
| Python | `dynamic-import` | `fastapi: fastapi/_compat/main.py` | 997 | 1314 |
| Python | `dynamic-import` | `fastapi: fastapi/_compat/shared.py` | 997 | 1314 |
| TypeScript | `unsupported-construct` | `rxjs: src/internal/types.ts` | 226 | 1224 |
| TypeScript | `unsupported-construct` | `fp-ts: src/HKT.ts` | 198 | 1224 |
| TypeScript | `unsupported-construct` | `react-bootstrap: src/helpers.ts` | 195 | 1224 |
| TypeScript | `unresolved-alias` | `react-bootstrap: src/helpers.ts` | 195 | 1224 |
| TypeScript | `unresolved-alias` | `react-bootstrap: src/ThemeProvider.tsx` | 189 | 1224 |
| TypeScript | `unresolved-alias` | `rxjs: spec/helpers/observableMatcher.ts` | 147 | 1224 |
| TypeScript | `parse-error` | `fp-ts: src/Either.ts` | 189 | 1224 |
| TypeScript | `parse-error` | `fp-ts: src/Filterable.ts` | 189 | 1224 |
| TypeScript | `parse-error` | `fp-ts: src/FilterableWithIndex.ts` | 189 | 1224 |
| JavaScript | `unsupported-construct` | `webpack: lib/util/identifier.js` | 600 | 1508 |
| JavaScript | `unsupported-construct` | `webpack: lib/util/memoize.js` | 596 | 1508 |
| JavaScript | `unsupported-construct` | `webpack: lib/RuntimeGlobals.js` | 594 | 1508 |
| JavaScript | `unresolved-alias` | `webpack: lib/util/identifier.js` | 600 | 1508 |
| JavaScript | `unresolved-alias` | `webpack: lib/util/fs.js` | 593 | 1508 |
| JavaScript | `unresolved-alias` | `webpack: lib/Template.js` | 591 | 1508 |
| JavaScript | `unmeasured-reader` | `webpack: schemas/WebpackOptions.json` | 589 | 1508 |
| JavaScript | `unmeasured-reader` | `webpack: schemas/plugins/WatchIgnorePlugin.json` | 587 | 1508 |
| JavaScript | `unmeasured-reader` | `webpack: schemas/plugins/optimize/MergeDuplicateChunksPlugin.json` | 587 | 1508 |
| JavaScript | `dynamic-import` | `webpack: lib/ProgressPlugin.js` | 586 | 1508 |
| JavaScript | `dynamic-import` | `webpack: lib/WebpackOptionsApply.js` | 586 | 1508 |
| JavaScript | `dynamic-import` | `webpack: lib/css/cssMinify.js` | 586 | 1508 |
| JavaScript | `external-unpinned` | `eslint: lib/rules/utils/ast-utils.js` | 209 | 1508 |
| JavaScript | `external-unpinned` | `eslint: lib/linter/code-path-analysis/debug-helpers.js` | 26 | 1508 |
| JavaScript | `external-unpinned` | `eslint: lib/shared/traverser.js` | 21 | 1508 |
| Go | `unmeasured-reader` | `cli: acceptance/acceptance_test.go` | 1 | 1391 |
| Go | `unmeasured-reader` | `cli: api/client.go` | 1 | 1391 |
| Go | `unmeasured-reader` | `cli: api/client_test.go` | 1 | 1391 |
| Go | `unsupported-construct` | `cli: acceptance/acceptance_test.go` | 1 | 1391 |
| Go | `unsupported-construct` | `cli: api/client.go` | 1 | 1391 |
| Go | `unsupported-construct` | `cli: api/client_test.go` | 1 | 1391 |
| Go | `external-unpinned` | `cli: acceptance/acceptance_test.go` | 1 | 1391 |
| Go | `external-unpinned` | `cli: api/client.go` | 1 | 1391 |
| Go | `external-unpinned` | `cli: api/client_test.go` | 1 | 1391 |
| Go | `unresolved-alias` | `cli: internal/config/migration/multi_account_test.go` | 1 | 1391 |
| Go | `unresolved-alias` | `cli: internal/safepaths/absolute_test.go` | 1 | 1391 |
| Go | `unresolved-alias` | `cli: internal/tableprinter/table_printer_test.go` | 1 | 1391 |
| Go | `unbounded-glob` | `prometheus: promql/promqltest/test.go` | 1 | 1391 |

Notes. `fp-ts` `parse-error` hubs are tree-sitter errors on generic call-signature and generic interface lines (HKT style); the grammar cause is not diagnosed. webpack `unmeasured-reader` hubs are `schemas/*.json` files that `require` reaches (no reader for JSON). eslint `unsupported-construct` is one file, `lib/types/index.d.ts` (316 of 389 closures), whose bare imports of a workspace package and a types package fall outside the reader's package resolution.

### 10.6 Digests

| Artifact | SHA-256 |
|---|---|
| `lx-40-graph-views-preregistration.md` (with Addendum A and B) | `53dac59b759b4b8ee29d3fe0a5d00292088483d2202cd639e3f416cf1bf2ca52` |
| `cmd/fathom-lang/closure_native_test.go` (replaces the section 9 digest: env switch and unknowns dump added) | `2fee144637c1092ba76ef2a46390dc446d3dbadfb391d9da3012905d10f435f1` |
| `calibration/oracles/lx-closure/lx40_m5_tallies.py` | `4d5269853c54db90bc36807441cbf458cea0bda87680b63366e9bc20a8f2edfc` |
| `workspace/lx40/m5/results-m5.json` | `28de3480aa16010e11da4661321531127fe022781339ce7e30092f29726276e0` |

Reproduction: step 3 of section 8 with `FATHOM_LX40_NATIVE` set to a work directory that holds a copy of `manifest.json` and `FATHOM_LX40_DEPS_KINDS=import,embed`; then `python3.13 -I -B -S lx40_classify.py WORK` for M3 and M4, and `python3.13 -I -B -S lx40_m5_tallies.py WORK_EVERY_KIND WORK` for sections 10.1, 10.3, 10.4 and 10.5 (`WORK_EVERY_KIND` holds the every-kind `compare/`; since Addendum D that run needs `FATHOM_LX40_DEPS_KINDS=build-input,config-ref,embed,exec,import,include`).

### 10.7 Matrix cells and debt (F19-R1)

The view cells are computed from the view's prerequisites (`needs`, worst state wins, `pkg/lang/capabilities.go` `viewState`). `closure`, `cycles` and `paths` need `read` and any of `deps` or `links`. For Python, TypeScript and JavaScript `read` is proven, `deps` is partial and `links` is not-applicable (it drops out), so the three views derive `partial`. Go derives `unmeasured` (its `deps` is unmeasured), so Go has no entry. Nine `view_evidence` cells in `lx-1-evidence.json` (Python, TypeScript and JavaScript, each for the three views) cite this reading as the dependency-arc reading. They carry no cap, because the derived state is already partial. Python's reason also carries the MISS: four files read complete while the closure omitted parent package initializers. The Python view debt is in `lx-2-debt.json` (three rows, `closure`, `cycles`, `paths`, each LX-56).

LX-40 verdict: MISS (Python M4: 4 of 116 closure-complete files have 115 native-only items outside the preregistered RC5, a library closure that reads complete omits what parent package initializers import. Python missed under both instrument versions for different reasons: v1 had three M3 miss files and zero M4 miss files, v2 has zero M3 miss files and four M4 miss files. Go bar 3 is unproven: no Go file can read complete under the no-trust setup. Python M4 is vacuous on real closures, TypeScript and JavaScript M4 are vacuous (0 closure-complete files). Engine reference agreement, unknown rule and determinism pass.)

## 11. Addendum C: the exact graph (scope change under F21-R7, instrument unchanged)

The graph this reading ships ends a dependency edge that resolves to a directory at the directory node (`d:`). It does not expand the node to the files in it, and the output has no `via_directory`. `directory-dependency` on the node is class may in the code table: forward it hides the arcs to its files, reverse it may name any file under it. The earlier sections were first measured on a graph that expanded directories (the verdict run). Everything below is the same instrument run again on the exact graph: `closure_native_test.go`, the five scripts under `calibration/oracles/lx-closure/` and the frozen native truth are unchanged since Addendum B (the harness digest equals section 10.6, the Addendum B harness; section 9's digest predates the switch; script and truth digests re-checked equal). Preregistration Addendum C records the scope change.

### 11.1 Python, TypeScript and JavaScript are byte-identical

Rerun: `FATHOM_LX40_NATIVE=workspace/lx40/exact` (every kind; with Addendum D, `FATHOM_LX40_DEPS_KINDS=build-input,config-ref,embed,exec,import,include`) and `workspace/lx40/exact/m5` with `FATHOM_LX40_DEPS_KINDS=import,embed`, same manifest and truth. For every Python, TypeScript and JavaScript subject the exact `compare/NAME.json` equals the verdict run once the `deps_kinds` field (added to the harness in Addendum B) is removed, and equals the Addendum B every-kind rerun (`m5/base`) byte for byte. The M5 `compare/` and every `unknowns/` file are byte-identical too. First 16 hex of SHA-256, verdict run, equal to exact with `deps_kinds` removed: fastapi `2a9ce5c334c68ca7`, flask `9b7224d08892db00`, attrs `c33c1fc16f1a31de`, fp-ts `cc5e6860edd94a03`, rxjs `064e0f72c9b760e9`, react-bootstrap `e042faf8a77e09a7`, headlessui `a06d9adb76402213`, eslint `5e18ec9886f81efd`, openlayers `67865ca33fa46cb6`, webpack `1f56b8d284b97b15`. Exact files with the field: fastapi `8113b68a6a5a51c9`, flask `1b66176fa8c3e931`, attrs `19f2fe1731f8a792`, fp-ts `2fa94a954b788ab1`, rxjs `870edb5543b300d7`, react-bootstrap `ab8b46b494a4cc7b`, headlessui `0c2f6e2e2fb1c778`, eslint `3c2604f3cc74daa8`, openlayers `61e80acfbe506342`, webpack `da00fd4359cf26d5`. The classifier output for Python, TypeScript and JavaScript (`by_lang`, main, supplementary and M5) is equal to the verdict run. The Python finding (four M4 miss files, 115 items) and the verdict MISS do not change. The directory expansion applies to Go only (a Go package import resolves to a directory), which is why only Go moves.

### 11.2 Go, verdict run (expansion) against exact graph

| Measure | Verdict run | Exact graph |
|---|---:|---:|
| Files, read complete, closure complete (every kind and import+embed) | 1,391, 0, 0 | 1,391, 0, 0 |
| M3 files, M3 misses, M4 files, M4 misses | 0, 0, 0, 0 | 0, 0, 0, 0 |
| Bar 3 | unproven | unproven |
| S1 (1,327 files with truth): misses | 0 | 0 |
| S1 library items compared, files with truth (`has_truth`; cobra, cli, prometheus) | 32,225 (70, 20,465, 11,690) | 12,342 (70, 6,474, 5,798) |
| S1 residue | RC1 2,654, RC2 3,075, RC3 73 | RC1 2,654 |
| Closures stopped by `directory-dependency` | 1,171 | 1,171 |
| Closures stopped by `external-unpinned` | 1,386 | 1,380 |
| Closures stopped by `unresolved-alias` | 258 | 90 |
| Closures stopped by `read-limit` | 69 | 0 |
| Closures stopped by `unbounded-glob` | 36 | 4 |
| Closures stopped by `unmeasured-reader`, `unsupported-construct` | 1,391, 1,391 | 1,391, 1,391 |
| Closures stopped by a code alone | none | none |
| M5 (import+embed) stoppers: `directory-dependency`, `external-unpinned`, `unresolved-alias`, `read-limit`, `unbounded-glob`, `unsupported-construct` | 988, 1,364, 126, 42, 18, 1,341 | 988, 1,334, 40, 0, 1, 1,340 |

Every Go row in this section is pre-GOD-2a. Go closure-complete share is 0 of 1,391 both ways, by the setup: every Go file carries its own `unmeasured-reader` and `unsupported-construct` stopper, so no Go closure reads complete whatever the directory handling. The Go M3 and M4 populations are empty on both graphs, so Go bar 3 stays unproven, not passed. The smaller counts for `external-unpinned`, `unresolved-alias`, `read-limit` and `unbounded-glob` come from closures that no longer continue into the files of an imported package. `directory-dependency` still stops 1,171 closures, now as a class-may stopper on the directory node itself. S1 lost RC2 and RC3 because no arc leaves a directory node, and still has no miss.

On the exact graph a Go closure ends at its first package, so S1's subset check covers far fewer items (12,342 against 32,225, files with truth) and "S1 has no miss" is a weaker claim than on the expanded graph. Both counts are over the 1,327 files with native truth (`has_truth`); counting every selected Go seed gives 32,949 and 12,590, which includes files S1 does not compare. Cobra's compare files are identical on both graphs, because no directory node is reached there: only cli and prometheus move.

Section 6 (determinism, GOMAXPROCS 1 and 4) comes from the verdict run. It was not rerun on the exact Go output. The Python, TypeScript and JavaScript digests transfer by the byte identity in 11.1.

Tallies on the exact graph: sections 10.3 (Go `unsupported-construct` labels for cli and prometheus) and 10.5 (Go hubs, both populations) are replaced in place. Sections 10.1, 10.2 and 10.4 and all non-Go rows are unchanged because their inputs are byte-identical.

### 11.3 Digests

| Artifact | SHA-256 |
|---|---|
| `lx-40-graph-views-preregistration.md` (with Addenda A, B and C) | `06c1ffc17cca8a1cdfe283cebc4abec7bc05b21fd55d07ab280e34ab2820be6e` |
| `cmd/fathom-lang/closure_native_test.go` (unchanged, equals section 10.6) | `2fee144637c1092ba76ef2a46390dc446d3dbadfb391d9da3012905d10f435f1` |
| `calibration/oracles/lx-closure/lx40_classify.py`, `lx40_closure_native.py`, `lx40_closure_ts.cjs`, `lx40_m5_tallies.py`, `test_lx40_classify.py`, `test_lx40_native.py` (unchanged, equal sections 9 and 10.6) | as listed there |
| `workspace/lx40/exact/results-main.json` | `383b8257467ce7df0c1ec89aed0778f49c6db4d3d26ccbef57bd174eb3bc60eb` |
| `workspace/lx40/exact/results-supp.json` | `79d771c3b7d8ae3f185e004aa8738c5a95f85cc4c466ce1c72f72732273bc6e2` |
| `workspace/lx40/exact/results-sens.json` | `472467e3b3a6465a72c4d6121165a2879ba9897f3b490b48bccdcd528a0fa3e1` |
| `workspace/lx40/exact/m5/results-m5.json` | `124b067d286c1c0c5983be27e3753ada6b35ae1b49ac83b342f1e5a655758a58` |
| `workspace/lx40/exact/m5/tallies.md` | `cd8d9b0063868941acb81f871bde6d76050b09ed1ec187b3815e5809d2794c32` |

Exact Go compare files (first 16 hex): cobra `a15abf6b03b1c3cd`, cli `0a05cffa2d508809`, prometheus `5d561711d2120dff`. M5 exact: cobra `1ee33ba1442ec89a`, cli `791b86200a61d6a5`, prometheus `d4d4e9310824683e`.

Reproduction: section 8 with `FATHOM_LX40_NATIVE` set to a copy of the work directory holding `manifest.json` (and a second one for M5 with `FATHOM_LX40_DEPS_KINDS=import,embed`), then `python3.13 -I -B -S lx40_classify.py WORK [supplementary|sensitivity]` and `lx40_m5_tallies.py WORK M5WORK`.

## 12. Addendum D: default kinds (import, embed, build-input), M7 (post-hoc, outside the verdict)

Architect ruling F33-R3 changed the default of `closure`, `cycles` and `paths` to the load arcs (`import`, `embed`, `build-input`); `config-ref`, `include` and `exec` are opt-in. The instrument is unchanged (`closure_native_test.go` digest equals section 10.6; the harness with `FATHOM_LX40_DEPS_KINDS` unset now follows the new default). The verdict (MISS, above) stays on the preregistered every-kind population. Preregistration Addendum D records this. Sections 1 to 11 are unchanged apart from the population line (line 5), the preregistration digest line (line 9), the section 8 step 3 reproduction line, the section 10 method and section 10.6 reproduction lines (which say every kind where they said default) and the section 11.1 rerun line. Preregistration C2's "verdict run" harness is the Addendum B harness (section 10.6 digest): section 9's digest predates the Addendum B switch.

### 12.1 The every-kind population reproduces byte for byte

The Go files below are pre-GOD-2a on both sides: the equality is between two runs of one tree, not a statement about the shipped Go reader.

Rerun with `FATHOM_LX40_DEPS_KINDS=build-input,config-ref,embed,exec,import,include` into a fresh work directory. All 13 `compare/NAME.json` files equal `workspace/lx40/exact/compare/` (SHA-256 equal, 13 of 13) and all 13 `unknowns/NAME.json` files are byte-equal. First 16 hex: fastapi `8113b68a6a5a51c9`, flask `1b66176fa8c3e931`, attrs `19f2fe1731f8a792`, fp-ts `2fa94a954b788ab1`, rxjs `870edb5543b300d7`, react-bootstrap `ab8b46b494a4cc7b`, headlessui `0c2f6e2e2fb1c778`, eslint `3c2604f3cc74daa8`, openlayers `61e80acfbe506342`, webpack `da00fd4359cf26d5`, cobra `a15abf6b03b1c3cd`, cli `0a05cffa2d508809`, prometheus `5d561711d2120dff`.

### 12.2 Closure-complete share, default kinds (read complete in brackets)

Python, TypeScript and JavaScript move nowhere against import+embed (section 10.1): their `compare/` files are identical to `exact/m5/` apart from `deps_kinds`, so build-input reaches nothing there. Go has build-input reach (12.5) and still reads 0 complete.

| Language | Subject | Selected | Closure complete, default |
|---|---|---:|---:|
| Python | fastapi | 1175 | 110 (9.4%) |
| Python | flask | 83 | 3 (3.6%) |
| Python | attrs | 56 | 3 (5.4%) |
| Python | all | 1314 | 116 (8.8%) [223 = 17.0%] |
| TypeScript | rxjs | 586 | 34 (5.8%) |
| TypeScript | fp-ts, headlessui, react-bootstrap | 638 | 0 |
| TypeScript | all | 1224 | 34 (2.8%) [250 = 20.4%] |
| JavaScript | eslint | 389 | 46 (11.8%) |
| JavaScript | openlayers | 373 | 84 (22.5%) |
| JavaScript | webpack | 746 | 0 |
| JavaScript | all | 1508 | 130 (8.6%) [448 = 29.7%] |
| Go | cobra, cli, prometheus | 1391 | 0 [0] |
| Go | all | 1391 | 0 (0.0%) [0 = 0%] |

Against the every-kind verdict population (TypeScript 0, JavaScript 0): dropping config-ref frees 34 TypeScript and 130 JavaScript closures. Python and Go do not move.

### 12.3 M3 and M4, default kinds

| Language | M3 files | M3 exact | M3 misses | M4 files | M4 equal | M4 residue | M4 misses |
|---|---:|---:|---:|---:|---:|---:|---:|
| Python | 223 | 223 | 0 | 116 | 46 | 66 | 4 files, 115 items |
| TypeScript | 250 | 250 | 0 | 34 | 34 | 0 | 0 |
| JavaScript | 448 | 448 | 0 | 130 | 130 | 0 | 0 |
| Go | 0 | 0 | 0 | 0 | 0 | 0 | 0 |

Python keeps the four M4 miss files (attrs 1, fastapi 3), so the MISS reason is the same. Go bar 3 stays unproven. `lx40_classify.py` run on `workspace/lx40/default` (`sensitivity`: 4 files, 115 items, all covered by the parent initializer closure).

### 12.4 M7: how useful an incomplete answer is

Per language, over closures with native truth (py 1,220, ts 991, js 1,508, go 1,327; 391 seeds have none, including all 233 react-bootstrap seeds). Recall is the share of native closure items the library reports, precision the share of library items that are native. Pooled is the sum of intersections over the sum of sizes, median is per closure. Items are files (Go also in-module package directories); externals are not items and the seed is not counted. Raw first.

| Language | Closures | Native items | Recall pooled / median | Precision pooled / median | Empty native / empty library |
|---|---:|---:|---|---|---:|
| Python | 1,220 | 43,826 | .959 / 1.0 | .9995 / 1.0 | 102 / 196 |
| TypeScript | 991 | 26,047 | .9996 / 1.0 | .984 / 1.0 | 220 / 216 |
| JavaScript | 1,508 | 608,096 | .895 / 1.0 | .999 / 1.0 | 152 / 204 |
| Go (default kinds, pre-GOD-2a) | 1,327 | 29,415 | .329 / .40 | 1.0 / 1.0 | 156 / 167 |

Adjusted (post-hoc; residue classes counted as agreement, `lx40_classify` imported unchanged; the preregistration applies native-only classes to M4 complete closures only): Python recall .980 / 1.0 (RC5, a parent package initializer that native reports and the library omits), JavaScript recall .900 / 1.0 (RC4). Go adjusted is not shown: every native-only directory item is RC2, so adjusted recall would count every missed package as agreement. TypeScript has no preregistered adjustment.

Complete against incomplete, complete share first (closures with native truth):

| Language | Complete closures | Native items | Recall, complete | Incomplete closures | Recall incomplete pooled / median | Precision incomplete pooled / median |
|---|---:|---:|---|---:|---|---|
| Python | 116 (9.5% of 1,220) | 259 | 0 (library reports none) | 1,104 | .964 / 1.0 | .9995 / 1.0 |
| TypeScript | 34 (3.4% of 991) | 14 | 1.0, precision 1.0 | 957 | .9996 / 1.0 | .984 / 1.0 |
| JavaScript | 130 (8.6% of 1,508) | 102 | 1.0, precision 1.0 | 1,378 | .895 / 1.0 | .999 / 1.0 |
| Go (default kinds, pre-GOD-2a) | 0 | none | no split | 1,327 | .329 / .40 | 1.0 / 1.0 |

Reading. Incomplete answers are useful in Python, TypeScript and JavaScript (recall .90 to 1.0, precision .98 to 1.0) and not in Go (recall .33 on package items missing: LX-40b). Python's 116 complete closures are the dependency-free files before LX-56: 70 closures with native items were walked as the seed alone and 115 items sit in four closures under a parent package initializer, one cause, so Python complete recall 0 is not evidence about incomplete answers.

Caveats.
1. Medians sit at 1.0 because most closures are tiny. Pooled leads. JavaScript pooled is dominated by webpack (532,184 of 608,096 native items), and TypeScript has 220 closures with no native items that are excluded from the recall median.
2. Go recall depends on the graph. The verdict run expanded directories (recall .898 every kind, .526 import and embed). The shipped exact graph ends at the directory node: on the exact graph .329 (9,688 of 29,415 native items) applies to both every-kind and default kinds, and .142 (4,186 of 29,415) is import and embed only. Each figure is its own population. Expansion arcs are absent from the shipped graph.
3. Go file and package-directory items are not counted separately yet (LX-40b). Tree-complete closures (LX-40d) are not a stratum yet.
4. Python precision (.9995) and the flask value (.652, 66 library items against 43 native) include RC7 library-only items (bare specifier) that the adjusted column counts as agreement.
5. The default drops config-ref arcs, which in webpack reach 75 native items (`file:package.json`, loaded by `require("../package.json")`): JavaScript recall is .8948 every kind and .8947 default. Every-kind also adds config-file items that native does not list. Webpack closures are all incomplete, and the JavaScript complete closures all equal native, so nothing here is unsound.

### 12.5 Arc kinds and build-input reach

The compare file records incoming arc kinds only on library-only items. On the default population every such item (2,369) is reached by an `import` arc and none by `build-input`, which says nothing about items shared with native. The reach of build-input is therefore measured by difference: default kinds against import and embed (`exact/m5`), same trees and truth.

Counted over closures with native truth (the M7 population), so closures and items share one population.

| Language | Closures whose library items differ | Items added by build-input | Of those, native |
|---|---:|---:|---:|
| Go | 866 (cli 457, prometheus 409, cobra 0) | 5,502 (cli 2,319, prometheus 3,183) | all (precision 1.0) |
| Python, TypeScript, JavaScript | 0 | 0 | 0 |

Cobra's node sets also differ (35 closures, 723 nodes added by Go sibling-file build-input arcs), but none of those nodes projects to a library item, so its item count is 0. Over all selected files (not only those with native truth) the figures are 877 closures (cli 462, prometheus 415) and 5,599 items. Build-input reach is therefore zero in Python, TypeScript and JavaScript and 5,502 items in Go, all native. Go recall moves from .142 / .20 (import and embed) to .329 / .40 with precision unchanged at 1.0. The 5,502 equals the E-all intersection gain over E-m5 in M7 (config-ref, exec and include add no native items in Go; they add library-only items: precision .785 every kind). Go closure-complete stays 0 of 1,391.

### 12.6 Digests

| Artifact | SHA-256 |
|---|---|
| `lx-40-graph-views-preregistration.md` (with Addenda A to D) | `082bf9f67cc2c1a4560f0083c789ca146d0a4af7a3c2463c1af4e4a136151508` |
| `cmd/fathom-lang/closure_native_test.go` (unchanged, equals section 10.6) | `2fee144637c1092ba76ef2a46390dc446d3dbadfb391d9da3012905d10f435f1` |
| `calibration/oracles/lx-closure/lx40_classify.py` (unchanged, equals section 9) | `3976c13133ae43f8d5e84257b6353bc8b16288ebcb6ce60bf29aa20f2d806753` |
| `calibration/oracles/lx-closure/lx40_m7.py` (new) | `69fd2b61049f039c1acd4ba2322524d09b6d638b12fe419a2a3c816870724812` |
| `workspace/lx40/default/results-main.json` | `59dd4ba84fdc50b42c14bc1e253c5373477e25301116bd0cd38ea5f619dcd588` |
| `workspace/lx40/default/results-supp.json` | `125dcd956b94dd8eb55cf5eda72fb91eac85a524e15e3e716ed540682000ef74` |
| `workspace/lx40/default/results-sens.json` | `472467e3b3a6465a72c4d6121165a2879ba9897f3b490b48bccdcd528a0fa3e1` |
| M7 output, `lx40_m7.py` over `default`, `exact`, `exact/m5` with `--all` | `b539825e8f58872dfa59c1b8099093aa80c301f2139ccae9f02fc01ac5fcb4ca` |

Reproduction. Default kinds: section 8 step 3 with `FATHOM_LX40_NATIVE` set to a copy of the work directory holding `manifest.json` and `FATHOM_LX40_DEPS_KINDS` unset; then `python3.13 -I -B -S lx40_classify.py WORK [supplementary|sensitivity]`. M7: `python3.13 -I -B -S lx40_m7.py OUT.json D-default=WORK E-all=WORK_EVERY_KIND E-m5=WORK_IMPORT_EMBED --all` (the population names are keys in the output, so they are part of the digest). Every-kind verdict run: the explicit list in section 8 step 3.

### 12.7 Matrix cells

The view cells derive from the readers' proven state (`needs`), not from the default kinds, so no cell state changes. The evidence reasons cite this reading's path unchanged. One change supersedes section 10 for Python only: the three Python cells now carry cap `partial`, so they cannot read proven before the F27-R1 reread closes their LX-56 view debt, and the parity rule that every capped cell owes view debt keeps those three debt rows in place (LX-40a FIX 1). The cells still read partial. TypeScript and JavaScript carry no cap.

## 13. Rerun on LAND-73

Same instrument, same frozen cohorts, same frozen native truth and manifest (copied unchanged). Not a re-interpretation: the preregistered verdict MISS stands, and the plan row stays open. LX-56 is not composed (it lands separately), LX-40b (package-directory expansion) and LX-40d (stopper classification) are out of scope.

Tree identity. Base `bb30e20a8` (main at LAND-73), stack `5b65ca670`, `e241a50da`, `d74885b04`, `d36463366` (`git rev-parse HEAD` = `d3646336603383b8acebd2396b935a841456ef1d`), plus the uncommitted LX-40 fix-round working tree: `git diff HEAD | shasum -a 256` first 16 hex = `aa26dde2a1530cac`, taken before this section was written. Main on this base carries GOD-2a (Go runtime import targets), LX-61 (JavaScript package resolver requires package absence), LX-63 (valid UTF-8 tracked paths admitted) and LX-64 (outside-tree proof code, no producer). LX-56 is absent.

Instrument digests are unchanged: `closure_native_test.go` `2fee144637c1092ba76ef2a46390dc446d3dbadfb391d9da3012905d10f435f1` (equals section 12.6), `lx40_classify.py` `3976c131...a806753` (equals section 9), `lx40_m7.py` `69fd2b61...4812` (equals section 12.6), `lx40_closure_native.py` unchanged by `git status`. The M7 script reproduced the archived M7 digest `b539825e8f58872d` on the archived work directories before it was used on the new ones.

Commands. Every Go invocation went through the lane lock with `-p 2`, one at a time, without `-race` (as the archived runs): `FATHOM_LX40_NATIVE=workspace/lx40/land73-everykind FATHOM_LX40_DEPS_KINDS=build-input,config-ref,embed,exec,import,include go test -p 2 -count=1 -timeout 50m ./cmd/fathom-lang -run TestClosureNativeAgreement` (111.6 s) and the same with `land73-default` and `FATHOM_LX40_DEPS_KINDS` unset (156.6 s). Both pass. Then `lx40_classify.py WORK [supplementary|sensitivity]` on each and `lx40_m7.py` over `D-default=land73-default E-all=land73-everykind E-m5=exact/m5 --all`. The import+embed (M5) population was not rerun, so `E-m5` is the archived pre-GOD-2a run.

### 13.1 Numbers, archived against LAND-73

Closure-complete share, M3 and M4 (read complete in brackets for M3 files). Archived rows keep their pre-GOD-2a labels.

| Language | Population | Closure complete, archived | Closure complete, LAND-73 | M3 files (exact, misses), archived | M3, LAND-73 | M4 files (equal, residue, miss files), archived | M4, LAND-73 |
|---|---|---:|---:|---|---|---|---|
| Python | every kind | 116 of 1,314 | 116 of 1,314 | 223 (223, 0) | 223 (223, 0) | 116 (46, 66, 4) | 116 (46, 66, 4) |
| TypeScript | every kind | 0 of 1,224 | 0 of 1,224 | 250 (250, 0) | 250 (250, 0) | 0 | 0 |
| JavaScript | every kind | 0 of 1,508 | 0 of 1,508 | 448 (448, 0) | 445 (445, 0) | 0 | 0 |
| Go (pre-GOD-2a archived) | every kind | 0 of 1,391 | 0 of 1,391 | 0 | 0 | 0 | 0 |
| Python | default | 116 | 116 | 223 (223, 0) | 223 (223, 0) | 116 (46, 66, 4) | 116 (46, 66, 4) |
| TypeScript | default | 34 | 34 | 250 (250, 0) | 250 (250, 0) | 34 (34, 0, 0) | 34 (34, 0, 0) |
| JavaScript | default | 130 | 130 | 448 (448, 0) | 445 (445, 0) | 130 (130, 0, 0) | 130 (130, 0, 0) |
| Go (pre-GOD-2a archived) | default | 0 | 0 | 0 | 0 | 0 | 0 |

Closure-complete share by language is unchanged on both populations: Python 8.8%, TypeScript 0% every kind and 2.8% default, JavaScript 0% every kind and 8.6% default, Go 0%. Files read complete: Python 223, TypeScript 250, Go 0, JavaScript 445 (archived 448). Python M4 still has four miss files (attrs `src/attr/_config.py`; fastapi `fastapi/dependencies/__init__.py`, `fastapi/openapi/__init__.py`, `fastapi/openapi/constants.py`) and 115 items; the sensitivity result is unchanged (4 files, 115 items, all covered by the parent initializer closure). Go bar 3 stays unproven (every Go file carries `unmeasured-reader`).

Stopper tallies (closures stopped by the code, denominator the selected files of the language). Only rows that moved:

| Language | Code | Archived (every kind and default) | LAND-73 every kind | LAND-73 default |
|---|---|---:|---:|---:|
| JavaScript | `external-unpinned` | 259 | 19 | 19 |
| JavaScript | `parse-error` | 0 | 340 | 340 |
| JavaScript | `unsupported-construct` | 1,356 (default) | 1,508 | 1,067 |
| Go (archived pre-GOD-2a) | `external-unpinned` | 1,380 | 1,280 | 1,280 |

Alone-stoppers moved on the default population: JavaScript `external-unpinned` 21 to 1, `unsupported-construct` 488 to 405, new `parse-error` 306; Go `unmeasured-reader` alone 0 to 10. Python and TypeScript tallies are unchanged. Go `directory-dependency` 1,171, `unresolved-alias` 90 and `unbounded-glob` 4 are unchanged (no LX-40b expansion).

M7 (default kinds): all four languages, and every complete/incomplete split, are identical to section 12.4 (Python recall .959 / 1.0, precision .9995 / 1.0; TypeScript .9996 / 1.0 and .984 / 1.0; JavaScript .895 / 1.0 and .999 / 1.0 on 1,508; Go .329 / .40 and 1.0 / 1.0 on 1,327). Go is now measured on GOD-2a, and its pooled and median recall do not move because the archived and the new library items are the same (9,688 of 29,415 native items). Every-kind M7 moved for JavaScript only: library items 547,282 to 551,787 with intersection unchanged (544,135), so pooled precision .9942 to .9861 and recall .8948 unchanged. The extra 4,505 items are 15 `package.json` files in the eslint test fixtures that the LX-61 absence proof now reads as config inputs (see below), listed by no native closure.

### 13.2 Files compared with the archived runs

Archived: `workspace/lx40/exact` (every kind) and `workspace/lx40/default`. New: `land73-everykind` and `land73-default`. Same 13 subjects, same file lists.

Byte-equal `compare/` and `unknowns/`, both populations: fastapi, flask, attrs (Python), fp-ts, rxjs, react-bootstrap (TypeScript). Differing, with cause:

| Subject | Files that differ (of selected) | What changed | Cause |
|---|---|---|---|
| cobra, cli, prometheus (Go) | 36, 701, 574 (of 36, 737, 618) | `own_codes` and `stoppers` only; library items and nodes identical. `external-unpinned` unknowns fall 178 to 11, 3,932 to 1,235, 4,248 to 1,456 | GOD-2a: a trusted Go import of a toolchain package resolves to a runtime target. Not LX-40 |
| eslint (JavaScript) | 340 of 389 | 402 `parse-error` unknowns added (8 to 410) in place of `external-unpinned` (534 to 142); `unselected_skips` 9 to 0; every kind also adds 15 `package.json` config-ref items to 340 closures (`lib_only`, `lib_items`) | LX-61: a bare package import is no longer reported as external when the tree holds a package manifest; the absence proof reads every manifest and the 340 new `parse-error` stoppers carry the bare package name as `Raw`. The manifest list now includes `tests/fixtures/ignored-paths/broken-package-json/package.json`; the inventory refusal is inferred from that, the per-file cause was not traced. LX-63: the 9 skipped tracked paths are now admitted |
| openlayers (JavaScript) | 279 of 373 | `external-unpinned` 86 to 44, `unresolved-alias` 57 to 50, `unsupported-construct` 2,194 to 2,669; 3 files lose `file_complete` | LX-61 (a package name the inventory finds is `unresolved-alias`, others re-coded) |
| headlessui (TypeScript) | compare 0, unknowns changed | `compare/` differs only in `unselected_skips` 2 to 0; unknowns `external-unpinned` 11 to 69, `unresolved-alias` 277 to 330, `unsupported-construct` 568 to 463, `dynamic-import` 2 to 3 | LX-63 (skips 2 to 0) and LX-61 inferred (not traced); no closure, M3 or M4 change |
| webpack (JavaScript) | compare 0, unknowns changed | `compare/` differs only in `unselected_skips` 45 to 0; unknowns `external-unpinned` 57 to 45, `unmeasured-reader` +14, `unresolved-alias` +1, `unsupported-construct` +61 | LX-63 (the 45 skipped tracked paths are now read) and LX-61 |

The default-kinds `compare/` differs from the archive in the same files for the same causes; there the eslint 340 closures stop on `parse-error` and the config-ref items do not appear. The FIX 1 and fix-round graph rules (admission, wording) moved no `closure complete` flag in any subject; the only `file_complete` change is the three openlayers files. GOD-2a explains every Go difference, LX-61 and LX-63 explain every JavaScript and TypeScript difference, and no difference is attributed to LX-56 (not composed).

### 13.3 Does the verdict change

No. Python M4 has the same four miss files and 115 unclassified items, so bar 3 stays MISS by the preregistered rule. JavaScript and TypeScript M3 and M4 stay exact (zero misses; M3 JavaScript 445 instead of 448 because three openlayers files lose their read-complete status under LX-61). Go bar 3 is still unproven, not passed. The plan row stays open.

### 13.4 Digests

| Artifact | SHA-256 (first 16 hex) |
|---|---|
| `workspace/lx40/land73-everykind/results-main.json` | `545534aaf0619f05` |
| `workspace/lx40/land73-everykind/results-supp.json` | `e3a2e66a70e73884` |
| `workspace/lx40/land73-default/results-main.json` | `2eb45a959ff3966d` |
| `workspace/lx40/land73-default/results-supp.json` | `c8b66c54b5143d15` |
| `results-sens.json`, both (equals archived) | `472467e3b3a6465a` |
| M7 output over `land73-default`, `land73-everykind`, `exact/m5` with `--all` | `098cc4c54a1a1e8b` |
| `compare/` every kind: fastapi, flask, attrs, fp-ts, rxjs, react-bootstrap (equal to section 12.1) | `8113b68a6a5a51c9`, `1b66176fa8c3e931`, `19f2fe1731f8a792`, `2fa94a954b788ab1`, `870edb5543b300d7`, `ab8b46b494a4cc7b` |
| `compare/` every kind: headlessui, eslint, openlayers, webpack, cobra, cli, prometheus | `bf182c11f4a4dac9`, `e2ed7f4420c4adf8`, `f4b6c19fb057c25e`, `2e58f25d648b2664`, `f898abbdf6501e35`, `53c0b4bbc8812987`, `1c6509c61f05e3e2` |

## 14. Rerun on LAND-92

Same instrument, same frozen cohorts, same frozen native truth and manifest (copied unchanged). Not a re-interpretation: the preregistered verdict MISS stands, and the plan row stays open. LX-56 is not composed, LX-40b (package-directory expansion) and LX-40d (stopper classification) are out of scope. This is the first rerun on the candidate's own base: the stack is committed on a branch whose base is main at LAND-92, with no uncommitted working tree.

Tree identity. Base `ae278824e` (main at LAND-92), stack `d6c9aade1` (depgraph views), `ab955a3aa` (the closure, cycles and paths verbs, which carries the section 13 fix round), `7e5aed7bd` (this reading); `git rev-parse HEAD` = `7e5aed7bdd699b269e41997b762f2f406e22c85a`, no uncommitted tracked change. Since LAND-73 the base gained, among others, GOD-3a (LAND-83, `ea515cd8e`, test companions omitted from ordinary Go builds), LX-62 (LAND-88, a Python top-level name proven outside the tree), LX-65 (LAND-90, Java) and the LX-41 rollup (LAND-92). LX-56 is absent.

Instrument digests are unchanged: `closure_native_test.go` `2fee144637c1092ba76ef2a46390dc446d3dbadfb391d9da3012905d10f435f1` (equals sections 12.6 and 13), `lx40_classify.py` `3976c131...a806753` (equals section 9), `lx40_m7.py` `69fd2b61...4812` (equals section 12.6). `manifest.json` is byte-equal to the LAND-73 copy.

Commands. Every Go invocation went through the lane lock with `-p 2`, one at a time, without `-race`: `FATHOM_LX40_NATIVE=workspace/lx40/land92-everykind FATHOM_LX40_DEPS_KINDS=build-input,config-ref,embed,exec,import,include go test -p 2 -count=1 -timeout 50m ./cmd/fathom-lang -run TestClosureNativeAgreement` (135.1 s in the test log) and the same with `land92-default` and `FATHOM_LX40_DEPS_KINDS` unset (123.4 s in the test log). Both pass. Then `lx40_classify.py WORK [supplementary|sensitivity]` on each and `lx40_m7.py land92-m7.json D-default=land92-default E-all=land92-everykind E-m5=exact/m5 --all`. The import+embed (M5) population was not rerun, so `E-m5` is still the archived pre-GOD-2a run.

### 14.1 Numbers against LAND-73

Closure-complete share, M3 and M4 are identical to section 13.1 in every row, both populations. Python 116 of 1,314 (8.8%), TypeScript 0 of 1,224 every kind and 34 default, JavaScript 0 of 1,508 every kind and 130 default, Go 0 of 1,391. Files read complete: Python 223, TypeScript 250, JavaScript 445, Go 0. M3 has no miss in any language. M4: Python 116 files (46 equal, 66 residue, 4 miss files, 115 unclassified items), TypeScript default 34 (34, 0, 0), JavaScript default 130 (130, 0, 0), Go 0. The four Python miss files are the same (attrs `src/attr/_config.py`; fastapi `fastapi/dependencies/__init__.py`, `fastapi/openapi/__init__.py`, `fastapi/openapi/constants.py`) and the sensitivity result is byte-equal (`472467e3b3a6465a`). Go bar 3 stays unproven (every Go file carries `unmeasured-reader`).

Stopper tallies (closures stopped by the code, denominator the selected files of the language). Only rows that moved, identical on both populations unless stated:

| Language | Code | LAND-73 | LAND-92 | Alone, LAND-73 | Alone, LAND-92 |
|---|---|---:|---:|---:|---:|
| Python | `outside-tree` | 0 | 1,196 | 0 | 60 |
| Python | `missing-config` | 1,198 | 1,137 | 78 | 2 |
| Go (default only) | `unsupported-construct` | 1,352 | 1,093 | 0 | 0 |
| Go (default only) | `unmeasured-reader` | 1,391 | 1,391 | 10 | 21 |

Python `dynamic-import` (1,120), Go `directory-dependency` 1,171, `external-unpinned` 1,280, `unresolved-alias` 90 and `unbounded-glob` 4 are unchanged. Every-kind Go `unsupported-construct` stays at 1,391. TypeScript and JavaScript tallies are unchanged.

M7 (default and every kind): the output is byte-equal to section 13 (`098cc4c54a1a1e8b`), so every recall and precision figure, complete and incomplete split, and the pooled and median Go figures (9,688 of 29,415 native items, recall .329 pooled and .40 median over 1,327 closures) are unchanged.

### 14.2 Files compared with LAND-73

Archived for comparison: `workspace/lx40/land73-everykind` and `land73-default`. New: `land92-everykind` and `land92-default`. Same 13 subjects, same file lists, and in each differing subject the same files differ on both populations.

Byte-equal `compare/` and `unknowns/`, both populations: eslint, fp-ts, headlessui, openlayers, react-bootstrap, rxjs, webpack. Differing, with cause:

| Subject | Files that differ (of selected) | What changed | Cause |
|---|---|---|---|
| attrs, fastapi, flask (Python) | 53 of 56, 1,065 of 1,175, 78 of 83 | `own_codes` and `stoppers` only. Unknowns recoded from `missing-config` to `outside-tree`: 150, 1,848 and 319 unknowns, equal in count in each subject, no other unknown code changes. The stopper occurrences of `outside-tree` are 432, 37,198 and 1,590. `closure_complete` and `file_complete` counts are unchanged | LX-62: the recoded names are standard-library and third-party modules (for example `pickle`, `os`, `pytest`, `pydantic`, `starlette`), now proven outside the tree. Pairing per unknown: 112 of 118 distinct (line, name) pairs in attrs, 230 of 341 in fastapi and 134 of 195 in flask match a lost `missing-config` pair exactly. The rest is inferred from the equal totals, not traced |
| cobra, cli, prometheus (Go) | 24 of 36, 699 of 737, 552 of 618 | `unsupported-construct` unknowns fall 398 to 214, 9,199 to 2,319, 10,928 to 4,247 over selected files (lost 184, 6,880 and 6,681, none gained). Every lost unknown names a `_test.go` file in its `raw`. Closure-complete and file-complete counts unchanged. Library items and nodes unchanged. `unsupported-construct` stopper occurrences fall on both populations (default 369 to 319, 3,007 to 1,191, 3,912 to 2,411; every-kind 441 to 391, 4,481 to 2,665, 5,148 to 3,647) while the closure tally (`stop_any` 1,391) is flat on every kind | GOD-3a: a test companion is no longer an input of an ordinary build, so a non-test file no longer carries the unknown for it (4,884 of the cli unknowns and 4,386 of the prometheus unknowns sit on non-test files). `_test.go` files themselves lose 1,996 and 2,295 (sampled raws name test companions of other imported packages, consistent with GOD-3a, not traced further) |

Go `unmeasured-reader` alone, default: 10 to 21 closures (cli 3 to 9, prometheus 7 to 12, cobra 0). The 11 new ones carry `unsupported-construct` at LAND-73 and no longer do, so they are the same GOD-3a effect seen from the stopper side. Which `_test.go` files each one named was not traced file by file.

### 14.3 Does the verdict change

No. Python M4 has the same four miss files and 115 unclassified items, so bar 3 stays MISS by the preregistered rule. No closure-complete flag, M3 or M4 figure moved in any language, and Go bar 3 is still unproven, not passed. The plan row stays open.

LX-62 changes only how a Python stop is named. 60 Python closures are now stopped by `outside-tree` alone (attrs 3, fastapi 55, flask 2), and 1,136 more with other codes (1,196 in total). LX-62 produces that code for a name it proves outside the tree. LX-40 classes `outside-tree` as `may` (reason "class decided in LX-40d under its proof contract (F40, F45): the reader proved no tracked file supplies the name (the Python reader produces it since LX-62); until LX-40d decides it, it stays a stopper both ways"; the reason text was updated in this change, since it had said no producer reached the graph, and the harness output records codes, not reasons, so no digest here depends on it), and until LX-40d decides it, those 60 closures still read incomplete. This reading does not reclassify it.

### 14.4 Digests

| Artifact | SHA-256 (first 16 hex) |
|---|---|
| `workspace/lx40/land92-everykind/results-main.json` | `35790f7e2528f9f3` |
| `workspace/lx40/land92-everykind/results-supp.json` | `e12234083f125e1b` |
| `workspace/lx40/land92-default/results-main.json` | `c28fae61a6ec3bf2` |
| `workspace/lx40/land92-default/results-supp.json` | `e04c0ab5ee6d5313` |
| `results-sens.json`, both (equals LAND-73 and archived) | `472467e3b3a6465a` |
| M7 output over `land92-default`, `land92-everykind`, `exact/m5` with `--all` (equals section 13.4) | `098cc4c54a1a1e8b` |
| `compare/` every kind: fp-ts, rxjs, react-bootstrap, headlessui, eslint, openlayers, webpack (equal to section 13.4) | `2fa94a954b788ab1`, `870edb5543b300d7`, `ab8b46b494a4cc7b`, `bf182c11f4a4dac9`, `e2ed7f4420c4adf8`, `f4b6c19fb057c25e`, `2e58f25d648b2664` |
| `compare/` every kind: fastapi, flask, attrs, cobra, cli, prometheus | `2862322625dcf9ec`, `d0da5fc137488d88`, `6ddefee28e958a8b`, `c3d2bc34aaf887ad`, `57d7e66494282985`, `1de6a55df256714b` |

## 15. Reread with LX-56 and the admitted Go reader

**Reread verdict: MISS.** TypeScript is unproven under the new minimum. Only 12 of its 34 default-kinds closure-complete files have a nonempty library or native closure, below 30. Go, Python and JavaScript meet their bar 3 conditions. Sections 1 to 14 retain the original MISS on four Python files.

### 15.1 Identity and reproduction

Measured on public commit `26521f2cda23fc5a679f84b5d7c2329438829c47`, tree `a08597c9c5d8456c7915f248e1c9a4862d5c120b`. [Addendum E](lx-40-graph-views-preregistration.md#addendum-e-2026-12-12-reread-on-the-admitted-reader) was fixed before any library run and has SHA-256 `3850c2a2f1c2a16e66c131a0cdfbf3412cded13418a13a45f296614abdf9902d` as an appendage. Thirteen checked-out pins and all selected files match the registered populations. All ten non-Go truth hashes match section 9. The rebuilt manifest SHA-256 is `377dfe4288aa92d78e049e64283beffb1b58140b23caceee88bbec91a4c008f8`.

The original Go truth files were unavailable. Two rebuilds using the pinned Go 1.27.4 and existing module cache, with no downloads, each had twelve listings exit 0 with zero error rows. The normalized digests match each other and are recorded in Addendum E. The archived Go totals were 1,327 with truth, 64 gaps and 29,415 native items. The rebuilt totals are 1,340 with truth, 51 gaps and 29,418 native items. The remote-storage example and PromQL tools module sets contain the same 13 additional truth-bearing files and three items whether or not the set includes `internal/tools/go.mod`, whose sole selected file was already unlisted. Sections 4 and 10 to 14 used 1,327 Go files with truth. The Go gaps described in section 4 are `native-build-excluded` and `native-unlisted`. The 164 in section 7 counts occurrences of `"Error":` in one `go list` stdout stream.

The historical LAND-92 source was recovered at `7e5aed7bdd699b269e41997b762f2f406e22c85a`, tree `6c3c35a84e5e27589898ecf15049753513884676`. Its original compare files were unavailable. The reproduced LAND-92 harness at `2fee144637c1092ba76ef2a46390dc446d3dbadfb391d9da3012905d10f435f1` reached 9,688 shared items of 29,415 over 1,327 closures outside the F191 modules on each population, as required by F191-R5b. Twelve every-kind compare hashes match section 14.4. Prometheus changed from archived prefix `1de6a55df256714b` to the rebuilt value in the digest table below. The additional truth rows are known in the rebuild. With only the historical digest, individual archived rows and their causes cannot be recovered. The comparisons below use the recovered LAND-92 tree on exactly the rebuilt truth. The original LX-40d work directories were unavailable.

Run section 8 on both trees with the same rebuilt manifest and truth. Use `FATHOM_LX40_NATIVE=WORK go test -p 2 -count=1 -timeout 50m ./cmd/fathom-lang -run '^TestClosureNativeAgreement$'` once per tree with `FATHOM_LX40_DEPS_KINDS=build-input,config-ref,embed,exec,import,include`, and once per tree with that variable unset. No trust flag. Run the unchanged classifier in main, supplementary and sensitivity modes and the unchanged M7 grader on both populations. `python3.13 -I -B -S calibration/oracles/lx-closure/lx40_reread_population.py WORK` counts the minimums. The optional `--f191-census` compares the minimums without the 13 Go truth-bearing files. The exact counter digest is in Addendum E.

The preregistered controls passed. All 10,000 naive reference graphs matched at both `GOMAXPROCS=1` and `4`. The input-order, unknown-stop, and deterministic byte-output graph checks passed at both settings. The CLI golden and unknown-stop checks and its `GOMAXPROCS` byte comparison passed.

### 15.2 Grades alongside the LAND-92 baseline

| Language | Selected | Read complete | Closure-complete every kind | Closure-complete default | M3 shared every kind | Default closure-complete nonempty | Bar 3 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| Go | 1,391 | 0 → 1,104 | 0 → 0 | 0 → 98 | 1,005 | 0 | PASS on M3 |
| Python | 1,314 | 223 → 223 | 116 → 110 | 116 → 110 | 177 | 80 | PASS |
| TypeScript | 1,224 | 250 → 250 | 0 → 0 | 34 → 34 | 228 | 12 | Unproven |
| JavaScript | 1,508 | 445 → 445 | 0 → 0 | 130 → 130 | 361 | 46 | PASS |

Python residue, identically on both populations: M3 has 45 RC5 and 44 RC7 items. M4 has 20 RC5 items in 14 residue-only files. The other 96 M4 closures are exact. Neither M3 nor M4 has an unclassified item. The six files no longer closure-complete are attrs `src/attr/_config.py`, FastAPI `fastapi/dependencies/__init__.py`, `fastapi/openapi/__init__.py` and `fastapi/openapi/constants.py`, and Flask `tests/test_apps/blueprintapp/apps/__init__.py` and `tests/test_apps/cliapp/inner1/inner2/__init__.py`. The LX-56 implied initializer arcs reach previously omitted initializers and their stoppers. Python M7 moves from 42,008 to 43,826 shared of 43,826 native items, with library items from 42,031 to 44,008. The same dependency arcs are graded here. Python's separate LX-40d tree-completeness debt keeps the three graph cells partial.

Go has 1,104 M3 files and no M3 misses on either population. Every kind has 2,208 RC1 config-ref items. M3's 1,005 shared-item files are the same with the F191 set removed. All 98 default-kinds closure-complete rows are empty against empty, and 12 are among the new truth rows. Go M3 measures direct in-module imports and embeds. Directory targets carry `directory-dependency`. Forward closure through files of the target package is measured over import and optional embed by [LX-40b](lx-40b-go-package-closures.md) and [LX-73f](lx-73f-configured-go-closure.md). The reread supplies no grade for Go reverse closure, cycles or paths. M7 moves from 9,688 to 10,129 shared of 29,418 on either population (pooled recall .3293 to .3443, median .4000 to .4211). Outside the F191 modules the same 441 shared items are gained over 29,415 native items. Default pooled precision stays 1.0, and every-kind pooled precision rises from .7833 to .7908.

Both TypeScript and JavaScript have zero M3 misses, vacuous every-kind M4, and zero unclassified default M4 items. Default M4 is exact on all 34 TypeScript and 130 JavaScript closures. Only JavaScript reaches the 30-nonempty minimum with 46. The M7 figures are unchanged against the reproduced historical baseline for both languages.

### 15.3 Changes against the reproduced LAND-92 files

Comparison omits the new `tree_complete` and stopper `class` fields. All counts describe selected compare rows. Changed rows by language are Python 564 on either population, Go 1,391 on either, TypeScript 1,224 every kind and zero default, JavaScript 1,508 every kind and 592 default. The per-file comparison records the changed fields and both values.

- Python, LX-56 (`8a8b770ff`). The implied initializer edges account for the new closure nodes, imported files and reachable stoppers. Flask has three reorderings of the existing own-code sequence as the initializer pass checks the package root. These reorderings preserve the code multiset.
- TypeScript and JavaScript, LX-58 (`731230893`). All changed stopper entries are JSON targets. Valid JSON loses the old unsupported-construct and retains the incomplete-scope stop where an uncovered kind is followed. Invalid JSON reports `parse-error`. The every-kind changes are on eslint, openlayers, webpack and the four TypeScript subjects. The default change is the 28 webpack JSON targets reached by build input in 592 closures. Read completeness and projected closure items are unchanged.
- Go, F107 (`0bac74190`). Admission changes `measured` on all 1,391 reads and removes their 1,391 own `unmeasured-reader` codes. The corresponding propagated stops change along the paths that reach those reads.
- Go, GOD-2b (`3b9a5809a`). Checked archive binding removes 2,564 written `external-unpinned` sites with config-file and lockfile authority. Archive targets stay outside the tree-item projection.
- Go, GOD-3b (`5d935ef60`). Internal-test package classification and companion handling remove 2,354 test-context stops. The config-ref items keep their file identities, and their incoming arcs now name the additional reached siblings. Every shared-item gain belongs to a test seed: 114 items across 70 CLI seeds and 327 across 110 Prometheus seeds. The new directory stops also occur on test seeds, which now reach those in-tree package directories.
- Go, LX-73a (`e862d50ff`) enabled by F107. The 3,096 line-free stops that name constrained Go files in other directories disappear at written imports whose directory edge was already proven. Package selection and those directory edges are retained. The file and closure flags follow the resulting reader and walk stops.

The Go certification commits `7f7624834` and `d9cd9a273` certify import and embed. The graph consults them via `81108a2e2`. Both measured populations follow build-input too, so neither suppresses Go stops under that certificate. This harness requests neither the package-member expansion of `f1785f9e5` nor the named build of `49889353c`. The standard package census `74dedaada` applies to needs while retaining the existing portable edge inventory. Workspace binding `359643115` has no input here because none of the three pinned subjects has a tracked `go.work`.

### 15.4 Digests

| Subject | Rebuilt LAND-92 every kind | Current every kind | Current default |
| --- | --- | --- | --- |
| attrs | `6ddefee28e958a8b` | `19aa55e33731d59d` | `65fe36969c788155` |
| cli | `57d7e66494282985` | `d0e2f1fdc4d54dc1` | `2b17e6b95ce34053` |
| cobra | `c3d2bc34aaf887ad` | `4607dce9914dd1bf` | `ffafd21a889f3a3c` |
| eslint | `e2ed7f4420c4adf8` | `e0e7fa0fc32ee4bb` | `e5240c46b37786d5` |
| fastapi | `2862322625dcf9ec` | `2650e5cda6f656da` | `e155c1bbc077dd20` |
| flask | `d0da5fc137488d88` | `6d8bf5c058d4bd40` | `abf358cdde65742a` |
| fp-ts | `2fa94a954b788ab1` | `253153c73025d8d5` | `c40503224344e8d4` |
| headlessui | `bf182c11f4a4dac9` | `d3755deff7032cc1` | `41a51546e44af593` |
| openlayers | `f4b6c19fb057c25e` | `cf829693cad0e8cf` | `4271b3c2bbe8d7e7` |
| prometheus | `9ccbd42b5fc95a69` | `a9cac9f09fdf754f` | `3c517b2d09115088` |
| react-bootstrap | `ab8b46b494a4cc7b` | `4da9a1b61a6abdb9` | `cf44178f1d01c9bb` |
| rxjs | `870edb5543b300d7` | `4ec1d899037527bf` | `8c76781f655385fd` |
| webpack | `2e58f25d648b2664` | `b0ad7c2f30332f1d` | `deac278e494baf0d` |

The three Go normalized truth digests remain those of Addendum E. The raw Go truth SHA-256 values before the current-tree runs were:

- cli `3a9bbae23065da84ef933ea105ca0d80e9940d15b6fd85f4f326c9aff4edd004`
- cobra `55a7550a4f5500276ec52328db2bfe7b60ab6933e8f599452448c9fc95c8dc45`
- prometheus `5e833300d1c47909f19bd722da532cc5b826a0c44eb5eea2915a4eba11794395`

| Result | Every kind SHA-256 | Default SHA-256 |
| --- | --- | --- |
| results-main.json | `9a8a3e593cde6a68a227dcab4c31e6410fcac0904ba61341747854a6b22bbd6b` | `bf57c1a65f1ec923bab29c3265fb1369a177a9b5290c1879764c12fabb0ce3f1` |
| minimums.json | `e0d2d74579a9ae01b8fc7a98a69bc22c3d61583c5b0c6857f1c7d14fe2c82cfa` | `279e55e8e6f26a994db9f843b0263da339802dc45cbce67473591a65142efb29` |
| results-supp.json | `ee2f9c1b9c96285727c8dd7cd9d96421ef70a688024aa7145583239d26c38666` | `51297e21d551c3045881abf3acf6f54e2b5684bb3ac4db30aceceaff033154b8` |

Raw M7 outputs on the two available populations have SHA-256 `2f72403656ef00ea656bde0349a873bb2bb8dca3c55469d7d188b192f07756c2` for the recovered baseline and `0d8fce2729d3890ff9ad528282e0c49cc01ca055a69f7ab6e4652f3e879347de` for this reread. The older M7 digest covers the archived import+embed run as well.
