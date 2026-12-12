# LX-67 `needs` for Go packages, embeds and companions: the union reading

## Intent

Use case U19, minimal vendoring (`docs/design/minimal-vendoring.md`). For a consumer and a provider inside one tree, state the provider files the consumer needs, each with a reason, and say when the set cannot be proven complete. This row is the Go part: packages reached by imports, their files, embed targets and compiled companions. References that are not Go imports are LX-69. The check is LX-68.

## What exists today

- The Go dependency reader (`pkg/lang/deps/go.go`) answers per file and per build. A constrained sibling, a conditional file name, cgo, a native companion and most `//go:` lines each make an unknown, and any unknown keeps the file incomplete. Its unknowns carry a code, a raw value and a line, and no typed cause.
- A module-internal import resolves to a directory edge only when the directory holds at least one Go file with no constraint, no cgo, no platform suffix and no `main` clause (`packageSources`), the module path's first element has a dot, and no `replace`, `vendor/` directory, workspace file or nested module file interferes. A directory holding only platform files reads `unresolved-alias` today.
- `closure` cannot give a complete forward answer for Go: a directory import ends at a directory node that nothing expands.
- The tree reader (`view.ReadTree`) skips binary files and caps a read at 4,096 files, 64 MiB and 30 seconds. This repository alone has about 14,400 files.
- The LX-66 count: with a harness, import extraction across every constraint re-finds 1,828 of 1,847 vendored packages, and the 19 misses are `tool` lines of `go.mod`.
- `scripts/kit-closure.sh` computes the same kind of set with the Go toolchain for five platforms.

## The definition

The need set is defined over every build configuration at once, as `go mod vendor` defines it.

- The constraint rule is the toolchain's "any tag" rule, evaluated per occurrence: every tag other than `ignore` is satisfied in whichever polarity the expression asks at that place, so `linux`, `!linux` and `linux && !linux` are all satisfied, and `ignore` is never satisfied, so `!ignore` and `ignore || x` are satisfied. Every file-name suffix for an operating system or architecture is admitted. Only the header before the package clause counts, and a `+build` line counts only where no `//go:build` line is present. A file whose name starts with `_` or `.` is not a package file.
- E1 The consumer is what `go list ./...` of its module matches: no `testdata` directory, no directory whose name starts with `.` or `_`, no nested module, and not the provider. `-consumer` narrows it. Roots are the consumer's Go files that the rule admits, with its test files unless `-no-tests`, and the `tool` lines of the consumer's module file. An embed target of a root file that lies inside the provider is kept. Module files belong to the consumer.
- E2 An import of a root or of a followed file that resolves into the provider makes that directory needed. Resolution reuses the reader's module rules and adds a union mode in which a directory is a package when it holds any Go file the rule admits.
- E3 A needed directory keeps as one unit: every Go file directly in it that is not a test file, each labelled `selected` when the rule admits it and `no build selects` when it does not (design N4), every compiled companion file directly in it (the reader's own closed list of suffixes), and the targets of the embed lines of its admitted non-test files. Other files of the directory are not kept by this row.
- E4 Imports of the admitted, kept Go files are followed (E2) to a fixed point. A file labelled `no build selects` is kept and not followed.
- E5 Embed patterns follow the toolchain. A pattern is matched as a glob against the package's directory tree, and a glob match keeps a file whatever its name. A matched directory is walked, and the walk drops names starting with `.` or `_` unless the pattern starts with `all:`, and silently skips a directory holding a module file, version control directories and files that are not regular. A pattern that matches nothing, matches only an empty directory, or directly names an irregular file or a file in a nested module is an unknown.
- E6 A `//go:linkname` line that names a package of the provider is an edge to that package. Every other `//go:` line adds nothing to the set. A `default.pgo` file of a provider `main` package reached by a tool line is kept with it.
- E7 Each kept file carries one reason: its kind (import, unit member, embed, compiled companion, tool line, linkname) and one shortest chain from a root, each step with its file and line.

## Unknowns

Only what can change the set is a stopper. The constraint, file-name, cgo and companion unknowns of the per-build reader are decided by E1 to E6 and are not stoppers here.

- U1 A followed Go file whose imports cannot be parsed.
- U2 An unresolved import whose path lies under the provider's module path, or behind a `replace` line with a local path, or whose first element has no dot and that is not a package of the reader's standard library inventory (only a workspace or a `replace` resolves such a path). Every other unresolved import is listed and does not stop the reading.
- U3 An import that resolves into a nested module inside the provider.
- U4 An embed pattern that E5 calls an unknown, or a target that is a symlink or lies outside the package.
- U5 A quoted `#include`, or a `-I` or `-L` flag, in a cgo preamble or in a `.c`, `.h` or `.s` file of a needed directory that resolves inside the tree outside that directory, or that uses the source directory variable with `..`. System headers and plain library flags are not stoppers.
- U6 A Go file, or a file U5 reads, under the consumer or the provider that is skipped or unread, including the skip reason `read-deadline`. Other skipped files are listed and are kept or not by name.
- U7 A limit of the walk that was reached. The view walks Go files, module files and the files U5 and E5 need, under limits it states. A flag raises the file count of the walk, its deadline and its memory ceiling; two bounds are fixed reader bounds that no flag raises: 2 MiB per file and 4,096 entries per directory.

Every reach target (an import, a tool line, a linkname path, an embed target, an include path or a search directory) ends in exactly one of four outcomes: kept, followed (a consumer or passed-through directory, or the reaching directory itself), proven outside the tree by a rule of a closed list (the standard library, decided by the reader's inventory; a module path that no local `replace`, `vendor/` directory or workspace file maps into the tree; an in-module path with no package any build selects, which is listed; an include or search path that names no file of the tree; an absolute path or one above the root), or a stopper. A module file that cannot be read or parsed is a stopper for every import, and a native directive or flag form outside the forms the view checks is a stopper.

The narrowed complete set (round 4 of the build, issue 430). The view reads complete only for a consumer with no `-consumer` flag, no native file in a needed directory, no `replace` line in the module file, and no `go.work` file or `vendor/` directory at the root. Everything else reads not complete with one `outside-complete-set` stopper per reason, whose detail names the reason. Complete covers the tree: a module outside the tree that a target ended in is listed under `outside_modules` with the first file and line that reached it, and is not read, so a package of it that imports a package of this module back is not seen. The toolchain also finds a `go.work` file above the root, or one `GOWORK` names; the view does not. Widening the complete set is a later row.

With any stopper the view reads not complete and lists each with its file, line and cause. `-on-unknown refuse` (default) keeps nothing more. `-on-unknown widen` keeps the smallest stated unit that holds every possible target and marks those files kept without proof.

## Shape

- The verb is `fathom-lang needs -root DIR -provider PATH [-consumer PATH ...] [-no-tests] [-on-unknown refuse|widen]`.
- The logic lives in `pkg/lang/view`. It gets imports, embeds, constraints and module facts from `pkg/lang/deps` through an unexported observer and a union flag on the reader's own Go read, nil and false for every public caller. Causes are recorded at the reader's existing unknown sites. The output of the public dependency reader does not change by one byte, for any file.
- JSON, versioned, sorted, byte-identical on two runs and from a second checkout path: `kept[]` (path, unit, label, reason, chain), `complete`, `stoppers[]`, `unresolved_listed[]`, `kept_without_proof[]`, `outside_modules[]`, `consumer_files`, `provider_files`, `skipped[]`, `limits`.
- The view enters the capability matrix through the generator with a fallback cap whose closing row is open, so only Go reads measured.

## Count before build

A prototype in an opt-in test, no product code. It is its own lane. The build lane starts only on GO.

- Reachability first: one fixture module with a dotted module path where the prototype reads complete, shown before any subject is read. Then, before the gate, list the stoppers of every subject by cause. A cause that fires on every subject whatever the tree holds is a defect of this definition: stop and report it for an edit. That is not a CEILING.
- C1 Subjects, pinned before the first run, each read whole with limits set and recorded per subject. This repository at `9b44007aa`, where the agentic-kit mirror is still whole: consumer as E1 defines it, provider the mirror, truth is source (a) of `scripts/kit-closure.sh` only. `tailscale/tailscale` with consumer `cmd/tailscaled`, `rclone/rclone` with the root package, `cli/cli` with `cmd/gh`: for each the provider is the rest of the module. `prometheus/prometheus`, which has a workspace file, is a negative control that must read not complete.
- Truth for a subject: `go list -deps -test` of the consumer's packages with the workspace off, cgo on and `-e`, over the five platform pairs the script fixes, test variants folded into their package, restricted to provider directories, plus the consumer's in-module tool packages.
- C2 Per subject: truth directories, needed directories, missing, extra, and for each extra whether a file excluded on all five platforms explains it. Stoppers by cause. Whether the reading is complete.
- C3 File level, per needed directory of C1: the Go files and compiled companions E3 keeps against `go list -json` (Go files, cgo files, ignored Go files without `ignore`, and the compiled lists) over the five platforms. Other files are reported, not gated.
- C4 Sizes: embed patterns by form, cgo preambles by form, nested modules inside providers, tool lines, linkname lines naming a provider package.
- Gate, fixed now: GO if at least two subjects read complete with zero missing directories, no subject misses a directory where it reads complete, and the negative control reads not complete. Otherwise CEILING with the stoppers ranked.

## Bars for the build

Each minimum is fixed before the reading. Minimums count complete subjects only.

- B1 Sufficiency. Zero truth directories missing wherever the reading is complete. Minimum: 2 complete subjects and 200 truth directories pooled. A subject under 30 truth directories is reported and does not count.
- B2 No unexplained extra. Every needed directory outside the truth is explained by a file that all five platforms exclude, and is listed. Zero unexplained.
- B3 Files. Per needed directory, the Go files and compiled companions E3 keeps equal the `go list -json` lists of C3. Zero differences. Minimum 300 directories.
- B4 The constraint rule equals the toolchain's. One generated dependency module behind a local `replace`, one file per expression with a unique import, then `go mod vendor` offline: the set of vendored imports equals the set the view admits. Both syntaxes, negation, `ignore` in every position, placement before and after the package clause, name suffixes. Zero differences. Minimum 500 expressions.
- B5 Embed expansion equals `go list -json` embed files over the five platforms on every package of the subjects that has an embed line and no embed error. Zero differences, or the pattern is an unknown.
- B6 Reasons are true. For 200 kept files drawn by seed, every step of the chain is an import, embed, tool or linkname line at the stated file and line.
- B7 The public reader is unchanged: its goldens and the development pool output are byte-identical before and after.
- B8 Determinism, as in the shape.
- B9 The build proves it. On each complete subject, a scratch tree holding only the consumer, the module files and the kept set passes `go build`, `go vet` and `go test -run '^$'` of the consumer on the five platforms.
- A holdout is owed after the row: two public repositories named by the architect, not read here.

## Trust boundary

No symlink is followed. Nothing outside the root is read. Reads are bounded and the bounds are stated in the output. No tool runs from non-test code. The opt-in tests fetch pinned subjects and modules once, then run the Go toolchain offline.

## Risks

- R1 Same-module providers only. A provider reached through `vendor/` or a workspace is a stopper today. LX-67b and GOD-5 lift those.
- R2 The union reading keeps more than any one build needs. That is the definition, and B2 lists the difference.
- R3 A consumer that reads provider files at run time by path is not a Go import. LX-69a covers paths written from the root. LX-69 closes at a ceiling with paths built at run time declared and not proven (ADR-120 addendum 2026-12-12).
- R4 The observer is a second reader of the same parse. It shares the reader's parsing and resolution code and copies none.
- R5 A command the consumer runs out of the provider (source (b) of the closure script) is reached by a script or a task file, not by an import. That slice of LX-69 is unbuilt at its ceiling: no declared file depends on it.

## Decisions, ruled

- D1 Consumer test files are roots by default. Provider test files are never kept in this row.
- D2 `-on-unknown widen` is in the first bundle.
- D3 The truth uses the five platform pairs the closure script fixes.
- D4 A Go file no build selects is kept and labelled, as design N4 says. It is not followed.

## Decision models

None applies. The set is computed from the tree and graded against the toolchain. Provider `none` is the whole feature, and not calling the view is the opt-out.
