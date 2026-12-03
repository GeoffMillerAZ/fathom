# DS-5: the agentic-kit mirror's closure, counted before any prune (2026-12-03)

**Verdict (plain language).** Under half: this repository's closure of the
agentic-kit mirror keeps 215 of the mirror's 2,454 tracked files (210 from
the four sources and the read-by-path tests, 5 more from the one seeded
include line), so the prune goes ahead (issue #413, rule 1). Nothing was
deleted when this was counted.

**Final counts at the delivered head.** 2,454 tracked before; the closure
keeps 244 files and the one symlink; the prune removes 2,209. The rules
added after this count (what a kept test needs to build, vet and run) are in
the last section.

Measured on the base `9b44007a` with the mirror at agentic-kit
`9950526963e2`, by `bash scripts/kit-closure.sh --kit agentic-kit --count`,
which computes the closure and writes and prunes nothing. Every path below is
relative to the mirror root.

## Counts

| | files |
|---|---:|
| tracked before (2,453 regular files and the one symlink) | 2,454 |
| kept by (a) Go packages fathom's own packages reach, tests included | 152 |
| kept by (b) commands run out of the mirror (`cmd/release-notes`) | 2 |
| kept by (c) paths a non-Go file outside the mirror names | 16 |
| kept by (d) provenance and identity files and `fathom-pack/` | 11 |
| kept by (e) files a test of fathom reads by path | 29 |
| kept by the include list (`docs/project-intent/`) | 5 |
| **closure** | **215** |
| removed (the symlink is kept) | 2,238 |

Each file is counted under the first reason, in the order a, b, c, d, e,
include, that keeps it. Counted under every reason: a 152, b 2, c 30, d 16,
e 29, include 7 (two of the include line's seven files are named outright
already). Without the include list the closure is 210.

The (e) files: the 27 `_test.go` files of `foundations/decision`,
`foundations/decision/llm`, `foundations/decision/openai` and
`foundations/decision/typesafe` that `internal/decide/hexagonal_test.go`
parses (the decision package and every one of its subpackages
`internal/decide` imports, `decisiontest` excepted), and two schemas a test
compiles: `foundations/evidence/evidence-producer/schema.cue`
(`internal/semantic/producers_test.go`) and
`foundations/quality/scenario-bank/schema.cue` (`schema/labs/schema_test.go`).

## By top-level directory (kept of before, kept symlinks included)

```text
  .agents/                         1 of     1
  .claude/                         1 of    40
  .editorconfig                    0 of     1
  .fathom/                         1 of    17
  .fathomignore                    0 of     1
  .github/                         0 of     3
  .gitignore                       0 of     1
  .kit-consumers.env.example       0 of     1
  .vendor-commit                   1 of     1
  AGENTS.md                        1 of     1
  CHANGELOG.md                     0 of     1
  LICENSE.md                       1 of     1
  README.md                        1 of     1
  TRACKING.md                      0 of     1
  Taskfile.yml                     0 of     1
  VISION.md                        0 of     1
  cmd/                             2 of   457
  cue.mod/                         0 of     1
  docs/                           13 of   478
  examples/                        0 of    42
  fathom-pack/                     9 of     9
  foundations/                   181 of  1092
  go.mod.upstream                  1 of     1
  go.work.sum.upstream             1 of     1
  go.work.upstream                 1 of     1
  internal/                        0 of     9
  kits/                            1 of   205
  lefthook.yml                     0 of     1
  prototypes/                      0 of     7
  runtimes/                        0 of     7
  scenarios/                       0 of    29
  scripts/                         0 of     7
  specs/                           0 of     2
  surfaces/                        0 of    13
  toolchains/                      0 of    19
```

## By extension (kept)

```text
  .go            182
  .md             20
  .cue             4
  .sh              4
  .upstream        3
  (none)           1
  .toml            1
```

## Symlink, scopes and cited names

- `.agents/skills -> .claude/skills` is kept: its target keeps
  `.claude/skills/intent-release/SKILL.md`, which `AGENTS.md` names.
- Scopes, not references (keep nothing): the glob over the mirror root in
  `.fathom/guard.cue` and in `docs/intent/README.md`.
- Cited names that are not mirror files, carried per kit in the script with a
  reason: `LICENSE` (ADR.md quotes the license file by its name of that day),
  `.../coverage` (a comment in `.fathom/config.toml` elides a path), and
  `go.mod`, `go.work`, `go.work.sum` (renamed to `*.upstream` by ADR-070).
  The scan skips `scripts/vendor-check_test.sh` (its fixture sibling's
  names) and `testdata/`.

## Final counts at the delivered head (round 2, same day)

Recomputed after merging `main` (the mirror still at agentic-kit
`9950526963e2`, 2,454 tracked paths), by the same `--count` on the full copy,
then `--write` and `--prune`.

| | files |
|---|---:|
| tracked before (2,453 regular files and the one symlink) | 2,454 |
| kept by (a) | 152 |
| kept by (b) | 2 |
| kept by (c) | 16 |
| kept by (d) | 11 |
| kept by (e) | 58 |
| kept by the include list (`docs/project-intent/`) | 5 |
| **closure (`third_party/agentic-kit.keep`)** | **244** |
| kept symlink (`.agents/skills`, its target keeps a file) | 1 |
| removed | 2,209 |

Counted under every reason: a 152, b 2, c 30, d 16, e 99, include 7. The 29
(e) files counted above grew to 58 at first reason in two steps:

- Round 1, `go mod tidy` (the mirror is packages of fathom's module, so tidy
  loads every kept test file): the kit packages a kept `_test.go` imports,
  with their dependencies, 7 files
  (`foundations/decision/decisiontest/conformance.go`,
  `foundations/evidence/record-fingerprint/types.go`,
  `foundations/quality/eval-gate/{gate,types}.go`,
  `foundations/quality/fitness-function-registry/{profile,registry,types}.go`).
- Round 2, a stranger builds, vets and tests the reduced tree: a kept
  `_test.go` keeps the non-test files of its own package and that package's
  `testdata/`, the files of its directory it names by a string literal, and,
  for a kept `.cue` file, the `.cue` files of each kit CUE package it imports
  with `cue.mod/module.cue`, to a fixed point with the imports rule. 22 files:
  `kits/assignment-kit/{evaluate,types,validate}.go`,
  `kits/assignment-kit/testdata/valid.cue`, `kits/assignment-kit/schema.cue`
  (its test runs `cue vet schema.cue`),
  `foundations/quality/fitness-function-registry/{profile,schema}.cue` and
  `cue.mod/module.cue` (that schema imports the registry's CUE package), and
  14 `testdata/` files of `foundations/decision` and its `llm`, `openai` and
  `typesafe` adapters.

On the pruned tree: `go build` and `go vet` of the mirror pass (now part of
`scripts/kit-closure.sh --check`), `go mod tidy` changes neither `go.mod` nor
`go.sum`, and `go test` of the mirror, run once by hand, passes every package
but one test: `foundations/decision`'s `TestCoreImportsNoAdapterPackage`
looks for the kit's upstream import path in `go list` output, which the
import-path rewrite (ADR-070) changes; it fails the same way on the full
mirror at `main`, so the prune does not cause it, and a kept file is not
edited here.

Removed, by top-level directory: `.claude/` 39, `.editorconfig` 1, `.fathom/`
16, `.fathomignore` 1, `.github/` 3, `.gitignore` 1,
`.kit-consumers.env.example` 1, `CHANGELOG.md` 1, `TRACKING.md` 1,
`Taskfile.yml` 1, `VISION.md` 1, `cmd/` 455, `docs/` 465, `examples/` 42,
`foundations/` 888, `internal/` 9, `kits/` 199, `lefthook.yml` 1,
`prototypes/` 7, `runtimes/` 7, `scenarios/` 29, `scripts/` 7, `specs/` 2,
`surfaces/` 13, `toolchains/` 19.
