# Minimal vendoring

Status: accepted direction, 2026-12-03. Use case U19 of the standalone library. Rows LX-66 to LX-70 in `docs/plans/library-excellence.md`, and DS-5 in `docs/plans/distribution.md`.

## The problem

A repository that vendors another tree (a kit mirror, a `vendor/` directory, a copied package) usually copies more than it uses. In a public repository every copied file is published. This repository mirrors two kits under `third_party/`. One of them, app-kit, already holds only the files this repository needs: `scripts/kit-closure.sh` computes that set and a gate checks it. The other, agentic-kit, is mirrored whole (ADR-019): 2,454 files. A static count, not `go list`, finds this repository's Go code reaching about 30 of some 230 package directories.

Each ecosystem has a vendoring command (`go mod vendor`, `cargo vendor`, a bundler). They prune by package or by module, they need the toolchain and often the network, and none of them sees a reference that crosses languages: a document that cites a kit file, a script that runs one, a stylesheet that imports one.

## What the library provides

For a consumer tree and a provider tree, the smallest set of provider files the consumer needs, with a reason for every file, and a plain statement when that set cannot be proven complete.

- N1 The view is `fathom-lang needs`. Input: the consumer's roots and the provider's root inside one tree. Output: one row per needed provider file with the chain of edges that requires it (the consumer file, each step, the kind of each step), and a completeness statement with its stoppers.
- N2 Read-only. The library plans and checks. It never copies, deletes or rewrites a file. Writing stays with the ecosystem's own command or the repository's sync script.
- N3 Whole files only. A needed file is kept byte for byte. Nothing is trimmed inside a file, so a vendored file still matches its upstream.
- N4 Units follow the ecosystem. A Go package is kept as a whole directory unit: every non-test Go file, its other compiled files and its embed targets. A file no build configuration selects is kept by that unit rule and labelled so, never called needed, and imports are followed for every constraint but `ignore`. A document, a script or a stylesheet is kept as the one file.
- N5 An unknown keeps the set from reading complete. Where an edge cannot be decided the view says so and names the file and the reason. The caller chooses: refuse, or widen to a stated unit that holds every possible target and mark those files "kept without proof". Where no such unit can be stated, the view refuses.
- N6 The check is the product. `needs -check` compares a tree with the computed set and fails on a provider file with no proven reason and on a needed file that is absent (a broken build).
- N7 Sufficiency is proven by the consumer's own build and tests on the reduced tree. Minimality is proven by the view only when it reads complete. A reading states both separately.
- N8 Exposure report: rank directories by published bytes and show which proof accounts for them. A later reading counts the qualified names the consumer writes per provider Go package.

## Where the toolchain is available

`go list -deps` is exact for Go packages under one build configuration, and over a fixed set of configurations it stays the truth the Go rows are graded against. The library does not replace it there. What the library adds is the answer without a toolchain or a network, the references no build tool sees, the reason per file, and the same view for trees that are not Go.

## Order

1. DS-5, now: the agentic-kit mirror holds only this repository's closure, by the existing script made to serve both kits. No library work is needed for it.
2. LX-66: count before build, on the two mirrors here and on public Go repositories that commit `vendor/`, where `vendor/modules.txt` is the native truth.
3. LX-67: `needs` for Go packages and embeds, graded against `go list`.
4. LX-68: `needs -check`, and its adoption here as a second reading beside `kit-closure.sh`. Built: `needs -check` with `-entry` (a command of the provider that nothing imports) and `-declared` (exact paths kept for a reason the view does not read, each with that reason), and `scripts/kit-needs-check.sh` in `task scripts-check`, which declares the paths `kit-closure.sh` keeps for reasons c, d, e or include and makes the view prove the rest (ADR-120 addendum; reading `docs/bench/readings/library-excellence/lx-68-needs-check.md`). Registered, not built: globs in the declared file, widening the complete set (LX-67c), the standard library inventory for every port (LX-67d).
5. LX-69: references that are not Go imports: paths written in documents, scripts and configuration, CUE imports, stylesheet imports. Built, LX-69a: `needs -written` with `-written-exclude` keeps a non-Go provider file whose path, written from the tree root, occurs in a file outside the provider, with the naming line as its one-step chain (reason `written path`); a Go file is listed, never kept; directories, patterns, missing names and paths through a symbolic link are listed, never kept. `kit-needs-check.sh` passes it, and 17 and 7 declarations turn redundant (ADR-120 addendum; reading `docs/bench/readings/library-excellence/lx-69a-written-paths.md`). It proves a name, not a use. Registered, not built: relative spellings and other prefixes (LX-69b), patterns and directories (LX-69c), CUE imports and stylesheet `@import` (LX-69d), paths a test builds at run time (first registered as LX-69e; the plan gave that id to the F108 narrowing of conformance retention), and following from a kept non-Go file. LX-69 closes at a ceiling (ADR-120 addendum 2026-12-12; reading `docs/bench/readings/library-excellence/lx-69-non-go-references.md`): of the 28 files the mirrors declare, no unbuilt slice would prove 10. A pattern whose match set under its own reader is everything under one directory is a directory name, covered and proving nothing under N5. For patterns the reopen trigger fires when patterns that are not directory names under that rule together prove 10 or more of the declared files; a check repeats the reading's method, and no tool computes it.
6. LX-70a: `needs -check -exposure` groups the check walk by directory and proof. LX-70b reports declared and written qualified names per provider Go package, including refusal and side-effect import counts.

Languages follow what the kits hold: Go first, then CUE, Markdown references, JSON, shell, CSS and JavaScript.

LX-67f owns `needs` for a consumer and a provider in a dialect other than Go, one reading per dialect, and is not
scheduled. A CUE or stylesheet reader started under it would build what the registered slices of LX-69 describe.

## Non-goals

- Editing a vendored file to remove unused declarations.
- Running a build, a package manager or a network fetch from library code.
- Rewriting history. Reducing a mirror stops new files from being published. A file already pushed stays in the history of a public repository.

## Decision models

None applies. The set is computed from the tree and graded against the ecosystem's own tool. Provider `none` is the whole feature, and not calling the view is the opt-out.
