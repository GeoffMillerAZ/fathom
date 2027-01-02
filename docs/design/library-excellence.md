# Library excellence: capability set, core parity and the next waves

Status: Accepted for build on 2026-12-01 (owner direction, architect ruling).
Decision: [ADR-118](../../ADR.md#adr-118-capability-evidence-and-parity-for-the-standalone-understanding-library-2026-12-01).
Plan: [library excellence](../plans/library-excellence.md).
Research: [library capability research](../assessments/2026-12-01-library-capability-research.md).
The ratings and bars below are fixed at acceptance. Build and measurement state lives in the plan.

## 1. Owner direction

Make the standalone understanding library excellent first: add the features many use cases need, and bring a core
set of the most common languages and tools to the full capability set, so the core set always carries the latest
capabilities. Plan and specify durably before building. Then return to the regular roadmap.

## 2. Intent that applies

- I69, ADR-092: the door needs no store, daemon, index, git or network. ADR-116: helpers and a row export, not a
  query language, not an MCP server, not an index.
- ADR-114: soundness by disclosure. A capability says unknown where it cannot decide.
- CH-D2 to CH-D4 of `docs/design/consumer-helpers.md`: existing output is frozen, disclosure over guessing, a
  helper returns positions and facts, never file text the Result does not carry.
- `docs/design/language-breadth.md`: levels L1 to L4 and their oracles stay the measure of how well a dialect
  reads. This program adds what a dialect can do, not a second grading scale.
- Fired triggers: ADR-092 "a consumer asks for another capability" (the owner asks, class attested, unseen).
  Register entries LREG-20 (fact delta as a subcommand) and LREG-21 (input inventory) are promoted by this ruling.
  The Kubernetes and Helm contract entries (HZ-21 and the IF rows) are NOT promoted: this program reads facts and
  links for those formats, not provider or API contracts.

## 3. Findings (audit of main at 08ca96332, sources below)

- LX-F1 No capability table and no parity test exist. `DialectInfo` carries level and grade only. See [DialectInfo](../../pkg/lang/types.go) and the [level table](../../pkg/lang/levels.json).
- LX-F2 Call references from code dialects carry no line (`pkg/lang/types.go`, Reference.Line), and code dialects
  emit no unresolved references. See the code and document result paths in [reader.go](../../pkg/lang/reader.go).
- LX-F3 Dependency readers exist for 5 dialects: python, javascript and typescript measured at low coverage, go
  unmeasured, dockerfile detect-only. Java, C, C++, C#, Rust and every other tool format have none. See [DEP-M1](../bench/readings/dependency-edges/dep-m1.md), [DEP-M2](../bench/readings/dependency-edges/dep-m2.md), [DEP-M3](../bench/readings/dependency-edges/dep-m3.md) and [COV-M3](../bench/readings/dependency-edges/cov-m3.md).
- LX-F4 A file-level symbol exists for 5 of the 15 common languages, so "enclosing symbol" means different things
  per dialect. The five are Bash, C++, JavaScript, Python and TypeScript. The [module symbol census test](../../internal/extractor/tsextract_module_test.go) records the manifest set.
- LX-F5 The following committed readings measure less than 100 percent oracle range agreement.
  LX-11 covers the four ring 1 dialects in this list.

  - [bash](../bench/readings/lang/bash.json) 99.90%
  - [c](../bench/readings/lang/c.json) 99.83%
  - [cpp](../bench/readings/lang/cpp.json) 99.66%
  - [csharp](../bench/readings/lang/csharp.json) 96.48%
  - [kotlin](../bench/readings/lang/kotlin.json) 99.47%
  - [luau](../bench/readings/lang/luau.json) 99.78%
  - [matlab](../bench/readings/lang/matlab.json) 99.98%
  - [objective-c](../bench/readings/lang/objective-c.json) 99.96%
  - [powershell](../bench/readings/lang/powershell.json) 99.70%
  - [r](../bench/readings/lang/r.json) 99.58%
  - [ruby](../bench/readings/lang/ruby.json) 99.35%
  - [scala](../bench/readings/lang/scala.json) 80.42%
  - [sql](../bench/readings/lang/sql.json) 93.88%
  - [swift](../bench/readings/lang/swift.json) 99.69%
  - [tcl](../bench/readings/lang/tcl.json) 97.03%
  - [typescript](../bench/readings/lang/typescript.json) 99.14%
  - [vhdl](../bench/readings/lang/vhdl.json) 99.95%
  - [vue](../bench/readings/lang/vue.json) 99.98%

- LX-F6 Tree-sitter dialects recover from syntax errors without reporting where they are in the public [Result](../../pkg/lang/types.go).
- LX-F7 Dockerfile and Taskfile sit below their level targets. The [generated board](../languages.md#excellence-board-generated)
  and [level table](../../pkg/lang/levels.json) both report Go at L4 good. The handwritten Go entry
  in [languages.md](../languages.md) says L3.

The baseline audit was corrected at landing. The span list now comes from committed range-agreement metrics,
which exclude Makefile, and the Go discrepancy is in the handwritten entry.

## 4. Decisions

- LX-D1 Two kinds of capability. A **fact capability** is something a dialect's reader provides (it varies per
  dialect). A **view** is a pure function over facts (it does not vary per dialect) and names the fact
  capabilities it needs. Fact capabilities, closed list, grows only by decision record:
  `read`, `span`, `signature`, `refline`, `unresolved`, `check`, `docspan`, `links`, `deps`, `resources`, `inputs`,
  and the descriptive `module`. Views: `at`, `outline`, `rows`, `delta`, `window`, `annotate`, `find`, `inventory`.
- LX-D2 The capability matrix is data generated into the door, like the level table: per dialect and fact
  capability one of `proven` (a reading or a named test proves it), `partial` (proven with its measured share and
  the reason for the rest), `ceiling` (cannot be done soundly from source, with the reason and what would decide
  it), `unmeasured`, `not-applicable`. A view's state for a dialect is computed from its needs.
  `fathom-lang capabilities` prints it, and `DialectInfo` carries it (additive, provisional).
  T17 requires at least 200 native-attested sites for any proven links cell. Below that floor, the
  cell reads partial and the reading opens with the attested count. The full emitted-site metric stays
  separate from the native-attested population.
- LX-D3 The parity gate. For every dialect in ring 1 and every applicable fact capability, the state is `proven`,
  `partial` with a reading, or `ceiling` with a reason. The descriptive `module` is outside the gate. `unmeasured` fails the gate unless the pair is listed in
  the parity debt file with the plan row that will close it. A new fact capability cannot land without a state
  for every ring 1 dialect. A release cannot be cut while the debt file names a capability that an earlier
  release already shipped. This is how the core set always carries the latest capabilities.
- LX-D4 The core set. Ring 1 languages: go, java, c, cpp, csharp, python, javascript, typescript, rust. Ring 1
  tools: dockerfile, docker-compose, kubernetes, helm, kustomize, terraform, cloudformation, github-actions. Ring 2,
  under the same gate once ring 1 is green: kotlin, ruby, php, swift, bash, sql, gitlab-ci, makefile, taskfile,
  justfile, jenkinsfile, ansible, protobuf, openapi.
- LX-D5 Tree mode stays stateless. Views that need more than one file read a file tree through an `fs.FS`, in
  memory, in deterministic order, under hard limits on files, bytes and time, and disclose every file they skipped.
  Nothing is persisted. A cross-file answer by name is a candidate with its strategy stated, never a resolved
  claim. Resolved, typed and persisted answers stay the product's.
- LX-D6 Build order follows evidence. Prioritize syntax checks on edit, skeletons, windowed reads and search based on
  the external studies, and structural diffs for review and upgrades. Binding symbol context to a grep hit or
  a read window is a design inference from the separate entity-search and window-size results. A primitive that needs types, flow or a build to be trustworthy is a labelled candidate or
  is refused: breaking-change verdicts, dead-code verdicts, data flow, test mapping.
- LX-D7 A ceiling is a valid outcome. Where a dialect cannot provide a capability soundly (C and C++ include
  resolution without a build description, Helm without rendering), the program records the ceiling with a census
  of what blocks it. It does not ship a heuristic.
- LX-D8 Every row has a bar fixed before its reading. A miss is reported as a miss. No row claims that agents do
  better: that measurement belongs to the bench program.
- LX-D9 Ratings use the owner's scale (value, effort, risk, 1 to 5, bar at least 4, at most 3, at most 2). The
  owner's direction that the common languages reach full capability overrides the bar for ring 1 parity rows:
  they run census first and may end in a ceiling. Since ADR-121 the bar orders and no longer excludes: library work
  runs by dependency, then reach over effort plus risk.

### Ring 1 applicability and parity debt

The `module` capability is descriptive and sits outside the parity gate. A named test can
prove a configured file-level symbol. Where a dialect emits none by design, the matrix
reports `not-applicable`. The parity gate uses the following applicability and closing work.

| Fact | Applicable ring 1 dialects | Evidence or closing work |
|---|---|---|
| `read` | All | Committed level readings. |
| `span` | All | Committed range readings, LX-11 for the four language gaps and LX-28 for the tool readings without a range measurement. |
| `signature` | All languages and the tool dialect with structural signature kinds, Terraform | Named reader tests, including `TestStructuralKindsHoldNoValue` for Terraform. The other tools withhold text that can carry a value. Their values travel as facts with a value class. |
| `refline` | Dialects that emit references | LX-10 covers code call sites and explicitly tests reference lines or discloses a ceiling for the other applicable dialects. |
| `unresolved` | All | LX-12 covers the census. LX-21 and LX-24 supply evidence for their dialects. |
| `check` | All | LX-3. |
| `docspan` | All, except tool documents without a binding tool | LX-6 for languages and LX-29 for tools. Tools without a binding tool read not-applicable, ruled 2026-12-24. Helm stays open because helm-docs binds a comment to a values key. |
| `links` | Tools | LX-20 to LX-26 for their dialects and LX-30 for CloudFormation. Code cross-file relations are dependency edges. |
| `deps` | Languages and Dockerfile build inputs. T12 and T22 fix the named tool dispositions. | LX-13 to LX-16 close the language gaps. Existing measured shares cover Python, JavaScript and TypeScript. Dockerfile remains detect-only until admission. Compose, GitHub Actions and Kustomize file loads belong to links and their deps cells read not-applicable. Kubernetes keeps T12-R4. Helm, Terraform and CloudFormation keep T12-R5 debt under LX-31. |
| `resources` | Terraform, CloudFormation and Kubernetes | Resource-door readings for Terraform and CloudFormation. LX-32a covers Kubernetes YAML and LX-32b covers JSON manifests. The other dialects have no resource declarations with attributes read through the resource door. |
| `inputs` | Tools | The tool rows for their dialects, LX-27 for the inventory view and LX-30 for CloudFormation. Language external inputs are dependency edges with a version. |

## 5. Program A: capabilities (wave A, all rows selected)

| Row | What | V / E / R | Bar, fixed now |
|---|---|---|---|
| LX-1 | Capability registry, generated matrix, `capabilities` verb, `DialectInfo.Capabilities` | 5 / 2 / 1 | The matrix equals what the readings and named tests prove (a test regenerates and compares). Every ring 1 pair has a state. |
| LX-2 | Parity gate and debt file | 5 / 2 / 1 | The gate fails on an injected `unmeasured` pair, on a new capability with a missing ring 1 state, and passes on main with the initial debt listed. |
| LX-3 | `check`: syntax error positions (fact capability `check`, verb `check`) | 5 / 2 / 2 | Section 6.1 |
| LX-4a | Bounded Go tree reader and `find` | 5 / 1 / 1 | Section 6.2. Static filesystem during the read. |
| LX-4c | Shared supervision and scoped SIGINT | 4 / 2 / 3 | Section 6.2. Retain completed output under cancellation. |
| LX-4b | `annotate` for witnessed hits | 5 / 2 / 3 | Section 6.2. Requires LX-4a and LX-4c. |
| LX-5a | `delta`: exact fingerprint-based symbol changes after LX-54 (LIB-13 through the door) | 5 / 3 / 2 | Section 6.3 |
| LX-6 | `docspan` (the comment block bound to a symbol, as positions), skeleton outline with doc spans, `window` (a read plan snapped to symbols) | 4 / 2 / 2 | Section 6.4 |
| HLP-15 | Row export for dependency edges | 4 / 2 / 2 | Section 6.5 |
| LX-7 | Cookbook chapters for every new verb, each recipe executed by the test | 4 / 1 / 1 | The cookbook test covers every new verb. |

## 6. Capability contracts

### 6.1 LX-3 `check`

- `lang.Result` gains `SyntaxErrors []SyntaxError` (additive): `Line`, `Column`, `EndLine`, `Kind` (`error` or
  `missing`), and `Expected` (the grammar's name for a missing token, never file text). At most 50 per file, with
  `SyntaxErrorCount` carrying the total. A withheld dialect read by the tree-sitter door fills the count and
  leaves the list nil (LX-53b), so a count above the length of the list means a cap only where the dialect is
  not withheld. Empty for a clean read. Existing fields and goldens stay byte-identical
  for files with no syntax error. If a golden changes for a clean file, stop and escalate.
- Sources: tree-sitter ERROR and MISSING nodes, the Go parser's error list, HCL diagnostics, the YAML, JSON and
  TOML decoders' error positions. A line scanner with no failure concept reads `ceiling`.
- `fathom-lang check [-root DIR] [-strict] PATH...` prints `{"schema_version":1,"files":[{"path","error",
  "dialect","checked","check_state","clean","syntax_error_count","syntax_errors":[...],"incomplete"}]}`.
  An unread or withheld file has `checked:false`. A syntax finding outside a proven dialect is advisory.
  The `-strict` flag fails for a file that is not clean in a proven dialect. Input errors keep the exit status of `extract`.
  `check` reaches a file through the same path door `extract` uses (`resolvePath`): it has no lookup of its own
  and no fallback that cleans a path after an error. A path that door cannot resolve is that file's `error`.
  For every spelling, `check` and `extract` name the same file or both report an error.
  Tree context. `check` is decided by the file alone and reads no sibling list. The door classifies and
  checks a file with no siblings and again with every marker its classifier can read on the file's ancestor
  directories (`langroute.TreeMarkers`: a `Chart.yaml`, a `timoni.cue`, a `cue.mod/module.cue`, a role's
  `tasks/main.yml`). When the two readings differ in dialect, skip reason or syntax verdict, or the door's
  own `siblings-empty` note says the file's classification reads sibling paths, the file's classification
  depends on the tree. The row reads `checked:false`, `check_state:"unobserved"`, reason
  `needs-tree-context`, `advisory:true`, `incomplete:true`, count 0, with the dialect the file alone reads as.
  A test pins the dialects this yields. There is no outside-root state.
- Proof. A mutation corpus per ring 1 dialect from its golden and pinned-corpus files, fixed seed: delete a
  closing delimiter, truncate mid-token, insert a stray token, duplicate an operator. Truth is the dialect's
  native-tier parser where the language program already pins one. Bars: zero reported errors on every
  unmutated file the native parser accepts, and at least 90 percent of native-rejected mutants reported.
  T16 requires at least 200 native-accepted originals, 500 native-rejected mutants and the entire enrolled scope
  covered for `proven`. The `syntax_check` metric gives measured misses a `partial` state with their detection
  share and false-alarm count. Above one percent false alarms the check is a `ceiling` and the reader withholds
  the dialect's syntax findings. The command gives the reason `grammar-false-alarms`. A dialect without a pinned
  native syntax oracle reads `unmeasured`. Its debt names the missing oracle, and its capability record cites the behavior test. Publish the reading per dialect.
- LX-3a (F160) is the `check` verb decided by the file alone. It carries `Result.SyntaxErrors` and
  `SyntaxErrorCount`, the `syntax_check` evidence metric, the withholding above, the output fields and the verb,
  and nothing more. Three facts. (1) A zero count is omitted from `extract` and its rows (`omitempty` on both
  fields), so a clean file and a file with no completed check look alike there. `check` always prints
  `syntax_error_count` and `syntax_errors`, with `checked` and `clean` telling them apart. (2) The reader applies
  the withholding: it skips the syntax fill for a dialect whose `check` fact is `ceiling`, and the verb reports
  `checked:false` with reason `grammar-false-alarms` and a printed count of 0. LX-53b keeps one part: for such a
  dialect the reader keeps the count of the tree-sitter door's report and leaves the list nil, and nothing of a
  document or native report. A consumer that states a syntax error states one only for a dialect that is not
  withheld, and for a withheld dialect states unknown, whatever the count. (3) For a
  tree-sitter dialect the count is the number of captures of the reader's error query (`[(ERROR) (MISSING)]`),
  so nested error and missing nodes each count, and positions stop at 50 while the count goes on. The Go,
  HCL, JSON, YAML and TOML readers count one per parser diagnostic, and the JSON, YAML and TOML decoders stop at
  the first. LX-3 stays open for dialects that need tree context, the BuildKit adapter, emission for
  TypeScript and Dockerfile, the E3 section of LX-43a for dialects outside LX-43e and SARIF.

### 6.2 LX-4a tree reader and `find`, LX-4c supervision, LX-4b `annotate`

T23 records the split after the original LX-4 reached four FIX rounds. LX-4a contains the tree reader
and find. It acquires the root once and reads relative to that acquisition. The tree’s names, bytes,
symlinks and special files are untrusted, and the filesystem is assumed static during one read.
Skip or refuse unsafe entries with a reason and keep reads inside the acquired root. The integrator sequences LX-4a and LX-3 by readiness. The first on main owns the single door path-position
function, which the other adopts.

- Go API `view.ReadTree(ctx, fsys, opts) TreeResult`: bounded worker pool, deterministic output order, limits on
  files, total bytes and time from `opts`, every skipped file listed with its reason. In memory only.
- `fathom-lang annotate [-root DIR]` reads grep-shaped lines `PATH:LINE:TEXT` (or `PATH:LINE`) on stdin and prints
  one JSON line per hit: the path, the line, the enclosing symbol's key, kind, span and signature with its status
  (`found`, `none`, `unknown`), and the hit text exactly as given on stdin. It reads each file once. It adds no
  file text of its own. Report a symbol only for a witnessed file under the root and one valid line field in the record. Pass every other line through with an explicit unresolved state and reason.
- `fathom-lang find [-root DIR] [-kind CANONICAL] [-dialect ID] [-max N] PATTERN` walks the tree and prints symbols
  whose name matches (exact, prefix, or a simple glob), with path, span, kind and signature, in deterministic
  order, and a final line stating files read, files skipped and whether the limit cut the result. It never claims
  that a name match is the definition a reference resolves to.
- Proof: byte-equal output under shuffled input and worker counts, limits honored and disclosed (injected large
  tree), `annotate` equals `at` on the same positions, goldens, cookbook recipes ("ripgrep, then annotate").
  LX-4a preserves the pinned 13-pool output at one and four workers and publishes files and symbols per second.
- LX-4c owns completed output on cancellation during either child request write or reply read. It scopes
  SIGINT to the supervised verbs and proves a fresh finite pipe remains readable while the canceled caller-owned
  pipe is open. LX-4b takes those controls as prerequisites.

### 6.3 LX-5a `delta` after exact-node fingerprints

The line-based trial reads MISS after five rounds. It used a whole line to attribute a change to an
unchanged symbol on that line. Its grader shared the same evidence limit. F26 stops that cut and
leaves LX-5a open. Tree delta supplies the file-level change report.

- Rebuild `view.Delta` and `fathom-lang delta [-root DIR] OLD NEW` after LX-54 is on main. Use `-`
  with `-path` for one stdin snapshot. Use ordinary door supervision. LX-4c proves partial output,
  error status and caller-owned input at the shared boundary.
- When the two reads yield different dialects, emit only a counted document-scope residual with its reason.
  Incomplete or skipped inputs make the comparison partial.
- Within the same dialect, match kind, name, known owner and occurrence index. An exact identity present
  on one side is `added` or `removed`. A rename is two independent entries. A matched identity is
  `changed` when the LX-54 fingerprints differ. Equal fingerprints produce no change entry. Count
  identities missing a needed exact fingerprint as document-scope residuals with their reasons.
- Keep the 200-commit Go history, replay and ring 1 goldens. Use native syntax node spans to prove each
  reported entry and account for each native change as an entry or a residual. Prove identity, eligibility
  and occurrence multiplicity, including controls for forbidden credit and omitted occurrences. Include
  unchanged neighbors on a shared source line. Publish `LX-5a verdict: PASS` when both directions pass.
- LX-5b follows LX-43 under LU-D5. A census comes first. Candidate strategies carry a preregistered
  per-dialect precision bar and withhold below it. A rename requires positive body evidence on both sides.

### 6.4 LX-6 `docspan`, skeleton, `window`

- Fact capability `docspan`: for a symbol, the line range of the comment block bound to it by the dialect's rule
  (the contiguous comment lines directly above it, or the language's own doc construct such as a Python
  docstring). Positions only. `lang.Symbol` gains `DocLine`, `DocEndLine` (additive, 0 when none or unknown).
- `view.Outline` nodes carry the doc span, and `outline -skeleton` prints, per node, its span and doc span so a
  caller can print signatures and doc comments without bodies. The library still prints no file text.
- `view.Window(ix, line, size) WindowPlan`: the line range to read around a position, snapped outward to the
  nearest symbol boundary when that fits in `size`, with the breadcrumb of enclosing symbols. Verb
  `fathom-lang window PATH:LINE [-size N]`, default 100 lines.
- Proof: per ring 1 language a golden set of doc-comment shapes with a native-tier truth where the language
  program pins a tool that reports doc comments, otherwise hand-labelled fixtures marked as such. Bar: zero wrong
  bindings on the fixtures. Window: property tests, never exceeds `size`, always contains the line.

As built (Phase 1): Go only. `docspan` binds as go/ast binds `Doc` (a func or method, a type or value spec, a
struct field, never a trailing comment), reads 0 when undecidable, and `window` snaps to the largest enclosing
extent that fits `size`. F15-R4, binding rules for the dialects still to come: native doc forms only for java,
csharp, javascript, typescript and rust; any own-line comment run for go, c and cpp; the docstring for python;
a blank line breaks binding. F15-R5: Phase 1 ships as its own bundle. The tree-sitter engine side channel and
the eight dialects are Phase 2. Reading: `docs/bench/readings/library-excellence/lx-6-docspan-window.md`.

### 6.5 HLP-15 dependency rows

- `fathom-lang deps -rows` prints JSON Lines in place of the nested document. The reads, flags and
  exit codes are the same. Default output stays byte-identical.
- Order is the nested document's file order. Each file row precedes its edges and unknowns in array order.
  The header carries `rows_version` 1 and `schema_version`. A file row carries all `deps.FileDeps` fields
  except the two arrays, including `complete`, `measured` and `trusted`. Edge and unknown rows carry
  `path`, `i` and all fields under their existing JSON names. `decidable_by` stays an array.
- Reuse HLP-3's row writer and schema test helpers. Publish `fathom-lang schema deps` and
  `deps-rows` using HLP-3's embedding, publication and provisional rules. Put `DepRows` beside
  the deps package so `pkg/lang/view` keeps its import boundary.
- Proof: lossless round trips on every deps golden, a drift guard, schema accept and reject cases,
  a binary golden, and an executable SQL cookbook recipe that reports the files that depend on the
  requested file and the files that could not be decided. The HLP-15 reading records row counts by
  kind on the development pools and the verdict. The row remains in the library roadmap plan.

## 7. Program B: ring 1 languages to full capability (wave B)

Each row is census first. Outcome per dialect and capability: proven, partial with its share, or a ceiling.

| Row | What | V / E / R | Bar |
|---|---|---|---|
| LX-10 | `refline`: tree-sitter and Go call-site lines (`Reference.Lines`, additive, with the first also in `Line`), plus reference-line evidence for every other ring 1 dialect that emits references | 4 / 3 / 2 | Per ring 1 language, call sites agree with the native-tier L2 oracle and reference counts per file remain the same. For every other ring 1 dialect that emits references, a test proves each reference has a line or the reading records a ceiling. Strict verify every plan for the engine change. |
| LX-11 | `span` to 100 percent or a stated ceiling for c, cpp, csharp, typescript | 4 / 2 / 2 | Oracle range agreement 100 percent, or the residue classified by construct with a reason. |
| LX-12 | `unresolved` for every ring 1 dialect: references the reader saw and could not bind in the file | 3 / 3 / 2 | Census first, then record `proven`, `not-applicable` with the reason, or a ceiling for each dialect. Build where a ring 1 view needs it. The LX-21 and LX-24 disclosure work supplies evidence for its dialects. |
| LX-13 | Go dependency reader to a first admission | 5 / 3 / 3 | GO-D1 to GO-D9, with the Go runtime decision recorded by that lane. B1 to B3 pass on development and held pools, with at least 100 graded complete files on each. B4 reports coverage and B5 governs failed admission. |
| LX-14 | Rust dependency reader: `mod` and `use` resolution by file layout, external crates pinned by `Cargo.lock` | 4 / 3 / 2 | Spec owed by the architect before start (LX-RUST). Bars B1 to B5 of ADR-114, sealed holdout, instrument proven first. |
| LX-15 | Java dependency reader | 4 / 4 / 3 | Census and design first (LX-JAVA, owed). Imports to source files by source-root convention, build files for pins. A ceiling is acceptable. |
| LX-16 | C, C++ and C# dependency readers | 3 / 4 / 3 | Census only in this wave: what share of includes and namespace uses can be bound from the repository view alone. The architect then rules build or ceiling. |
| LX-17 | Correct the handwritten Go level entry in `docs/languages.md` | 3 / 1 / 1 | Remove the numeric level from that handwritten entry or add a check that handwritten levels in the file agree with the generated level table, following the file’s generation rules. |

## 8. Program C: ring 1 tools to full capability (wave C)

Reading labels from the research: readable from source (S), needs sibling files (SIB), needs rendering or
execution (X). X is always an unknown with a reason, never a guess.
Before a joiner's first build, census its pinned corpus without writing the joiner. Count the share
of sites the admitted plain forms can decide. Since ADR-121 a share below 20 percent no longer blocks a joiner whose
precision bar passes: it ships with the matrix cell partial and the share leading its reading.
T18 applies this to every lane.

| Row | What | V / E / R | Bar |
|---|---|---|---|
| LX-20 | Dockerfile: stage graph and `COPY --from` links, base image split (registry, repository, tag, digest, pin class), ARG and ENV scope with a value class, heredocs, the build-context reader moved from detect-only to measured | 4 / 2 / 2 | Agreement with the pinned BuildKit parser on the pinned corpus for every fact. A `FROM` behind an ARG reads `defaulted`, never `literal`. Level target L3 met or the miss reported. |
| LX-21 | Kubernetes manifests: object identity, image references, `links` (selector to labels, workload to service account, ConfigMap and Secret references, RBAC bindings) across the files of one tree, resource reads with value classes | 5 / 3 / 2 | [LX-K8S](#lx-k8s-kubernetes-source-evidence). Truth from the pinned `kubectl` dry-run oracle. A missing link target is `unknown: target-not-in-tree`, never "dangling". |
| LX-22 | Docker Compose: services, images, build context to Dockerfile link, `depends_on`, `include` and `extends` | 3 / 2 / 2 | Agreement with `docker compose config` on single-file fixtures. Merged or interpolated values are unknown. |
| LX-23 | Kustomize: resource graph, patch targets, transformers, replacements | 3 / 2 / 2 | Agreement with the pinned `kustomize` oracle on the graph. Remote bases and generators are unknown. |
| LX-24 | Helm source-link trial and render ceiling under T18 | 4 / 3 / 3 | Record the admitted and whole-capability figures, classified unknowns and the pinned render receipt that could decide them. |
| LX-25a | Value-free Terraform and OpenTofu structured facts, unknown reasons and read sets | 5 / 3 / 2 | HZ-3 and the HZ-4 structured blocks. Existing standalone parse outcomes remain byte-equal. LX-50 owns the module graph and links under T20. |
| LX-25b | Value-free change set by address with class transitions, on LX-25a | Inherited | HZ-6 and its IF-C4 proof through the port. |
| LX-25c | Binding resolver and opt-in values, after LX-25a and LX-25b land | Inherited | HZ-4b. Withhold every value with a reason when any file has a syntax error, an override is present, the exact lock is missing or invalid, catalog digest or source differs, or schema import finds conflicting flags on one attribute before pruning. |
| LX-26 | GitHub Actions: reusable-workflow contract (caller inputs and secrets against the callee), permissions, `uses` pin class for every reference kind | 4 / 2 / 2 | Agreement with the pinned workflow parser. A remote callee is unknown. |
| LX-27 | `inventory`: one typed list of external inputs with a pin class across families (base images, manifest and Compose images, actions, Terraform modules and providers, chart dependencies) | 5 / 2 / 2 | Every entry traces to a fact with its line. Constraints are reported as written, with class `constraint`, never as a resolved version. |

### Additional ring 1 parity work

| Row | What | V / E / R | Bar |
|---|---|---|---|
| LX-28 | Span grading for Docker Compose, Kubernetes, Helm, Kustomize, CloudFormation and GitHub Actions. Each tool lane grades its own dialect inside its existing work. | 4 / 2 / 2 | Compare symbol line ranges with the oracle's node ranges. Require 100 percent agreement or classify the residue. |
| LX-29 | Tool doc spans for comment blocks bound to declarations. Schedule after wave C. Tools without a binding tool read not-applicable, ruled 2026-12-24. | 3 / 2 / 1 | LX-6's doc-span bar. |
| LX-30 | CloudFormation links for nested stacks and applications, plus template-location inputs with a pin class | 3 / 2 / 2 | Read the links through the tree joiner, with explicit unknowns and template locations as input facts. |
| LX-31 | Outstanding T12-R5 dependency evidence only | 4 / 3 / 2 | T22 stops the Compose, GitHub Actions and Kustomize pilot. LX-40c measures their shipped links. Remaining evidence is exact chart and render context for Helm, a selected module file set with override and shadow rules for Terraform, and LX-30 with a pinned local package loader for CloudFormation. |
| LX-32a | Kubernetes YAML block-mapping resource occurrences and value classes through the resource door. Promoted from LX-R14. | 4 / 3 / 2 | One plain decoded root decision and an explicit unknown for flow-style roots. Report the JSON count and scope in the reading and matrix reason. Differentially verify incumbent .json outputs in both modes across the six pins, CloudFormation goldens and prior JSON controls. Verify unchanged six-pin YAML replay. Retain the conservative image oracle property, six empty fields for excluded references and Dockerfile byte parity. |
| LX-32b | Kubernetes JSON resource occurrences after LX-49. | 3 / 2 / 2 | Decide roots from decoded keys and take spans from decoder offsets. Prove escaped slash, escaped key letter and competing-root controls. Require six-pin JSON agreement with the pinned native reader. |

### LX-K8S Kubernetes source evidence

Contract reconciliation (2027-01-01). The [original measurement scope](../bench/readings/library-excellence/lx-21-kubernetes-preregistration.md)
fixes the inputs, the offline client and the units. Keep its default-namespace
comparison as a historical series. For the current source result use LP2-218
for named ports and LP2-235 for applied-together candidates. Compare the
complete multiset of outcomes at each declaration, including candidate
strategy and endpoint, fan-out and unknown reasons. No implicit default
namespace or candidate can establish a confirmed endpoint. T17 still
governs the links cell.

Pair workload identity facts and image parts with the written fields on
each comparable object. Grade declarations and lines separately. Classify
native refusals, other dispatches, nonliteral inputs and any span residue.
A matching source reading leaves the measured capability shares intact.
LX-32a covers YAML resource values. LX-32b and the combined LX-32 row keep
their own scope and verdicts.

## 9. The idea register (rated, not selected now)

Since ADR-121 (2026-12-23) a trigger's consumer half ("a consumer asks", "a consumer needs", "a consumer with such a
build", "a consumer runs") is void. An entry moves on its evidence half alone, or through a platform row that
supersedes it (`docs/plans/library-platform.md`).

| ID | Idea | V / E / R | State and trigger |
|---|---|---|---|
| LX-R1 | Ranked repository map under a token budget | 3 / 3 / 3 | Register. No ablation exists. Trigger: the bench measures a gain, or a consumer asks. |
| LX-R2 | One-hop caller and callee neighborhood by name across a tree | 4 / 3 / 3 | Promoted to LX-45 as a measured candidate view under ADR-119. |
| LX-R3 | Syntax-aware chunks for retrieval, as positions with breadcrumbs | 3 / 1 / 1 | Register. Evidence is contested. Trigger: a consumer building retrieval asks. |
| LX-R4 | Per-function complexity | 3 / 3 / 2 | Register. Size per symbol is already one SQL query over the row export: add that recipe to the cookbook now. |
| LX-R5 | A tree-query or pattern verb | 3 / 2 / 3 | Refused for now. ast-grep exists. Wins if a consumer needs matches joined to facts. |
| LX-R6 | Public API surface delta as candidates (ADJ-11) | 4 / 3 / 3 | Promoted to LX-43 for changed signature text under ADR-119. |
| LX-R7 | Related tests by name or import, as a ranked hint | 3 / 2 / 3 | Register. |
| LX-R8 | Unused-symbol candidates | 2 / 2 / 4 | Refused. Wins if entry points are declared by the caller and the output is labelled candidate. |
| LX-R9 | Data flow or a code property graph | 2 / 5 / 5 | Refused. The product's typed pass owns flow. |
| LX-R10 | Cross-family links by name: Dockerfile to the workflow that builds it to the manifest that runs it | 4 / 3 / 3 | Promoted to the LX-51 census under ADR-119. |
| LX-R11 | Symbol history | 3 / 1 / 1 | Cookbook recipe only (`git log -L` with a span from `at`). The library reads no git. |
| LX-R12 | Licence header, TODO and deprecation markers as facts | 2 / 2 / 1 | Register. |
| LX-R13 | Runtime-provided packages for JavaScript and Python dependency readers (GOD-R1) | 4 / 2 / 3 | Register. Trigger: Go passes admission with the class. |
| GOD-5 | Go workspace module binding | Unrated | Candidate. Census written workspace use and replace lines first. GOD-M1 found workspace references and unresolved-alias stops on 1,017 held files. The spent subjects can join development. Fix the workspace mode of both sides before any fresh admission. |
| LX-R17 | Malformed recovered call targets in C++ and TypeScript | 3 / 2 / 2 | Register. Trigger: the language program's next regrade of either dialect. See [O1519](../../.fathom/observations/O1519.md). |
| LX-R18 | Kustomize object targets | Unrated | Register. Trigger: a consumer needs this and native builds on a pinned corpus attest at least 50 object-target sites. Assert links only from plain written facts. Disclose aliases, anchors, merges, repeated or case-folded keys, and tags with an existing unknown reason. |
| LX-R19 | Code owners file reader and an owners join on the impact set | 3 / 2 / 2 | Register. Trigger: LX-43 proven. |
| LX-R20 | Configuration key links: environment reads in code against declarations in Dockerfile, Compose, manifests and workflows | 4 / 3 / 3 | Register. Needs literal call arguments, which references do not carry. Trigger: a consumer asks, then a census per language. |
| LX-R21 | Graph export for graph databases (CSV for node and edge import) | 3 / 1 / 1 | Register. Trigger: a consumer asks. The SQL kit covers the queries. |
| LX-R22 | Affected build targets for Bazel, Gradle and package workspaces | 4 / 4 / 3 | Register. Trigger: LX-41 proven and a consumer with such a build. |
| LX-R23 | SARIF output for `check` and policy results | 3 / 1 / 1 | Register. Trigger: a consumer runs these in code scanning. |
| LX-R24 | Kubernetes and Helm contract facts against API schemas | 4 / 4 / 3 | Register, unchanged from HZ-21. |
| LX-R25 | A ranked repository map built on closure and fan-in | 3 / 2 / 3 | Replaces LX-R1's blocker: fan-in exists after LX-40. Trigger unchanged. |
| LX-R26 | Call-site argument counts, to plan a signature change | 4 / 2 / 3 | Register. Trigger: LX-55 proven. |
| LX-R27 | JavaScript package-absence proof, and imports of a package declared inside the tree resolve to its files or read a distinct unknown code (F18) | 5 / 3 / 3 | Register. Census first. Trigger: LX-40's stoppers table lands. Selected next if it is the top JavaScript stopper. |
| LX-R28 | Helm value and template links from a render receipt supplied by the caller (T18) | 4 / 4 / 3 | Register. LX-24 ended as a ceiling at 2,112 of 180,328 sites. Trigger: a consumer asks and can run the pinned Helm. Read the supplied receipt. |

Earlier registers stay where they are: HLP-5 to HLP-16 in `docs/design/library-roadmap.md` section 7, the
adjacent capabilities ADJ-1 to ADJ-12, and the ENG rows. HLP-6 (tree reader) is promoted into LX-4a. HLP-9
(readability report) is assigned to LX-1's matrix plus a cookbook recipe in LX-7.

## 10. Order, machines and sessions

- Wave A starts with LX-1 and LX-2. LX-3, the LX-4 slices, LX-6 and HLP-15 follow, with LX-7 last. F26 defers LX-5a until LX-54 lands.
- Wave B and wave C rows are independent lanes. Each change is independently reviewed and gated before it lands. LX-13 (Go) and LX-20 (Dockerfile) start with
  wave A because their specs are complete. Rows marked "spec owed" wait for the architect's spec file.
- Then the regular roadmap resumes with the dependency coverage reading and the engine query rows.
- Parity is checked continuously: every lane that lands a fact capability updates the matrix in the same bundle.

## 11. Risks

- LX-RK1 The matrix becomes decoration. Guard: it is generated from readings and tests, and the gate fails on drift.
- LX-RK2 Breadth over soundness. Guard: LX-D7, and every tool row names its unknowns before it names its facts.
- LX-RK3 Additive fields change output for existing consumers. Guard: clean-file goldens stay byte-identical,
  every new field is provisional, and the row export and schemas are updated in the same bundle.
- LX-RK4 The tree reader grows into an index. Guard: LX-D5, no persistence, hard limits, and ADR-116.
- LX-RK5 Parallel lanes collide in the extractor. Guard: one lane owns an engine change at a time (LX-10), and
  each tool lane stays inside its dialect's files.
- LX-RK6 External numbers get retold as this project's results. Guard: the research record keeps its class line.

## 12. Decision models

None applies. Whether a dialect provides a capability, where a syntax error sits, what changed between two
versions and which inputs are pinned are computed from source and graded against a pinned oracle. Provider `none`
is the whole feature, and not calling a verb is the opt-out. The one judged question in this area, whether an
agent does better with a capability, is a bench measurement and is not asked of a model here.
