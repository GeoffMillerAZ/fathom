# LX-61 JavaScript package absence

## Development replay, 2027-01-01

**The pinned Node check passed.** The reader reported 210 external sites. Node graded all
210 and selected zero tracked files, above the minimum of 200 graded sites. The separate
workspace control caught the deliberately false external claim for `@invented/locality`.
The reader itself returned `unresolved-alias` there. The class of `external-unpinned`
remains `may` under ADR-119 LU-D3 until every emitter proves absence.

The reader at `242f91d91` ran on the same frozen development selections as the original
reading below. LP2-243 (`b37d9c6c6`) changed how the inventory handles links and paths
that the repository view cannot carry. The earlier zero-site result no longer describes
the reader. The current census contains 10,451 bare sites. The site population changed,
so the complete-file counts below describe the current tree without attributing the
whole difference to package resolution.

| Project | Files | Complete files | Bare sites | External pinned | External unpinned | Node graded | Tracked targets |
|---|---:|---:|---:|---:|---:|---:|---:|
| eslint | 389 | 304 | 1,206 | 0 | 157 | 157 | 0 |
| openlayers | 373 | 146 | 5,489 | 22 | 31 | 53 | 0 |
| webpack | 746 | 128 | 3,756 | 0 | 0 | 0 | 0 |
| Total | 1,508 | 578 | 10,451 | 22 | 188 | 210 | 0 |

### Closure comparison

The [LX-40 section 10.4](lx-40-graph-views.md#104-stop-codes-on-the-import-and-embed-population)
count of 21 closures with `external-unpinned` as the only file stop code is now
**308**. All 308 agree exactly with the native tree file set. None is currently
reported tree-complete. This estimates the effect of that single stop code on this
development population. The graph reported 181 of 1,508 closures (12.0%) tree-complete.
All 181 agreed with the native file sets. The separate LX-40d tally found no
inconsistent stopper classes. This JavaScript result does not cover the general
external-edge path or the page, CUE and Dockerfile readers.

The comparison followed `import,embed` with no trust. TypeScript 6.0.3 under Node
v26.12.0 supplied native truth for all 1,508 files, with zero gaps. “Stopped” counts
closures with at least one file stopper carrying `external-unpinned`. “Alone” counts
those with no other file stop code. Equality requires zero library-only and zero
native-only tree items. Each match column refers to the preceding population.

| Project | Selected | Complete | Tree-complete | Tree matches | Stopped | Alone | Alone matches |
|---|---:|---:|---:|---:|---:|---:|---:|
| eslint | 389 | 47 | 47 | 47 | 340 | 308 | 308 |
| openlayers | 373 | 84 | 84 | 84 | 5 | 0 | 0 |
| webpack | 746 | 50 | 50 | 50 | 0 | 0 | 0 |
| Total | 1,508 | 181 | 181 | 181 | 345 | 308 | 308 |

### Replay

Use the three pinned JavaScript checkouts below and the Node and TypeScript identities
in `calibration/oracles/deps-tsjs/pins.json`. Set `FATHOM_DEP_TSJS_ABSENCE` to the parent
of the clean checkouts and `FATHOM_DEP_TSJS_NODE` to the pinned executable. Set
`LX40_TS_COMPILER` to the pinned `typescript.js`. In a separate work directory
`$WORK`, prepare `truth/` and the [LX-40 manifest](lx-40-graph-views.md) with
one entry per project, `lang` set to `js`, the absolute checkout as `root`,
and the absolute path to `$WORK/truth/NAME.json` as `truth`.

```sh
export PATH="$(dirname "$FATHOM_DEP_TSJS_NODE"):$PATH"
export FATHOM_DEP_TSJS_ABSENCE_OUT="$WORK/census.json"
go test -race -count=1 -v -timeout 25m ./pkg/lang/deps \
  -run '^(TestTSJSAbsenceCensus|TestJSRepositoryPackageIdentity|TestJSRepositoryInventoryRefusal)$'
oracle=calibration/oracles/lx-closure
for name in eslint openlayers webpack; do
  python3.13 -I -B -S "$oracle/lx40_closure_native.py" ts "$name" \
    "$FATHOM_DEP_TSJS_ABSENCE/$name" "$WORK/truth/$name.json"
done
FATHOM_LX40_NATIVE="$WORK" FATHOM_LX40_DEPS_KINDS=import,embed \
  go test -race -count=1 -v -timeout 30m ./cmd/fathom-lang -run '^TestClosureNativeAgreement$'
python3.13 -I -B -S "$oracle/lx61_closures.py" "$WORK"
python3.13 -I -B -S "$oracle/lx40d_tree.py" "m5=$WORK"
```

## Original reading

Complete-file share falls from 448 to 445 of 1,508 files (29.7% to 29.5%): openlayers loses 3 complete files, eslint and webpack are unchanged. The after-fix native bar reads INCONCLUSIVE with 0 graded sites, because no JavaScript site on the pinned subjects reads external any more.

LX-61 verdict: FIXED

A JavaScript bare specifier read `external` (an `npm:` edge, plus `external-unpinned` without a
pin) without the repository-wide package-absence proof the TypeScript path runs. An import of a
same-tree workspace member by its package name therefore read as an external package. The
JavaScript path in `pkg/lang/deps/tsjs_package.go` now runs the same `provePackageAbsent` proof.
When it does not hold, the read gives what the TypeScript path gives today: a resolved tree file
where that path resolves one exactly, otherwise its existing unknown code. No unknown code, kind
or closed-set member was added.

## Reproduction

`TestJSRepositoryPackageIdentity/workspace_member_by_name` in `pkg/lang/deps/tsjs_locality_test.go`:
a root `package.json` with `workspaces`, a member `packages/member/package.json` named
`@invented/locality`, and `main.js` requiring that name. Before the fix the reader returned
`npm:@invented/locality` with `external-unpinned`; after it returns `unresolved-alias` and an
incomplete file, the same as the TypeScript path for the same tree. The native control in
`TestTSJSAbsenceCensus/control` links the member as a workspace installation would, and pinned
Node selects the tracked `packages/member/index.js` for that specifier.

## Census

Subjects: the three pinned JavaScript subjects of `calibration/oracles/deps-tsjs/pins.json`
(eslint `a438ec39512c3381f4785a1f3058982ce9845970`, openlayers
`88fc44564552176b761dbb9531f9977386d041c0`, webpack `5a106753839fd7e1b86138c3a5f6b348341147a7`),
each at its frozen selection, read by the shipped reader. A site is one bare specifier at one
line of one file (not relative, absolute, `#` or scheme-qualified). The census has 11,197 sites
before and after; only the external sites changed.

| Subject | Files | External sites before (pinned / unpinned) | Proven absent after | Resolve into the tree after | Unknown after, by reason |
|---|---:|---:|---:|---:|---|
| eslint | 389 | 157 (0 / 157) | 0 | 0 | 157 `unsupported-construct` |
| openlayers | 373 | 53 (22 / 31) | 0 | 0 | 53 `unsupported-construct` |
| webpack | 746 | 0 | 0 | 0 | — |
| Total | 1,508 | 210 (22 / 188) | 0 | 0 | 210 `unsupported-construct` |

The reason is the proof's own inventory refusal. It never follows or skips an uninspectable
region of the tree. eslint tracks a `tests/fixtures/{curly-path}` directory, whose name the
repository view cannot carry as a path. openlayers tracks two symbolic links
(`config/jsdoc/api/template/static/theme`, `site/src/theme/ol.css`). In both trees no bare
specifier can be proved absent, so every former external site is now an unknown. Path admission
belongs to LX-63; this lane adds no proof and does not widen the inventory.

| Subject | Complete files before | Complete files after |
|---|---:|---:|
| eslint | 302 | 302 |
| openlayers | 146 | 143 |
| webpack | 0 | 0 |
| Total | 448 of 1,508 (29.7%) | 445 of 1,508 (29.5%) |

The 3 openlayers files had only pinned external sites. The other 207 former external sites sat in
files that were already incomplete.

## Native check

Pinned Node `v26.12.0` resolves each site the reader calls external, from the importing file,
through `require.resolve` and `import.meta.resolve`. Before resolving, every tracked
`package.json` identity is linked into a root `node_modules`, the way a workspace installation
would link it (an identity tracked more than once has no single target and is not linked: webpack's
`mypackage`, 3 times). A site is graded when Node gives a definite answer. A violation is a
graded site whose answer is a tracked file of the checkout. The links are removed and the frozen
selection is checked clean again afterwards.

| Reader | External sites | Graded | Select a tracked tree file | Bar (minimum 200) |
|---|---:|---:|---:|---|
| Before (main) | 210 | 210 | 0 | PASSED |
| After (this lane) | 0 | 0 | 0 | INCONCLUSIVE |

On these subjects the previous reader's external statements were true, and the fix trades 210
true external statements for unknowns because the proof cannot hold on these trees. The defect is
real on workspace trees the proof can inspect, as the reproduction and the native control show.

## Notes for later rows

- Under a `jsconfig.json` with `moduleResolution: bundler`, a bare builtin name such as `fs` skips
  the builtin branch and takes the package path. On a tree the proof refuses it now reads unknown,
  as TypeScript already does (`TestJSRepositoryInventoryRefusal/bundler_builtin_name`).
- The proof adds a `config-ref` edge for each inventoried `package.json` to every JavaScript file
  that reaches it, as it does for TypeScript.
- `ReadFile` builds a fresh inventory per call, so a caller reading JavaScript files one at a time
  walks the tree once per file that reaches the proof. `ReadFiles` shares one inventory per batch.
  That cost is unmeasured here and is a candidate for a later row.

## Commands

    FATHOM_DEP_TSJS_ABSENCE=<scratch>/subjects \
    FATHOM_DEP_TSJS_NODE=<scratch>/node-v26.12.0-linux-x64/bin/node \
    FATHOM_DEP_TSJS_ABSENCE_OUT=<scratch>/after.json \
    FATHOM_DEP_TSJS_ABSENCE_BEFORE=<scratch>/before.json \
      go test ./pkg/lang/deps -run TestTSJSAbsenceCensus -v -count=1

`before.json` comes from the same command with main's `pkg/lang/deps/tsjs_package.go` in place.
Subjects are cloned at their pins into a scratch directory outside the repository tree.
