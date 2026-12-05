LX-68 count: GO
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
