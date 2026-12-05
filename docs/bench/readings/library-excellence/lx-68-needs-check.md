LX-68 count: GO
LX-68 build: B1 PASS both reduced mirrors read pass: app-kit 317 files, 242 proven, 75 declared (61 Go), 77 redundant declarations, agentic-kit 244 files and 1 symbolic link (explained), 154 proven, 90 declared (38 Go), 49 redundant; on each 0 unexplained (measured), 0 absent (measured), 0 failed declarations (by construction), the reading complete (measured), every file kept only for a or b proven (165 of 165, 105 of 105, measured), the (b) files through -entry (163 of 163, 1 of 1), 0 declared files the view does not prove carry a or b (measured), the view proves 165 and 105 files with no declaration behind them; B2 PASS both whole mirrors read fail and unexplained equals W minus closure(W) minus the kept symbolic links in both directions (agentic-kit 2,209, app-kit 1,437; 0 differences, measured); B3 PASS 22 mutations flip pass (12 app-kit, 10 agentic-kit), the stated non-flip holds on both, 7 s; B4 PASS 0 false completes (measured) on 80 entry seeds, 49 complete (minimum 30), seeds 1 to 300 unchanged (122 complete, same causes), B10 runs ungated (28.9 s under -race with round 2's seeds); round 2 nested seeds 381 to 400: 0 false completes and 0 nested-module files kept (measured; 5 and 9 before the fix), closing a gap LX-67 shipped with; B5 PASS 10 of 10 LX-67 readings byte-identical (0 differences, measured), goldens unchanged; B6 PASS sorted, a second run byte-identical on both mirrors, limits reported. Time: the script 18.0 to 19.0 s plus its test 6.5 to 6.9 s, against the two --check runs 27.0 to 27.1 s.
agentic-kit: C1 complete (152 kept, 30 needed directories, 0 stoppers); C2 104 of 104 a-only paths kept, 0 unproven; C3 1 a-or-b path with a b, 0 kept by the proxy, 1 in the entry directory itself (a root of the proxy), 0 unproven, no stopper other than `outside-complete-set`; C4 105 only a or b, 139 carrying c, d, e or include, 1 symbolic link, 0 none; C5 0. app-kit: C1 complete (77 kept, 22 needed directories, 0 stoppers); C2 2 of 2 kept, 0 unproven; C3 163 a-or-b paths with a b, 145 kept by the proxy, 18 in the entry directory itself, 0 unproven, no stopper other than `outside-complete-set`; C4 165 only a or b, 152 carrying c, d, e or include, 0 symbolic links, 0 none; C5 0. C6 agentic-kit W 2,454, closure(W) 244, W minus closure(W) 2,210, of those the view keeps 0; app-kit W 1,806, closure(W) 369, W minus closure(W) 1,437, the view keeps 0. C7 27.6 s (69 s wall with the race build). C8 step 1 27.4 s against the two `--check` runs 29.2 s warm (63.5 s cold).

# LX-68 `needs -check`: the count before build

Row LX-68 of [the library excellence plan](../../../plans/library-excellence.md), issue 433, design rules N1 to N8
of [minimal vendoring](../../../design/minimal-vendoring.md). Phase 1 is this count, on main as it is (base
`1783fce`, the `needs` view of LX-67), with a test-only harness and no product code. It was committed and pushed
before any product code existed on the branch.

## 1. Instrument

- Harness: `pkg/lang/deps/needs_lx68_count_test.go`, `TestLX68Count`, opt-in (`FATHOM_LX68_COUNT` names a JSON
  spec of scratch trees and reasons files). It reads each tree with `deps.Needs` through `os.OpenRoot`, as
  `fathom-lang needs` does, twice: once with the mirror as provider and no consumer flag (C1, C2), once as the
  proxy of C3 (`-consumer third_party/K/<cmd> -no-tests`). It lists the mirror with its own walk, which skips no
  directory and follows no symbolic link (C4).
- Trees, all in a scratch directory outside the repository: (1) a copy of the tracked tree of main (the reduced
  mirrors); (2) the same with `third_party/agentic-kit` replaced by the whole mirror of `be5ef2a88^`; (3) the same
  with `third_party/app-kit` replaced by the whole mirror of `f3c029f0e^`. Both parents carry the same
  `.vendor-commit` as main. Both commits were fetched from this repository's public history; no kit repository
  was fetched.
- Tree (3) needs ten `require` lines of `f3c029f0e^`'s module file (and its `go.sum` lines) added to main's,
  because the whole app-kit holds packages (`appkit/cli/tui`, `cmd/appkit-mcp`) whose modules main's module file
  no longer requires; without them `kit-closure.sh`'s `go list ./...` fails before it lists anything. The view
  reads a `require` line only to name an outside module, so this changes no reading of the mirror.
- Reasons: `bash scripts/kit-closure.sh --kit K --reasons` in each scratch tree (unchanged script).

## 2. The count

### agentic-kit (reduced, main)

Mirror: 245 entries, 244 regular files and 1 symbolic link (`.agents/skills`); 244 reason paths.

- C1 complete. 152 files kept, 30 needed directories, 0 stoppers.
- C2 104 paths carry only reason a: 104 kept, 0 unproven.
- C3 1 path carries only a or b with a b: `cmd/release-notes/main.go`. The proxy keeps none, because the proxy
  makes the command directory the consumer: the file is a root of the proxy, read and followed, and under
  `-entry` it is a kept unit member (E1). 0 unproven. The proxy's only stopper is `outside-complete-set` (the
  `-consumer` flag), set aside as the note says.
- C4 105 only a or b, 139 carrying c, d, e or include, 1 symbolic link, 0 none.
- C5 0 view-kept files without an a or b reason.

### app-kit (reduced, main)

Mirror: 317 regular files, no symbolic link; 317 reason paths.

- C1 complete. 77 files kept, 22 needed directories, 0 stoppers.
- C2 2 paths carry only reason a: 2 kept, 0 unproven.
- C3 163 paths carry only a or b with a b: 145 kept by the proxy, 18 are the `cmd/appkit` Go files themselves
  (roots of the proxy, kept unit members under `-entry`), 0 unproven. The proxy's only stopper is
  `outside-complete-set`.
- C4 165 only a or b, 152 carrying c, d, e or include, 0 symbolic links, 0 none.
- C5 0.

### C6: the whole mirrors

| Kit | W | closure(W) | W minus closure(W) | of those the view keeps | closure(W) against main's keep list |
|---|---:|---:|---:|---:|---|
| agentic-kit (`be5ef2a88^`) | 2,454 (1 symbolic link) | 244 | 2,210 | 0 | equal |
| app-kit (`f3c029f0e^`) | 1,806 | 369 | 1,437 | 0 | 52 only in closure(W), 0 only in the keep list |

On both whole trees the view reads complete with the mirror as provider (same kept counts as on the reduced
trees: 152 and 77), and the proxy has no stopper but `outside-complete-set`: the whole app-kit's two nested
modules (`spikes/wails-gallery`, `data/design-assets`) and the whole agentic-kit's (`kits/docextract/pdf`,
`kits/docextract/xlsx` and six under `testdata/`) are not reached, and no native file is in a needed directory.
The symbolic link is in W minus closure(W) on the whole agentic-kit, as on the reduced one (the keep list holds
regular files only).

Finding about `kit-closure.sh`, not about the view: on the whole app-kit its closure holds 52 paths main's keep
list lacks, 50 of them `testdata/` files of a kept `_test.go` and 2 files a kept test names by a string literal
(`appearance/appearance_test.mjs` and `live/live_test.mjs`). The kept `_test.go` files are kept by reason c (the CSS globs of
`scripts/ui-css.sh` and `cmd/fathom/ui/input.css`); the reduced mirror has no `testdata/` there, so the closure
of the reduced tree does not keep them, and `--check` passes. The closure is not idempotent: closure(W) differs
from closure(closure(W)). Recorded, not changed (the ruling forbids touching the script and the keep lists).

### C7 and C8: times

- C7: `TestNeedsB10GeneratedDifferential` once, `FATHOM_LX67_B10=1 bash scripts/temp-path-canary.sh go test -race
  -count=1 -run '^TestNeedsB10GeneratedDifferential$' ./pkg/lang/deps`: the test 27.63 s, 69 s wall with the race
  build. Under 180 s: B10 loses its environment gate in phase 2 (B4).
- C8 (step 1 of the script, `--reasons` for both kits, against the two `--check` runs), on this cloud VM:

| Run | app-kit | agentic-kit | together |
|---|---:|---:|---:|
| `--reasons`, first | 15.0 s | 12.8 s | 27.8 s |
| `--check`, first (cold build) | 49.0 s | 14.5 s | 63.5 s |
| `--reasons`, second | 14.1 s | 13.3 s | 27.4 s |
| `--check`, second (warm) | 16.0 s | 13.3 s | 29.2 s |

  Step 1 is within the ceiling on both runs. `--reasons` repeats the five-platform listing; the two kits'
  listings are independent, so the script may run them side by side. The rest of the script (a scratch copy of
  the tracked tree 2.0 s, the view 1.2 s per kit, a build of `fathom-lang` 2.8 s cold) is measured whole in
  phase 2.

## 3. The gate

GO needs, on both kits: C1 complete (yes, yes), C2 zero unproven (0, 0), C3 zero unproven with no stopper other
than `outside-complete-set` (0 and none, 0 and none), and C4's last class empty (0, 0). GO: phase 2 follows in the
same pull request.

## 4. Phase 2: the build

Built: E1 to E6 in `pkg/lang/deps` (`needs_check.go`; `NeedsOptions.Entries`, `.Declared`, `.Check`;
`NeedsReport.Check`), the flags `-entry`, `-declared` and `-check` of `fathom-lang needs`, both schema copies and
their golden, the usage text, recipe `needs-check` of cookbook recipe 26 (its raw output validates against the
printed schema), `scripts/kit-needs-check.sh` and `scripts/kit-needs-check_test.sh` in `task scripts-check`, the
entry seeds of B10, the ADR-120 addendum, step 4 of the design note, a change note and the plan row's contract
(`checkProvider`, `pkg/lang/deps`). `needs` already had its recipe (26) and its `schemaVerb` row on main; no
capability row was added.

### B1: the reduced mirrors on main

`bash scripts/kit-needs-check.sh` on a scratch copy of the tracked tree:

| Kit | files | symbolic links | proven | declared (Go) | redundant | unexplained | absent | failed |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| app-kit | 317 | 0 | 242 | 75 (61) | 77 | 0 | 0 | 0 |
| agentic-kit | 244 | 1 | 154 | 90 (38) | 49 | 0 | 0 | 0 |

By construction here: every file is in the keep list, and zero failed declarations (the lines are generated from
existing files). Measured: the reading is complete (0 stoppers, no limit reached, 9,068 files walked), zero absent,
and every file kept only for a or b is proven: 165 of 165 on app-kit and 105 of 105 on agentic-kit, the (b) files
through `-entry` (163 of 163 and 1 of 1, each chain starting with a step of kind `entry`). The one symbolic link,
`.agents/skills` to `../.claude/skills`, is explained: its target holds a declared file.

Round 2 (item 5). The grouping rule declares a path with any reason among c, d, e or include, even when it also
carries a or b, so such a file could sit in the closure by the toolchain's word while the view never proves it. The
count, from `kit-closure.sh --kit K --reasons` against the report's `declared` list: 0 declared files the view does
not prove carry reason a or b, on app-kit and on agentic-kit (measured). Every file with an a or b reason that the
view does not prove is therefore none; the 77 and 49 declared files that carry one are redundant declarations,
proven as well.

The view proves 165 files on app-kit and 105 on agentic-kit with no declaration behind them (proven minus
redundant: 242 minus 77, 154 minus 49). On app-kit 2 of them are kept for reason a alone and 163 for reason b
alone, through `-entry`; on agentic-kit 104 for a alone and 1 for b alone. Those are the files this second reading
proves on its own. Since round 2 the script fails unless that set is at least one path and the check's `proven`
count is at least its size, so a reasons file with no a or b line (the test's old baseline) no longer passes.

### B2: the whole mirrors

The check on the C6 trees, declared lines from closure(W)'s reasons c, d, e and include:

| Kit | verdict | W | closure(W) | kept symbolic links | W minus closure(W) minus kept links | unexplained | differences |
|---|---|---:|---:|---:|---:|---:|---:|
| agentic-kit | fail | 2,454 | 244 | 1 | 2,209 | 2,209 | 0 |
| app-kit | fail | 1,806 | 369 | 0 | 1,437 | 1,437 | 0 |

Both directions are equal. The whole app-kit reads `fail`, not `unproven`: its two nested modules and two native
files are not reached, so no stopper fires (C6).

### B3: mutations

`bash scripts/kit-needs-check_test.sh`, seed 68 (directories picked from sorted lists by `cksum` of the seed and the
choice). Its scratch tree is the tracked module files and the two mirrors, so the consumer is each mirror's own
command through `-entry`, and every keep-list path is declared (a proven one is a redundant declaration); the reading
of fathom's own packages is the script's, in B1. Each mutation is applied alone, read, and undone, and the tree reads
pass again at the end. On app-kit: two needed directories deleted (absent, each named), two stray non-Go files in
kept directories, one stray `_test.go` in a needed directory, one stray file in a new directory, one under `.claude/`,
one stray Go file in a kept directory that is not needed (unexplained), the entry deleted (absent, kind `entry`), a
declared line for a missing path (failed declaration), a `replace` line and a `go.work` file (unproven, nothing called
unexplained): 12 flips. On agentic-kit the same but the two deletions: its command reaches no other mirror package on
this tree, so a needed directory an import chain reaches exists only on app-kit: 10 flips. 22 in all, at least 20.
The stated non-flip holds on both: a stray non-test Go file in a needed directory is proven by the unit rule (R1).
Time: 6.5 to 6.9 s. The first version read the whole tracked tree (24 flips, 43 to 53 s) and broke the time ceiling
with the script; the narrower tree keeps every mutation of a mirror.

### B4: entry seeds

`TestNeedsB10GeneratedDifferential` gains seeds 301 to 380, in the narrowed family: the narrowed tree of the seed
plus a `main` package `lib/run` that nothing imports, importing one to three of the tree's packages under the same
header kinds (a test file, `linux`, `customtag`, `ignore`), with an embed and a `default.pgo` three times in ten,
read with `-entry lib/run`; the truth adds `go list -e -deps` of `./lib/run` on the three configurations. Seeds 1 to
300 are generated by the same function and draws (122 complete; U2 73, U3 37, U4 36, U7 31, outside-complete-set 110,
as in the LX-67 reading). Entry seeds: 49 complete, 0 false completes (measured), 31 not complete (U3 14, U4 12,
U7 8). C7 read 27.6 s, at most 180, so B10 lost its environment gate: it runs whenever a Go toolchain is on the
path, skipped only under `-short`. With the entry seeds it took 34.9 s under `-race` with the gate's symlinked
TMPDIR and GOTMPDIR.

### Round 2: nested modules the walk skips

This closes a gap LX-67 shipped with. The view's walk skips `_`, `.` and `testdata` directories before it looks for
a `go.mod`, so a nested module under one of them was unknown, and an import reaching into it (or an `-entry` naming
it) was followed and kept as if the main module held it, reading complete; the toolchain builds no such directory as
part of the main module. One helper, `nestedModule`, now answers "is this directory inside a nested module" by
looking for a `go.mod` in the directory and each parent up to the root (excluded), and `edge`, `goTarget` and the
entry seeding ask it, so the reading stops with U3 naming the nested module. Unit tests hold it for `lib/_gen`,
`lib/testdata/gen` and `lib/.gen`, by import and by entry (`needs_lx68r2_test.go`).

B10 gains seeds 381 to 400, in the narrowed family: a nested module under `lib/_gen` or `lib/testdata/gen` (crossed
with how it is reached), reached by an import from `cmd/app` or from `lib/a` (which `cmd/app` imports) on odd seeds
and by an `-entry` on even seeds. Before the fix 5 entry seeds read complete and 9 kept a file of the nested
module with a proven reason (all entry seeds; the import seeds read not complete before the fix, on U2 stoppers,
and the unit test holds the import case); after it, 0 false completes and 0 such files (measured): 19 read U3, one
stops first at the walk limit, and 3 carry U7. Seeds 1 to 380 are generated by the same functions and draws: 122 and 49 complete with
the same causes. The whole test took 28.9 s under `-race` with the symlinked TMPDIR and GOTMPDIR (60 s wall with
the race build).

The fix changes no output on this tree or on the C6 whole mirrors: `needs` without the flags on both mirrors, and
`needs -check -entry` on both whole mirrors, are byte-identical between the binary before round 2 and after it, so
B1, B2 and B5's subjects on this tree stand.

Two more round 2 fixes in the check. A declaration `Stat` accepts under a spelling the check's walk lists no
regular file under (another case on a case-insensitive file system) is a failed declaration, not dropped from
every list; a case-folding view stands in for such a file system in the test. And every `Stat` error but
not-exist on a declared path reads "a symbolic link, an irregular file, or a path the reader cannot read", which is
true of each case reaching it (a FIFO, a link, a directory of mode 000); the unreachable "not a regular file"
branch is gone.

### B5: byte-identical without the flags

The product binary of main and this branch's, on the LX-67 subjects at their pins (fetched into scratch) and this
tree, without `-check`, `-entry` and `-declared`: fathom with provider `third_party/agentic-kit` and with
`third_party/app-kit`, tailscale (`util`; and `.` for `cmd/tailscaled`; and `util` widened), rclone (`backend`; and
`.` for `.`), cli (`pkg`; and `.` for `cmd/gh`), prometheus (`.` for `cmd/prometheus`). 10 of 10 outputs and exit
codes byte-identical. The `needs` goldens (`needs.json`, the cookbook recipes) are unchanged.

### B6: determinism and limits

The lists are sorted (paths, then file and line), two runs of the script give the same bytes on both mirrors
(231,680 and 164,269), and `TestNeedsCheckDeterministic` holds it on a generated tree. The check's own walk is bound
by `-max-files` and the deadline; reaching either is a U7 stopper and the verdict reads `unproven`
(`TestNeedsCheckWalkLimit`). The report states its limits as LX-67's does, and the check's counts state how many
files and symbolic links its walk listed.

### Time

| Run | first | second |
|---|---:|---:|
| `kit-closure.sh --check` app-kit + agentic-kit | 14.7 + 12.4 = 27.1 s | 14.5 + 12.5 = 27.0 s |
| `kit-needs-check.sh` (both kits) | 18.0 s | 19.0 s |
| `kit-needs-check_test.sh` | 6.5 s | 6.9 s |

The script runs the two `--reasons` listings side by side while it builds the view and copies the tree; together
with its test it adds 24.5 to 25.9 s, inside the ceiling of the two `--check` runs. `kit-closure.sh` is unchanged.

## 5. What stays independent

The view's proof, without a toolchain, of every file kept only for reason a or b, and absent under the any-tag
rule. Files with reasons c, d, e or include are trusted from `kit-closure.sh`. For them the check says only that
they exist. Nothing is committed beside the keep list, and `kit-closure.sh` is not changed.

## 6. What the check cannot see

- R1 A file removed from a directory that still exists. The view's unit is the directory as found. Here
  `kit-closure.sh --check` catches it (the tree lacks a manifest file). `scripts/vendor-check.sh` compares content
  with the source only where the source checkout is present, which it is not in CI.
- R2 A declared file is not read. If it needs another file, nothing shows it.
- R3 Everything LX-67 states: complete covers the tree, a module outside the tree importing back is not read, a
  workspace file above the root is not seen.
- R4 A reference that is not a Go import is declared, not proven, until LX-69.

## 7. Decisions applied

- Each "Decision for the architect" ruled as its first recommendation; the issue's rulings bind (no change to
  `kit-closure.sh`, the vendor scripts, the keep lists or either mirror; `Taskfile.yml` gains only the two lines).
- E1: an `-entry` outside the provider, or an existing path that is not a directory (a file, or a path through a
  symbolic link), is a usage error (exit 2); a missing entry is not, since E3 names it absent.
- E2: lines are exact paths relative to the root, under the provider; an empty line is skipped. `-declared` without
  `-check` is a usage error. The file is read under the reader's 2 MiB bound.
- E4: a symbolic link's target is resolved one hop; a target that is itself a link, absolute, or outside the
  provider is unexplained. An irregular file is unexplained. On `unproven` the unexplained list is empty.
- `entry` joins the closed sets of step kinds and reach kinds (and the kind set the schema states as their union);
  it is never a reason.
- The CLI states a failed or unproven check as "the verdict is ...", not as an unread file.

## 8. Holdout

Not owed: the check adds no new definite statement about a tree it has not read. B4's generated seeds are its
independent evidence.

## 9. Wanted, not done

- Globs in the declared file, widening the complete set (LX-67c), the standard library inventory for every port
  (LX-67d), references that are not Go imports (LX-69) and the exposure report (LX-70): registered, not built.
- The `kit-closure.sh` finding of C6 (closure(W) is not closure(closure(W)) on app-kit: 52 `testdata/` and
  literal-named files of tests kept by reason c) is recorded, not changed.
- Outside this lane: `fathom-lang needs` without `-check` states a not-complete reading on stderr as "one or more
  files could not be read", which is not its reason.
