LX-69a count: GO
Round 2 (issue 440): the maintainer withdrew the gate's numeric floors (30 and 16) as a definition defect, inconsistent with W3b; they were not lowered. W3 keeps 17 files on agentic-kit and 9 on app-kit, and 15 and 10 Go files named exactly are refused by W3b by design. The rest of the gate held as measured: every C2 file is kept by W3 or falls in a named class, and "other" is empty on both kits. The round 1 reading below, first line CEILING, stays as it was committed (8e8d04c).
Payoff, small, stated first: with phase 2 built, declared-and-unproven files go from 90 to 73 on agentic-kit and from 75 to 68 on app-kit (measured on main by `kit-needs-check.sh`). The maintainer builds it for two stated reasons: it is exact by construction, and it is the base for the pattern slice LX-69c, where 122 app-kit files are kept only through a glob.
Round 2 bars, all met: B1 every file a written path keeps is a regular non-Go provider file whose chain's line holds the path: 7 and 17 chains re-read by `kit-needs-check_test.sh`, 0 Go files kept (by construction since round 3: each segment is matched to an exact directory entry and the Go test runs on the listed name; and measured). B2 declarations a written path makes redundant: 17 agentic-kit, 7 app-kit, exactly C4, pinned by the script's test; every (c) path stays declared; `counts.proven_written` 17 and 7. B3 19 tests written from scratch (`pkg/lang/deps/needs_written_test.go`), at least three fixtures per rule. B4 the four mutations hold on both reduced mirrors and on a fixture tree (4 of 4 per kit, measured). B5 without `-written`, 12 of 12 outputs byte-identical to main (the 4 LX-67 public subjects at their pins, `needs` and `needs -check`; both mirrors, `needs` and `needs -check -entry`): 0 differ, measured. B6 a second run is the same bytes on both mirrors (measured); every list is sorted; bytes read are reported (118,248,019 and 111,128,866); W1's limits changed no verdict (0, by construction since round 3: the written walk runs last, after the check's walk and the widened units, and the check classes what its walk listed without reading the deadline; and measured by two fixtures and a context-cancelling view).
Also measured: C6 circularity, with no exclusion the keep lists alone would prove 34 agentic-kit and 70 app-kit files. `written_unread`: agentic-kit 60 NUL byte and 4 over the byte bound, app-kit 65 and 5. `written_missing`: 25 and 10 names that name nothing, all but two of them fixture names in Go tests (paths a test writes into a temporary tree); the two others are the names `kit-closure.sh` lists as cited (a license file as an old ADR quotes it, an elided path in a config comment).
Round 3 (issue 440, an independent review): four false statements fixed, each with a failing test first. A written name resolves by exact directory entries, never by Lstat (a case-folding view kept `lib/docs/ONE.md` and a Go file under another case; a view with no Lstat followed a link). The written walk runs after every other walk (a run cancelled during it gained `widen-incomplete` and lost `kept_without_proof`). A `..` segment is tested before trailing dots and slashes are removed. A walk cut at the deadline says that the file it reached and every later file in walk order are unread, and its scope says it was cut. Also: `kit-needs-check.sh`'s guard compares `proven - proven_written` with the a/b-only count, and occurrences are classed per file (both mirrors byte-identical before and after). On both mirrors the lists read as in round 2 (section 6).
What a written path does not say (W6), in plain words: the file is named, not shown to be read or run; a name in a comment, a changelog or a string counts; a file that lists the provider's files (a keep list, a manifest, a reading) proves every file it lists, so the caller excludes it (C6 measures the damage: 34 and 70); with a root below the repository root, a repository-root spelling can name a file of another tree; and a name that names nothing is counted, never a verdict.
Round 1 (CEILING, superseded by the ruling above): floor missed on both kits: W3 keeps 17 files on agentic-kit (floor 30) and 9 on app-kit (floor 16), measured. Ranked classes of the shortfall: (1) Go files, which W3b refuses: 15 distinct on agentic-kit and 10 on app-kit named exactly (with them, 32 and 19); (2) relative spelling: 0 and 1; (3) prefix other than the tree root, named only in an excluded or unread file, other: 0 on both (measured). The rest of the gate holds: every C2 file is kept by W3 or falls in a named class, and "other" is empty on both kits (measured). No product code was built.
Definition defect, for the architect: the floors 30 and 16 match the files named exactly counting Go files (32 and 19 here; the note's "about 33 and 19"), but W3b keeps no Go file. Under W3b the most W3 can keep on main is 17 and 9 whatever is built, so the gate cannot read GO as written.
C1 agentic-kit 84 occurrences: 29 kept (17 files), 20 Go (W3b), 7 directories, 3 patterns, 25 missing, 0 links; app-kit 51: 27 kept (9 files), 11 Go, 3 directories, 0 patterns, 10 missing, 0 links. Unread: agentic-kit 60 with a NUL byte and 4 over the byte limit, app-kit 65 and 5. C2 agentic-kit 30 files, all named exactly: 15 kept, 15 Go; app-kit 137 files, 15 named exactly (122 only through a glob): 9 kept, 5 Go, 1 relative spelling. C3 agentic-kit 2 (fixture names in a Go test, both also kept for reason d), app-kit 0. C4 declared and not proven: agentic-kit 90 to 73 (W3 proves 17), app-kit 75 to 68 (W3 proves 7). C5 1 per kit, each a name with no use. C6 (circularity, no exclusion): the keep lists alone would prove 34 agentic-kit and 70 app-kit files that nothing else names. C7 agentic-kit 9,706 files, 110.9 MB, 0.43 s; app-kit 12,117 files, 118.0 MB, 0.44 s.

# LX-69a written paths: the count before build

Row LX-69 of [the library excellence plan](../../../plans/library-excellence.md), first slice LX-69a, issue 440,
design rules N1 to N8 of [minimal vendoring](../../../design/minimal-vendoring.md). Phase 1 is this count, on main as
it is (base `e81bbfb`, `needs -check` of LX-68 on main), with a test-only harness and no product code. It was
committed and pushed before any product code existed on the branch; on CEILING the lane stops here.

Provider paths below are written relative to the mirror (`third_party/K/` left off), so this reading does not
itself name them.

## 1. Instrument

- Harness: `pkg/lang/deps/needs_lx69a_count_test.go`, `TestLX69aCount`, opt-in (`FATHOM_LX69A_COUNT` names a JSON
  spec of scratch trees and reasons files). It carries its own reading of the note's W1 to W4, since no product
  code exists: W1 walks the tree from the root through `os.OpenRoot`, skips directories named `.git`, the provider
  and each excluded path, follows no symbolic link, and leaves a file over 2 MiB (`NeedsMaxFileBytes`) or holding a
  NUL byte unread; W2 finds the provider path, `/`, and a run of one or more bytes outside the note's set, at the
  start of a file or after a byte that is not a path byte, with trailing dots and slashes removed; W3 and W4 class
  each occurrence by `fs.Lstat` along its path (a `..` segment, `*`, `?` or a run cut at `[`, `{` or `$` is a
  pattern; a symbolic link on the way is a link; then directory, missing, Go file, kept).
- The script's reason (c) is read back from `kit-closure.sh --kit K --reasons` (unchanged script) and, to tell an
  exact name from a glob or a link, the harness re-scans each naming file with the script's own rule (no boundary,
  trailing dots then trailing slashes removed). A (c) file is named exactly when every one of its (c) lines' naming
  files holds the file's path as such a reference.
- C4 runs `deps.Needs` with `Check`, `-entry third_party/K/<cmd>` and the declared file `kit-needs-check.sh` writes
  (every path with a reason among c, d, e or include), as the adoption script does.
- Exclusions: app-kit `third_party`; agentic-kit `third_party`, `scripts/vendor-check_test.sh`, `testdata`, and,
  for the pathspec `**/testdata/**`, each outermost directory named `testdata` of the tracked tree outside
  `third_party` (194 directories): `-written-exclude` takes paths, not patterns, so the pattern is expanded.
- Trees, all in a scratch directory outside the repository: (1) a clone of the tracked tree of main (the reduced
  mirrors); (2) the same with `third_party/agentic-kit` replaced by the whole mirror of `be5ef2a88^` (2,454
  entries); (3) the same with `third_party/app-kit` replaced by the whole mirror of `f3c029f0e^` (1,806 entries).
  Both parents carry the same `.vendor-commit` as main and were fetched from this repository's public history; no
  kit repository was fetched. LX-68's ten `require` lines were not added: they exist so `kit-closure.sh`'s
  `go list` runs on tree (3), and C5 runs no `go list` (W1 reads `go.mod`, which names no mirror path at a
  boundary).
- Command: `FATHOM_LX69A_COUNT=<spec> go test ./pkg/lang/deps -run TestLX69aCount -count=1`.

## 2. The count

### agentic-kit (reduced, main)

- C1 84 occurrences in 9,706 files read: 29 kept (17 distinct files), 20 name a Go file (W3b), 7 a directory, 3
  patterns (`**`, in `.fathom/guard.cue` and `docs/intent/README.md`), 25 name nothing in the tree, 0 pass through a
  symbolic link. Of the 25 missing, 23 are fixture names in Go tests (`internal/kitrewrite/kitrewrite_test.go` 19,
  `internal/conserve/pinloss_vendored_test.go` 2, `internal/decide/hexagonal_test.go` 1,
  `internal/docindex/corpus_test.go` 1), and 2 are the cited names `kit-closure.sh` lists (`LICENSE` in `ADR.md`,
  `.../coverage` in `.fathom/config.toml`). `written_unread`: 60 files hold a
  NUL byte (all gzip files: compressed grammars and archives), 4 are over the byte limit (two JSON data files, a JSON Lines
  ledger, a log archive).
- C2 30 files carry a (c) line; all 30 are named exactly. W3 keeps 15. The 15 misses are all Go files (W3b):
  `cmd/release-notes/fragments.go`, six files of `foundations/decision` (`capabilities.go`, `kind.go`,
  `openai/openai.go`, `reading.go`, `record.go`, `types.go`), six of `foundations/quality/reliability-stats`
  (`holm.go`, `mcnemar.go`, `passk.go`, `rogangladen.go`, `tost.go`, `wildbootstrap.go`),
  `foundations/telemetry/heartbeat/heartbeat.go` and `kits/assignment-kit/assignment_test.go`. Relative spelling 0,
  prefix other than the tree root 0, named only in an excluded or unread file 0, other 0.
- C3 2 files W3 keeps carry no (c) line: `go.mod.upstream` and `go.work.upstream`, named in
  `internal/kitrewrite/kitrewrite_test.go` (171, 172), a Go file the script's scan skips. Both are fixture names
  for a file the test writes in a temporary directory (a name with no use, W6); both are kept for reason d anyway.
- C4 the adoption script declares 139 files; the view does not prove 90 (38 Go). W3 proves 17 of them; 73 stay
  declared, by the script's remaining reasons: e 58 (37 Go), d 9, include 5, and c alone 1, the Go file
  `kits/assignment-kit/assignment_test.go` (W3b).
- C5 the whole mirror of `be5ef2a88^`: W3 keeps 18 files; 1 of them the reduction removed: `docs/catalog.md`,
  named in `internal/docindex/corpus_test.go` line 51 as a path the corpus test writes into a temporary tree and
  expects excluded. A name with no use, not a script gap.
- C7 9,706 files, 110,902,656 bytes read, 0.43 s.

### app-kit (reduced, main)

- C1 51 occurrences in 12,117 files read: 27 kept (9 distinct files), 11 name a Go file (W3b), 3 a directory
  (`fathom-pack`), 0 patterns, 10 name nothing in the tree (all fixture names in `cmd/kitrewrite/main_test.go`
  and `internal/kitrewrite/kitrewrite_test.go`), 0 links. `written_unread`: 65 hold a NUL byte, 5 are over the
  byte limit.
- C2 137 files carry a (c) line; 15 are named exactly, and 122 are reached only through a glob (the stylesheet
  globs of `scripts/ui-css.sh` and `cmd/fathom/ui/input.css`; LX-69c). W3 keeps 9 of the 15. Misses: 5 Go files
  (W3b: `appkit/ui/tokens/tokens.go`, `apps/styleguide/draft.go`, `apps/styleguide/handler.go`,
  `cmd/appkit/main.go`, `internal/tailwind/tailwind.go`), 1 relative spelling (`appkit/ui/docs/prose.css`, written
  `../../../` plus the provider path in `cmd/fathom/ui/input.css` and `scripts/ui-css.sh`; LX-69b). Prefix other
  than the tree root 0, named only in an excluded or unread file 0, other 0.
- C3 0.
- C4 the adoption script declares 152 files; the view does not prove 75 (61 Go). W3 proves 7; 68 stay declared:
  c alone 62 (61 Go, W3b, and the one relative spelling), d 6.
- C5 the whole mirror of `f3c029f0e^`: W3 keeps 10 files; 1 the reduction removed: `appkit/ui/table/table.templ`,
  named in `internal/kitrewrite/kitrewrite_test.go` (52, 170, 243) as a fixture the test writes in a temporary
  directory. A name with no use.
- C7 12,117 files, 118,007,439 bytes read, 0.44 s.

### C6: no exclusion at all (the circularity W6 warns about)

| Kit | W3 keeps, no exclusion | named by a keep list | kept only by the keep lists | of those, kept with the exclusions | W3 keeps with the exclusions |
|---|---:|---:|---:|---:|---:|
| agentic-kit | 52 | 52 | 34 | 0 | 17 |
| app-kit | 79 | 79 | 70 | 0 | 9 |

With no exclusion the two keep lists (`third_party/agentic-kit.keep`, `third_party/app-kit.keep`) name every
non-Go file they hold, so they alone would prove 34 and 70 files that nothing else names: a file that lists the
provider's files proves every file it lists, and the caller must exclude it (W6).

## 3. The gate

GO needs, on both kits: every C2 file kept by W3 or in a named class (yes, yes: 15 kept and 15 Go; 9 kept, 5 Go,
1 relative), "other" empty (0, 0), and W3 keeps at least 30 on agentic-kit (17) and at least 16 on app-kit (9).
The floor fails on both kits. CEILING: the lane stops, no product code is built.

Classes ranked by how much of the floor they hold back, both kits:

1. Go files named exactly, refused by W3b: 15 agentic-kit, 10 app-kit (distinct files, C1). With them W3 would
   reach 32 and 19, over both floors.
2. Relative spelling (LX-69b): 0 and 1 of C2.
3. Prefix other than the tree root, named only in an excluded or unread file, other: 0 and 0.

Not part of the gate, for the size of the payoff: globs (LX-69c) explain 122 of app-kit's 137 (c) files.

The floors look like a definition defect, not a measurement: 30 and 16 sit just under the files named exactly
counting Go files (32 and 19 measured here, "about 33 and 19" in the note), while W3b keeps no Go file. The note's
own C4 estimate (90 to about 71, 75 to about 67) agrees with this count (90 to 73, 75 to 68). A ruling either
lowers the floors to the non-Go count (17 and 9 hold) or changes W3b; this lane does neither.

## 4. Not done (round 1)

Phase 2 (W1 to W6, bars B1 to B6, `kit-needs-check.sh`, the ADR-120 addendum, the plan row `LX-69a`, the reserved
ids LX-69a to LX-69e, a change note) is not built. No decision record changed; `Taskfile.yml` did not change.

## 5. Round 2: the build

The maintainer ruled the count GO (issue 440, round 2): the numeric floors were withdrawn as inconsistent with W3b,
and the half of the gate that stands held as measured. Phase 2 is built as the note defines it.

### What was built

- `pkg/lang/deps/needs_written.go`: options `Written` and `WrittenExclude`, the walk W1 (it ran inside the check,
  after the check's own walk; round 3 moved it after every other walk, section 6), the occurrence W2, the classes W3, W3b and W4,
  reason and step kind `written path` (one new member of the shared enum), the report part `NeedsWritten`
  (`written_exclude`, `written_read`, `written_go`, `written_directories`, `written_patterns`, `written_missing`,
  `written_links`, `written_unread`, present only under `-written`) and `check.counts.proven_written`.
- `fathom-lang needs -written [-written-exclude PATH ...]`; schema copies, schema golden, usage text, API snapshot,
  cookbook recipe 26 (`needs-written`).
- `scripts/kit-needs-check.sh` passes `-written` with `third_party` and the kit's `SCAN_EXCLUDE` pathspecs (the
  pathspec `**/testdata/**` expanded to the outermost `testdata` directories outside `third_party`), and prints the
  declarations a written path makes redundant. `scripts/kit-closure.sh`, the keep lists and the mirrors are not
  changed. `Taskfile.yml` did not change.
- Records: the ADR-120 addendum, the design note's step 5, plan row LX-69a, the reserved ids LX-69a to LX-69e, and a
  change note.

### The bars

| Bar | Reading | Zero labelled |
|---|---|---|
| B1 | every written keep is a regular non-Go provider file whose chain's line holds its path: 7 (app-kit) and 17 (agentic-kit) chains re-read by `scripts/kit-needs-check_test.sh` on the tracked tree | Go files kept 0, by construction (W3b, on the exact entry name since round 3) and measured |
| B2 | declarations a written path makes redundant: agentic-kit 17, app-kit 7, exactly C4, pinned by the script's test; `proven_written` 17 and 7; every (c) path stays declared | none |
| B3 | 19 tests written from scratch: boundary 18 texts, each of the 24 excluded bytes, trailing dots and slashes with both `x` and `x.` present (4), start, end, no final newline, carriage return (4), NUL (3), `..`, `*`, `?` and a run cut at `[`, `{` and `$` with the shorter name present (9), directories (3), missing (3), links (3), the walk following no link (3), Go files with their package not needed (4), over the byte bound (3), each `-written-exclude` form (5) and misuse, provider `.` included (8) | none |
| B4 | on both reduced mirrors (`kit-needs-check_test.sh`) and on a fixture tree: a file kept only by a written path deleted reads as before and moves to `written_missing`; a stray non-Go file named in a document reads proven and `proven_written` grows by one; the naming line removed reads unexplained; named only in an excluded file reads unexplained | none |
| B5 | without `-written`, 12 of 12 outputs byte-identical to `origin/main`'s binary: `needs` and `needs -check` on the four public LX-67 subjects at their pins (tailscale, rclone, cli, prometheus) and on both mirrors of the tracked tree; the committed `needs.json` golden is unchanged | differ 0, measured |
| B6 | a second run is the same bytes on both mirrors; every list sorted; bytes read reported (app-kit 12,069 files, 118,248,019 bytes; agentic-kit 9,659 files, 111,128,866 bytes); the written walk adds 0.34 s and 0.25 s to `needs -check` on the tracked tree; a consumer file over the byte bound naming nothing reads pass, naming a provider file reads fail with it in `written_unread`; the written walk's own file limit changes no verdict | verdict changes 0, by construction (since round 3: the written walk runs last) and measured |

The LX-67 subject `fathom` (pin `9b44007`) is not in this clone's history; its shape (provider
`third_party/agentic-kit`, every package outside it the consumer) is read on the tracked tree instead.

### The product against the count

The product reads what the phase 1 harness counted: `written_go` 20 and 11 occurrences (15 and 10 files),
`written_directories` 7 and 3, `written_patterns` 3 and 0 (the `**` scope of `.fathom/guard.cue` and
`docs/intent/README.md`), `written_missing` 25 and 10, `written_links` 0 and 0, `written_unread` 64 and 70. On
agentic-kit W3 keeps 17 files and all 17 are proven by the written path alone. On app-kit W3 names 9 files: 7 are
proven by the written path alone, and 2 (`appkit/ui/live/live.js` and `appkit/ui/palette/palette.js`) are kept
first by the view as `embed` targets, so they keep that stronger reason and `proven_written` is 7, as C4 counted.

### Decisions applied

- A `**/testdata/**` pathspec is expanded to the outermost `testdata` directories (196 exclusions on agentic-kit,
  `third_party` and `scripts/vendor-check_test.sh` included), because `-written-exclude` takes paths, not patterns.
- LX-68's `require` lines were not needed for C5: C5 runs no `go list`.
- The chain's one step is the first occurrence in walk order (lexical file order, then line), so it is the
  smallest (file, line).
- A name that reaches an irregular file is listed in `written_missing` with a `why`; a pattern carries its `why`
  (`holds * or ?`, `the run ended at [, { or $`, `a .. segment`).
- The written walk counts against `-max-files` on its own; past it each file is listed `max_files`. At the deadline
  the file in hand is listed once, saying the walk stopped there and that it and every later file in walk order are
  unread, and `written_read.scope` ends `; the walk was cut at the deadline` (round 3); a stopped child's report
  lists nothing.
- A unit of a written keep is the file itself; it has no label, and it never appears in `reaches`.

### Registered, not built

- LX-69c, patterns and directories: 122 app-kit files are kept today only through a glob (the stylesheet globs of
  `scripts/ui-css.sh` and `cmd/fathom/ui/input.css`), agentic-kit holds 3 pattern occurrences (`**`), and the
  directory names are 7 (agentic-kit) and 3 (app-kit, all `fathom-pack`). The question it must answer first: which
  glob syntax each written pattern uses (shell, gitignore, Go `path.Match`, a stylesheet tool's `**`), since the
  same text keeps different files under each.
- LX-69b relative spellings (1 app-kit file, `appkit/ui/docs/prose.css`), LX-69d CUE and stylesheet imports,
  LX-69e paths a test builds at run time, and following from a kept non-Go file.
- A holdout is not owed: a written path is true by construction.

### Plan row

`LX-69a` is added open, `{id: LX-69a, symbol: written, package: pkg/lang/deps, needs: LX-68}`. It stays open:
`fathom verify --service fathom --plan docs/plans/library-excellence.md` exits 0 for the plan, but marks the row ✗
in this VM (its index was not re-ingested at this head, and LX-68, which it needs, is open). LX-69 stays open.

## Appendix: the harness output

The raw output of `TestLX69aCount`, provider paths relative to the mirror.

```text
## agentic-kit

exclude: third_party scripts/vendor-check_test.sh testdata calibration/oracles/blade-grammar-screen/testdata calibration/oracles/dep-coverage/testdata calibration/oracles/dxc-ast/testdata calibration/oracles/glslang-ast/testdata calibration/oracles/lx-docspan/testdata calibration/oracles/python-packaging/testdata cmd/fathom-lang/testdata cmd/fathom/testdata cmd/indexbench/testdata cmd/loctruth/testdata internal/analysis/callgraph/testdata internal/analysis/coverage/testdata internal/analysis/review/testdata internal/ask/testdata internal/benchprep/testdata internal/connector/testdata internal/conserve/testdata internal/contextbench/publicloc/testdata internal/custodian/testdata internal/extractor/dialects/ada/testdata internal/extractor/dialects/alertmanager/testdata internal/extractor/dialects/ansible/testdata internal/extractor/dialects/argo/testdata internal/extractor/dialects/arm-templates/testdata internal/extractor/dialects/astro/testdata internal/extractor/dialects/aws-cdk/testdata internal/extractor/dialects/aws-iam-policy/testdata internal/extractor/dialects/azure-pipelines/testdata internal/extractor/dialects/azure-policy/testdata internal/extractor/dialects/bash/testdata internal/extractor/dialects/bazel/testdata internal/extractor/dialects/bicep/testdata internal/extractor/dialects/c/testdata internal/extractor/dialects/caddyfile/testdata internal/extractor/dialects/cargo/testdata internal/extractor/dialects/checkov-policies/testdata internal/extractor/dialects/circleci/testdata internal/extractor/dialects/cloud-custodian/testdata internal/extractor/dialects/cloudformation/testdata internal/extractor/dialects/cmake/testdata internal/extractor/dialects/commonlisp/testdata internal/extractor/dialects/compile-commands/testdata internal/extractor/dialects/composer/testdata internal/extractor/dialects/conan/testdata internal/extractor/dialects/cpp/testdata internal/extractor/dialects/crossplane/testdata internal/extractor/dialects/csharp/testdata internal/extractor/dialects/css/testdata internal/extractor/dialects/cuda/testdata internal/extractor/dialects/cue/testdata internal/extractor/dialects/dart/testdata internal/extractor/dialects/docker-compose/testdata internal/extractor/dialects/dockerfile/testdata internal/extractor/dialects/elixir/testdata internal/extractor/dialects/emacs-lisp/testdata internal/extractor/dialects/envoy/testdata internal/extractor/dialects/fathom-concerns/testdata internal/extractor/dialects/fathom-layer-packs/testdata internal/extractor/dialects/fathom-plan-rows/testdata internal/extractor/dialects/flux/testdata internal/extractor/dialects/gatekeeper/testdata internal/extractor/dialects/git-hooks-config/testdata internal/extractor/dialects/github-actions/testdata internal/extractor/dialects/gitlab-ci/testdata internal/extractor/dialects/glsl/testdata internal/extractor/dialects/go-mod/testdata internal/extractor/dialects/gradle/testdata internal/extractor/dialects/grafana-dashboard/testdata internal/extractor/dialects/graphql/testdata internal/extractor/dialects/haproxy/testdata internal/extractor/dialects/hcl-tools/testdata internal/extractor/dialects/helm/testdata internal/extractor/dialects/hlsl/testdata internal/extractor/dialects/html/testdata internal/extractor/dialects/java/testdata internal/extractor/dialects/javascript/testdata internal/extractor/dialects/jenkinsfile/testdata internal/extractor/dialects/jinja2/testdata internal/extractor/dialects/json-schema/testdata internal/extractor/dialects/jupyter/testdata internal/extractor/dialects/kong/testdata internal/extractor/dialects/kotlin/testdata internal/extractor/dialects/kubernetes/testdata internal/extractor/dialects/kustomize/testdata internal/extractor/dialects/kyverno/testdata internal/extractor/dialects/lua/testdata internal/extractor/dialects/luau/testdata internal/extractor/dialects/makefile/testdata internal/extractor/dialects/markdown/testdata internal/extractor/dialects/matlab/testdata internal/extractor/dialects/maven/testdata internal/extractor/dialects/meson/testdata internal/extractor/dialects/msbuild/testdata internal/extractor/dialects/nginx/testdata internal/extractor/dialects/nix/testdata internal/extractor/dialects/objective-c/testdata internal/extractor/dialects/openapi/testdata internal/extractor/dialects/otel-collector/testdata internal/extractor/dialects/package-json/testdata internal/extractor/dialects/perl/testdata internal/extractor/dialects/pgbouncer/testdata internal/extractor/dialects/php/testdata internal/extractor/dialects/powershell/testdata internal/extractor/dialects/prisma/testdata internal/extractor/dialects/prometheus/testdata internal/extractor/dialects/protobuf/testdata internal/extractor/dialects/proxysql/testdata internal/extractor/dialects/pulumi-yaml/testdata internal/extractor/dialects/python-packaging/testdata internal/extractor/dialects/python/testdata internal/extractor/dialects/r/testdata internal/extractor/dialects/rego/testdata internal/extractor/dialects/ruby/testdata internal/extractor/dialects/rust/testdata internal/extractor/dialects/scala/testdata internal/extractor/dialects/scss/testdata internal/extractor/dialects/serverless/testdata internal/extractor/dialects/simulink/testdata internal/extractor/dialects/solidity/testdata internal/extractor/dialects/sql/testdata internal/extractor/dialects/svelte/testdata internal/extractor/dialects/swift/testdata internal/extractor/dialects/taskfile/testdata internal/extractor/dialects/tcl/testdata internal/extractor/dialects/terraform/testdata internal/extractor/dialects/terragrunt/testdata internal/extractor/dialects/thrift/testdata internal/extractor/dialects/tiltfile/testdata internal/extractor/dialects/timoni/testdata internal/extractor/dialects/traefik/testdata internal/extractor/dialects/typescript/testdata internal/extractor/dialects/vcpkg/testdata internal/extractor/dialects/vhdl/testdata internal/extractor/dialects/vimscript/testdata internal/extractor/dialects/vue/testdata internal/extractor/dialects/wgsl/testdata internal/extractor/testdata internal/fusion/testdata internal/gatereceipt/testdata internal/harness/testdata internal/iacfacts/testdata internal/indexbench/testdata internal/langbench/testdata internal/mcp/costtest/testdata internal/mcp/testdata internal/readout/testdata internal/receipt/testdata internal/repofacts/testdata internal/reviewbench/testdata internal/scenariobench/testdata internal/scip/testdata internal/semantic/testdata internal/shellcmd/testdata internal/specdialect/testdata internal/stackframe/testdata internal/testrun/testdata internal/transcript/testdata internal/verify/testdata pkg/lang/deps/testdata pkg/lang/iac/testdata pkg/lang/langtest/testdata pkg/lang/testdata pkg/lang/view/testdata schema/bench/testdata schema/benchenv/testdata schema/binding/testdata schema/config/testdata schema/dependency-boundaries/testdata schema/dependency-edges/testdata schema/dependency-pathfilters/testdata schema/dialect/testdata schema/guard/testdata schema/harness/testdata schema/intent/testdata schema/labs/testdata schema/langqueue/testdata schema/learning/testdata schema/module/testdata schema/plan/testdata schema/plugin/testdata schema/project/testdata schema/readouts/testdata schema/records/testdata schema/research-bundle/testdata schema/risk/testdata schema/rules/archconformance/testdata schema/semantic/testdata schema/skills/testdata schema/support/testdata schema/techpack/testdata schema/testlayer/testdata schema/trace/testdata schema/wiring-proof/testdata testdata

C1 occurrences=84 files-read=9706 kept=29 go=20 directory=7 pattern=3 missing=25 link=0 irregular=0 distinct-kept-files=17
  unread max_file_bytes=4
    calibration/oracles/glslang-ast/registered-extensions.json
    docs/bench/readings/bench-prep/raw/bench-apps-r2-logs.tar.xz
    docs/bench/scenarios-ledger.jsonl
    docs/bench/tests-select-replay-2026-09-14.json
  unread nul byte=60
    docs/bench/readings/bench-prep/raw/bench-apps-r1-logs.tar.gz
    docs/bench/readings/bench-prep/raw/bench-subjects-r1-logs.tar.gz
    docs/bench/readings/bench-prep/raw/bench-subjects-r2-offline-logs.tar.gz
    docs/bench/readings/bench-prep/raw/bench-subjects-r3-testify-logs.tar.gz
    docs/bench/readings/cv-m13-method/fathom/r2-wholehead-per-function.csv.gz
    internal/extractor/tsengine/grammars/ada.wasm.gz
    internal/extractor/tsengine/grammars/astro.wasm.gz
    internal/extractor/tsengine/grammars/bash.wasm.gz
    internal/extractor/tsengine/grammars/bicep.wasm.gz
    internal/extractor/tsengine/grammars/c.wasm.gz
    internal/extractor/tsengine/grammars/cmake.wasm.gz
    internal/extractor/tsengine/grammars/commonlisp.wasm.gz
    internal/extractor/tsengine/grammars/cpp.wasm.gz
    internal/extractor/tsengine/grammars/csharp.wasm.gz
    internal/extractor/tsengine/grammars/css.wasm.gz
    internal/extractor/tsengine/grammars/cuda.wasm.gz
    internal/extractor/tsengine/grammars/dart.wasm.gz
    internal/extractor/tsengine/grammars/dockerfile.wasm.gz
    internal/extractor/tsengine/grammars/elisp.wasm.gz
    internal/extractor/tsengine/grammars/elixir.wasm.gz
    internal/extractor/tsengine/grammars/glsl.wasm.gz
    internal/extractor/tsengine/grammars/gotemplate.wasm.gz
    internal/extractor/tsengine/grammars/graphql.wasm.gz
    internal/extractor/tsengine/grammars/groovy.wasm.gz
    internal/extractor/tsengine/grammars/hlsl.wasm.gz
    internal/extractor/tsengine/grammars/html.wasm.gz
    internal/extractor/tsengine/grammars/java.wasm.gz
    internal/extractor/tsengine/grammars/javascript.wasm.gz
    internal/extractor/tsengine/grammars/jinja2.wasm.gz
    internal/extractor/tsengine/grammars/kotlin.wasm.gz
    internal/extractor/tsengine/grammars/lua.wasm.gz
    internal/extractor/tsengine/grammars/luau.wasm.gz
    internal/extractor/tsengine/grammars/makefile.wasm.gz
    internal/extractor/tsengine/grammars/matlab.wasm.gz
    internal/extractor/tsengine/grammars/meson.wasm.gz
    internal/extractor/tsengine/grammars/nix.wasm.gz
    internal/extractor/tsengine/grammars/objective-c.wasm.gz
    internal/extractor/tsengine/grammars/perl.wasm.gz
    internal/extractor/tsengine/grammars/php.wasm.gz
    internal/extractor/tsengine/grammars/powershell.wasm.gz
    internal/extractor/tsengine/grammars/prisma.wasm.gz
    internal/extractor/tsengine/grammars/protobuf.wasm.gz
    internal/extractor/tsengine/grammars/python.wasm.gz
    internal/extractor/tsengine/grammars/r.wasm.gz
    internal/extractor/tsengine/grammars/ruby.wasm.gz
    internal/extractor/tsengine/grammars/rust.wasm.gz
    internal/extractor/tsengine/grammars/scala.wasm.gz
    internal/extractor/tsengine/grammars/scss.wasm.gz
    internal/extractor/tsengine/grammars/solidity.wasm.gz
    internal/extractor/tsengine/grammars/sql.wasm.gz
    internal/extractor/tsengine/grammars/starlark.wasm.gz
    internal/extractor/tsengine/grammars/svelte.wasm.gz
    internal/extractor/tsengine/grammars/swift.wasm.gz
    internal/extractor/tsengine/grammars/tcl.wasm.gz
    internal/extractor/tsengine/grammars/thrift.wasm.gz
    internal/extractor/tsengine/grammars/typescript.wasm.gz
    internal/extractor/tsengine/grammars/vhdl.wasm.gz
    internal/extractor/tsengine/grammars/vim.wasm.gz
    internal/extractor/tsengine/grammars/vue.wasm.gz
    internal/extractor/tsengine/grammars/wgsl.wasm.gz
  go cmd/release-notes/fragments.go at .fathom/observations/O1384.md:4
  go cmd/release-notes/fragments.go at docs/plans/append-points.md:19
  go cmd/release-notes/fragments.go at docs/plans/append-points.md:20
  go foundations/decision/capabilities.go at docs/plans/judgment-foundations.md:34
  go foundations/decision/kind.go at ADR.md:5609
  go foundations/decision/openai/openai.go at docs/plans/decision-port.md:66
  go foundations/decision/reading.go at docs/contracts/iac-cfn-oracle.md:247
  go foundations/decision/reading.go at docs/contracts/iac-replay-decidability.md:277
  go foundations/decision/record.go at .fathom/observations.md:1687
  go foundations/decision/types.go at .fathom/observations/O1131.md:7
  go foundations/decision/types.go at .fathom/observations/O667.md:4
  go foundations/quality/reliability-stats/holm.go at docs/plans/bench-prep.md:47
  go foundations/quality/reliability-stats/mcnemar.go at docs/plans/bench-prep.md:46
  go foundations/quality/reliability-stats/passk.go at docs/plans/feature-labs.md:85
  go foundations/quality/reliability-stats/rogangladen.go at docs/plans/feature-labs.md:87
  go foundations/quality/reliability-stats/tost.go at docs/plans/bench-prep.md:49
  go foundations/quality/reliability-stats/wildbootstrap.go at docs/plans/bench-prep.md:48
  go foundations/telemetry/heartbeat/heartbeat.go at docs/contracts/wire-admission.md:354
  go foundations/telemetry/heartbeat/heartbeat.go at docs/contracts/wire-admission.md:673
  go kits/assignment-kit/assignment_test.go at docs/bench/readings/hk-3-process-wide-tests-2026-12-02.md:96
  directory cmd/release-notes at docs/contracts/lib-1-release.md:277
  directory docs/project-intent at docs/intent/README.md:5
  directory fathom-pack at docs/design/fathom-dir.md:105
  directory foundations/decision at internal/decide/hexagonal_test.go:32
  directory foundations/decision/typesafe at internal/ask/budget.go:10
  directory foundations/investigation/investigation-journal at docs/use-cases/platform-engineering.md:127
  directory foundations/quality/reliability-stats at docs/plans/bench-prep.md:114
  pattern ** at .fathom/guard.cue:86
  pattern ** at .fathom/guard.cue:87
  pattern ** at docs/intent/README.md:54
  missing .../coverage at .fathom/config.toml:60
  missing LICENSE at ADR.md:3198
  missing agentickit.go at internal/kitrewrite/kitrewrite_test.go:41
  missing cmd/kit-new/testdata/golden/main.go at internal/kitrewrite/kitrewrite_test.go:45
  missing cmd/kit-new/testdata/golden/main.go at internal/kitrewrite/kitrewrite_test.go:185
  missing docs/catalog.md at internal/docindex/corpus_test.go:51
  missing foundations/decision/d.go at internal/kitrewrite/kitrewrite_test.go:42
  missing foundations/decision/d.go at internal/kitrewrite/kitrewrite_test.go:168
  missing foundations/decision/d_test.go at internal/kitrewrite/kitrewrite_test.go:44
  missing foundations/decision/d_test.go at internal/kitrewrite/kitrewrite_test.go:184
  missing foundations/llmclient/c.go at internal/kitrewrite/kitrewrite_test.go:43
  missing go.mod at internal/kitrewrite/kitrewrite_test.go:37
  missing go.mod at internal/kitrewrite/kitrewrite_test.go:193
  missing go.mod at internal/kitrewrite/kitrewrite_test.go:241
  missing go.work at internal/kitrewrite/kitrewrite_test.go:38
  missing go.work at internal/kitrewrite/kitrewrite_test.go:193
  missing go.work.sum at internal/kitrewrite/kitrewrite_test.go:39
  missing go.work.sum at internal/kitrewrite/kitrewrite_test.go:193
  missing kits/pdf/go.mod at internal/kitrewrite/kitrewrite_test.go:46
  missing kits/pdf/go.mod at internal/kitrewrite/kitrewrite_test.go:186
  missing kits/pdf/pdf.go at internal/kitrewrite/kitrewrite_test.go:47
  missing kits/pdf/pdf.go at internal/kitrewrite/kitrewrite_test.go:186
  missing pkg/det.TestDeterminism at internal/conserve/pinloss_vendored_test.go:105
  missing pkg/det/det_test.go at internal/conserve/pinloss_vendored_test.go:18
  missing x/x.go at internal/decide/hexagonal_test.go:370
C2 c-paths=30 exact=30 not-exact=0 kept-by-W3=15 missed=15
  miss go file (W3b)=15
    cmd/release-notes/fragments.go
    foundations/decision/capabilities.go
    foundations/decision/kind.go
    foundations/decision/openai/openai.go
    foundations/decision/reading.go
    foundations/decision/record.go
    foundations/decision/types.go
    foundations/quality/reliability-stats/holm.go
    foundations/quality/reliability-stats/mcnemar.go
    foundations/quality/reliability-stats/passk.go
    foundations/quality/reliability-stats/rogangladen.go
    foundations/quality/reliability-stats/tost.go
    foundations/quality/reliability-stats/wildbootstrap.go
    foundations/telemetry/heartbeat/heartbeat.go
    kits/assignment-kit/assignment_test.go
C3 kept-without-c=2
  go.mod.upstream reasons=d named at internal/kitrewrite/kitrewrite_test.go:171
  go.work.upstream reasons=d named at internal/kitrewrite/kitrewrite_test.go:172
C4 verdict=pass declared-lines=139 declared-unproven=90 (Go 38) W3-proves=17 stay=73 redundant-before=49
  stay remaining-reasons=c only 1 (Go 1)
    kits/assignment-kit/assignment_test.go
  stay remaining-reasons=d 9 (Go 0)
  stay remaining-reasons=e 58 (Go 37)
  stay remaining-reasons=include 5 (Go 0)
C5 whole-mirror kept=18 removed-by-the-reduction-and-kept=1
  docs/catalog.md named at internal/docindex/corpus_test.go:51
C7 files-read=9706 bytes-read=110902656 seconds=0.43

## app-kit

exclude: third_party

C1 occurrences=51 files-read=12117 kept=27 go=11 directory=3 pattern=0 missing=10 link=0 irregular=0 distinct-kept-files=9
  unread max_file_bytes=5
    calibration/oracles/glslang-ast/registered-extensions.json
    docs/bench/readings/bench-prep/raw/bench-apps-r2-logs.tar.xz
    docs/bench/scenarios-ledger.jsonl
    docs/bench/tests-select-replay-2026-09-14.json
    testdata/scenariobench/public-go.json
  unread nul byte=65
    calibration/oracles/lx-docspan/testdata/population/python.jsonl.gz
    cmd/fathom-lang/testdata/golden/src/blob.bin
    docs/bench/readings/bench-prep/raw/bench-apps-r1-logs.tar.gz
    docs/bench/readings/bench-prep/raw/bench-subjects-r1-logs.tar.gz
    docs/bench/readings/bench-prep/raw/bench-subjects-r2-offline-logs.tar.gz
    docs/bench/readings/bench-prep/raw/bench-subjects-r3-testify-logs.tar.gz
    docs/bench/readings/cv-m13-method/fathom/r2-wholehead-per-function.csv.gz
    internal/extractor/tsengine/grammars/ada.wasm.gz
    internal/extractor/tsengine/grammars/astro.wasm.gz
    internal/extractor/tsengine/grammars/bash.wasm.gz
    internal/extractor/tsengine/grammars/bicep.wasm.gz
    internal/extractor/tsengine/grammars/c.wasm.gz
    internal/extractor/tsengine/grammars/cmake.wasm.gz
    internal/extractor/tsengine/grammars/commonlisp.wasm.gz
    internal/extractor/tsengine/grammars/cpp.wasm.gz
    internal/extractor/tsengine/grammars/csharp.wasm.gz
    internal/extractor/tsengine/grammars/css.wasm.gz
    internal/extractor/tsengine/grammars/cuda.wasm.gz
    internal/extractor/tsengine/grammars/dart.wasm.gz
    internal/extractor/tsengine/grammars/dockerfile.wasm.gz
    internal/extractor/tsengine/grammars/elisp.wasm.gz
    internal/extractor/tsengine/grammars/elixir.wasm.gz
    internal/extractor/tsengine/grammars/glsl.wasm.gz
    internal/extractor/tsengine/grammars/gotemplate.wasm.gz
    internal/extractor/tsengine/grammars/graphql.wasm.gz
    internal/extractor/tsengine/grammars/groovy.wasm.gz
    internal/extractor/tsengine/grammars/hlsl.wasm.gz
    internal/extractor/tsengine/grammars/html.wasm.gz
    internal/extractor/tsengine/grammars/java.wasm.gz
    internal/extractor/tsengine/grammars/javascript.wasm.gz
    internal/extractor/tsengine/grammars/jinja2.wasm.gz
    internal/extractor/tsengine/grammars/kotlin.wasm.gz
    internal/extractor/tsengine/grammars/lua.wasm.gz
    internal/extractor/tsengine/grammars/luau.wasm.gz
    internal/extractor/tsengine/grammars/makefile.wasm.gz
    internal/extractor/tsengine/grammars/matlab.wasm.gz
    internal/extractor/tsengine/grammars/meson.wasm.gz
    internal/extractor/tsengine/grammars/nix.wasm.gz
    internal/extractor/tsengine/grammars/objective-c.wasm.gz
    internal/extractor/tsengine/grammars/perl.wasm.gz
    internal/extractor/tsengine/grammars/php.wasm.gz
    internal/extractor/tsengine/grammars/powershell.wasm.gz
    internal/extractor/tsengine/grammars/prisma.wasm.gz
    internal/extractor/tsengine/grammars/protobuf.wasm.gz
    internal/extractor/tsengine/grammars/python.wasm.gz
    internal/extractor/tsengine/grammars/r.wasm.gz
    internal/extractor/tsengine/grammars/ruby.wasm.gz
    internal/extractor/tsengine/grammars/rust.wasm.gz
    internal/extractor/tsengine/grammars/scala.wasm.gz
    internal/extractor/tsengine/grammars/scss.wasm.gz
    internal/extractor/tsengine/grammars/solidity.wasm.gz
    internal/extractor/tsengine/grammars/sql.wasm.gz
    internal/extractor/tsengine/grammars/starlark.wasm.gz
    internal/extractor/tsengine/grammars/svelte.wasm.gz
    internal/extractor/tsengine/grammars/swift.wasm.gz
    internal/extractor/tsengine/grammars/tcl.wasm.gz
    internal/extractor/tsengine/grammars/thrift.wasm.gz
    internal/extractor/tsengine/grammars/typescript.wasm.gz
    internal/extractor/tsengine/grammars/vhdl.wasm.gz
    internal/extractor/tsengine/grammars/vim.wasm.gz
    internal/extractor/tsengine/grammars/vue.wasm.gz
    internal/extractor/tsengine/grammars/wgsl.wasm.gz
    internal/scip/testdata/tsfixture/index-no-display.scip
    internal/scip/testdata/tsfixture/index.scip
    pkg/lang/iac/testdata/registry.opentofu.org_example_widget.v1.iaccat.zip
  go appkit/ui/card/card.go at internal/kitrewrite/kitrewrite_test.go:51
  go appkit/ui/card/card.go at internal/kitrewrite/kitrewrite_test.go:169
  go appkit/ui/dashboard/nav.go at appkit.adoption.json:59
  go appkit/ui/dashboard/shell.go at appkit.adoption.json:55
  go appkit/ui/live/live.go at appkit.adoption.json:123
  go appkit/ui/palette/palette.go at appkit.adoption.json:115
  go appkit/ui/stat/stat.go at appkit.adoption.json:67
  go appkit/ui/tokens/tokens.go at appkit.adoption.json:71
  go appkit/ui/vizframe/vizframe.go at appkit.adoption.json:63
  go apps/styleguide/draft.go at appkit.adoption.json:111
  go apps/styleguide/handler.go at appkit.adoption.json:107
  directory fathom-pack at .fathom/observations/O1404.md:8
  directory fathom-pack at ADR.md:4029
  directory fathom-pack at docs/design/fathom-dir.md:105
  missing appkit/a.go at cmd/kitrewrite/main_test.go:26
  missing appkit/appkit.go at internal/kitrewrite/kitrewrite_test.go:50
  missing appkit/ui/table/table.templ at internal/kitrewrite/kitrewrite_test.go:52
  missing appkit/ui/table/table.templ at internal/kitrewrite/kitrewrite_test.go:170
  missing appkit/ui/table/table.templ at internal/kitrewrite/kitrewrite_test.go:243
  missing go.mod at cmd/kitrewrite/main_test.go:25
  missing go.mod at internal/kitrewrite/kitrewrite_test.go:48
  missing go.mod at internal/kitrewrite/kitrewrite_test.go:194
  missing go.sum at internal/kitrewrite/kitrewrite_test.go:49
  missing go.sum at internal/kitrewrite/kitrewrite_test.go:194
C2 c-paths=137 exact=15 not-exact=122 kept-by-W3=9 missed=6
  miss go file (W3b)=5
    appkit/ui/tokens/tokens.go
    apps/styleguide/draft.go
    apps/styleguide/handler.go
    cmd/appkit/main.go
    internal/tailwind/tailwind.go
  miss relative spelling=1
    appkit/ui/docs/prose.css (cmd/fathom/ui/input.css "../../../"; scripts/ui-css.sh "../../../")
  not-exact appkit/ui/appearance/appearance.go (W3 keeps: false)
  not-exact appkit/ui/appearance/appearance_test.go (W3 keeps: false)
  not-exact appkit/ui/callout/badge.go (W3 keeps: false)
  not-exact appkit/ui/callout/callout.go (W3 keeps: false)
  not-exact appkit/ui/callout/callout_test.go (W3 keeps: false)
  not-exact appkit/ui/callout/disclosure_test.go (W3 keeps: false)
  not-exact appkit/ui/callout/label_contrast_test.go (W3 keeps: false)
  not-exact appkit/ui/card/card.go (W3 keeps: false)
  not-exact appkit/ui/card/card_templ.go (W3 keeps: false)
  not-exact appkit/ui/card/card_test.go (W3 keeps: false)
  not-exact appkit/ui/card/card_test_templ.go (W3 keeps: false)
  not-exact appkit/ui/chrome/chrome.go (W3 keeps: false)
  not-exact appkit/ui/chrome/chrome_test.go (W3 keeps: false)
  not-exact appkit/ui/chrome/disclosure.go (W3 keeps: false)
  not-exact appkit/ui/chrome/disclosure_test.go (W3 keeps: false)
  not-exact appkit/ui/chrome/heading.go (W3 keeps: false)
  not-exact appkit/ui/chrome/heading_test.go (W3 keeps: false)
  not-exact appkit/ui/chrome/pagination.go (W3 keeps: false)
  not-exact appkit/ui/chrome/skeleton.go (W3 keeps: false)
  not-exact appkit/ui/chrome/tabs.go (W3 keeps: false)
  not-exact appkit/ui/chrome/tabs_skeleton_test.go (W3 keeps: false)
  not-exact appkit/ui/code/excerpt.go (W3 keeps: false)
  not-exact appkit/ui/code/excerpt_test.go (W3 keeps: false)
  not-exact appkit/ui/dashboard/account.go (W3 keeps: false)
  not-exact appkit/ui/dashboard/account_test.go (W3 keeps: false)
  not-exact appkit/ui/dashboard/dashboard.go (W3 keeps: false)
  not-exact appkit/ui/dashboard/dashboard_test.go (W3 keeps: false)
  not-exact appkit/ui/dashboard/nav.go (W3 keeps: false)
  not-exact appkit/ui/dashboard/nav_test.go (W3 keeps: false)
  not-exact appkit/ui/dashboard/page_heading_test.go (W3 keeps: false)
  not-exact appkit/ui/dashboard/shell.go (W3 keeps: false)
  not-exact appkit/ui/dashboard/shell_test.go (W3 keeps: false)
  not-exact appkit/ui/dashboard/widget.go (W3 keeps: false)
  not-exact appkit/ui/docs/anchor.go (W3 keeps: false)
  not-exact appkit/ui/docs/docs.go (W3 keeps: false)
  not-exact appkit/ui/docs/esc.go (W3 keeps: false)
  not-exact appkit/ui/docs/fragments_browser_test.go (W3 keeps: false)
  not-exact appkit/ui/docs/fragments_test.go (W3 keeps: false)
  not-exact appkit/ui/docs/toc.go (W3 keeps: false)
  not-exact appkit/ui/docs/toc_test.go (W3 keeps: false)
  not-exact appkit/ui/form/button_test.go (W3 keeps: false)
  not-exact appkit/ui/form/form.go (W3 keeps: false)
  not-exact appkit/ui/form/form_test.go (W3 keeps: false)
  not-exact appkit/ui/form/radio_feedback_test.go (W3 keeps: false)
  not-exact appkit/ui/form/select_state_test.go (W3 keeps: false)
  not-exact appkit/ui/form/settings.go (W3 keeps: false)
  not-exact appkit/ui/form/settings_browser_test.go (W3 keeps: false)
  not-exact appkit/ui/form/settings_test.go (W3 keeps: false)
  not-exact appkit/ui/form/settings_wrap_test.go (W3 keeps: false)
  not-exact appkit/ui/hitl/approval.go (W3 keeps: false)
  not-exact appkit/ui/hitl/diff.go (W3 keeps: false)
  not-exact appkit/ui/hitl/diff_test.go (W3 keeps: false)
  not-exact appkit/ui/hitl/hitl_test.go (W3 keeps: false)
  not-exact appkit/ui/hitl/linediff.go (W3 keeps: false)
  not-exact appkit/ui/hitl/linediff_test.go (W3 keeps: false)
  not-exact appkit/ui/hitl/toolcall.go (W3 keeps: false)
  not-exact appkit/ui/hitl/toolcall_test.go (W3 keeps: false)
  not-exact appkit/ui/hitl/trace.go (W3 keeps: false)
  not-exact appkit/ui/hitl/unified.go (W3 keeps: false)
  not-exact appkit/ui/hitl/unified_test.go (W3 keeps: false)
  not-exact appkit/ui/kanban/kanban.go (W3 keeps: false)
  not-exact appkit/ui/kanban/kanban_templ.go (W3 keeps: false)
  not-exact appkit/ui/kanban/kanban_test.go (W3 keeps: false)
  not-exact appkit/ui/live/live.go (W3 keeps: false)
  not-exact appkit/ui/live/live_test.go (W3 keeps: false)
  not-exact appkit/ui/overlay/overlay.go (W3 keeps: false)
  not-exact appkit/ui/overlay/overlay_test.go (W3 keeps: false)
  not-exact appkit/ui/palette/example_test.go (W3 keeps: false)
  not-exact appkit/ui/palette/palette.go (W3 keeps: false)
  not-exact appkit/ui/palette/palette_test.go (W3 keeps: false)
  not-exact appkit/ui/stat/stat.go (W3 keeps: false)
  not-exact appkit/ui/stat/stat_test.go (W3 keeps: false)
  not-exact appkit/ui/table/columns_test.go (W3 keeps: false)
  not-exact appkit/ui/table/containment_test.go (W3 keeps: false)
  not-exact appkit/ui/table/link_test.go (W3 keeps: false)
  not-exact appkit/ui/table/table.go (W3 keeps: false)
  not-exact appkit/ui/table/table_templ.go (W3 keeps: false)
  not-exact appkit/ui/table/table_test.go (W3 keeps: false)
  not-exact appkit/ui/table/table_test_templ.go (W3 keeps: false)
  not-exact appkit/ui/topology/topology.go (W3 keeps: false)
  not-exact appkit/ui/topology/topology_test.go (W3 keeps: false)
  not-exact appkit/ui/topology/tree.go (W3 keeps: false)
  not-exact appkit/ui/viz/bars.go (W3 keeps: false)
  not-exact appkit/ui/viz/bars_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/bars_value_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/costreward.go (W3 keeps: false)
  not-exact appkit/ui/viz/costreward_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/donut.go (W3 keeps: false)
  not-exact appkit/ui/viz/filter.go (W3 keeps: false)
  not-exact appkit/ui/viz/filter_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/fluid_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/funnel.go (W3 keeps: false)
  not-exact appkit/ui/viz/gauge.go (W3 keeps: false)
  not-exact appkit/ui/viz/gauge_caption_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/gauge_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/graph.go (W3 keeps: false)
  not-exact appkit/ui/viz/graph_example_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/graph_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/heatmap.go (W3 keeps: false)
  not-exact appkit/ui/viz/heatmap_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/heatmap_truth_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/meter.go (W3 keeps: false)
  not-exact appkit/ui/viz/rangebar.go (W3 keeps: false)
  not-exact appkit/ui/viz/rangebar_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/rating.go (W3 keeps: false)
  not-exact appkit/ui/viz/rating_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/sparkline.go (W3 keeps: false)
  not-exact appkit/ui/viz/stackbar.go (W3 keeps: false)
  not-exact appkit/ui/viz/steps.go (W3 keeps: false)
  not-exact appkit/ui/viz/steps_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/svg.go (W3 keeps: false)
  not-exact appkit/ui/viz/tier_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/timeline.go (W3 keeps: false)
  not-exact appkit/ui/viz/timeline_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/tornado.go (W3 keeps: false)
  not-exact appkit/ui/viz/tornado_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/viz.go (W3 keeps: false)
  not-exact appkit/ui/viz/viz_test.go (W3 keeps: false)
  not-exact appkit/ui/viz/waterfall.go (W3 keeps: false)
  not-exact appkit/ui/viz/waterfall_test.go (W3 keeps: false)
  not-exact appkit/ui/vizframe/vizframe.go (W3 keeps: false)
  not-exact appkit/ui/vizframe/vizframe_test.go (W3 keeps: false)
C3 kept-without-c=0
C4 verdict=pass declared-lines=152 declared-unproven=75 (Go 61) W3-proves=7 stay=68 redundant-before=77
  stay remaining-reasons=c only 62 (Go 61)
    appkit/ui/appearance/appearance_test.go
    appkit/ui/callout/callout_test.go
    appkit/ui/callout/disclosure_test.go
    appkit/ui/callout/label_contrast_test.go
    appkit/ui/card/card_test.go
    appkit/ui/chrome/chrome_test.go
    appkit/ui/chrome/disclosure_test.go
    appkit/ui/chrome/heading_test.go
    appkit/ui/chrome/tabs_skeleton_test.go
    appkit/ui/code/excerpt_test.go
    appkit/ui/dashboard/account_test.go
    appkit/ui/dashboard/dashboard_test.go
    appkit/ui/dashboard/nav_test.go
    appkit/ui/dashboard/page_heading_test.go
    appkit/ui/dashboard/shell_test.go
    appkit/ui/docs/fragments_browser_test.go
    appkit/ui/docs/fragments_test.go
    appkit/ui/docs/prose.css
    appkit/ui/docs/toc_test.go
    appkit/ui/form/button_test.go
    appkit/ui/form/form_test.go
    appkit/ui/form/radio_feedback_test.go
    appkit/ui/form/select_state_test.go
    appkit/ui/form/settings_browser_test.go
    appkit/ui/form/settings_test.go
    appkit/ui/form/settings_wrap_test.go
    appkit/ui/hitl/diff_test.go
    appkit/ui/hitl/hitl_test.go
    appkit/ui/hitl/linediff_test.go
    appkit/ui/hitl/toolcall_test.go
    appkit/ui/hitl/unified_test.go
    appkit/ui/kanban/kanban_test.go
    appkit/ui/live/live_test.go
    appkit/ui/overlay/overlay_test.go
    appkit/ui/palette/example_test.go
    appkit/ui/palette/palette_test.go
    appkit/ui/stat/stat_test.go
    appkit/ui/table/columns_test.go
    appkit/ui/table/containment_test.go
    appkit/ui/table/link_test.go
    appkit/ui/table/table_test.go
    appkit/ui/topology/topology_test.go
    appkit/ui/viz/bars_test.go
    appkit/ui/viz/bars_value_test.go
    appkit/ui/viz/costreward_test.go
    appkit/ui/viz/filter_test.go
    appkit/ui/viz/fluid_test.go
    appkit/ui/viz/gauge_caption_test.go
    appkit/ui/viz/gauge_test.go
    appkit/ui/viz/graph_example_test.go
    appkit/ui/viz/graph_test.go
    appkit/ui/viz/heatmap_test.go
    appkit/ui/viz/heatmap_truth_test.go
    appkit/ui/viz/rangebar_test.go
    appkit/ui/viz/rating_test.go
    appkit/ui/viz/steps_test.go
    appkit/ui/viz/tier_test.go
    appkit/ui/viz/timeline_test.go
    appkit/ui/viz/tornado_test.go
    appkit/ui/viz/viz_test.go
    appkit/ui/viz/waterfall_test.go
    appkit/ui/vizframe/vizframe_test.go
  stay remaining-reasons=d 6 (Go 0)
C5 whole-mirror kept=10 removed-by-the-reduction-and-kept=1
  appkit/ui/table/table.templ named at internal/kitrewrite/kitrewrite_test.go:52 internal/kitrewrite/kitrewrite_test.go:170 internal/kitrewrite/kitrewrite_test.go:243
C7 files-read=12117 bytes-read=118007439 seconds=0.44

## C6 agentic-kit (no exclusion)

kept=52 named-by-a-keep-list=52 kept-only-by-the-keep-lists=34 of-those-not-kept-with-the-exclusions=34 (with the exclusions kept=17) seconds=0.91

## C6 app-kit (no exclusion)

kept=79 named-by-a-keep-list=79 kept-only-by-the-keep-lists=70 of-those-not-kept-with-the-exclusions=70 (with the exclusions kept=9) seconds=1.03

```

## 6. Round 3: the review fixes

An independent review of pull request 442 confirmed W2's byte sets and boundary, the exclusions, the B2 pin, byte
identity without `-written`, the schema copies, the records and the first line, and found four false statements.
Round 3 fixes exactly those and two more items, each with a failing test first.

| Item | Fix | Test |
|---|---|---|
| 1 | a written name resolves by exact directory entries: each segment under the provider must be an entry of its parent spelled exactly, its type taken from the entry; a name with no exact entry is `written_missing`; the Go test runs on the listed name | `TestNeedsWrittenExactEntryNames`: os, case-folding and no-Lstat views; `lib/docs/ONE.md` and `lib/b/b.GO` missing, `lib/ln/one.md` a link, nothing kept but the exact name |
| 2 | the written walk runs last: the check's walk, the widened units, then the written walk, with and without `-check`; the check classes what its walk listed afterwards; a file a written path keeps is not also kept without proof | `TestNeedsWrittenRunsAfterWiden` (a view that cancels the run on the written walk's first file outside the provider: stoppers, `complete` and `kept_without_proof` equal with and without `-written`), `TestNeedsWrittenKeptIsNotWidened` |
| 3 | a `..` segment is tested on the run as written, before trailing dots and slashes are removed; such a run is listed in `written_patterns` as written, why `a .. segment` | `TestNeedsWrittenTrailingDotDot`; the row `lib/docs/one.md...//..` of `TestNeedsWrittenBoundary` now reads not kept, on purpose |
| 4 | at the deadline the one entry says the walk stopped there and that this file and every later file in walk order are unread; `written_read.scope` ends `; the walk was cut at the deadline`; both strings in the schema text | `TestNeedsWrittenDeadlineSaysCut`: verdict equal to the run without `-written`, `limits.reached` empty |
| 5 | `kit-needs-check.sh`'s guard compares `proven - proven_written` with the count of paths kept only for a or b | `kit-needs-check_test.sh`: every proven path given reason a plus one unproven a-only Go path reads proves too little, and still does with a stray file a written path proves |
| 6 | each occurrence is classed as its file is read; only what the report holds outlives the file | `TestNeedsWrittenClassesPerFile`; both mirrors' `kit-needs-check` reports byte-identical before and after (sha256 equal, 245,123 and 194,506 bytes, built from the parent commit and this one on one copy of the tracked tree with the same kit-closure reasons) |

On both mirrors after round 3: `written_go` 20 and 11, `written_directories` 7 and 3, `written_patterns` 3 and 0,
`written_missing` 25 and 10, `written_links` 0 and 0, `written_unread` 64 and 70, `proven_written` 17 and 7 (agentic-kit
and app-kit), the same as round 2; B2 reads 17 and 7. `Taskfile.yml` did not change.
