# Dependency edges contract

Status: accepted design, 2026-11-18 (ADR-114). The Go and JSON surfaces ship after
review of the public door. See the [design](../design/dependency-edges.md) for the
preregistered admission bars.

## Read and consume

`pkg/lang/deps` reads one file from bytes or a set of paths from a caller-supplied,
read-only, stable, repository-rooted `fs.FS`. A file record names its
repository-relative path, dialect, measurement and completeness, then its direct
edges and unknowns.
`fathom-lang deps` serializes the same records as JSON. Edges and unknowns are
sorted arrays, including when empty. Identical repository inputs produce identical
bytes across runs and checkout paths.

A file with `complete: true` has resolved dependency evidence for every kind.
Any unknown leaves the file incomplete. A
reader without a passing admission is unmeasured. Its files remain incomplete
unless the consumer explicitly trusts the dialect by name and the result records
that trust. A dialect with a failed soundness reading is detect-only. A consumer
must widen or run whenever the files in its closure include incomplete evidence.
A complete file can have runtime dependencies. The building toolchain supplies
their packages. For hermetic inputs, add the exact toolchain to the input set.
B2 is inconclusive when a reported local edge in a complete file has an ambiguous
or missing operand identity. The grading harness counts those cases separately
from wrong bindings and extra edges.

A reader may reuse `pkg/lang` reference and unresolved evidence. It does no
network reads, starts no toolchain and computes no closure or hash. It resolves
using the supplied repository view and keeps absolute paths out of every output,
including lexical diagnostics and untrusted extension returns. Raw dependency
operands are kept as portable path tokens when safe to disclose. Other operands
read `***`. Values covered by the library's redaction rule are withheld.

Call `deps.New(opts...)`, then `Reader.ReadFile(ctx, repo, deps.Input{Path: path, Dialect: dialect}, src)` or
`Reader.ReadFiles(ctx, repo, []deps.Input{{Path: path, Dialect: dialect}})`. A blank
dialect infers a built-in reader from the filename. Explicit dialect IDs take
precedence.

| Dialect | Filename inference | Admission |
|---|---|---|
| `go` | `.go` | Measured by the independent F107 run, with 749 of 1,046 files complete. Each file reports completeness and typed unknowns. |
| `javascript` | `.js`, `.jsx`, `.mjs`, `.cjs` | Measured, low coverage (DEP-M1). The COV-M1 final reading is unverified. |
| `json` | `.json` | Measured for `import` and `embed` (LX-58). Bounded UTF-8 JSON data has an empty built-in edge set for those kinds. |
| `typescript` | `.ts`, `.tsx`, `.mts`, `.cts` | Measured, low coverage (DEP-M1). The COV-D11 sealed baseline found 259 external-as-local claims across 222 baseline-complete files. R1 withholds completeness where repository locality is unproved, even with a version pin. The one R5 correction check closed with B1–B3 passing and 501 of 2,077 files complete. The COV-M1 final reading is unverified. |
| `python` | `.py` | Measured, low coverage (DEP-M2). The COV-M2 final reading is unverified. |
| `dockerfile` | `Dockerfile`, `Containerfile`, either with a dotted suffix, or a basename ending in `.dockerfile` or `.containerfile` (case-insensitive) | Detect-only (DEP-M3). |

The batch sorts paths and rejects duplicates. An unreadable file contributes an incomplete
record and the batch returns an error. A single byte read can use bytes the caller
has yet to store in the repository view. The reader checks every path component
below the supplied root with non-following metadata or parent directory entries.
Built-in reads, resolver reads and local resolver targets all refuse observable
symlinks and components they cannot safely inspect. These checks depend on an
accurate view that stays stable for the read. The CLI uses `os.OpenRoot` for
filesystem confinement.

Use `fathom-lang deps -root REPOSITORY path/to/data.json` to read a JSON data file.
`Reader.Dialects()` gives that dependency dialect's supported edge kinds. For JSON,
`complete_kinds: ["embed", "import"]` explicitly certifies the empty set
of edges of those kinds. A caller-declared import or embed stays visible
and withholds that scope with an `unsupported-construct` disclosure
decidable by declaration, alongside any unpinned external reason. The record
carries `complete: false`. Configuration evidence comes from a separate
configuration reader. Go's standard JSON parser admits nesting through
10,000 containers. Its maximum-depth diagnostic reports `read-limit`.
A syntax error encountered first or invalid UTF-8 reports `parse-error`.

An inadmissible path, including one with parentheses or square brackets,
refuses the whole batch. The coverage harness retains such inputs in the
selected denominator as incomplete and reports them separately.

`WithResolver(id, resolver)` replaces resolver-driven resolution for an
implemented detector. `Resolve(ctx, req)` receives a `ResolveRequest` containing
the repository view, source file, decoded operand, construct kind and source line.
It returns a `ResolveResult` with targets, a typed unknown, or both. The reader
sets the source, line and extension provenance and checks local targets in the
repository view. The override voids the built-in reading for that reader.
`WithDeclaredEdges(edges...)` adds logical edges with declared provenance and
leaves every existing unknown and incomplete verdict in place. A version from a
resolver or declaration comes from a manifest pin or lockfile.
`TrustUnmeasured(id)` records explicit opt-in in `trusted` for an implemented,
unmeasured reader. Detect-only and unimplemented readers stay incomplete.

For Go, `fathom-lang deps PATH...` reads `go.mod` as a
configuration input. From Go 1.17 onward, a requirement for an unrelated module
leaves local imports resolvable. An older or omitted `go` line with requirements
leaves local import binding ambiguous because a transitive module can supply it.
The reader discloses `unresolved-alias` for imports under a replaced or excluded
module or one of its declared ancestors. A standalone, non-vendored module
declaring Go 1.17 or later can exclude a published version of itself and
still bind imports to its unversioned checkout. Overlapping requirements,
replacements and exclusions of nested modules still apply. A local import
with a dotless first path component that could collide with the standard
library also gets `unresolved-alias`. Conflicting
replacement destinations, invalid remote replacement majors, invalid tool paths,
unvalidated GODEBUG settings and a Go floor above the native oracle pin leave
file-level unknowns. A written module version such as `v1` that needs lookup
leaves `unresolved-alias` on `go.mod`. The built-in reader leaves repository-local
replacements unresolved and discloses ambiguity for vendor and nested-module
boundaries. The reader treats a Go file in a directory skipped by the toolchain's
recursive wildcard like any other Go file, and its import edges describe the
bindings when the package is named explicitly.
[Go module directive reading](../bench/readings/dependency-edges/god-1.md)

In a Go workspace, the built-in reader can bind a written import to a package
directory under a module named by `use`. It requires one inspectable workspace
whose use paths name in-tree directories with valid module files. A workspace
replacement, incompatible configuration, or an unavailable use path keeps the
workspace unknown. A binding needs one matching module prefix and an ordinary
target package within that module. Other imports keep their unknowns. The
workspace manifest, any workspace checksum file and the used module manifests
are configuration references.
[Go workspace import census](../bench/readings/dependency-edges/lx-72-count.md)

For a Go import resolved within the current module, the built-in reader
identifies the target package by its directory. The target's `_test.go`
files are outside the importer's build inputs and contribute no
file-level unknowns to the importer. This applies to imports written in
ordinary source and in test source.
[Go target package test proof](../bench/readings/library-excellence/lx-41r-go-import-target-tests.md)

The built-in Go reader clears an existing in-module directory import’s
target-file unknown for a parseable regular Go source with a build
comment, platform filename or `import "C"`. The target's package-clause
selection stays the same. Unconditional clause mismatches, `main` and
`documentation` clauses, unreadable sources and other target evidence keep
their existing handling. Sibling scans and workspace probes retain their
own unknowns.
[Go target constraint reading](../bench/readings/library-excellence/lx-73a-go-target-constraints.md)

The built-in Go reader can certify imports and embeds with
`complete_kinds: ["embed", "import"]` when every unknown concerns package
membership or an admitted inert directive. Membership sites are a source's own
target-specific filename or a regular Go sibling with a target-specific
filename or build constraint, including a constrained sibling with a different
package clause. A name beginning with `.` or `_` cannot certify the source's
own scope.

The reader admits Go directive comments parsed as `generate`, `noinline`,
`nocheckptr`, `nosplit`, `noescape`, `norace`, `uintptrescapes`, and `fix`
with the exact argument `inline`. Their unmodelled lines cannot hide or
change an import or embedded file. Native companions, cgo imports,
unreadable or malformed siblings, the source's own constraint, any unlisted
or malformed directive, import-target unknowns and other causes withhold
certification. Every emission must qualify, including duplicates and ones
removed by workspace resolution. A marked file still has `complete: false`
and retains its edges and unknowns. Supplied Go resolvers cannot make this
claim.
[Go membership reading](../bench/readings/library-excellence/lx-73g-go-kind-complete.md) · [Go directive reading](../bench/readings/library-excellence/lx-73c-go-directive-completeness.md)

Portable Go toolchain imports have resolution `runtime`, a `go:PACKAGE`
identity and an empty version. The pinned inventory covers the 177 packages
common to all 47 Go 1.27.4 non-cgo ports in default and nojsonv2 modes.
The reader checks the module context before attributing a written import to
the toolchain. A supplied declaration or resolver can name an inventory member
as runtime. Boundary evaluation requires the file’s `supplied_resolver: true`
disclosure for a Go runtime edge with `extension` provenance.
See the [Go runtime reading](../bench/readings/dependency-edges/god-2a.md).

For an import outside the main module, a Go floor of at least 1.17 and
one covering requirement identify a candidate module and version. A payload
checksum in `go.sum` supports the candidate. The emitted target is
`go:MODULE+PACKAGE`, with the required version from `go.mod`. Go archive
package identities pass the same conservative path grammar at edge ingestion,
wire validation and boundary evaluation. A path outside the grammar leaves a
typed unknown in the reader and cannot support a verified boundary result.
A versioned Go archive edge with `extension` provenance needs file-level
`supplied_resolver: true` disclosure. Older records without this optional
field still decode. An undisclosed extension archive is refused as evidence
by the wire schema and makes its boundary scope unverified.
The admission reading compares the candidate version with the version
selected by the pinned Go toolchain.

### Go dependency admission

The independent F107 holdout admitted the built-in Go dependency reader
with 749 of 1,046 selected files complete (71.61%). Default reads use its admitted scope. Unknowns make individual
results incomplete. A supplied Go resolver requires explicit trust.
Portable runtime targets identify toolchain packages without a version.
[F107 admission reading](../bench/readings/dependency-edges/f107-go-admission.md)
and [changed consumer outputs](../bench/readings/dependency-edges/f107-go-consumers.md).

The earlier sealed GOD-M1 holdout graded 54 complete files against the
minimum of 100 and was inconclusive.
[GOD-M1 reading](../bench/readings/dependency-edges/god-m1.md)

## Extension and conformance

`Reader.Dialects()` lists the implemented dialect IDs, their construct kinds
and the Reader's measured state. IDs and kinds are sorted. A resolver override
sets the overridden dialect's `Measured` to false. Editing the returned metadata
has no effect on reads. A file result that invoked a caller-provided resolver
includes `supplied_resolver: true`, including on refusal. Its accepted edges
have `extension` provenance. The caller attests to the binding and the
library checks the identity at the same edge insertion point as built-in
and declared evidence.

Load a document dialect with `lang.New(lang.WithDialects(packFS))`. Give that
reader to `deps.WithPack(parser, id, kinds)` and supply the pack ID in
`Input.Dialect` for either read entry point. Close the language reader after
dependency reads finish. Map the pack's existing `cross_file` relation names to
dependency kinds. For example, map `includes` to `deps.KindInclude`. Dependency
kinds are the six values in the table below. The pack owns which constructs it
captures.

The dependency reader checks `repo-path` and `repo-root` targets in the supplied
repository view and reports file or directory edges with `pack` provenance.
A registered resolver can resolve a classified reference and reports
`extension` provenance. Unresolved captures, unclassified cross-file captures,
unsupported strategies and parser failures produce typed unknowns. Pack readers
are unmeasured. Trusting one opts into its coverage and still requires all
reported dependencies to resolve. See the runnable `ExampleWithPack` in
`pkg/lang/deps`.

`pkg/lang/deps/depstest.Check` runs a Reader twice against one repository view
and once against a copy at a second root. Supply independent direct-dependency
truth keyed by file, including an explicit empty row when the oracle found no
dependencies. The helper reports B1 missing local targets, B2 wrong or
inconclusive bindings, B3 byte-identical replay, and counts for coverage,
unknowns and extra edges. Score an unmeasured candidate with explicit trust.
Fixture outcomes are evidence for those inputs. Admission still requires the
preregistered population and bars, and detect-only built-ins remain detect-only.

## Direct import boundaries

`pkg/lang/deps/boundaries` evaluates the import edges in the supplied
`deps.FileDeps` scope. Read the rule document with `ParseRules`, then pass the
rules and file records to `EvaluateBoundaries`. The sibling package keeps direct
evaluation separate from the base language door.

A rule document is a version 1 JSON object with a nonempty `rules` array. Each
rule has a unique lowercase `id`, nonempty `from` path globs, exactly one
nonempty `deny` or `allow_only` list, and a nonblank one-line `reason`. An optional
`except` array exempts an import only when both the exception's `from` and `to`
lists match. Each list is any-of. Unknown fields, duplicate keys and null values
are invalid. A rule document can be at most 1 MiB. The schema lives in
`schema/dependency-boundaries`.

Globs are anchored, slash-separated logical paths, with `*`, `?` and bracket
classes within one component and a whole `**` component matching zero or more
components. Target globs can also use `.` for the repository root or a literal
ecosystem prefix such as `go:net/http/**`. External and repository targets occupy
separate namespaces. Absolute paths, dot and parent components, backslashes
and partial globstars are invalid.

`fathom-lang boundaries --rules FILE` takes explicit repository-relative paths
or discovers governed files under `--root` when paths are omitted. `--root`
defaults to the working directory. The rule file is opened relative to the
working directory unless its path is absolute. Discovery excludes root Git
metadata and does not follow symlinks. The selected dependency reader determines
dialect, measurement and trust. The binary needs no daemon or toolchain.

Stdout is one JSON object with `schema_version: 1` and `rules` sorted by ID.
Each result carries its `verdict`, `matched_files` count, offending `violations`
and `unverified` file evidence. Evidence arrays are sorted and empty arrays
stay arrays. A known forbidden import yields `violated` even if its target is
unpinned or other evidence is incomplete. A rule with no violation is
`unverified` if it matched no files or any matched file lacks measured or
trusted import evidence. A fully complete read or a Go read whose
`complete_kinds` includes `import` can provide that evidence. The rule still
requires every import edge to pass the existing evidence checks. Otherwise
the verdict is `clean`. Stderr has one line
per offending import or unverified file, or one line for an empty rule scope.
Exit 1 signals a violation, an operational error, or, with `--strict`, an
unverified verdict. Exit 2 signals invalid rules or usage. Otherwise exit 0.

### Repository gate and BND-M1

`task dependency-boundaries` applies `.fathom/rules/dependency-boundaries.json`
to the native Go production scope of the standalone family. It reports
incomplete evidence and fails on known violations. The existing native closure
tests continue to enforce package budgets and transitive closure, including
paths through external packages. The rule evaluator reports direct crossings
from the scoped repository files. The native fixture comparison includes a
forbidden crossing reached through a helper and the permitted opt-in CUE door.

BND-M1 opens when BND-3 lands and is due 30 days after landing. Count gate
evaluations, pre-merge violations caught and outside uses. Keep the capability
if it identifies at least one violation more clearly than the existing checks
or has at least one outside use. Otherwise demote it to the register.

## GitHub Actions path filters

Run `fathom-lang pathfilters --root DIR --map coverage.json [WORKFLOW...]`
against a checkout. The map and optional workflow paths are relative to the
checkout root, which defaults to the working directory. With no workflow
arguments, the command checks the scopes in the map. A requested workflow
without a declaration is unverified.

```json
{
  "schema_version": 1,
  "coverage": [
    {
      "workflow": ".github/workflows/ci.yml",
      "job": "build",
      "entries": ["src/main.ts"]
    }
  ]
}
```

Each declaration names a workflow or, with `job`, a job that builds or tests
the listed entry files. The map declares that relationship explicitly.
Every scope and its entry paths must be unique. Entries are repository-relative
file paths. A map is at most 1 MiB. Unknown fields, duplicate keys and null
values are invalid. The schema is in [schema/dependency-pathfilters](../../schema/dependency-pathfilters).

The companion checks `push` and `pull_request` separately. It evaluates every
entry and known transitive local dependency as the only changed file.
`paths` patterns match from the root and the last matching pattern wins.
`paths-ignore` excludes each matching file. Events with neither filter
include every file. See GitHub's [path filter rules](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#onpushpull_requestpull_request_targetpathspaths-ignore)
and [pattern examples](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#filter-pattern-cheat-sheet).

A miss means a known checkout file failed that event's path filter. An
unevaluated condition on the event, the selected job or any of its steps
is reported even when there is a miss. A workflow-scope declaration
considers the conditions of its jobs. The check also discloses unsupported
workflow syntax such as YAML aliases, incomplete dependency reads and
directory dependencies.
Resolved external dependencies contribute no checkout paths. The
inventory uses regular files in the checkout and excludes symlinks and
VCS metadata. A stable checkout is required for the duration of the call.

The result is a static per-file path check. GitHub evaluates changed-file
sets, branch and activity selectors, job and step conditions, and platform
diff limits at runtime. The checker neither runs workflows nor derives
the entries a job builds or tests. Only `push` and `pull_request` are checked.
No Git, language toolchain, daemon or network connection is required.

Stdout contains one JSON object with `schema_version: 1`, `results` and
`unused_patterns`. Results are ordered by workflow, job, entry and event
declaration. Each result records `paths`, `missed` and `unknowns` as arrays.
`missed` takes precedence when there is a known miss, followed by
`unverified` when any evidence is unknown. `covered` requires no misses
or unknowns. `--trust-unmeasured ID` opts in to a supported unmeasured
dependency reader, and `trusted` lists the closure files that used that
opt-in. Unused patterns are advisory and include their declaration
position. A partial inventory cannot prove that a pattern is unused.

Exit 0 means every result was covered. Exit 1 means at least one miss,
unverified result or operational failure. Exit 2 means misuse or an invalid
coverage map. The first use is `TestPathFiltersFixtureFirstUse` through the
normal command entry point. DEP-P1b owns the first live use in the CI kit,
which starts the 30-day PF-M1 window.

## Serialized facts

`complete_kinds` is optional and sorted by wire value. The field is present
only with `complete: false`. The schema admits the import and embed pair
for measured or trusted JSON data with no unknowns and for built-in Go
reads whose unknowns concern only package membership or admitted inert
directives. When the file has unknowns, none can hide, add or change an
edge of a listed kind. Every listed-kind construct
in the file's source has a resolved edge. A consumer with an explicit kind
filter can use the field when it covers every requested kind.
The graph views use `complete_kinds` to omit a file's unknowns from their
stoppers when it covers every followed dependency kind.

A closure claims the followed arcs from its seeds. Go package siblings are
reached only through build-input. External and toolchain packages are terminal.
The claim excludes tree files reached through an external module that imports
back into the tree or through a local replace supplying an external module,
workspaces above the tree root or selected by GOWORK, and the standard library
when the tree is GOROOT.

For one unnamed root, reverse dependency-only closure over import, with
optional embed, follows proven Go `package-member` arcs back to importers.
A changed member reaches the directory at depth one and a file with a
written import of it at depth two. This adds no sibling or test membership.
`-any-build` admits the same marked conditional members as the forward union.
A valid union listing that also has excluded generators retains its
directory stop alongside the admitted member paths. The excluded files
have no membership arc. A refused directory keeps its stop.
An unknown outside the reached set that
could name a tree file still matters, even on a manifest. The bounded reverse
rule also keeps inside stops that could bring another file within the bound.
A complete answer certifies the reached set for the selected kinds. A partial
answer gives only known paths. The [reverse reading](../bench/readings/library-excellence/lx-40e-go-reverse.md)
distinguishes these file paths from package-level impact.

Forward dependency-only closure over import, with optional embed, accepts an
explicit `-go-config GOOS/GOARCH/cgo0|cgo1` from a closed list. A complete
answer exactly names the tree files reached through the followed arcs by
`go list` or `go build` for that GOOS and GOARCH, with CGO_ENABLED set
explicitly, the gc compiler, no extra build tags, no overlay or alternate
module file, no `boringcrypto` experiment, and the same known target names.
The exclusions above still apply. No truth value is assigned to dotted tags.
Directories expand only when membership can be settled and the ordinary
import and package checks pass. The JSON echoes the scope in `go_config`
and DOT names it in a comment. A Go file seed outside the selected build
makes the answer incomplete and retains its unknowns as stoppers.

An edge names the importing path, kind, safe raw operand, target, resolution,
version if pinned, source line and provenance. Line is one-based when known
and zero for unlocated evidence. Paths are logical
repository-relative slash paths with portable printable characters and no dot
or parent segments. The directory target `.` names the repository root. An
external or runtime ID is `ecosystem:name` with `repo` reserved for repository
paths. A version comes only from a lockfile or manifest pin. Runtime uses an
empty version. Unknown targets carry a typed reason.
An unknown names its file, code, safe raw operand, line and possible evidence
sources. An empty `decidable_by` grants no trust.

An edge with `implied: true` was written by no statement. The language runs
the target because of where the file sits. The field is absent otherwise, and
an implied edge has an empty `raw` and line zero. The Python reader adds the
`__init__.py` of each regular package that contains the file, as it does for an
import target's ancestors. It stops at the first directory that is not a regular
package. When a regular initializer sits above that directory (a namespace gap
inside a package, a script beside a package, a repository-root `__init__.py`),
or an initializer is symlinked, native, not a regular file (never opened) or
cannot be opened, or a directory on the way cannot be read, or a regular
initializer sits in a directory whose name is no identifier, or the topmost
package directory, at the repository root or under a source root such as
`src/`, is named like a module the interpreter provides (the written import
reader's runtime-name boundary: a pinned list such as `sys` and `os`, and any
name starting with `_`), the package root is undecidable. The
file then carries `missing-config` and no implied edge. Only an importable `.py`
file gets implied edges: a stub (`.pyi`) never runs, and a file read as Python
without the suffix is no module. A `src/__init__.py` counts as a package. The
reader owns this edge with or without a `Resolver` override. A consumer that
wants only written dependencies leaves implied edges out. Direct import
boundaries do so: a rule never sees an implied edge, and a record marked
implied that is not this membership shape leaves its file unverified. Closure
and path filters keep them, since editing `p/__init__.py` changes every module below it. The checks
stat before they open, so a regular initializer replaced by a special file
between the two calls can still block the open, as for any file the reader
reads.

| Field | Closed values |
|---|---|
| Kind | `import`, `include`, `embed`, `build-input`, `exec`, `config-ref` |
| Resolution | `file`, `directory`, `external`, `runtime`, `unknown` |
| Provenance | `builtin`, `pack`, `extension`, `declared` |
| Unknown code | `dynamic-import`, `computed-path`, `unresolved-alias`, `missing-config`, `unbounded-glob`, `unsupported-construct`, `parse-error`, `unmeasured-reader`, `external-unpinned`, `read-limit`, `outside-tree` |
| Decidable by | `toolchain`, `lockfile`, `config-file`, `observation`, `declaration` |

Extending a closed set requires architect review. The public Go API snapshot
and the CUE schema with valid and invalid fixtures hold the reviewed shape.

## Declared-edge exchange

`fathom-lang deps` prints one JSON document with `schema_version: 1` and a
`files` array of `FileDeps`. `-export` instead prints a bare array of declared
edges, for example:

```json
[
  {
    "from": {"ecosystem": "repo", "name": "app/main.go"},
    "to": {"ecosystem": "repo", "name": "lib"}
  }
]
```

The source and each file or directory target use the `repo` ecosystem and the
logical slash path as their name. An external or runtime target
`ecosystem:name` supplies the two fields directly. Unknown targets are omitted. Pairs are sorted by source
then target and deduplicated. The caller maps each repository file or directory
to the ecosystem and name assigned by its unit resolver, and reconciles external
IDs with that same inventory. The closure engine rejects a pair whose source or
target is absent from the inventory. A caller checks the file records for
completeness before using a mapped result to skip work.

Implied edges are exported as pairs with the optional field `implied: true`.
The closure engine needs them for a sound closure. A pair that a written edge
also supports carries no mark, and the field is absent on every other pair, so
an export from before the field still validates and keeps its bytes. A consumer
that wants only written pairs leaves the marked ones out.

Declared-edge JSON is the sole exchange between the two libraries.
`cmd/fathom-lang` is the sole command authorized to compose their APIs in this
program. For path filters, the companion reverses the data edges and calls
`depgraph.Dependents` with the entry units as seeds to get their forward
dependency closure. It includes the entry units in the coverage check.

Every edge in the file records discloses provenance.
A pack, registered Go resolver or caller-declared edge list can supply facts.
The extension plan includes a conformance helper for grading readers.
