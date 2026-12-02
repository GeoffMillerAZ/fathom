Verdict: PASS. The Go reader scopes module uncertainty to the imports it affects.

# GOD-1 · Go module directives

GO-D1 keeps the nearest `go.mod` in the supplied repository view as a
configuration edge. It uses the strict Go module parser and applies uncertainty
where a directive can change resolution. Unknown directives and malformed
manifests leave the file incomplete.

| Directive | Effect on a source-file import | Reader evidence |
|---|---|---|
| `module` | Defines the local package path prefix. A dotless import prefix can also be supplied by the standard library. | Resolves under the nearest module root and checks for nested module and potential standard-library collisions. [Module directive](https://go.dev/ref/mod#go-mod-file-module) |
| `go` | Sets a toolchain floor and can change module selection through vendoring or graph pruning. | A floor beyond the pinned native toolchain leaves toolchain-dependent uncertainty. With requirements and `go` earlier than 1.17 or omitted, a transitive module can compete for a local import. The reader discloses that import as `unresolved-alias`. Workspace and vendor contexts remain ambiguous. [Go directive](https://go.dev/ref/mod#go-mod-file-go) · [Module graph pruning](https://go.dev/ref/mod#graph-pruning) |
| `toolchain` | Can select a different Go executable. Its suggestion gives no exact build toolchain version or changed local package path. | Local directory bindings need no added unknown. Outside-module imports stay unpinned in GOD-1. [Toolchain directive](https://go.dev/ref/mod#go-mod-file-toolchain) |
| `godebug` | Sets runtime compatibility behavior for main packages. A rejected setting prevents native loading. | Uses the active setting names from the pinned Go oracle and validates the `default=goVERSION` form. A malformed setting or a setting outside that evidence range leaves a file-level unknown. [Godebug directive](https://go.dev/ref/mod#go-mod-file-godebug) · [GODEBUG defaults](https://go.dev/doc/godebug#default) |
| `tool` | Declares a tool package dependency. An external tool uses the ordinary module requirements for its version. | Validates the tool's package import path. A valid declaration alone adds no unknown to a source-file import. [Tool directive](https://go.dev/ref/mod#go-mod-file-tool) |
| `ignore` | Changes package-pattern enumeration. An exact import can load a package omitted by that enumeration. | Adds no unknown to a literal import on this basis. The native coverage census retains any files excluded from enumeration in its denominator. [Ignore directive](https://go.dev/ref/mod#go-mod-file-ignore) |
| `retract` | Changes version queries and upgrades. An existing dependency on a retracted version can still build. | Adds no unknown to an existing import. [Retract directive](https://go.dev/ref/mod#go-mod-file-retract) |
| Comments | Supply lexical comments and annotations such as `indirect`. The requirement itself still participates in module selection. | The reader accounts for the directive and adds no unknown for its comments. [Go module lexical elements](https://go.dev/ref/mod#go-mod-file-lexical) · [Require directive](https://go.dev/ref/mod#go-mod-file-require) |
| `require` | Sets a minimum in the module graph. A required module that overlaps the main module's package path can compete for a local import. | Keeps `unresolved-alias` for overlapping local imports. Other outside-module imports stay unpinned in GOD-1. [Require directive](https://go.dev/ref/mod#go-mod-file-require) |
| `replace`, `exclude` | Can change the package provider at an affected module path or a containing module path. | Scopes `unresolved-alias` to affected imports. Conflicting old tuples, destination collisions among selected direct requirements, and incompatible remote replacement major versions leave file-level `parse-error`. Identical records are accepted. [Replace directive](https://go.dev/ref/mod#go-mod-file-replace) · [Exclude directive](https://go.dev/ref/mod#go-mod-file-exclude) |

An unrecognized directive leaves a whole-file `unsupported-construct` unknown.
Malformed directives leave `parse-error`. A written module version that Go
must look up leaves `unresolved-alias` on `go.mod`. A workspace or vendor
directory keeps the applicable ambiguity. An import across an observed nested
module boundary also discloses `unresolved-alias`. Those cases feed GOD-3's census.

## Evidence

The baseline failed 14 focused cases under the race detector. Six otherwise
resolvable local imports carried blanket configuration uncertainty. The
remaining failures covered scoped refusal, component boundaries and an
unrecognized directive.

Offline `go list` found the exact local import in all fourteen valid directive
fixtures. The Go 1.27.4 executable matches the COV-M3 pin,
`05f88ad8cc1e19f455104bd936e255e9ac9acf7b7725df96fb59e7260b425252`.
The `ignore` fixture imports a package placed in a directory
excluded by the directive's pattern. The reader fixture matrix also covers ten
malformed inputs, nine scoped refusals or external fallbacks, and the workspace,
vendor and nested-module controls. The mixed-import golden preserves the
unaffected local directory edge and the line-scoped refusal for an existing
repository-local replacement. A CLI run over that fixture produced the same
file record with no stderr output.

The existing context refusal fixture now replaces the imported module. The
positive unrelated-replacement fixture proves the local import remains usable.

The round-two baseline reported complete in ten additional controls. Four
offline native checks rejected conflicting replacements or malformed GODEBUG
defaults. The file-proxy control placed a competing transitive provider in an
isolated cache. Offline `go list` reported an ambiguous import with `go 1.16`
and with the `go` line omitted. The reader now withholds those local provider
claims. Both native and reader controls resolve the local import in a legacy
module without requirements and in the modern module fixture.

Round three reproduced seven more native refusals with synthetic fixtures.
The active GODEBUG table comparison excludes comments and matches all 51 keys
in the pinned oracle. Replacement destinations are checked for selected direct
roots after exclusions and version-specific precedence. Native controls also
resolve with inactive replacements, an unselected version, distinct
destinations and a matching remote major version. The reader withholds a local
edge for an import with a dotless first component. The `fmt` and `net/http`
fixtures show the standard library can supply the same import as such a module.
Native and reader controls both resolve the dotted-domain local import.

Round four adds the manifest-derived `go` root and any explicit `toolchain`
root to the destination check. Pinned Go rejects a shared replacement between
either of those roots and an explicit requirement. An unused `toolchain`
replacement remains inert. Remote replacement validation checks the
destination's path major against the version. Native Go still resolves the
local import with an unused replacement to a dotless path, and rejects the
wrong-major control.

Round five reads module versions before the parser can normalize them. An
offline native control confirms version lookup for `v1` in both replacement
positions and in require, exclude and retract directives. The reader keeps
the resulting local claim incomplete. The canonical dotless replacement and
canonical pseudo-version controls still resolve the independent local import.

The Go 1.27.4 oracle cannot grade a module requiring Go 1.28. Both the old reader
and round two reported a complete local claim for that control. The reader now
records `unsupported-construct` with toolchain evidence needed when the floor
exceeds the oracle's pin. Runtime edges and third-party pins remain GOD-2's work.

The complete touched package passed under the race detector with native controls
enabled. The CLI dependency JSON, narrow output, schema golden and path-filter
tests also passed under the race detector. GO-D3's version hypothesis and
both-pool admission are measured in later rows. Go dependency reading still
requires explicit trust.

```sh
FATHOM_COV_GO_CONTROL=1 go test -race -count=1 ./pkg/lang/deps
fathom-lang deps -trust-unmeasured go path/to/file.go
```
