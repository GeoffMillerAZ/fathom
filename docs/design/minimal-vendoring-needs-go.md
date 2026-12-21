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

The narrowed complete set for a same-module directory provider (round 4 of the build, issue 430). The view reads complete only for a consumer with no `-consumer` flag, no native file in a needed directory, no `replace` line in the module file, and no `go.work` file or `vendor/` directory at the root. Everything else reads not complete with one `outside-complete-set` stopper per reason, whose detail names the reason. Complete covers the tree: a module outside the tree that a target ended in is listed under `outside_modules` with the first file and line that reached it, and is not read, so a package of it that imports a package of this module back is not seen. The toolchain also finds a `go.work` file above the root, or one `GOWORK` names. The view checks the root workspace marker. The module-provider extension below has its own complete set.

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

The needs reader runs no tool. Its directory reads stay inside the consumer root and the one sibling provider root when selected. The only named file inputs are `-declared` and `-package-record`, through the opener specified below. Source reads do not follow symlinks. The record opener refuses a symlink. Reads are bounded and the bounds are stated in the output. The preparing command alone runs strict `go mod vendor` on a disposable copy and reads Go's environment metadata. It runs no build, test, tidy or other tool. The gates use generated fixtures and run offline.

## Go package records for module providers (T189)

A record applies to the exact target of an admitted local replacement selected by `-provider` or, in LX-67g, by `-provider-module`. A directory of the consumer's own module retains its current reading. Supplying a record for that directory adds the inapplicable-record stopper. Reports for that directory without the flag retain their existing bytes. `NeedsSchemaVersion` is 1. G7 compares LX-67g without the flag against the landed LX-67c on identical inputs.

### Invocation and preparation

```text
fathom-lang needs -root DIR (-provider PATH | -provider-module MODULE) [-package-record FILE]
fathom-lang prepare-package-record -root DIR (-provider PATH | -provider-module MODULE) -go ABSOLUTE-BINARY -out FILE
```

The commands use the same selector and replacement resolver. `-provider-module` is available when LX-67g ships. Preparation requires a module provider. The caller explicitly chooses the Go executable. Repository configuration cannot choose it. The preparer runs it directly through argv, with the existing command cancellation and exit conventions. Misuse exits 2. A failed preparation exits 1 and reports the toolchain's diagnostic on stderr when available. Success exits 0 after publishing the file. `needs -no-tests -package-record FILE` is misuse.

Resolve the caller roots, output parent and temporary parent before creating anything. Refuse an output that resolves inside either root and a temporary parent that would place a copy or the vendor output inside either root. Keep the resolved output parent pinned through publication. Inspect the final directory entry relative to that parent without following it, once before preparation and again before publishing. An absent entry or an existing regular file is eligible. Any existing final symlink is refused regardless of its target, including a dangling link, an in-root target or a target outside both roots. Other irregular entries are refused. If either check fails, leave the entry and any symlink target untouched. Publish by renaming within the pinned parent so the operation cannot follow a final symlink to a target. The invocation requires exclusive use of its output name during publication. For LX-67c, copy the consumer into a private `consumer` directory. Its in-tree provider and other followed replacements remain at their original relative paths. For LX-67g, also copy the one sibling target as a separate root, at the relative path written in the consumer's module file. Lay out both in the private temporary directory so that the original replacement spelling resolves to the copy, including any relative directory components it traverses. An overlap, unsafe traversal, unmapped local replacement or third root is refused. Copy confined local targets even if their directive remains a stopper for the reader. Keep inactive replacements, the root vendor directory and the root workspace marker in the copy. Those inputs do not confer eligibility for a complete reader report. Keep both module files and checksum files byte-for-byte. The temporary vendor output is a separate directory outside the copied consumer and provider. Its path cannot coincide with a copied replacement. Remove the temporary directory on success, failure and cancellation.

The executable runs from the copied consumer. It reports the effective environment with `go env -json`. The preparer requires empty effective `GOFLAGS` and records the toolchain's `GOVERSION`. Run exactly `go mod vendor -o <temporary-output>` in strict mode with `GOWORK=off` and `GOTOOLCHAIN=local`. The preparer sets no proxy and no module cache. This is the standalone, operator-invoked preparation exception under T189. Automatic Go invocations retain ADR-083's offline policy. The preparer checks the effective environment and the copy's `go.mod` and `go.sum` before and after the run, including whether either file exists. An unsuccessful command, changed input, invalid or missing strict list, exceeded bound or failed cleanup leaves the requested output untouched. Read the strict list and prepare the complete bytes before cleaning up the temporary runs. Then publish through a private temporary file beside the requested output and rename it atomically. Any pre-existing file remains untouched until that rename succeeds. Derive the input digests from the exact copy pass and recheck the caller's input digests before publication. A concurrent change that the recheck finds refuses publication.

### Record bytes and offline binding

The record is one UTF-8 JSON object ending in LF. Schema 1 fields are `schema_version`, `provider_module`, `toolchain_version`, `go_env`, `vendor_mode`, `root_digests` and `modules_txt`. `vendor_mode` is `strict`. `modules_txt` is standard padded base64 of the exact file bytes, preserving every header, annotation, package row, newline and replacement-only footer. `go_env` contains only the following fixed projection, keyed by effective Go setting name. The complete maps from the two `go env -json` calls stay in preparer memory. Compare them before and after preparation in their private normalized form and report the name of a changed setting without dumping the map. Check privately that `GOMOD` names the copied consumer's module file.

| Record form | Effective settings |
|---|---|
| Verbatim checked strings | `GOVERSION`, `GOOS`, `GOARCH`, `GOFLAGS`, `GOWORK`, `GOTOOLCHAIN`, `CGO_ENABLED`. Version and target values use Go's version and target token forms. The other values are closed by the checks below. |
| Domain-separated SHA-256 of normalized value | `GO111MODULE`, `GO386`, `GOAMD64`, `GOARM`, `GOARM64`, `GOMIPS`, `GOMIPS64`, `GOPPC64`, `GORISCV64`, `GOWASM`, `GOEXPERIMENT`, `GOFIPS140`, `GODEBUG`, `GOMOD`, `GOROOT`, `GOPATH`, `GOMODCACHE`, `GOENV`, `GOCACHE`, `GOTMPDIR`, `GOTOOLDIR`. These bind effective selection and local Go locations without publishing their values. |
| Fixed literal `redacted` | `GOPROXY`, `GOSUMDB`, `GOPRIVATE`, `GONOPROXY`, `GONOSUMDB`, `GOINSECURE`, `GOVCS`, `GOAUTH`, `GOCACHEPROG`, `GOPACKAGESDRIVER`, `AR`, `CC`, `CXX`, `GCCGO`, `PKG_CONFIG`, `CGO_CFLAGS`, `CGO_CPPFLAGS`, `CGO_CXXFLAGS`, `CGO_FFLAGS`, `CGO_LDFLAGS`, `GOGCCFLAGS`. These can contain credentials, private routing or arbitrary commands and flags. Their actual values participate in the private before-and-after comparison. Publish neither values nor digests of these settings. |
| Excluded from the record | `GOBIN`, `GOEXE`, `GOHOSTOS`, `GOHOSTARCH`, `GOTELEMETRY`, `GOTELEMETRYDIR`, and unrecognized keys. The known exclusions describe the host or install and telemetry locations. An unrecognized key stays private until a schema review classifies it. |

Hash the exact UTF-8 bytes of `fathom-go-env-v1`, NUL, the setting name, NUL, and the normalized value. Store lowercase hex. An absent digest-listed setting is omitted. An empty value that Go did report is digested as empty. Require `GOFLAGS` to be present and exactly the zero-length JSON string before and after vendor, and retain that exact field in the record. Missing, whitespace-only, nonempty and redacted `GOFLAGS` all fail. Require `GOWORK=off`, `GOTOOLCHAIN=local` and `CGO_ENABLED` equal to `0` or `1`. The offline reader validates the public projection's allowed keys and forms and checks `GOVERSION` against `toolchain_version`. It cannot recheck the private routing values or the sources a cache or proxy supplied. Those remain part of the producer's attestation. An effective local or build-setting change alters its public binding where published as a digest or verbatim. Selection also remains bound to the unchanged module and checksum inputs and successful strict preparation.

Before private comparison or hashing, replace every occurrence of the exact resolved temporary arena prefix followed by a path separator, list separator, space, tab, quote or end of value with `@scratch`, preserving the suffix and any surrounding syntax. Apply this to composite values as well as simple paths, including each scratch entry in a path list or a flag string. Leave other strings and spacing unchanged. Different random arena names therefore produce the same public bytes for identical preparation inputs. Encode the fixed fields in the order above and environment keys in byte order, with no pretty-print, timestamp or working-directory identity. Record `consumer` and, for a sibling, `provider` root digests. An in-tree provider shares the consumer digest. The report's record hash is SHA-256 of the exact JSON bytes read.

Use the same rooted walk for copy, digest generation and offline verification. Start at each acquired root. Walk through nested modules, all-tag and ignored Go files, `testdata`, hidden and underscore directories, and directories that the needs traversal merely passes through. File paths and directory entries participate even where source traversal would skip them. Exclude only the administrative VCS entries `.git`, `.hg`, `.svn` and `.bzr` from this projection and the copy. A replacement or input reference into excluded metadata is refused. Stream every regular file in this projection, including every `go.mod` and `go.sum`, Go sources, native inputs, embed targets and ordinary files. Digest symlinks as link text obtained without following the link. The preparer reproduces a relative link only after resolving its complete chain against the copied inventory and checking that traversal stays inside the copied roots. Check path elements in order before applying parent steps. A confined dangling link stays dangling. Refuse absolute or escaping links, loops and non-link irregular entries in the copy. The toolchain can only follow a reproduced link to an input of the copy. The needs reader continues to refuse a symlink as a source or package target. A local replacement that the reader does not follow keeps its stopper. Its contents still fall under the digest walk if it points inside an acquired root. No target outside the admitted roots is opened for hashing.

For each root, start a SHA-256 stream with ASCII `fathom-needs-root-v1` and NUL. Enumerate descendants in bytewise order of slash-separated, root-relative path. Include directories, including empty ones. For each descendant append one byte of kind (`d` for directory, `f` for regular file, `l` for symlink), an unsigned 32-bit big-endian path length, raw path bytes, an unsigned 32-bit big-endian permission mask (low nine bits) and an unsigned 64-bit big-endian content length. Append the exact file bytes for a regular file or the raw link text for a symlink. Link permission mask and directory content length are zero. Reject names that cannot be represented as confined slash-relative paths on the running platform. Store the resulting digest as 64 lowercase hex digits. Lengths separate paths and content unambiguously and the root slot separates independent roots. A rename, addition, removal, kind or permission change changes the stream. In particular, removing or adding a nested `go.mod` changes its record, while changing a Go file under `testdata` or in a passed-through directory changes the bytes even when the tree reader never selected that file. Root `go.sum` absence and an existing zero-byte file have different streams. The copy preserves this projection and its file permissions under the confined-link rule. It does not carry host-specific timestamps.

The record cap is 8 MiB of JSON as read. The digest and copy cap is 1,000,000 entries across the roots, 512 MiB per regular file and 16 GiB of total file bytes. Read at most one byte beyond any byte cap, account for directories and run within the command context. A count above the cap, interrupted walk, unrepresentable path, unreadable input or short read invalidates the entire binding. These limits are independent of the existing needs walk limits. The digest reads stream with bounded buffers. Preparation uses a two-minute default deadline, with the same positive `-deadline` option as `needs`.

Decode exactly one record, require the schema and its required fields, reject repeated or unknown fields and trailing data, and validate the metadata of strict mode, provider identity, toolchain/version agreement, empty effective `GOFLAGS`, workspace off and local toolchain. Check all root digests. Parse the whole list in order. Package rows belong to their current module header. Keep replacement-only headers distinct, even when they name another version of a module that also carries packages. The reader compares no module versions. Only rows whose enclosing module is the nominated provider seed directories. Validate module and import path element boundaries. The exact provider import maps to its root and any subpackage maps to its literal suffix. The directory must exist inside the provider, lie in the nominated module and be reachable without symlinks. Repeat the digest check after expansion before serving a complete record-backed report, so an observed change during the read stops the report. Preparation and reading assume stable inputs and a trusted producer. The digest is a staleness check.

### The opener and completeness

Use one caller-file opener shared by `-declared` and `-package-record`. It is separate from root acquisition. Open each supplied path at most once and send bounded bytes and, for records, the open result or typed failure to the supervised reader. The child receives no caller-file path to reopen. Record acquisition checks every path component without following a symlink, opens the final entry without following a symlink and checks regular-file type on the descriptor before reading. Use descriptor-relative no-follow traversal where required to make the check atomic with acquisition. An unsupported safe open fails closed. Temporary path-component handles support the one named-file open and do not admit directory roots or enumerations. `-declared` retains its existing command diagnostics and input behavior. The G5 recorder wraps both root acquisition and the shared caller-file opener, recording the kind, requested path and result of each acquisition. Its guard shows that a second file beside the record is unopened. The preparer is a different command with its own copy and output boundary.

With a module provider and no record, reaching an outside package adds `package-record-required` at the first such site. A closure confined to the owned roots and the standard library can still read complete. A trusted record lifts only that particular stopper. Existing stoppers under T174 and T178 still apply, including the root vendor and workspace markers and native-file rules.

With a trusted record, seed every provider directory in the list and expand it using the same admitted-file traversal as a tree-reached directory. Follow imports, embeds, linknames, cgo and native includes through the existing rules. Apply every resulting stopper. A record seed gets a synthetic package-row reason tied to its list line. Keep ordinary tree reasons for sites the tree can witness. Check coverage at each provider-targeting import and tool line, including those discovered during expansion. An absent target by such an edge is a disagreement. When the only reaching kind is an explicit `-entry` or linkname, issue its own stopper. If an import or tool also reaches that directory, use the disagreement stopper for that route.

| New stopper code | Trigger |
|---|---|
| `package-record-required` | A module provider's closure reaches an outside package without the flag |
| `package-record-inapplicable` | The flag names a record for a same-module directory provider |
| `package-record-unreadable` | A named record cannot be opened or completely read |
| `package-record-symlink` | A linked component on the named path prevents acquisition |
| `package-record-not-regular` | The opened descriptor is not a regular file |
| `package-record-open-unsupported` | The platform cannot acquire the named file with the required no-follow checks |
| `package-record-size-limit` | The record exceeds its JSON byte cap |
| `package-record-malformed` | The JSON is malformed or truncated, fields are incomplete or repeated, or manifest syntax is invalid |
| `package-record-schema` | The schema version is unsupported |
| `package-record-environment` | The record fails strict preparation metadata checks |
| `package-record-provider` | The provider module identity differs |
| `package-record-binding-input` | A required digest input cannot be represented or safely read |
| `package-record-binding-limit` | The digest walk crosses an entry, file-size, total-byte or time limit |
| `package-record-stale` | Root digest mismatches, including a change detected after expansion |
| `package-record-row-outside` | A provider row maps outside the provider's owned module or requires following a link |
| `package-record-row-missing-directory` | A confined provider row names a directory that does not exist |
| `package-record-tree-disagreement` | A provider directory reached by an import or tool line is absent from the list |
| `package-record-entry-unlisted` | An unlisted provider directory is reached only by an explicit entry |
| `package-record-linkname-unlisted` | An unlisted provider directory is reached only by linkname |

Emit `package_record` with fields `sha256` and `schema_version` on a report complete by a record. Omit it without a record. Complete then means: the tree and the record agree, as attested by the record's preparation on the toolchain it names, for the build list of the root module file with the workspace off, over every build tag but `ignore`, tests of dependencies left out. The reader cannot see a cache or an upstream source that changed, and cannot derive the list again.

### Preflight and proof

R6 comes after review of this design. Replay the held LX-67c tree reader on all 47 subjects, apply each strict list with the record rules above, and file the predicted verdicts, remaining codes, truth and unused directories, disagreements, and tool and linkname reach coverage. Include the four subjects without graded lists and Vault, treating the replacement-only footer under the reader rule. Build only if at least three predicted-complete subjects each have ten truth directories and one unused package directory, with at least 75 truth directories pooled and zero record/tree disagreements. File the 12-subject sibling source preflight with delivery. It inventories the T180-R4 stoppers with native-file witnesses first and assesses G1, including the two-subject, 20-directory back-only floor. Prometheus Operator is necessary for that floor. LX-67g waits for LX-67c review PASS.

A1 on a record-backed report grades the Go list and the reader's reading, mapping and expansion of it. It proves less about the tree reader than T174 A1 did. A1t pairs every trusted-record subject with its no-record report. Every tree directory is in native truth or has the reader's all-five exclusion explanation. A2 applies that rule to tree directories, and uses the T187 witness script for record-only extras. A3 grades both modes across the pool. Crossplane demonstrates the two restored directories with the whole provider. Vault is the narrowing control if its remaining stoppers allow completeness. A3 includes the twelve R7 e controls, at least five of each. A4 adds the two back-import follow kinds from R7 f, at least ten of each, with distinct per-case local proxies and the preparing command as the record producer. Native five-platform package evidence remains the oracle. Keep the missing consumer requirement stop, the T178 follow cases with records, and the two-root-only verdicts without records. T197 and T204 amend A6 as specified below. A5 keeps the T189 baseline; its new receipts bind the revised candidate. G2 through G8 follow R8, including G4 equality with the same record, G5's one-file boundary, G6's generated follow kinds and G7's no-record parity.

Gate fixtures set `GOENV=off`, `GOFLAGS=` empty, `GOWORK=off`, `GOTOOLCHAIN=local`, `GOSUMDB=off`, `GONOPROXY=none`, `GONOSUMDB=none`, `GOPRIVATE=` empty, `GOINSECURE=` empty, `GOAUTH=off` and `GOTELEMETRY=off`. Use an isolated GOPATH, GOCACHE and GOMODCACHE. Start with `GOPROXY=off` and use a single `file://` proxy with no fallback for a fixture that needs modules. Native receipts use cgo enabled, read-only module mode and the five fixed platforms. Exercise the normal CLI and supervisor, path and file bounds, replacement layout, copied-input and output-path safety, atomic failure and offline open recording. P1 through P4 use the 47 in-tree subjects for LX-67c on the pinned Go versions and filled cache with no network. P1 compares strict provider rows, P2 checks the single genuine strict failure, P3 seals Git status and module inputs at both roots before and after, and P4 checks two identical records prepared in different scratch arenas. The T197 and T204 amendment below specifies the added generated P2 proof and the separate sibling assignment. Alongside it, a synthetic Go environment contains credential sentinels in proxy userinfo and query parameters, authentication and command settings, and a composite flag value. Compare the prepared records and inspect both raw and decoded fields for those sentinels. Require the fixed redactions, stable normalized path digests and exact empty `GOFLAGS`. The output-path negative control puts an existing final symlink outside the caller roots pointing to a file inside. It requires a failed preparation with the symlink entry, its target bytes and the root seals intact. These are delivery proofs, alongside the required release note and review. They confer no grade at design review.

## T197 and T204 amendment for LX-67c

The frozen gopls-mcp pin replaces `golang.org/x/tools` with `./tools`
beside the nominated provider `./gopls`. The target and all nine
restored package directories lie outside the provider root. R3 affects
zero of the 17 complete reports. T204 lifts the path hold and withdraws
gopls-mcp as the required public stopper case. Regrade it under T197-R6
like any other complete subject, starting with the paired load check.
Count it toward A1 only if it is graded and passes. The older paired
failure showed the effect of the old reducer omitting `./tools` and
confers no grade. The delivery and change note state that the public
panel contains no case of the new stopper.

### Local replacement boundary and generated controls

On an otherwise admitted module-provider input, inspect every local
replacement in the consumer's module file before following packages.
Compare resolved directory paths by component. For a module distinct from
the consumer and the nominated provider, a target equal to or below the
provider root emits `local-replacement-under-provider`, naming that module
and the authored directive location. The same rule applies at any depth,
with and without a record, even for an unused replacement. Its directories
do not enter the needed set through tree traversal or record expansion.
Existing symlink, unsafe path and external-target rules still apply.
Targets elsewhere inside the consumer tree retain the current follow
behavior. The existing outside-both-roots stopper continues to govern the
held sibling layout.

Under T174-R3 a, a selector strictly inside an ancestor replacement is
an input error for both commands. Two local replacement lines resolving
to the nominated target also give an input error in both commands.
Selector admission precedes the R3 check, including for the equal-target
case. The identity in the target's module file does not break that tie.

Run at least five cases per stop shape. The second module is reached from
the consumer, reached only from the provider, reached only through an
outside module, nested two levels inside the provider, or unused with
its requirement present. Every record comes from the actual preparing
command. Test both evidence paths for each shape except the outside-only
shape, which requires a record-backed case. Add at least five
equal-target cases that produce the input error in both commands, and at
least five ancestor cases. Add at least five positive cases with a
second replacement outside the provider root. The positive controls keep
one provider package directory out, match the strict provider rows, and
pass the paired dependency load check.

The old nested-follow A4 kind becomes a stop kind with at least ten
cases. The second-local-replacement follow kind places the target outside
the provider root. A4 consequently loses the nested-follow proof. The A5
public dependency and same-module no-local-replace comparisons retain
their baseline and scope. The changed verdict of an in-scope nested
replacement is recorded separately. G7 compares the eventual sibling
candidate's no-record reports with the LX-67c version that lands, including
the nested replacement stopper. LX-67g remains held.

### A6 proof for LX-67c

Each reduced tree starts from an exact copy of the original. Remove
only files belonging to provider package directories outside the needed
set. Preserve every module file, every file outside the provider root and
any retained descendant package under an omitted parent. Use exact
provider-relative directory identities. File the file list and digests
for both trees. The lane may skip the paired commands only when both
inventories are identical. This proof covers the removal of provider
package directories. B9's broader retained-file claim remains distinct.

Use the subject's pinned Go executable and a filled cache in the same
recorded offline environment for both trees. Use `GOWORK=off`,
`GOTOOLCHAIN=local`, `GOPROXY=off`, `GOSUMDB=off` and empty
`GOFLAGS`. Run `go build -mod=readonly`, `go vet -mod=readonly` and
`go test -mod=readonly -run '^$' -exec /usr/bin/true` on the same
consumer package arguments per tree. Select arguments on the original
for the platform, retaining test-only directories for vet and test.
Build configurations are darwin/arm64, darwin/amd64, linux/amd64,
linux/arm64 and windows/amd64, with cgo on for linux/amd64 under the
existing B9 setup. If a subject needs a second environment with its
libraries, record both and run the paired check once there.

On every complete report check `go list -mod=readonly -deps` on the
same consumer arguments, without `-e`, on both trees across those five
configurations. Record exit and diagnostics for each. A new reduced-tree
load error is a stop, including for a subject with no build grade. The
load check earns no build grade. Grade a subject only when the original
build passes on at least four platforms. Every original-passing command
must pass on the reduced tree. Record the first error and cause for
each excluded original command, and disclose the weaker evidence. List
complete subjects without build proof in the delivery and change note.
A3 still evaluates their truth. State the build false-complete count
over graded subjects only. A1 counts only graded and passing subjects
with ten truth directories or more and at least one omitted provider
package directory, with a minimum of three subjects and 75 pooled.

### Reader receipts and preparation failures

Regenerate paired reader reports, A1, A1t, A2, A3, A4, A5 and the controls
against the eventual new candidate. Carry P1 through P4 only if the
preparing executable digest is unchanged. LX-67c preparation covers
47 in-tree inputs and one genuine strict failure. This is weaker P2
coverage. The held sibling row owns the unread 12 and the second strict
failure, both disclosed in the LX-67c change note if it remains held.

Use five distinct offline preparation failures: missing module at the
fixture proxy, incorrect source checksum, imported package absent from
the fixed build list, newer required Go version, and an ambiguous import
present in two required modules. Stage dependencies with fixture-only
file proxies. Each case begins with an existing output record. Match a
cause-specific diagnostic from the actual pinned Go command running in
the copy. Record that invocation, nonzero exit and unchanged output
bytes. An early preparer refusal cannot count as one of the five.

The reader's I69 library boundary and automatic offline operation under
ADR-083 still apply. T197-R9's helper gate exception is conditional on
the E7 capacity reading and requires the selected vet and race receipts
from the lane and an independent integrator gate.


## Risks

- R1 Workspace and root vendor trees still produce stoppers. The record extension covers local replacement module providers. A same-module directory still has no evidence for imports that return from outside the tree (T189-R10).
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

None applies. The reading is computed from the tree and, when supplied, a strict Go package record. Native Go evidence grades the result.
