# LX-40 bar 3 preregistration (written before any measurement)

Contract: architect ruling F17-R2 on design sections E3 and E4.

## Populations
Development pool of the cov-census only (the sealed holdout is not touched).
Python: fastapi, flask, attrs. TypeScript: fp-ts, rxjs, react-bootstrap, headlessui.
JavaScript: eslint, openlayers, webpack. Go: cobra, cli, prometheus.
Pins and selection rules are those of calibration/oracles/deps-python/pins.json,
deps-tsjs/pins.json and dep-coverage/cov_go_pins.json (selection digest checked).
Selected files = the pinned selection. Library = `fathom-lang closure -kinds deps`
semantics (cmd/fathom-lang buildGraph + depgraph.Closure, forward, depth 0, no trust),
read with Go-API limits large enough that no file is skipped.

## Measures per language (denominators are selected files)
M1 closure-complete share: closure.Complete / selected files.
M2 file-complete share: FileDeps.Complete / selected files.
M3 subset check (bar 3, F17-R2): for every selected file with FileDeps.Complete and native truth,
   projected(library closure) minus projected(native closure) minus seed must be empty after
   residue classification.
M4 equality check: for every selected file with closure.Complete and native truth,
   projected sets equal exactly, or the difference is classified residue (either direction).
M5 stoppers ranked (F17-R3): per stop code, number of closures it stops (selected files whose
   closure lists it) and number it alone stops (that code is the only code in the closure stoppers).

## Native closures (projected)
- Go: `go list -e -deps -test -json ./...` per go.mod in the cov_go.py context (GOOS darwin,
  GOARCH arm64, CGO_ENABLED=0 primary, CGO_ENABLED=1 as the RC3 witness), projected to in-module
  package directories plus embed files. Library side projected to directories the same way.
- Python: stock modulefinder, closure mode (transitive), search path = tracked roots + isolated
  stdlib, module files kept when tracked and inside a root. New script; the DEP-M2 adapter is untouched.
- TS and JS: TypeScript 6.0.3 `createProgram({rootNames:[file]})` with the oracle's per-config options
  (nearest tsconfig/jsconfig, else Node16, allowJs, noLib, types []), source files filtered to tracked
  files outside node_modules and lib.
Items compared are tracked repository files (Go: directories plus embed files). The seed is excluded.
A file with no native truth (native failure, config unavailable, not in program, cgo or generated
attribution gap) is RC6: excluded from M3 and M4 and counted.

## Residue classes (item in library-only or native-only difference)
An item is explained when no incoming arc of the library closure is unexplained. An arc is
explained when it matches a class rule below, or its source is itself a residue item (class inherited).
The class of an item is the lowest-numbered matching rule. An item with an unexplained arc is
UNCLASSIFIED = a miss for that language.
- RC1 config-ref target: arc kind config-ref whose target is a configuration file (go.mod, go.sum,
  tsconfig*.json, jsconfig*.json, package.json, pyproject/setup/config files) or any json/toml/cfg/ini/yaml file.
- RC2 directory expansion: arc leaves a directory node (expansion), or the target is a non-source file or
  a _test.go file reached by expansion; Go: the dir is reached by import resolution.
- RC3 build constraint or cgo context: Go only. Source file of the arc is listed ignored/invalid or
  cgo-attributed by the native listing, or the target directory is in the CGO_ENABLED=1 native closure of
  the same file, or the target directory's package is excluded by constraints in this context.
- RC4 TS ambient, triple-slash or elided type-only: arc kind config-ref with line>0 (reference path/types),
  or target is a declaration file (.d.ts, .d.mts, .d.cts), or the arc is an import/export written as type-only.
- RC5 Python parent __init__: target is an `__init__.py` whose package directory is a proper ancestor
  package of the seed or of a native closure member.
- RC6 native-no-truth: whole file excluded, counted.
- RC7 external/local identity: the arc specifier is bare (non-relative) and the library resolved it to a
  tracked local file while the native closure lacks it, or the target lies under node_modules/ or site-packages/.
- RC8 guarded or TYPE_CHECKING import: the arc's source line lies inside `if TYPE_CHECKING` /
  `if typing.TYPE_CHECKING`, a `try` body or handler catching ImportError/ModuleNotFoundError, an `if sys.version_info`/
  `sys.platform` branch (Python, by ast), or a try block (JS/TS, by lexical scan).
Native-only items (native minus library) are reported separately for M4 only and classified by the
same classes (RC5 and RC2 chiefly); they never decide M3.

## Decision rules
- Per language bar 3 passes iff M3 misses = 0 and M4 unclassified = 0.
- Where a language has fewer than 30 closure-complete files, M4 is reported as vacuous (not a pass reason).
- LX-40 PASS iff: naive reference agreement 10,000/10,000, unknown rule tests pass, determinism at
  GOMAXPROCS 1 and 4 byte-identical, and bar 3 passes for Go, Python and TypeScript (JavaScript counts if the
  same pinned tool covers it, and it does here). Any other outcome is MISS with the reason.
- A miss is reported as a miss. Classification rules are not edited after measurement; an amendment
  is recorded as a dated addendum below with the reason, and the pre-amendment numbers stay reported.

## Addendum A (2026-12-02): instrument amendments after first measurements

Original text above hashes to `6639abd39dc6db585eedc68b6722ab7cf5dd906136dd75f9fbc12e92493fcd0f`. No residue class definition or decision rule changed. Pre-amendment numbers stay reported in the reading.

- A1 Python native instrument. The preregistration said "stock modulefinder". The instrument subclasses `find_module` (namespace-package fallback, stdlib block). v1 declared the entry's parent packages without scanning their initializers (M3: 3 miss files, 36 items; M4: 0 miss files, RC5 132). v2 scans parent initializers, which is what importing executes (M3: 0 misses; M4: 4 miss files, 115 unclassified items). Python misses under both v1 and v2.
- A2 Native gap rule (v3). modulefinder records a relative import it cannot place in a package in `badmodules`, and the closure silently omits it. When a scanned tracked file has a relative import whose path target is a tracked file the closure lacks, the entry has no native truth (RC6, counted, excluded). Effect: Python RC6 10 to 94. Direction: native under-reporting made M3 stricter and M4 looser, so the repair removes untrustworthy truth and cannot create a pass.
- A3 Code hardening, no number moved: a leftover unexplained item is unclassified (it was labelled RC8), RC5 for native-only items checks the proper-ancestor condition in code, native tool pins (CPython and modulefinder digest, Go version and executable digest) are enforced, and raw `go list` exit codes and error-row counts are recorded.
- A4 Interpretations the decision rules did not cover. M3 with zero files read complete leaves the language's bar 3 unproven (not passed), by analogy with the M4 vacuity rule. M4 is vacuous below 30 closure-complete files and is not a pass reason. Next preregistration: add a minimum M3 population.

## Addendum B (2026-12-02): post-hoc supplementary M5 and stop tallies, outside the verdict

Added after the verdict was read, on architect ruling F19-R4 and F19-R5. Nothing above, including Addendum A, is changed, and no bar or decision rule moves.

- B1 M5 is post-hoc. It is the closure-complete share per language and subject when the closure follows only the `import` and `embed` deps edge kinds (the `-deps-kinds import,embed` filter, added by F19-R3 after the measurement). It is outside the LX-40 verdict and no bar is attached.
- B2 M3 and M4 are recomputed on that population with the same classifier, the same residue classes and the same frozen native truth. Residue classes are unchanged (RC1 config-ref targets simply no longer arise, because config-ref arcs are not followed).
- B3 The two stop tallies (unsupported-construct and missing-config by construct or missing input, and hub files per stop code) are diagnostics with no bar. Labels are chosen by a fixed rule in `calibration/oracles/lx-closure/lx40_m5_tallies.py`, written after the measurement.

## Addendum C (2026-12-02): scope change to the exact graph, instrument unchanged

Added on architect ruling F21-R7 (foreman ACK of the F21 split). Nothing above, including Addenda A and B, is changed.

- C1 The graph LX-40 ships ends a dependency edge that resolves to a directory at the directory node. It does not expand the node to the regular files directly in it, and carries no `via_directory` or attributed reach. The directory node carries `directory-dependency`, classed as able to name a tree file (forward it hides the arcs to its files, reverse it may name any file under it). The expansion, `via_directory` and attributed reach move to a later bundle (LX-40b).
- C2 The measurement is repeated against that graph. The instrument is unchanged: the harness `cmd/fathom-lang/closure_native_test.go`, the scripts under `calibration/oracles/lx-closure/` and the frozen native truth are byte-identical to the verdict run (digests in the reading, section 11). No residue class, decision rule or population changed. Python, TypeScript and JavaScript compare files are byte-identical to the verdict run apart from the `deps_kinds` field the harness gained in Addendum B.
- C3 The public numbers of the reading are those of the exact graph. The expansion-graph numbers stay reported in the reading as the verdict run.

## Addendum D (2026-12-02): default deps kinds changed, verdict population unchanged

Added on architect ruling F33-R3 and F33-R7 item 1. Nothing above, including Addenda A to C, is changed.

- D1 `fathom-lang closure`, `cycles` and `paths` follow the load arcs by default: `import`, `embed` and `build-input`. `config-ref`, `include` and `exec` are opt-in through `-deps-kinds`. The answer states the kinds in `deps_kinds`.
- D2 The instrument is unchanged: `cmd/fathom-lang/closure_native_test.go`, the scripts under `calibration/oracles/lx-closure/` and the frozen native truth are byte-identical. With `FATHOM_LX40_DEPS_KINDS` unset the harness now follows the new default.
- D3 The preregistered verdict population is every deps kind. It is reproduced with `FATHOM_LX40_DEPS_KINDS=build-input,config-ref,embed,exec,import,include`. The verdict (MISS) is computed on that population and does not move.
- D4 The default-kinds population (`import`, `embed`, `build-input`) is reported beside it as a supplementary reading with no bar: closure-complete share, M3 and M4, and M7 (the share of native closure items the library reports, and the share of library items that are native, pooled and median per language, over closures with native truth). M7 is raw first. Adjusted values (residue classes counted as agreement) are post-hoc and shown only for Python RC5 and JavaScript RC4. Go adjusted is never shown.
- D5 One new file, `calibration/oracles/lx-closure/lx40_m7.py`, computes M7. It imports `lx40_classify.py` unchanged.

## Addendum E (2026-12-12): reread on the admitted reader

Fixed before the library measurements under RS-3 and F191. The preregistered populations, measures, residue classes and Addenda A to D stand. Every earlier result stays reported.

- E1 Tree and instrument. The reread is pinned to public main `26521f2cda23fc5a679f84b5d7c2329438829c47`. The harness SHA-256 now begins `32e270c919af7c4a`. Commit `7ec2b1137` added `tree_complete` and stopper `class` to the harness used in sections 12.6, 13 and 14 (`2fee144637c1092ba76ef2a46390dc446d3dbadfb391d9da3012905d10f435f1`). The classifier reads neither field. The recorded classifier (`3976c13133ae43f8`), native script (`4eee4fba88774a47`), TypeScript helper (`45516a01a72195f9`) and M7 script (`69fd2b61049f039c`) are unchanged.
- E2 Admission. Use the preregistered reader settings and no trust flag. Go can read complete on this tree through admission.
- E3 Minimum M3. A language needs at least 30 files with `file_complete`, `has_truth` and `lib_items - len(lib_only) > 0`. Only shared items count. The counting file `lx40_reread_population.py` has SHA-256 `d91908489cfd344fdbd7700b79ff9b4bac00c7553d2f6a179b572714af095984`. It reports the Go minimum both on the full truth and without the same 13 truth files identified below.
- E4 If every-kind M4 is vacuous, bar 3 needs M3 at the stated minimum plus at least 30 default-kinds closure-complete files with native truth and a nonempty library or native side, with zero unclassified M4 items. Go instead uses M3 alone. On this harness an in-module directory ends the closure with `directory-dependency`, so Go M3 measures direct in-module imports and embeds. Forward Go graphs expanded by package membership are measured in LX-40b and LX-73f over import and optional embed. This Go result does not grade reverse closure, cycles or paths.
- E5 The verdict population explicitly names all six kinds (`build-input,config-ref,embed,exec,import,include`). The default-kinds population runs beside it. It carries only the supplemental bar in E4.
- E6 Go truth under F191. The rebuilt totals are 1,340 files with truth, 51 gaps and 29,418 native items. The archived totals were 1,327, 64 and 29,415. Both rebuilds have twelve listings at exit 0 with zero error rows. The normalized digests repeated.

| Go subject | Normalized SHA-256 |
| --- | --- |
| cli | `b80404a09ae5e1c63fbd0af6f864885f648197b6f958c29fe13f42ea43199cf1` |
| cobra | `9af9597cd7ab3d618e2ad79fdc41084bde6cd3437d20c27e58756740f47e48cc` |
| prometheus | `caa4f03c31be15501b9f63570d80bc8beb662726bd2b1659844f4abb9530c264` |

| Subject | Tracked module file | Selected | With truth | Build-excluded | Unlisted | Native items | Requires |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| cli | `go.mod` | 737 | 728 | 8 | 1 | 18,202 | 157 |
| cobra | `go.mod` | 36 | 35 | 1 | 0 | 11 | 4 |
| prometheus | `documentation/examples/remote_storage/go.mod` | 11 | 11 | 0 | 0 | 3 | 108 |
| prometheus | `go.mod` | 604 | 564 | 40 | 0 | 11,202 | 236 |
| prometheus | `internal/tools/go.mod` | 1 | 0 | 0 | 1 | 0 | 102 |
| prometheus | `web/ui/mantine-ui/src/promql/tools/go.mod` | 2 | 2 | 0 | 0 | 0 | 17 |

The qualifying whole-module sets are the remote-storage example and PromQL tools modules, and that same pair plus `internal/tools/go.mod`. The latter adds one file already unlisted. Both sets identify the same 13 files with truth and three items. F191-R5b requires the LAND-92 baseline outside these modules to reproduce 9,688 shared items over 29,415 native items and 1,327 closures before the reread.
