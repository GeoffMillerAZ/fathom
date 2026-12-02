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
