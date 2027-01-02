# The Language Library

Read a source file or a configuration file into symbols, references and declared facts from your own Go program or shell script, without a store, a daemon, an index, git or a network. The same extraction `fathom ingest` runs, with the level fathom measured for each dialect attached to every answer.

---

## When to use this

- You are writing a tool (a policy checker, a linter, a documentation generator) that needs to know what a Terraform, Go, Python, Dockerfile, YAML or Markdown file defines and references, and you do not want to run fathom's daemon to get it.
- You want to know how well fathom reads a language before you trust it: every `Result` and every dialect carries the measured level (L1 to L4, `none` or `unmeasured`).
- You have a format fathom does not read and want to add it as a data pack, or as a Go extractor, and prove it against goldens.

It is not a query engine. Nothing is stored, nothing is joined across files, and a symbol in one file is not resolved against another. For that, use the indexed tools in [coding-context.md](coding-context.md).

---

## Surfaces

| Name | Kind | What it gives you |
|---|---|---|
| `pkg/lang` | Go package | `lang.New`, `Reader.Extract` (one `Result` per file: dialect, symbols, references, unresolved references, facts, level, notes), `Reader.Dialects`, `WithDialects`, `WithExtractor`, `WithLimits`, `EnableCompilationCache` |
| `pkg/lang/cue` | Go package | `cue.Option()` links CUE and Timoni extraction. Without it `pkg/lang` links no `cuelang.org/go` and a `.cue` file reads `Skipped: not-linked` |
| `pkg/lang/iac` | Go package | `iac.ReadFile` and `iac.ReadModule`: the resources, data sources and module calls of Terraform, OpenTofu, CloudFormation, Pulumi YAML and Kubernetes YAML, each attribute with a path, a class, its references and a span (see Resource reads) |
| `pkg/lang/deps` | Go package | Direct file dependencies and typed unknowns from a repository `fs.FS` |
| `pkg/lang/langtest` | Go package | `CheckPack`: a pack's validation, required kinds and goldens, for pack authors |
| `pkg/lang/view` | Go package (provisional) | `NewIndex`, `Enclosing`, `EnclosingRange`, `Touched`, `Slice`: span lookups over one `lang.Result` |
| `cmd/fathom-lang` | Binary (stdlib flags only) | `extract`, `dialects`, `capabilities`, `resources`, `deps`, `pathfilters`, `boundaries`, `contract` and `catalog import`, printing the same facts as JSON for tools not written in Go |

---

## From Go

```go
r, err := lang.New()
if err != nil { /* a bad option or pack: the error says which */ }
defer r.Close()

res, err := r.Extract(ctx, lang.File{Path: "infra/main.tf", Src: src, Siblings: paths})
// res.Dialect, res.Skipped, res.Symbols, res.References, res.Unresolved, res.Facts, res.Level, res.Incomplete, res.Notes, res.Stop
```

- **Bytes and a path.** `Path` is repository-relative with forward slashes. `Siblings` (the other paths in the same repository) is optional: some classifications read it (an Ansible role, a Helm chart, a Timoni module), and `Notes` says so when leaving it out may have changed the answer.
- **Skipped, with a reason.** A file no dialect reads is not an error. `Skipped` is one of `binary`, `oversize`, `generated`, `ambiguous`, `unclassified`, `not-linked`, `busy` or `read-deadline` (see Reading hostile input), and a skipped file has no facts.
- **Incomplete.** `res.Incomplete` is true when an engine could not fully read the file, and `Notes` gives a one-line reason (a decode failure, or the budget a very large file spent, such as the grammar module's 64 MiB memory limit). A policy tool that must not pass a file it could not read should refuse on it. The tree-sitter dialects recover from a syntax error without reporting it, so `false` means no engine reported a failure, not that every construct was read.
- **Syntax diagnostics.** `res.SyntaxErrors` carries up to 50 parser observations with 1-based positions. A missing token carries its grammar name. A zero coordinate means the parser gave no position for it. `SyntaxErrorCount` includes observations beyond the saved 50. In Go, an empty non-nil slice records a completed check, and nil means syntax checking was unavailable. Both empty cases keep the nested `extract` JSON unchanged. Use `check` for a per-file cleanliness verdict.
- **Credentials.** The door is not a secret scanner. It follows one rule about which of the file's own text lands in a `Result`, and the rule fails closed. A `Signature` from a code dialect on a list a test holds (Go, Java, Python, JavaScript, TypeScript, C, C++, CUDA, C#, Rust, Kotlin, Scala, Swift and Dart, each of whose string and char literal forms opens with a quote character) is kept up to its first quote character (`'`, `"` or a backtick) and reads `***` from there on, and in JavaScript, TypeScript and Scala from its first `<` if that comes first (JSX text and XML literals open with `<`, so generics are over-masked; regex bodies are not covered, and comment text is left out before any cut), whatever a quote is (a C++ digit separator cuts too, and a Rust lifetime stays); a value written before the first quote stays. A `Signature` from any other code dialect (Ruby, PHP, Elixir and the rest) is empty. A `Signature` from a dialect that is no code (a manifest, a pipeline, a template) is empty unless the symbol's `Kind` is one whose `Signature` is a keyword or a declared name, and then it is cut at its first quote the same way, so a script's text is never returned. A `Fact` value under a credential-looking key (password, secret, token, apikey, credential, private_key) reads `***`, as does a literal a fact value binds with `=`, `:=` or `:`; other `Fact` values are returned as written. The userinfo of a URL, with or without its scheme, is dropped wherever it lands, without changing the URL's host. `Notes` carry a reason and a line, never the file's text. A name, a reference target and any value the rule does not name are returned as written, and an image reference or a module source is read from `Reference.To`.
- **Limits that refuse.** A parser that recurses on nesting is handed no file nested past 10,000 levels, and a few parsers refuse a shape that cost them hours (a template that melds past a budget, a TOML document of 40,000 keys or a table header of 64 segments, a proto file with a bracket open at its end). Those files read `Incomplete` with the reason. No other shape is promised refused, or bounded in time or memory, in process: see Reading hostile input. A panic in an extractor is one file's `Incomplete`, not the batch's end.
- **References.** `Reference.To` is the target as the dialect writes it (with a URL's userinfo dropped), and `ToKey` is the `Key` of the one symbol of the same file it names, empty otherwise (another file, an ambiguous name). `Edge` is the relation the dialect declared (`ref`, `depends_on`, `uses`, `references`), `call` for a call, and `reference` for a document dialect that declares none. `Lines` lists recorded call sites, including repeats on one line. `Line` gives the first position or zero if the reader has none.
- **Calls without a file key.** In C, C++, C#, Go, Java, JavaScript, Python, Rust and TypeScript, `Reference.ToKeyReason` explains an empty `ToKey` on calls. `no-file-match` means no symbol key or name in this result equals the target. `ambiguous-file-match` means multiple symbol positions matched. A bare method call may have a qualified declaration in this very file. Use these reasons to investigate a join, never to diagnose a missing declaration. The optional JSON field is `to_key_reason`. In the SQL kit, join `rows_reference` to `rows_site` by path and reference index to count the occurrences for each reason.
- **Tool references without a file key.** CloudFormation, Compose, Dockerfile, GitHub Actions, Helm, Kubernetes, Kustomize and Terraform use the same exact-match reasons. A Dockerfile `external-image` skips the stage lookup. An output and a resource with the same name in CloudFormation can yield `ambiguous-file-match`. A `strategy-target` skips the file join. Read `strategy` for how to look up the target, such as `repo-path` for a Kustomize resource. Use `links` to check the outcome in the tree. A strategy can succeed even with an empty file key.
- **`Canonical` and `Kind`.** `Symbol.Canonical` is a closed cross-dialect vocabulary that only grows, and is compatibility surface. `Symbol.Kind` is each dialect's own name (for example `TerraformResource`) and changes as a language improves: do not branch on a `Kind` across dialects.
- **Concurrency and determinism.** A `Reader` is safe for concurrent use. Equal inputs give byte-equal JSON.
- **Opt-in caches.** The library opens no socket. By default it writes no files. `lang.EnableCompilationCache(dir)` keeps compiled grammars in one private directory. `lang.OpenResultCache(dir, identity)` keeps complete file readings for a known reader. Use `cache.Extract(ctx, reader, file)` for one read or pass `lang.WithResultCache(ctx, cache)` to a tree view. A nil cache requests an independent read.
- **Limits.** Files over 2 MiB are skipped. `WithLimits` may lower the limit, never raise it.
- **Context and the deadline.** `Extract` checks `ctx` on entry and between a file's stages, and returns by `lang.DefaultReadDeadline` (30 seconds, lowered by `WithLimits`). A context that ends mid-parse returns its error at once and abandons the read. The deadline, the engine's own 10 second parse and query deadline and a grammar module's memory limit are the wall-clock and memory inputs to a `Result`: a slower machine can read fewer files fully than a faster one.
- **Dialect and Level.** `Dialect` is "" only for a skipped file. The JSON and TOML files no dialect claims are read by `generic-json` and `generic-toml`, which `Dialects` lists as unmeasured. `Level` is "" on a skipped file.

The runnable versions are the godoc examples on `Reader.Extract`, `Reader.Dialects` and `WithExtractor`.

### Markdown section fingerprints

For an admitted `.md` document, each ATX section carries a byte span,
a signature fingerprint over its level and raw heading text, and a body
fingerprint over its written body lines. The section ends just before
the next heading at any level. The body comparison drops line terminators
and edge blank lines. Empty bodies carry no body value.

A container, setext or empty heading withholds fingerprints for the whole
document. The same applies to `.mdx`, bare CR, VT or FF on a heading line,
a leading byte order mark and invalid UTF-8. The reader still reports its
incumbent headings when it can read the input.

### Packs and extractors

`lang.WithDialects(fsys)` adds a dialect pack (`dialects/<id>/dialect.json` with the queries and doc specs it names) to a `Reader`. It is merged with the built-in dialects, held to the same rules, compiled at `New` and refused whole with a `*lang.PackError` (a `Pack*` reason) when any rule breaks. `lang.WithExtractor(match, e)` registers a Go extractor under the same routing rules. A pack or extractor dialect always reads `unmeasured` in this version: no mechanism loads a reading for it. A pack may not take a file whose extension a built-in dialect owns (a glob of `**/*` still reads `.tf` and `.go` files with their own dialects), and is refused whole for a glob that is not a pattern, an empty tags query, a tags capture of a kind the manifest does not declare, an extension variant whose own query does not compile, and any file in a dialect directory the manifest does not name. Run `langtest.CheckPack` in the pack's own tests.

---

## From a shell

For repeated questions, set a private absolute directory outside all input trees.

```sh
fathom-lang find -root project -result-cache "$HOME/.cache/fathom-reads" New
fathom-lang links -root project -result-cache "$HOME/.cache/fathom-reads"
fathom-lang serve -root project -result-cache "$HOME/.cache/fathom-reads"
```

`-result-cache DIR` is optional on tree commands. It reuses completed
`lang.Reader.Extract` results for the same reader, options, path, bytes and
sibling list. Directory walks, dependency resolution, specialized parsers and
review confirmation reads still run. A build without a known version keeps
nothing. Keep the directory private. It holds symbol names, paths and other
file facts. Only the operator of `serve` can choose the directory at startup.
Requests cannot set it, and editor overlays stay in memory.

For a dense source file that reports `module-memory-limit`, try
`fathom-lang extract -module-memory 128MiB path/to/file.py`. The provisional
flag accepts 64 to 256 whole MiB on extract, at, outline, window, links and
inventory. Values above 64 MiB require one supervised worker and enough
`-max-memory` for the pool and parser overhead. The file size limit stays
unchanged. Archive, in-process, WASI and served reads cannot opt in.

### Command forms

```
fathom-lang extract [-root DIR] [-siblings FILE|-] [-walk] [-cache DIR] [-result-cache DIR] [-pack DIR]
                    [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE] [-in-process] [-rows] PATH...
fathom-lang extract [-root DIR] [-siblings FILE|-] [-walk] [-cache DIR] [-pack DIR]
                    [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE] [-in-process] [-rows]
                    [-git DIR -rev REV] PATH...
fathom-lang check [-root DIR] [-result-cache DIR] [-strict] PATH...
fathom-lang at [-root DIR] [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE] [-in-process] PATH:LINE[-END]...
fathom-lang window [-root DIR] [-size N] [-deadline DURATION] [-max-memory SIZE] [-module-memory SIZE]
                    [-in-process] PATH:LINE...
fathom-lang outline [-root DIR] [-format text|json] [-max-nodes N] [-skeleton] [-deadline DURATION]
                    [-max-memory SIZE] [-module-memory SIZE] [-in-process] PATH...
fathom-lang links [-root DIR] [-max-memory SIZE] [-module-memory SIZE] [-result-cache DIR]
                    [-jobs N] [-family ID] [-broken [-base OLD] [-sarif]] [-brief]
fathom-lang inventory [-root DIR] [-max-memory SIZE] [-module-memory SIZE]
fathom-lang rows [-engine sqlite|duckdb] [-file PATH]
fathom-lang facts [-root DIR] [-values]
fathom-lang sbom [-root DIR]
fathom-lang treedelta [-symbols] [-facts] [-graph] OLD NEW
fathom-lang find [-root DIR] [-jobs N] [-kind CANONICAL] [-dialect ID] [-max N] PATTERN
fathom-lang closure [-root DIR] [-reverse] [-depth N] [-kinds deps,links,order] [-deps-kinds LIST] [-go-config GOOS/GOARCH/cgo0|cgo1]
                    [-trust-unmeasured ID] [-format json|dot] [-max-memory SIZE] [-any-build] PATH[#KEY]...
fathom-lang closure -root NAME=DIR [-root NAME=DIR]... [flags] NAME:PATH[#KEY]...
fathom-lang closure -reverse -go-packages [-root DIR] FILE.go...
fathom-lang cycles [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST] [-trust-unmeasured ID]
                   [-max-memory SIZE]
fathom-lang paths [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST] [-trust-unmeasured ID]
                  [-max-memory SIZE] A B
fathom-lang affected [-root DIR] [-kinds deps,links,order] [-deps-kinds LIST] [-go-config CONFIG]
                     [-trust-unmeasured ID] [-observed DIR] [-declared FILE] [-max-memory SIZE] PATH...
fathom-lang affected -keys [-toolchain VALUE] [-observed DIR] [-declared FILE] [-go-config CONFIG]
fathom-lang stoppers [-root DIR] [-reverse] [-kinds deps,links,order] [-deps-kinds LIST] [-trust-unmeasured ID]
                     [-max-memory SIZE] PATH[#KEY]...
fathom-lang schema NAME
fathom-lang resolve [-root DIR] [-expect FINGERPRINT] [-deadline D] [-max-memory SIZE] [-in-process] ADDRESS
fathom-lang mentions [-root DIR]
fathom-lang bisect [-predicate pinned|exported] DIR...
fathom-lang bisect [-predicate pinned|exported] -git DIR OLD..NEW
fathom-lang mutants [-root DIR] FILE
fathom-lang receipt [-declare ADDR]... OLD NEW
fathom-lang receipt [-declare ADDR]... -base DIR -diff FILE
fathom-lang cite [-root DIR] [-defines ADDRESS]... [-encloses ADDRESS:LINE]... [-imports PATH=TARGET]... [-occurs PATH:LINE=NAME]...
fathom-lang cite [-root DIR] -claims FILE
fathom-lang keys [-check FILE]
fathom-lang dialects [-pack DIR] [-json]
fathom-lang capabilities [-pack DIR]
fathom-lang resources [-root DIR] [-module DIR] [-values | -declarations] [-deadline DURATION] [-max-memory SIZE]
                      [-in-process] PATH...
fathom-lang deps [-root DIR] [-dialect ID] [-trust-unmeasured ID] [-any-build] [-export | -rows] PATH...
fathom-lang deps -build-context DIR [-root DIR] DOCKERFILE
fathom-lang pathfilters --map FILE [--root DIR] [--trust-unmeasured ID] [WORKFLOW...]
fathom-lang pathfilters -changed PATH [-changed PATH...] [--root DIR]
fathom-lang boundaries --rules FILE [--root DIR] [--strict] [--trust-unmeasured ID] [--sarif] [PATH...]
fathom-lang contract -catalog PATH [-source S] [-version V] [-kind K] [TYPE [ATTR]]
fathom-lang catalog import -dir DIR [-version V] [-licence SPDX] [-tool NAME] [-replace] <export.json | V=export.json>...
fathom-lang catalog import -dir DIR -region REGION [-spec FILE] [-licence SPDX] <schemas.zip>
fathom-lang catalog diff A[@VERSION] B[@VERSION]
```

A `gha.script.expression` fact (provisional) gives the line of each `${{ }}` in a `run` script or an
`actions/github-script` `script` input. Its entity is the step by position, such as `build/steps[2]`. Its value is one
class. `untrusted:` names the entries of GitHub's list of contexts an outside person can write. `indirect` reads `env`,
`steps`, `needs`, `inputs` or `matrix`, whose source is not followed, so it is not a safe verdict. `trusted` reads none
of these. `unknown:` carries the reason. The fact states no severity and prints no other expression text.

A `gha.workflow.trigger` fact (provisional) names one event that starts a workflow. For each `actions/checkout` step,
`gha.checkout.persist` reads `not-set`, `on`, `off` or `expression` from `persist-credentials`, and `gha.checkout.ref`
reads `not-set`, `literal`, `fork-head` or `expression`. `fork-head` means the ref or repository reads the head of the
pull request or of the triggering run. A value that cannot be read is an unknown. No fact joins the two into a verdict.

`facts`, `review`, `sbom` and `closure` carry a provisional `provenance`
field. In `sbom` it is the `fathom:provenance` metadata property, and
`closure -format dot` has none. It holds the reader identity, the binary digest
and, for each tree, the tree digest and the content digest of every regular
file in it. The command compares tree digests before and after reading.
When they differ, the affected tree reports `unknown: tree-changed-during-read`
and omits both the digest and input list. Use an immutable tree for replay.
An edit reverted between checks can go undetected. The identity digest
is unknown when the build names no released version. The binary digest differs by platform and is not part of the identity.

`deps` (provisional) adds a `coverage` list to each file, and `deps -rows` adds `coverage` rows: one record per edge kind with `scope`, `family`, `state` (`vouched`, `partial` or `unvouched`) and `grounds`. Only `import` can read `vouched`. `exec` has the ground `unsupported-construct`, and `build-input`, `config-ref`, `embed` and `include` have `unmeasured-reader` (`docs/bench/readings/library-platform/lp2-13-coverage.md`). A path that `deps -tree` skipped has a skip and no record.

A native JSON document carries `schema` (the name to pass to `fathom-lang schema NAME`) and `tier` (the schema’s stability, from `x-tier`). Older documents may omit either. In JSON Lines these fields appear on the header only. The tier of a symbol row still describes its evidence. Headerless streams, the flat dependency export and foreign formats such as SARIF and CycloneDX retain their original shapes.

`extract` prints `{"schema_version":1,"files":[{"path":...,"error":...,"result":...}],"schema":"extract","tier":"provisional"}`, `dialects` prints `{"schema_version":1,"dialects":[...],"schema":"dialects","tier":"provisional"}`. Both are JSON with the field names of `lang.Result` and `lang.DialectInfo`. PATH may be absolute or relative to `-root`. A file that cannot be read has an `error` and a null `result`, and the other files are still read. `extract` reads in a child process it supervises (see Reading hostile input). The output is compatibility surface for tools not written in Go: fields are added, never renamed, `schema_version` changes only with a break, and a change is a reviewed edit of the goldens under `cmd/fathom-lang/testdata/golden`. Exit 0 when every file was read, 1 when a file could not be read or the run failed, 2 on misuse (a bad flag, no PATH, an unknown command). The command links no CUE: a `.cue` file reads `Skipped: not-linked`, and a Go program adds CUE with `pkg/lang/cue`.

Use `extract -walk -root DIR` when classification depends on siblings,
for example a Helm template beside a chart. The directory itself may
be a symlink. The walk skips symlinks inside the tree and excludes
`.git`. Use `-siblings FILE` to supply the paths directly.

To read a tarball without unpacking it to disk, use `extract -archive source.tar`
(provisional). Give each root a distinct name when reading several tarballs.
Use `-out` for a resumable JSON Lines file.

```sh
fathom-lang extract -archive api=api.tar -archive web=web.tar.gz -out batch.jsonl
fathom-lang extract -validate-archive batch.jsonl
```

After an interruption, rerun the first command with the same executable,
inputs and reader settings. It checks complete rows before reusing them
and reads the rest again, including a cut final row. A damaged complete
row stops recovery. Keep the file for inspection and choose a fresh output
path. A complete older stream with only a footer digest still validates.
An unfinished one with undigested file rows cannot resume.

The validator needs only the stream. Use `-validate-archive -` for stdin.
It checks order, counts and digests. On success it prints, for example,
`files=10 errors=1 incomplete=0` and exits 0. Check those counts separately
for extraction failures. A corrupt, truncated or unreadable stream exits 1.
Combining validation with other options or paths exits 2.

For each new file row, `row_digest` is the SHA-256 of the exact JSON object
before appending that last field, including the closing brace and excluding
the newline. The footer digest covers every preceding byte including newlines.
These checks detect damage. They do not authenticate the writer.

In the `dialects` output each dialect also carries `cohort_state` and, when it has a table, `cohorts` (provisional): ranges of releases that share syntax, each with `id`, `from`, `to`, `constructs`, `oracle` and `state`. `lang.LoadCohorts` returns the same tables and `lang.CohortState` the dialect state. `lang.DialectInfo` does not carry them. A dialect with no table, or with any range not yet proven, reads `unmeasured`, which is not a claim of support. A release outside every range, older than the first `from` or newer than the last `to`, is in no cohort and reads `unmeasured`. `schema dialects` prints the schema.

`fathom-lang capabilities` prints a provisional JSON document with
`schema_version: 1`, the fact names, rollout rings, view declarations and
dialect rows. A fact carries its state, reason and any proof scope, measured
share and repository-relative citations. Check `readable` for default
dispatch and `runnable` before invoking a view. A planned view can have
proven prerequisites while its verb is still pending. Shipped views can
report incomplete results. The same fact entries are additive on
`lang.DialectInfo.Capabilities` and on each entry from `fathom-lang dialects`.
`verbs_without_view` names each verb that has no per-language view, with the
reason.
A view lists `needs` (every fact must hold) and may list `any_of` groups (each needs one applicable member and takes the lowest state among them). A dialect's view row may carry `evidence` (reading, reason, optional `cap` of `partial` or `unmeasured`), and a cap only lowers the derived state. Every capped cell names the open plan row that would lift its cap, and once an `any_of` view ships, each cell that reads `proven` or `partial` cites its reading.
A view fallback applies to reader dialects outside the generated dialect
table. When it lowers a view state, that state's evidence gives a reason
and the open plan `row` that would lift the cap. A dialect's `rows` state
follows its `read` state. Row export is a reshape of `extract`, and every
listed dialect's samples round-trip and keep the join rule under test.
Custom dialects report unmeasured facts. Capability metadata can change in
a minor release. The states are `proven`, `partial`, `ceiling`,
`unmeasured` and `not-applicable`.

The command below inspects one dialect's evidence without reading project files.

```sh
fathom-lang capabilities | jq '.dialects[] | select(.id == "typescript")'
```

Evidence rules live in [the LX-1 evidence input](../bench/readings/library-excellence/lx-1-evidence.json).
They cite published readings and named tests. Run `go generate ./pkg/lang`
after changing a cited measurement or evidence rule and review the generated
matrix. A range share is agreement on eligible matched definitions. A B4
share is the fraction of selected files read complete in the cited pool.

```
$ fathom-lang extract -root infra main.tf | jq '.files[0].result | {dialect, level, symbols: [.symbols[].name]}'
{ "dialect": "terraform", "level": "L3", "symbols": ["aws_s3_bucket.logs", "var.name"] }
```

Dockerfile reads include the source-local stage graph. `docker.from_stage`, `docker.copy_from`, and
`docker.mount_from` name an earlier stage when its index or alias binds. Ambiguous bindings, named contexts,
and unevaluated expressions have entries in `unresolved`. External base-image references retain their written target with an empty `to_key`. Build-context dependencies from `fathom-lang deps` remain detect-only.

```sh
fathom-lang extract Dockerfile | jq '.files[0].result | {
  image: [.facts[] | select(.key | startswith("image."))],
  stage_edges: [.references[] | select(.edge | startswith("docker."))],
  unknowns: .unresolved
}'
```

The `image.*` facts keep the source's registry, repository, tag, and digest. Omitted parts are blank. The pin
classes are `digest`, `tag`, `untagged`, `none`, and `unknown`. Image substitutions that read declared ARG
defaults have class `defaulted`. Other value classes are `literal`, `expression`, and `unknown`. ARG and ENV
facts expose variable names, stage ownership, and value classes. Heredocs carry the inline file name and
body line range, with tab stripping and expansion flags.

Kustomize source reads expose indexed `kustomize.*` facts for resources, bases, components,
patch target selectors, name and label transformers, and replacements. Each declaration carries its
source line. Remote resource paths, Helm charts and custom generators carry an explicit unknown reason.
Patch bodies and literal replacement values stay out of the new facts.

```sh
fathom-lang extract overlays/sample/kustomization.yaml | jq '.files[0].result | {
  declarations: [.facts[] | select(.key | startswith("kustomize."))],
  unknowns: [.unresolved[] | select(.edge | startswith("kustomize."))]
}'
```

`at` (provisional) answers which symbol holds a line or range, reading each distinct file once in the same supervised child as `extract`. It prints `{"schema_version":1,"queries":[{"path","start","end","status","enclosing","touched","complete","error"}]}` in argument order. `status` is `found`, `none` or `unknown`. `unknown` means the read cannot decide: a symbol with no end line may hold the range, the read is incomplete or skipped, or the file is TypeScript, TSX or JavaScript and its grammar could not fit part of it (`syntax_error_count` above zero), so the reader may have missed a declaration on any line (`view.UnfitSyntax`, LX-53b). Then `enclosing` is the best candidate or null, and `complete` false says `touched` may be missing symbols. For a range, `enclosing` is the innermost symbol holding the whole range. No source text is printed. LINE and END must be at least 1 and END not below LINE, else exit 2. Other exit codes are those of `extract`. The shape may change in a minor release until the LP-8 readings pass and one release has shipped.

```
$ fathom-lang at -root infra main.tf:2 main.tf:1-5 | jq '.queries[] | {start, end, status, enclosing: .enclosing.key}'
```

From Go, `pkg/lang/view` gives the same answers over one `lang.Result` (`view.NewIndex(r).Enclosing(line)`, `EnclosingRange`, `Touched`, and `view.Slice` for the bytes of a symbol's lines in your own source). It is provisional too. A consumer of `view` links one package more than a consumer of `pkg/lang` alone.

`outline` (provisional) prints the shape of each file in place of the file: its symbols nested by span containment, reading each PATH in the same supervised child as `extract`. Symbols that share one line range are listed side by side unless one owns the other (a module, or a member named after its owner). The text form is a header `# PATH dialect=D level=L[ incomplete][ syntax_error_count=N][ skipped=REASON]`, one line per node, `LINE-END KIND NAME[  SIGNATURE]` indented two spaces per depth (`END` is `?` for a symbol with no end line, `KIND` is the canonical kind or else the kind), and a footer `# symbols=N references=N unresolved=N facts=N notes=N[ omitted=N]`. `-max-nodes N` drops the deepest level first, then the next, until at most N nodes remain, and the footer ends with `omitted=`. `-format json` prints `{"schema_version":1,"files":[{"path","error","outline"}]}` with `outline` null for a file that could not be read. An incomplete or skipped read still prints an outline, flagged in its header, so a consumer is told it may be partial. A TypeScript, TSX or JavaScript file whose grammar could not fit part of it carries `syntax_error_count` (JSON `syntax_error_count`, omitted when zero and for every other dialect): the outline is what the reader read, which may miss declarations, and its nesting does not say which symbol is innermost (LX-53b). Only strings the read carries are printed, never source text. From Go, `view.Outline(path, result, view.OutlineOptions{MaxNodes: n})` and `OutlineDoc.Text()` give the same bytes. The shape may change in a minor release until the LP-8 readings pass and one release has shipped.

`extract -rows` (provisional) prints JSON Lines in place of the nested document, with the same reads, flags and exit codes. The first line is `{"row":"header","rows_version":2,"schema_version":1}`. Each file has a `file` row, followed by its `symbol`, `reference`, `unresolved`, `fact`, `note` and `site` rows. Use `path`, `row` and `i` to identify a row. Reference rows use `to_i` and `from_i` for symbol positions in the same file, unresolved rows use `from_i`, and facts use `entity_i`. A null position means the reader lacks a unique binding. Each site has a `reference_i` for its reference and a nullable `line`.

A file read error produces a `file` row with `error` and `has_result: false`. `null_arrays` preserves the nested document's distinction between null and empty arrays. A `file` row carries `stop` when the nested result does, and omits it otherwise. In Go, `view.Header(schemaVersion)`, `view.Rows(path, errText, result)` and `view.WriteJSONLines` produce the same format. The row shape can change in a minor release while provisional.

`fathom-lang rows [-engine sqlite|duckdb] [-file PATH]` prints a SQL load script and views for a rows v2 export. The default engine is SQLite and the default input name is `rows.jsonl`. Run the script in your SQL engine. Check `rows_identity_duplicates` for repeated row positions before relying on the query views, and check each answer's `lower_bound` for incomplete evidence.

In SQLite and DuckDB, `q14_identical_go_bodies` returns each Go symbol in groups
of at least two bodies with identical LX-54a normalized tokens and at least
50 tokens per body. Each row has the symbol's `path`, `i` and `key`, the
body fingerprint, `body_token_count`, `member_count` and `lower_bound`.
Group by the body fingerprint and count. Use fresh `extract -rows` output
for Q14. If a body hash lacks a positive integer token count, the
view omits it and marks the remaining answers with `lower_bound = 1`. The view withholds results when row identities
conflict. Decide from the source whether the repeated body is worth
changing.

`treedelta OLD NEW` (provisional) compares two directory trees by path, content digest, executable bit and symlink target. It reports added, removed and changed paths, exact moves and groups of identical files. The command exits 1 for an incomplete comparison. Read `refused`, `skipped` and `residuals` before using the result to rule out changes. Its `tree_digests` name each root by `lang.DigestTree`, a SHA-256 over the root's regular files and symlinks by path, mode and content. The root `.git` entry is left out, so two checkouts of the same files digest the same. A root with a refusal, a residual or any other skip has `unknown` with that reason in place of a digest, and `not-read` marks the side that was never opened. Equal digests mean equal trees under that rule. An unreadable or partly listed root refuses the comparison. A skip other than a root `.git` entry, or a residual other than an oversize file, withholds every move. With `-symbols` (provisional) a `symbols` section (`view.TraceRenamedSymbols`) names the Go and Python declarations that moved between files by equal tokens, never intent. `renamed` lists those that changed their name inside one file with all else equal and a body of 20 tokens or more. A symbol gone from its old file with no proven new place or name is unknown, never deleted. With `-facts` (provisional) a `facts` section (`view.DiffFacts`) lists added, removed and changed facts per file, entity and catalog key template with both lines and no value. What it could not compare is in `facts.unknown`.
`treedelta OLD NEW` (provisional) compares two directory trees by path, content digest, executable bit and symlink target. It reports added, removed and changed paths, exact moves and groups of identical files. The command exits 1 for an incomplete comparison. Read `refused`, `skipped` and `residuals` before using the result to rule out changes. Its `tree_digests` name each root by `lang.DigestTree`, a SHA-256 over the root's regular files and symlinks by path, mode and content. The root `.git` entry is left out, so two checkouts of the same files digest the same. A root with a refusal, a residual or any other skip has `unknown` with that reason in place of a digest, and `not-read` marks the side that was never opened. Equal digests mean equal trees under that rule. An unreadable or partly listed root refuses the comparison. A skip other than a root `.git` entry, or a residual other than an oversize file, withholds every move. With `-symbols` (provisional) a `symbols` section (`view.TraceMovedSymbols`) names the Go, Python and JavaScript declarations that moved between files by equal tokens, never intent. TypeScript is not traced. A JavaScript move also needs a declaration that reads no name bound by its file and the same CommonJS or ESM setting. A symbol gone from its old file with no proven new place is unknown, never deleted. With `-facts` (provisional) a `facts` section (`view.DiffFacts`) lists added, removed and changed facts per file, entity and catalog key template with both lines and no value. What it could not compare is in `facts.unknown`.

`links` walks `-root` and emits versioned JSON with source-based cross-file candidates. Use `-family docker-compose` for Compose includes or `-family kustomize` for Kustomize file endpoints. Use `-family markdown` for the documents that name a file: a local link reads `linked`, `target-not-in-tree` or `directory-target`, with its `range` and whether it had a `fragment`. A fragment also gives an `anchor` link to a heading slug or HTML id, which is `linked`, `anchor-not-in-file` or unknown. Images are counted in `markdown_images` and not joined. Every link names its strategy and source line. A linked row can carry checks with the subject, name and outcome of each declaration comparison. An unknown link carries a reason and a null target. The CLI parses the bounded source in a supervised child. The walk lists skipped paths and identifies a wholly skipped directory with `subtree: true`. The default limits are 200,000 directory entries, 65,536 files, 512 MiB total, 2 MiB per file and 10 minutes. Exit 1 signals an incomplete tree read. An ordinary unknown link can appear in a successful report.

In a Terraform module directory `links -family terraform` also joins each `var.`, `local.`, `module.`, `data.`, `ephemeral.`, `action.` and resource reference to the block that declares it, with edge `references` and strategy `module-name`. `module.NAME.OUTPUT` also joins to the output of a local child module (strategy `module-output`). A name nothing declares reads `missing`, so `links -broken` shows what a rename broke. It is unknown where the directory has a file that was not read, a `.tf.json`, `.tofu` or override file, a remote child, or an output read inside `try` or `can`. `each`, `count`, `self`, `path`, `terraform`, `for` variables and `dynamic` iterators are no reference.

`links` also joins names inside one file, with the strategy `in-file-name`. In a GitHub Actions workflow or action these are `needs` entries, `needs.J` and `steps.ID` in expressions. In a Compose file they are `depends_on` and the named volumes, networks, secrets and configs a service uses. The target is the same file and the name. A name nothing declares reads `missing`, and `links -broken -base OLD` lists what a rename broke. A computed name is unknown. So is an undeclared name in a Compose file with `include`, `extends`, merge keys or an override beside it. A Compose file that is layered onto another with `-f` under any other file name is not detected.

Use `fathom-lang links -family manifest -root .` to follow the paths that
`tsconfig*.json` and `package.json` name: `extends`, `files` and `references`,
and `main`, `module`, `types`, `bin`, each `exports` target that starts with
`./` and `workspaces`. A path resolves from the folder of the file that writes
it. A moved base config or entry file reads `missing`, and `links -broken` lists
it. A package name in `extends`, a pattern that cannot be expanded or selects
nothing, and an ignored build output are unknown. So is an absent entry in a
usual output folder, such as `dist`, that holds nothing while a `scripts` entry
may write it (`built-output`). `include` globs are not links
(`docs/bench/readings/library-platform/lp2-175-manifest-links.md`).

Use `links -family cloudformation` for nested stack `TemplateURL` and
serverless application `Location` declarations. A local path resolves from
the parent template to one readable CloudFormation template in the tree.
A deleted local target can be missing. Remote, computed, ambiguous and
outside-tree locations stay unknown. The reader never downloads templates.

Kustomize resolves local resource and patch-file paths within that tree. Patch and
replacement object targets, remote inputs, generators and incomplete closures carry
explicit unknown reasons. The command does not run generators or render overlays.


Use `-family kubernetes` to join declared manifest names and selectors to the
objects and label sets present in the tree. Image fields share the Dockerfile pin
class and value class. A named `targetPort` of a Service (edge `target-port`)
links to each selected workload whose containers or sidecars declare the name. A
port name in an Ingress backend (edge `backend-port`) links to the Service that
declares it. A name none of them declares reads `missing` (`port-not-declared`),
so `links -broken` shows what a rename breaks. When neither side writes a
namespace, every match is read and a link is `candidate`. No match, a templated
label and an unread manifest read `unknown`. A manifest written as JSON is not
read. The incumbent Service selector uses the default namespace
when omitted. Other scoped references require a declared namespace. A dropped
expression can carry a note without making an otherwise readable document incomplete.


### Annotate search hits

```sh
rg --color never --no-heading -n -H 'Build' src | fathom-lang annotate
fathom-lang schema annotate
```

The command reads one `PATH:LINE[:TEXT]` record at a time and emits JSON Lines
in input order. A hit with exactly one witnessed file and line carries the
root-relative path, line, authored hit text and enclosure status. A found
enclosure includes the symbol's key, kind, span and signature. A complete
read with no enclosing symbol reports `none`.

An unresolved row has `status: "unknown"` and an error. Its text preserves the
entire input record, excluding its line terminator. If the record contains
invalid UTF-8, decode `input_bytes` from base64 for the original bytes.
Absolute spellings must name the acquired root at a directory prefix.
The command checks the remaining path components under that root before
reading any file. A written `..` component in that suffix yields
`unwitnessed-path`. Repeated hits on the same root-relative file reuse its read.
The command exits 1 if any row is unresolved.

### Partition a file

```sh
fathom-lang segment -root ./source-tree pkg/a.go
fathom-lang schema segment
```

`segment` (provisional) cuts a Go, Python, TypeScript or Markdown file into
header, symbol and gap regions of whole lines. Offsets are bytes from zero
with exclusive ends, and the regions cover the whole file. `status` is
`partial`, with reasons, when a region may hide a symbol. The Go SDK
equivalent is `view.SegmentFile`.

Each file also carries `lexical.spans`, the same bytes cut into `code`, `comment`
and `string` runs for Go, Python and TypeScript. A file that could not be read
that way is one `unknown` span with a reason. The Go SDK equivalent is
`view.ReadLexicalSpans`.
### Ask what two sides both changed

```sh
fathom-lang align -path pkg/a.go base.go ours.go theirs.go
fathom-lang schema align
```

`align` (provisional) classes each symbol and gap of one Go or Python file by
what two sides changed from a base. It prints addresses and byte ranges, never
file text. The Go SDK equivalent is `change.AlignFile`.

### Merge one Go or Python file by symbol

```sh
fathom-lang splice -path pkg/a.go base.go ours.go theirs.go
```

`splice` (experimental) prints the merged bytes when no symbol and no gap was
changed on both sides in different ways. Otherwise it exits 1 with one reason
from a closed list. It writes no file. The Go SDK equivalent is
`change.SpliceFile`, and `change.SpliceReasons` is the list.

### Find written symbol names

`find` reports symbols with exact or prefix name matches, or uses a shell-style glob when you pass a quoted pattern such as `'Build*'`. It can filter by canonical kind and dialect. Each JSON line names the logical path and carries the source symbol, including its span and signature. The final summary reports files read, skipped entries with their reasons, and whether matching symbols were omitted by `-max` (default 1000). A skipped name with invalid UTF-8 includes an escaped display path and base64 path_bytes. Find emits written name matches from complete file reads. Incomplete files remain in the skip summary. A TypeScript, TSX or JavaScript file whose grammar could not fit part of it keeps its matches and is listed under `unfit` with reason `unfit-syntax` (omitted when empty), whatever `-max` cut, when the `-dialect` filter admits it: a name missing there is not shown absent, and the run exits 1 (LX-53b). Check skipped paths and the dialect evidence before relying on coverage. Exit 1 indicates a failed or interrupted tree read, or a complete read that listed a file under `unfit`. The stream is provisional.

Go clients can call `view.ReadTree(ctx, fsys, options)`. The reader returns results in path order, with skip reasons for files it could not visit or admit. A directory skip covers its subtree. If a source fills the total byte budget before returning EOF, the reader records a byte-limit skip. Defaults are up to four workers, at most 200,000 inventory entries, 65,536 input files, 512 MiB in total, the library's per-file limit and 10 minutes for inventory and reads. The tree lives in memory for this call. See the [executed examples](library-agent-cookbook.md#7-find-a-written-symbol-name).

The tree's names and bytes are untrusted. The filesystem is assumed unchanged during one read.

`facts [-root DIR] [-values]` composes the current views into one policy input document. It identifies unavailable sections and counts deferred link sites. `declared_versions` lists the versions the tree writes for bands A and B and for C#, PHP, Ruby, C and C++, each with its position or a gap with a reason. Each written version has a `support`: `proven`, `version-unmeasured`, `no-table` or `unknown` when the value cannot be compared. C# comes from `.csproj`, `Directory.Build.props` and `global.json`, PHP from `composer.json`, Ruby from `.ruby-version`, gemspecs and the Gemfile `ruby` line, C and C++ from the CMake standard settings. `suppressions` lists inline checker suppressions for Go, Python, TypeScript, JavaScript and Terraform, and the files not read for them. The [policy guide](lang-policy/README.md) shows how to use the Rego verdict helper. Under `-values` it also lists the declared type of each protobuf and OpenAPI field as `idl.fieldtype.<name>`, with `idl.unread` for the types whose fields may be short. `treedelta -facts` reports a changed type. A protobuf file also states `idl.package` and one `idl.import` for each imported file. A changed package is one `idl.package` row. The type of a message or enum the file declares is its full name without the package, and any other reads `unresolved <name>`. Equal unresolved names under other imports or another package are unknown with reason `type-name-unresolved`, and so are different names with the same last part. A value read on one side only is unknown with `value-unread-old` or `value-unread-new`. `idl.unread` and `idl.import` give no change row. A side with `idl.unread` has an `idl.*` unknown row with `idl-unread-old` or `idl-unread-new`. A changed file whose types read unknown on both sides has one `type-unread` row with their count.

`keys` (provisional) prints the fact-key catalog and its digest: each key template, its dialects and tier. A resource attribute path is one open template, because its names come from the provider and the author.

`schema NAME` (provisional) prints the JSON Schema (draft 2020-12) of the nested document, one line of rows, the `at`, `window` or `links` document, the `outline -format json` document, the nested `deps` document, or one line of `deps -rows`, `occurrences`, or `annotate`, embedded in the binary so a consumer gets the schema of the version it runs. `fathom-lang help -all` lists the names. The same files are under `docs/schema/fathom-lang/`.
`roles [-root DIR]` (provisional) prints one JSON line per file with one role of `generated`, `vendored`, `test`, `fixture`, `example`, `docs` or `source`, and the id of the rule that decided it. A file no rule claims is `source` with `default-source`. A file whose role needs something that was not read has `unknown` and no role. Only `.gitattributes` files inside the tree are read. `.git/info/attributes`, `core.attributesFile`, the global attributes file and `core.ignorecase` are not. The library call is `view.ClassifyFiles`.
`schema NAME` (provisional) prints the JSON Schema (draft 2020-12) of the nested document, one line of rows, the `at`, `window` or `links` document, the `outline -format json` document, the nested `deps` document, or one line of `deps -rows`, `occurrences`, or `annotate`, embedded in the binary so a consumer gets the schema of the version it runs. `fathom-lang help` lists the names. The same files are under `docs/schema/fathom-lang/`.
`roles [-root DIR]` (provisional) prints one JSON line per file with one role of `generated`, `vendored`, `test`, `fixture`, `example`, `docs` or `source`, and the id of the rule that decided it. A file no rule claims is `source` with `default-source`. A file whose role needs something that was not read has `unknown` and no role. Only `.gitattributes` files inside the tree are read. `.git/info/attributes`, `core.attributesFile`, the global attributes file and `core.ignorecase` are not. The library call is `view.ClassifyFiles`. A `.py`, `.ts` or `.tsx` test file also carries `test_unit` (`runner`, `dir`, `config`), the pytest or jest configuration that collects it, or `test_unit_unknown` with the reason. `test_unit_unknown` never means that the file is not a test. No configuration is run. The library call is `compose.FindTestUnits`.

A file row also carries `entry_points`, each with a kind and a line: `go-main`, `go-handler` (a registration on the `net/http` mux), `python-main-guard`, `console-script` (`pyproject.toml` and `setup.cfg`) and `workflow-entry-job` (a job with no `needs`). `entry_unknown` says why one may be missing, such as `setup.py` code or a receiver whose type the file does not show. `fan_in` counts the other files with a dependency or link arc into the file, and `fan_in_rank` 1 is the highest count. The summary reads `fan_in` `partial` with `fan_in_unknown` stop codes when a count is only a lower bound. The library calls are `compose.FindEntryPoints` and `compose.FanIn`.

Entry and test readers do not reopen files skipped by the role scan.
A skipped test configuration is unread, so the reader cannot use it
to confirm membership. If graph loading fails, `roles` still prints
the file classifications and any independent test results. File rows
have `entry_unknown` and omit `fan_in` and `fan_in_rank`. The summary
reports `partial` with `not-read`. The command returns the graph error
after writing the summary, so check the exit status even when rows arrive.


```
$ fathom-lang extract -rows -walk -root infra main.tf | jq -c 'select(.row=="symbol") | {path, canonical, name}'
```

Loaded into SQLite (one table per row kind, columns as the row's fields), symbols per canonical kind per file and references with no in-file target are two queries:

```sql
SELECT path, canonical, COUNT(*) FROM symbol GROUP BY path, canonical ORDER BY path, canonical
SELECT r.path, r."from", r."to", r.line FROM reference r LEFT JOIN symbol s ON s.path = r.path AND s.key = r.to_key WHERE s.key IS NULL ORDER BY r.path, r.i
```

A reference with no in-file target may still resolve in another file: the rows hold one read of one file, and nothing joins across files here. `TestRowsLoadIntoSQLite` executes both queries.

`deps` takes repository-relative slash paths and prints direct dependency edges and typed
unknowns. Read `complete` before using the edges for skip decisions. `-export` writes unit
pairs for the declared-edge exchange. See the [dependency-edge contract](../contracts/dependency-edges.md)
for the output and trust rules.

`deps -rows` (provisional) prints JSON Lines in place of the nested document, from the same reads, flags and exit codes, so a cross-file question is one SQL join. The first line is `{"row":"header","rows_version":1,"schema_version":1}`. Each file then has one `file` row (every field of the nested file except its two arrays: `path`, `dialect`, `measured`, `trusted`, `complete`, and when present `complete_kinds` and `supplied_resolver`) followed by its `edge` rows and then its `unknown` rows, in array order. An `edge` or `unknown` row has `path`, `i` (the zero-based position in its array) and every field of the nested object under its JSON name, and `decidable_by` stays an array. `complete`, `measured` and `trusted` are on every `file` row, so a query can refuse to conclude that a file has no dependency when its `complete` is false: no edge row for such a file means the read did not find one, not that none exists. A file that could not be read has a `file` row with `complete` false and a `missing-config` or `read-limit` unknown, and the run exits 1. `-rows` with `-export` has no row meaning and exits 2. The rows carry nothing the nested document withholds, and a field added to the nested file, edge or unknown appears in its row under the same name. From Go, `deps.Header(schemaVersion)` and `deps.Rows(fileDeps)` give the same rows and `view.WriteLines` the same bytes. The shape may change in a minor release until the LP-8 readings pass and one release has shipped. The agent cookbook's recipe 8 runs one executed example in SQLite. The `fathom-lang rows` SQL kit reads extract rows only, not these.

`pathfilters` checks whether each known file in a declared entry's dependency
closure passes a GitHub Actions workflow's `push` and `pull_request` path filters
individually. Declare what the workflow or job builds or tests in a
repository-relative JSON map. The command reports misses, incomplete evidence
and unused patterns. Exit 1 covers both misses and unverified results.
See the [coverage map and output contract](../contracts/dependency-edges.md#github-actions-path-filters).

`pathfilters -changed PATH` (provisional, repeatable) needs no map. It lists, for every workflow under `.github/workflows`, whether a change to the named files runs its `push`, `pull_request` and `pull_request_target` events: `runs`, `skipped` or `unknown`. `passed` names the files that passed the filter. An event with no path filter runs for every file. Other events are listed in `not_path_filtered`. `not_evaluated` names the branch, tag, type and job conditions, which can still change the outcome. GitHub does not apply path filters to a tag push, and it has limits on very large diffs that are not modeled. An unread or invalid workflow reads `unknown` and the run exits 1. Print the shape with `fathom-lang schema pathfilters-changed`.

`review -base DIR -diff FILE` (provisional) applies a unified diff to DIR in memory and reviews the result, so an agent can check a patch before it touches the tree. Nothing is written. It reads git's headers for new, deleted, renamed and mode-changed files. A hunk applies only at its stated line with its exact context, with no fuzz and no offset. One refusal refuses the whole diff: `header.refused.new` reads `patch-` and the reason, and stderr names the file section and diff line. A binary patch, a copy and a submodule change are refused. Go callers use `view.PatchTree`.

`review -catalog FILE` (experimental) forecasts CloudFormation replacement. Build the catalog from a schema archive and a resource specification file you downloaded, then pass it:

```sh
fathom-lang catalog import -dir ./catalogs -region us-east-1 -spec ./specification.json ./schemas.zip
fathom-lang review -catalog ./catalogs/<file> ./old ./new
```

`hazards.replacements` has one row per changed property: `replaces`, `may-replace`, `in-place` or `unknown`, with the field that says so. It reads both sources, and where they differ the stricter one stands. `in-place` needs the specification to say so and the schema to list nothing, else the row reads `unknown` with `one-source-only`. No catalog, a type the catalog lacks, a transform type or an intrinsic value reads `unknown`. A replacement that carries over from a referenced resource is not read, so every property that reads a changed resource is `unknown`. It takes no `-sarif`. The measured recall is under its bar ([reading](../bench/readings/library-platform/lp2-50e-replacement.md)).

`boundaries --sarif` and `review -sarif` (provisional) print SARIF 2.1.0 through `pkg/lang/export`, with unknowns as result kind `open`.
The boundary options digest includes the bytes of the parsed rules file.
Moving an unchanged rules file outside the source tree preserves that
options digest. Review distinguishes an unknown classification from
an unknown conflict between classes on each changed side. Both appear
as open results without raw attribute values or host errors.


`boundaries` checks direct imports against a JSON rule file. Pass repository-relative
paths to restrict the scope or omit them to discover governed files. JSON goes to
stdout and findings go to stderr. A violation exits 1. Use `--strict` to also
fail on unverified rule verdicts.

A rule file with `schema_version` 2 may use `deny_reachable` (provisional) in place
of `deny`. It forbids reaching a target through any chain of imports. The command
then reads the whole tree. `chains` holds one shortest chain for each violating
file, with the file and line of every step. A file with no chain is clean only when
every file on its walk is vouched. Otherwise it is listed in `undecided` and the
files that stopped the walk are in `unverified`. A read whose only unknowns are
unpinned external packages is vouched for this walk. An `except` entry applies to the
pair of start and target. A chain ends at an external or runtime name. A tree over
the graph read limits answers `unverified`. Version 1 files read as before. Go
callers use `boundaries.EvaluateReachable` and supply the dependency records.

## Signature shape fingerprints

`signature_shape_fingerprint` (provisional) hashes a signature's tokens with
the declared name replaced by a fixed mark. Go and Python functions, methods,
classes and types carry it. A rename keeps the value and any other signature
token change alters it. It is absent when the signature holds a string or
number literal and when the fingerprint is withheld. `window` omits it.

## JavaScript declaration fingerprints

Exact declaration spans, body and signature fingerprints and authored
context are available for admitted declarations in `.js`, `.cjs` and
`.mjs`. This includes named functions and classes, admitted class
methods, initialized module-level declarators and direct callable member
assignments. Each value covers one token region of the authored source.
The context uses the written extension, module indicator, class owners,
directive prologues and declaration modifiers. A callable assignment
keeps its written target in the signature.

JSX-bearing declarations, `.jsx` files, shebang-only JavaScript, prototype
assignments and direct CommonJS value assignments read `no-exact-node`.
JavaScript fingerprint evidence is partial pending an independent
holdout. See the [development reading](../bench/readings/library-excellence/lx-54f-javascript-fingerprints.md).

## Exact file deltas

JavaScript (`.js`, `.cjs`, `.mjs`, provisional) is compared by symbol where the name is unique and the fingerprints are complete. JSX stays uncompared. A side with a syntax error withholds every symbol. The document adds `carried`, the symbol spans with equal bytes on both sides, and `residue`, every other byte named by its header, gap or symbol region. Together with the entries they cover both files. `treedelta -symbols` adds the same document per differing file as `javascript_deltas`.

```sh
fathom-lang delta before.go after.go
fathom-lang delta -parameters before.py after.py
fathom-lang delta -parameters before.ts after.ts
git show HEAD^:app.go | fathom-lang delta -path app.go - app.go
```

For Kubernetes manifests and Terraform files (provisional) the entries are resources and blocks whose lines were added, removed or changed. A resource is its kind, namespace and name. A change outside every block is the residual `outside-blocks`. A repeated identity, a templated manifest, an alias across documents and a syntax error read unknown with a reason.

The Go helper `view.Delta` takes two door results and their original bytes
as `view.Sources`. Use an empty snapshot for a file known to be absent.
The provisional JSON reports `added`, `removed` and `changed` for admitted
Go and Python symbols and Markdown sections. An occurrence uses dialect, kind,
name, recorded owner and its one-based index. Repeated Markdown names also carry
`heading_path`, an array from the outermost ancestor to the section. A path
addition or removal can reflect an ancestor retitle or re-level, so it does not
claim the section text itself is new or gone. Go repeats need disjoint native
nodes in source order; Python repeats still read `unknown-occurrence`.
Renaming an admitted symbol or a uniquely named section produces a removal and
an addition.

CUE (provisional) is compared for definitions and fields that are written
once and reached through plain struct braces. A repeated name reads
`unknown-occurrence`. A name under a list, comprehension, embedding, `let`,
pattern constraint or larger expression, or under a quoted label with a dot,
reads `unknown-scope`. Imports, the package clause, `let` clauses and pattern
constraints are counted as `outside-exact-scope`. A side that does not parse,
or holds a CR or a byte order mark, reads `no-fingerprint` and compares
nothing. `review` lists a CUE path with `absence-unmeasured`.

For Python, the command uses the new path or `-path` as the shared
logical name. The library withholds comparisons across different
recorded owners. Each nonempty side needs usable symbol evidence.
Every Python delta carries a `<module>` residual for source outside
the comparison. The `partial` bit reports input health.

For Markdown, both file paths and any stdin logical path must end in
exactly `.md` to use a shared logical owner. Unique names keep flat heading
identity. Repeated names use ancestor paths only when section spans tile the
source from the first heading on (a preamble or front matter may precede it);
otherwise their path-tier members read `unknown-identity`. A path holds the
reported names exactly, so the ssh `git` account and a digest image stay apart
from the same text without them. A level
change requires matching written heading text, and every ancestor must pass the
same identity check. Each document carries a `<document>` residual for text
outside its sections. A populated side needs at least one exact section, and
text in a supplied empty body is checked from the bytes.

`fathom-lang serve -root DIR [-result-cache DIR]` (provisional) answers `at`, `boundaries`, `closure`, `deps`, `extract`, `find`, `mentions`, `outline`, `window` and `describe` as JSON-RPC 2.0 over standard input and output, one object per line. A request may be up to 1 MiB before the line ending. A longer line returns JSON-RPC error `-32600` with a null ID and closes the session. Every verb request names the tree digest that `describe` returns. A Go embedder gets the same protocol from `supervise.ServeStdio` and the same documents from `pkg/lang/view` (`AnswerAt`, `AnswerWindow`, `OutlineEntry`, `Find`). See the cookbook recipe. `serve -mcp` speaks MCP over the same session (`supervise.ServeMCP`), listing the tools from the agent tool table that the session can run. An `initialize` request with no parameters selects the default protocol version.

The `overlay` method (provisional) takes `tree` and either `files` (path to base64 bytes) with `delete` (paths), or a unified `diff`. It applies them in memory and returns a new tree digest that later requests of the session may name. An overlay is never written to disk and ends with the session. A session retains up to 64 distinct overlay digests and 256 MiB of changed file contents in total. Each layer counts the full resulting files it writes, including unchanged lines in a patched file. Repeating a digest is free. A new tree beyond either limit returns `overlay-limit` and all earlier trees remain available. Start a fresh session to release them. A path in both `files` and `delete` returns `named-twice`, even if its bytes do not change. A change that does not apply is refused with a typed reason such as `context-mismatch`. `closure` refuses an overlay with `overlay-unsupported`. The Go form is `supervise.ApplyOverlay`. MCP mode has no overlays.

For paired Go and Python occurrences, the door compares the exact-node
signature and body fingerprints with the authored context digest. A change in grouped
const position or effective expression, or in an admitted directive,
can produce a changed entry with equal node tokens. An implicit repeat
needs a unique native const-spec position and an admitted context digest.
A declaration-kind change with complete evidence produces a removal and
an addition under the two distinct identities.

A changed dialect, missing evidence, or ambiguous occurrence stays a
document residual. Facts, references and unresolved references carry
separate document counts. Incomplete or skipped reads mark the document
partial.

Release archives carry `fathom-lang` beside `fathom`, and `task deploy` installs it next to the daemon binary.

---

### Find exact identifier spellings

```sh
fathom-lang occurrences -root ./source-tree handler
fathom-lang schema occurrences
```

The lexical view reads Go, Python, Rust, Java, TypeScript, JavaScript, bash and
PostgreSQL. It emits a JSON Lines file row for each path with a
matching identifier, comment or string. Every identifier range points
into the authored bytes. Byte offsets start at zero. Lines and UTF-8 byte
columns start at one. An exclusive end marks the first byte after the token.
Comments and strings have separate counts of the written spelling.
A string escape contributes only the bytes written in the source.

Rust files are `.rs`. A keyword and a lifetime are never identifiers. A name
inside a macro call or a `macro_rules` body is an identifier. `r#type` is
reported for `type`, and its range covers `r#`. A file that does not lex is
skipped as `syntax-error`.

Python files are `.py` and `.pyi`. A reserved keyword is never an
identifier, and a soft keyword such as `match` is. A name inside an f-string
replacement field is an identifier, and the literal text around it counts in
`string_matches`. A file with a syntax error is skipped as `syntax-error`.
The check is the pinned grammar plus rules for Python 2 forms, indentation,
number and bytes literals and parameter defaults. It is not CPython's parser.
Some files CPython refuses are still read, for example a positional argument
after a keyword argument or `return` outside a function. A coding cookie other than UTF-8 and invalid
UTF-8 are skipped as `unreadable`.

TypeScript files are `.ts`, `.tsx`, `.mts` and `.cts`. JavaScript files are
`.js`, `.jsx`, `.mjs` and `.cjs`. An identifier is a token the TypeScript
compiler parses as an identifier or a private name, so `undefined`, export
specifiers, property names and JSX names count and the `constructor` keyword
of a class does not. A private name is written with its `#`. A name inside a
template substitution is an identifier, and the literal text around it counts
in `string_matches`. JSX text is not counted. A file with a grammar recovery
is skipped as `syntax-error`. The check is the pinned tree-sitter grammar, not
a compiler, so it refuses some files the compiler accepts and can read some
the compiler refuses.

A Java identifier is an identifier token, including a contextual keyword such as
`record` or `var` where it names something. `true`, `false`, `null` and the
inferred type `var` are not names. Javadoc counts in `comment_matches`. A
Unicode escape outside a comment or literal, or one that stands for a quote,
backslash, line break, `*` or `/`, skips the file as `unicode-escape`. A file
with a grammar recovery is skipped as `syntax-error`. The grammar refuses some
files that JavaParser accepts.

Bash files are `.sh` and `.bash`. A file without one of these extensions is
not read. A name is a function definition, a command name written as a literal
word, or a variable: an assignment, a declaration, an expansion, an arithmetic
operand, a `for` name, a `local -n` or `declare -i` value, a bare `trap`
handler, or a name given to `read`, `unset`, `getopts`, `mapfile`, `readarray`,
`printf -v`, `complete -F`, `compgen -F`, `wait -p` or `test -v`. Any other
argument is text and counts in `string_matches`, also after `sudo` or `xargs`.

`unknown` lists places that may read the name and do not say so.
`evaluated-string` is an `eval` argument or a quoted `trap` handler that is
computed or holds the name. `indirect-expansion` is `${!x}` or `${!prefix*}`.
`computed-name` is a command name, a builtin name argument or a `-n` target
written as an expansion.
`name-argument` is the name given to `type`, `hash`, `command` or `builtin`.
`alias` is an `alias` argument that is computed or holds the name. Check these
before you rename. Names that other files or the environment read are not
listed.

A file with a grammar recovery is skipped as `syntax-error`. So is a file where
the grammar joins a line that opens with a backslash to the line before it.

Read the final summary for the number of files examined and skipped.
Other dialects appear with reason `unmeasured-dialect`. An unreadable or
bounded input returns the completed rows, a summary and exit status 1.
The Go SDK equivalent is `view.ReadOccurrences`.

## SPDX headers

```sh
fathom-lang licences -root ./source-tree
fathom-lang schema licences
```

`licences` (provisional) prints one JSON line per file and a summary that names the version of the SPDX list the binary carries. A file is `written`, `none-written` or `unknown`. A listed expression is printed with its range. Any other value is `custom` and withheld. The Go SDK equivalent is `view.ReadLicences`.

## Coding tasks

```sh
fathom-lang tasks -root ./source-tree
fathom-lang schema tasks
```

`tasks` (provisional) lists the Go functions whose name a test of the same package uses, so a caller can mask a body. A use is a candidate, not proof. The Go SDK equivalent is `change.ListMaskTasks`.

A lexical match can appear in multiple scopes and syntactic roles. Use
the ranges to locate the authored tokens.


## Names in documents

```sh
fathom-lang mentions -root ./source-tree
fathom-lang schema mentions
```

`mentions` (provisional) prints one JSON line per inline code span of the `.md` and `.markdown` files, and a summary. A `candidate` row lists the address of every Go, Python or TypeScript symbol the span may name. A span matches when its whole text, less a trailing call, is a name or a dotted owner and name. Any other span is `unknown` with its reason. A candidate is a spelling match and proves no binding. The Go SDK equivalent is `view.ResolveMentions`.

`bisect` (provisional) reads an ordered list of tree directories and prints each step where a workflow step or a base image changes between pinned and not pinned. A step that gives no answer widens the flip to a window. A file is read again only when its content digest changes. With `-git DIR OLD..NEW` the steps are OLD and its first-parent commits up to NEW, read from the object store. The Go SDK equivalents are `change.FindFlips` and `gittree.ListFirstParents`.

With `-predicate exported` it prints when a public name of a Go or Python file appeared or went away. A site is a `path` and a `name`. A name absent from a file read whole is `no`. A file with a syntax error or a computed `__all__` is unknown, and so is one with `+=` on `__all__`. A name is not followed to another file, and each flip says `name-not-followed`. A name the file only imports is not in its surface.

### Check syntax

Run `fathom-lang check -strict path/to/file` after an edit. Read `checked` for
whether a parser observed syntax, `clean` for the file result, and
`check_state` for the dialect's evidence. Strict mode exits 1 for an
unclean file in a proven dialect. Other findings carry `advisory:true`.
A grammar whose measured false-alarm rate exceeds one percent reports
`checked:false` with reason `grammar-false-alarms`. An unreadable file
still produces exit 1. Diagnostics carry positions and grammar token names.
`check` resolves each PATH exactly as `extract` does, so one spelling names one file in both verbs
or is that file's error in both.
A file whose dialect or syntax verdict changes when its ancestor directories hold a chart, role, module or
Timoni marker is not decided by the file alone. `check` reports it `checked:false`, `check_state:"unobserved"`,
reason `needs-tree-context`, whatever its path or root. The classes include CloudFormation, Kubernetes
and Helm files under a `templates`, `tasks`, `handlers`, `defaults`, `vars`, `meta`, `roles`, `group_vars`,
`host_vars` or `inventory` directory. CUE and Timoni files are decided alone, because one parser reads both.
The command links that parser. A file with CUE syntax errors reads `checked:true`, `clean:false`,
`check_state:"unmeasured"` and `advisory:true`, so `-strict` exits 0 on it. A file nested too deep to hand to the
parser reads `checked:false`. `-strict` passes over these files: an
unobserved file is never a strict finding, so run `check` without `-strict` to list them.
See the ring 1 reading for each dialect's measured scope.

## Mutants of a workflow, a Dockerfile or a Go test

```sh
fathom-lang mutants -root ./source-tree Dockerfile
fathom-lang schema mutants
```

`mutants` (provisional) lists one edit per commit pin, base image digest and `read` grant, with the fact change to expect. Nothing is written. In a `_test.go` file it lists `add-skip` and `drop-assertion` sites. A site with no safe edit is listed with a reason. The Go SDK equivalent is `change.ListMutants`.

## Setup & notes

- **Import cost.** An outside module that imports `pkg/lang` links 81 non-standard packages today (80 for the library itself, its own package among them, and the consumer's `main`; LL-M1's recorded bar of 80 is one under and awaits an owner decision, design section 8) and builds a stripped binary under 30 MiB (reading: `docs/bench/readings/lang-library/m1-closure.md`). `TestLangClosure` fails if the door reaches fathom's store, fusion, connectors, MCP server, `net/http` or CUE, and `TestOutsideModuleBuilds` builds a real outside module offline against this tree.
- **One module.** `pkg/lang` lives in fathom's module, so a consumer takes fathom's Go version and dependency pins. A nested module is kept open (design `docs/design/lang-library.md` section 7) and will be cut if a real consumer reports a version conflict.
- **API changes are deliberate.** `TestLangAPISnapshot` holds `go doc -all` for the three packages. After an intended change run `go test ./pkg/lang -run TestLangAPISnapshot -args -update-api` and read the diff of `pkg/lang/testdata/api`.
- **What it does not do.** Policy checks and baselines are separate work (ADR-091, ADR-092). Resource reads are below.

---

## Compose declarations and file links

Use `fathom-lang extract compose.yaml` for declared services and their
image parts, build context, Dockerfile path and service dependencies.
The result labels build and dependency defaults and records interpolation
and merge-dependent settings as unknown.

The environment slot facts are experimental. `compose.env.<index>.<NAME>.value_class`
is `literal`, `defaulted`, `expression`, `inherited` or `unknown`.
`compose.envfile.<index>` has a `value_class`, and a `path` when it is literal.
No slot value and no default is printed. Merge keys and aliases are resolved
inside one file, and a slot keeps the line it is written on. What `extends` or an
unresolved merge would give is unknown
(`docs/bench/readings/library-platform/lp2-48b-compose-env.md`).

Use `fathom-lang links -family docker-compose -root .` to follow local
includes, extends declarations and build files. A relative Dockerfile
path is evaluated from its declared build context. Inline Dockerfiles
have no separate file endpoint. Links to unreadable or absent files carry
an unknown reason.

The `reads` edges name the files a service reads: `env_file`, `label_file`,
the `file` of a top-level config or secret, and the source of a bind mount.
A path is relative to the Compose file's folder. A bind source folder links to
the folder. An absent required file reads `missing`. An interpolated path, an
entry that an override file may replace, a file an `include` reads under
another project directory, an absent bind source and an absent optional env
file are unknown. A file layered with `-f` is not detected
(`docs/bench/readings/library-platform/lp2-168-compose-reads.md`).

## Rego rules limited to a type (provisional)

The `rego.type` facts are experimental. `fathom-lang extract` and `facts` give
one for each rule of a Rego file that is not a function, on each body.
`rego.type.state` is `limited`, `unknown` or `not-limited-here`. A limited rule
has `rego.type.field` (`kind`, `request.kind.kind`, `request.object.kind` or
`resource_changes[].type`) and its types as `rego.type.name.<index>`. A type
that has not the shape of a Kubernetes kind or a Terraform type is counted in
`rego.type.withheld`. An unknown rule has `rego.type.reason`. A test inside a
helper rule, a negation, a `with` and a computed set read unknown.
`not-limited-here` means that this body has no such test. It never means that
the rule matches every type. The reading missed its bar
(`docs/bench/readings/library-platform/lp2-68b-rego-types.md`).

## Image names from build to run (provisional)

Use `fathom-lang links -family container-image -root .` to find where the
tree runs an image name that a Compose service builds. The producer is a
service with `build` and a written `image`. A consumer is a Kubernetes
container, a GitHub Actions job or service container, or a Compose service
without `build`. Every match is a `candidate`, because an equal name does
not show which build made the image. `written-name` means both names are
written the same. `default-registry` means they are equal only after
Docker's default registry, `library/` prefix and `latest` tag are applied.
A name with an expression, a build without `image` and a service whose
build may be merged in have an unknown link with a reason.
An incomplete file still gives the names it did read. The report lists the
file under `skipped`.

## GitHub Actions declarations and reusable links

Use `fathom-lang extract .github/workflows/ci.yml` for declared workflow
and job permissions, reusable-workflow declarations and caller names, and
the pin class at each `uses` site. A shorthand remote ref has an unknown
pin class when its branch or tag namespace is unspecified. The reader
reports matrix instances as unknown.

Use `fathom-lang links -family terraform -root .` to find the directory each
local module call loads. The key of the target is empty and its path is the
directory. A registry, Git or archive source reads `unknown` with `remote`. An
interpolated source reads `needs-render`. A call that an override file also
sets reads `ambiguous`. Calls written in `.tf.json` and `.tofu` files are not
read.

Use `fathom-lang links -family github-actions -root .` for the reusable
workflows the tree supplies. A linked callee may have input and secret
checks labelled `matched`, `defaulted`, `missing-required`, `undeclared`
or `unknown`. Expression values and inherited secrets can leave a check
unknown. Remote callees and remote actions have an unknown link with a
reason. A check reports names and declaration properties. It leaves the
policy decision to its consumer.

The same command lists the scripts that the `run` steps of workflows and
composite actions call, as `runs` edges: `./x.sh`, `bash x.sh`, `python x.py`
and `source x`, from the step's working directory. `$GITHUB_WORKSPACE` is the
tree root and `github.action_path` is the action folder. A script that was
renamed reads `missing`. It reads `unknown` for a computed word or directory,
a shell other than sh or bash, a call after `cd`, a step after a checkout into
another path, and a script an earlier step may write. A script reads `missing`
only after commands that are known to write no file. In a composite action
that holds only under `github.action_path`.

## Doc spans and windows

`Symbol.DocLine` and `DocEndLine` give the lines of the comment block bound to a
symbol (0 when none or unknown). Go symbols carry them, bound as go/ast binds a
Doc. The spans are available in raw extract rows and in `rows_raw` when loaded
through the SQL kit. Other dialects read 0 until their rules ship.
`fathom-lang outline -skeleton`
prints each node's span and `doc=FIRST-LAST` (`doc=-` when none or unknown), with no
comment text.

```
fathom-lang window -size 60 pkg/lang/reader.go:360
```

`window` plans the lines to read around a position: the largest symbol extent,
doc block included, that holds the line and fits `-size` lines (default 100), else
`-size` lines centered on the line, with the breadcrumb of enclosing symbols. It
prints positions only. The Go view is `view.Window(ix, line, size)`. Use
`fathom-lang schema window` for the wire contract.

## Graph views

```sh
fathom-lang closure -root . -reverse src/util.py
fathom-lang cycles -root .
fathom-lang paths -root . src/a.py src/b.py
fathom-lang stoppers -root . src/a.py src/b.py
fathom-lang affected -root . src/util.py
```

`affected` (provisional) prints what a change to the PATHs may reach. `core` is reached only through files read whole. `widened` is what a file that may hide an arc adds, and `stoppers` names those files. `reached` marks a widened file that a chain of read arcs joins to the change. An unmarked file means no read arc. Each file has its `role`, `test` for a test file. `unvouched_kinds`, `unfollowed_kinds` and `unread_feeders` name the arcs the answer does not prove. In Go, call `compose.ComputeAffected`. When every PATH is a Go file the go command builds or a file that `//go:embed` matches, and no kind flag is given, written Go imports and embed patterns answer instead: `go_packages` lists the package folders, a test file reaches only the tests of its folder, and a deleted file is listed in `not_in_tree`. An embedded file seeds the folder that embeds it, only its tests when a test file embeds it. The answer covers every build. `-go-config linux/amd64/cgo0` limits it to one build, names it in `go_config` and lists in `outside_build` the PATHs that reach nothing there. In Go, call `compose.AffectedGoBuild`.
`affected` (provisional) prints what a change to the PATHs may reach. `core` is reached only through files read whole. `widened` is what a file that may hide an arc adds, and `stoppers` names those files. Each file has its `role`, `test` for a test file. `unvouched_kinds`, `unfollowed_kinds` and `unread_feeders` name the arcs the answer does not prove. In Go, call `compose.ComputeAffected`. When every PATH is a Go file the go command builds or a file that `//go:embed` matches, and no kind flag is given, written Go imports and embed patterns answer instead: `go_packages` lists the package folders, a test file reaches only the tests of its folder, and a deleted file is listed in `not_in_tree`. An embedded file seeds the folder that embeds it, only its tests when a test file embeds it. The answer covers every build. `-go-config linux/amd64/cgo0` limits it to one build, names it in `go_config` and lists in `outside_build` the PATHs that reach nothing there. In Go, call `compose.AffectedGoPackages`. `-observed DIR` and `-declared FILE` add what tests read while they run. Any changed file can then be a PATH, and a test folder with no record is a stopper. Reads by a started program and reads outside the tree are not seen. In Go, call `compose.AffectedGoWithTestInputs`. `affected -keys` takes no PATH and prints one input key per test package folder. A key is evidence that nothing it covers changed, not a proof that a test passes.

`stoppers` (provisional) ranks the files that keep target closures incomplete.
It walks each distinct target separately over one shared graph index.
With `-kinds order`, use `PATH#KEY` to target a symbol. Stops on symbols
count under their file. A file blocks a given verdict at most once.

- `blocks` counts verdicts the file blocks. `unblocks` counts those it
  blocks alone. Clearing the stops completes that many verdicts if the
  read adds no other stops or arcs.
- `codes` and `reasons` list distinct codes and nonempty explanations in
  sorted order. A code need not have an explanation.
- `class` is `may` if any counted stopper could hide an arc to a tree node,
  and `cannot` otherwise. Both classes can block a complete verdict.
  Older reports may lack `class` and `reasons`.

In Go, use `compose.RankStoppers` for the ranking or
`depgraph.WalkStoppers` for the stops of each target.
See the [batch reading](../bench/readings/library-platform/lp2-28-stoppers.md).

`resolve` (provisional) prints the current span of one symbol address, or refuses it with exit 1 as `not-found`, `ambiguous`, `stale` or `unread`. `-expect` takes the `fingerprint` of an earlier answer. In Go, call `view.ResolveAddress`.

`cite` (provisional) answers claims that a file defines a symbol, that a symbol encloses a line, that a file imports a target or that a line writes a name: `yes`, `no` or `unknown`, each with a ground and a coverage record. `no` needs vouched coverage, which only imports and `-occurs PATH:LINE=NAME` can have. `occurs` reads Go and Python, claims a written identifier and never what it binds to, and says when the line has the name only in a comment or a string. In Go, call `claim.CiteClaims` of `pkg/lang/claim`, which reads no file and takes the symbols, the import arcs, the identifiers and their coverage from the caller. `cite -claims FILE` joins claims with `all`, `any`, `not` and `forall` over a set of files, and a set that was not read whole never lets `forall` hold. In Go, call `claim.EvaluateClaimSet`.

`paths` takes a path or `PATH#KEY` at each end. In one tree, you can also
paste a node ID from the graph. Use `f:PATH` for a file, `d:DIR/` for a
directory, `s:ADDRESS` for a symbol with `-kinds order`, or `x:TARGET`
for an external node in that graph. Keep the address escapes and any
`~DISAMBIGUATOR` intact. For example, `s:a%23b.go#sample.A` looks up
`sample.A` in `a#b.go`. If an external ID also names a file, the command
reports ambiguity. Use `f:x:lib.js` to select the file `x:lib.js`.

`paths` also answers whether A reaches B, in `reach` (provisional): `yes` with a shortest `witness`, `no`, or `unknown` with `stoppers`. `no` needs every file with no known path to B to have vouched coverage for each followed kind, which only `import` can have. An endpoint can be a Go package, written `d:DIR/`. In Go, call `compose.FindReachWitness`.

`closure` walks forward from each path, or with `-reverse` to what depends on it, and prints the reached set as JSON or, with `-format dot`, Graphviz DOT. `complete` is true only when no reached file has an unknown that may hide an arc. A reverse walk stops on every file outside the set with an inward stop: an unknown that may name a tree file, or an outside-tree stop, which counts inward for the scalar answer although it is classed cannot. With `-depth`, a forward stopper at a seed or at the depth limit keeps the answer incomplete. A reverse walk counts only inward stoppers, and a bounded reverse walk also counts a stopper inside the set that an outside node reaches within the bound minus one arc. A complete reverse answer has exact membership. Each stopper carries a `class` from the checked-in stop table: `may` when one of its stops may hide an arc to a tree file, `cannot` otherwise (`order-unmodelled`, and `outside-tree`, a name the reader proved no tracked file supplies). One exception reads the dependency read itself (K401): when it is incomplete, has no unknown classed `may` and its `complete_kinds` misses a followed kind, the stopper is `may` unless the read is explained (measured or trusted, with unknowns and no `complete_kinds`, in a dialect whose `complete` covers every kind), and an explained read's `unmeasured-reader` stop does not make it `may`. No stop changes for it. `tree_complete` is true when no stopper is `may`: the tree files of the answer are then exact, though arcs to things outside the tree may be missing. `complete` implies it. The class does not change `complete`, the stoppers or a stop's `inward` flag: an `outside-tree` stop still counts inward, so a reverse closure or a `cycles` run stopped only by it reads `complete: false` and `tree_complete: true`. A reported depth is the length of a known path, an upper bound on the true distance. With `-kinds order` a file contains every symbol its reader emitted, of any dialect, and a symbol of a dialect with no order model carries `order-unmodelled` (or `order-unresolved` when its reader emitted a reference other than a call, resolved or not, which a reverse walk and cycles count): a forward closure or a path that reaches it is incomplete, and `-reverse` and `cycles` ignore it. A symbol node ID writes `%` and `#` in its path and key as `%25` and `%23`, so two different (path, key) pairs never share an ID. The ID is `s:` and the symbol address (`lang.FormatSymbolAddress`). An ID ends `~DISAMBIGUATOR` when the symbol has a signature fingerprint or shares its key in one file. `PATH#KEY` names a key declared once and `PATH#KEY~DISAMBIGUATOR` names one symbol of a shared key. A `PATH#KEY` spelling that names a file and a symbol, or two symbols is refused with exit 2. A tracked path outside the written-operand grammar, such as `app/[id]/page.ts`, is read as literal data. Only a path with a control character, invalid UTF-8, an empty, `.` or `..` component, or more than 512 bytes is skipped as `invalid-path` (the run exits 1). `cycles` prints strongly connected components and `paths` one shortest path with the source line of each edge. Dependency-only `closure` with `-deps-kinds import` or `-deps-kinds import,embed` expands proven unconditional Go package directories. The `package-member` arcs reach direct non-test Go files. With one unnamed root, `closure -reverse -deps-kinds import lib/a.go` follows those arcs back to the directory at depth one and to its importers at depth two. Unresolved files elsewhere, including `go.mod`, can still prevent a complete answer. A refused listing keeps `directory-dependency`, as does a conditional candidate outside a build mode that admits it. For forward walks only, `-go-config GOOS/GOARCH/cgo0|cgo1` selects the files for one build. Both cgo settings are available for Darwin amd64 and arm64, Linux amd64 and arm64, and Windows amd64. The JSON echoes `go_config` and DOT includes it in a comment. The scope uses gc, explicit CGO_ENABLED, no extra tags, no overlay or alternate module file, and no `boringcrypto` experiment. Dotted tags have no assigned truth value. A Go seed outside the selected build keeps its stoppers and makes the answer incomplete. The existing tree scope exclusions still apply. An unexpanded directory dependency still stops a path search that reaches it, a reverse walk whose result it can change, and a cycle search over the tree. `-deps-kinds` (comma list of `import`, `embed`, `config-ref`, `build-input`, `include`, `exec`; refused when `-kinds` omits deps) sets the deps arcs followed. Without it the verbs follow the load arcs: `import`, `embed` and `build-input`. `config-ref`, `include` and `exec` are opt-in, and the every-kind answer is `-deps-kinds build-input,config-ref,embed,exec,import,include`. The default does not reach `package.json` and `tsconfig.json` through `config-ref`, which no reader can complete, so a TypeScript or JavaScript closure can read complete. The answer names the kinds in `deps_kinds` (and in a DOT comment) and a forward `complete` is judged over the files they reach. A reverse walk still stops on every tree file outside the set whose unknown may name a tree file. A JSON data file reads no edge and certifies only `import` and `embed` (`complete_kinds`), so it stops a walk with `unmeasured-reader` unless every followed kind is one of those: `-deps-kinds import` over JavaScript that requires JSON data reads complete in both directions, while the default (which includes `build-input`) and `config-ref` keep a TypeScript reverse closure incomplete at `package.json` and `tsconfig.json`. When a dependency read has unknowns and lists `complete_kinds`, those unknowns cannot change any import or embed edge the list certifies. The graph views use `complete_kinds` to omit a file's unknowns from their stoppers when it covers every followed dependency kind. A closure claims the followed arcs from its seeds. Membership among a file’s own Go package siblings follows `build-input`. In the import scopes above, imported package membership follows `package-member`. With `-any-build`, an excluded generator can leave `directory-dependency` beside the known member arcs. The generator itself has no such arc. External and toolchain packages are terminal. The claim excludes tree files reached through an external module that imports back into the tree or through a local `replace` supplying an external module, workspaces above the tree root or selected by `GOWORK`, and the standard library when the tree is `GOROOT`. Package expansion assumes builds without flags that change files or the module graph, such as `-overlay` or `-modfile` through the command line or `GOFLAGS`, and a Go toolchain whose target names the reader recognizes. With `-kinds order` alone and every seed in a GitHub Actions workflow or a Compose file, `closure` claims the written `needs` and `depends_on` names (LP2-170, `docs/bench/readings/library-platform/lp2-170-order-names.md`). The capability matrix does not change. A stop in another file then does not count, except that an unread file or folder that may be a Compose file stops a Compose seed. The answer stays incomplete for a computed or dangling name, an undeclared symbol, a file that was not read in full, a merge or `extends` the reader did not follow, a name that `links`, `volumes_from` or a `service:` mode adds without `depends_on`, and a Compose file joined to the seed's by include, extends, an override file beside it or a Compose file beside it that redefines one of its services or names one in `depends_on`. A file that only a `-f` flag merges is not seen when it does neither, or when it is in another folder. With every seed in a Taskfile, `closure` claims the written `deps` names (LP2-179, `docs/bench/readings/library-platform/lp2-179-taskfile-order.md`). The answer stays incomplete for a templated or dangling name, a task that calls another with `task:`, a merge key, a `for` loop over anything but a written list, a file that has `includes`, and a file that another Taskfile includes or may include. The graph is only as complete as the readers. A Python module's own package initializers (each ancestor `__init__.py`) are implied arcs (LX-56), with the package root decided from the initializer chain alone. Against the exact pinned native closure, neither `complete: true` nor `tree_complete: true` omits a native item on the development pool, but 22 of the 148 graded tree-complete Python closures (14 of the 110 complete ones) are unequal: each holds an ancestor `__init__.py` the native instrument never runs (28 items, all in fastapi `docs_src/`, where no pinned root reaches the package through an `__init__.py` chain, so the seed runs with no package context; LX-40d reading, `docs/bench/readings/library-excellence/lx-40d-tree-complete.md`).

How far to trust an incomplete answer (LX-40 reading, default kinds, closures with native truth, development pool). Complete share is the share of selected files whose closure reads complete. M7 is the share of native closure items the library reports (recall) and the share of library items that are native (precision), pooled then median per closure, raw.

| Language | Closure complete | M7 recall pooled / median | M7 precision pooled / median |
|---|---:|---|---|
| Python | 116 of 1,314 (8.8%) | .959 / 1.0 | .9995 / 1.0 |
| TypeScript | 34 of 1,224 (2.8%) | .9996 / 1.0 | .984 / 1.0 |
| JavaScript | 130 of 1,508 (8.6%) | .895 / 1.0 | .999 / 1.0 |
| Go | 0 of 1,391 (0%) | .329 / .40 | 1.0 / 1.0 |

An incomplete answer is a useful lower bound in Python, TypeScript and JavaScript and not in Go, where directory imports end at the package node. Medians sit at 1.0 because most closures are tiny, so read pooled first. Following `config-ref` too (every kind) never reads complete in TypeScript, JavaScript or Go and adds config-file items that native closures do not list (Go precision .785). In webpack, `config-ref` also reaches 75 native items (`file:package.json`, loaded by `require("../package.json")`), so the default gives up that recall (JavaScript .8948 every kind, .8947 default). No webpack closure reads complete, so this is not unsound.

`needs -root DIR -target FILE` (provisional) lists the tree files a TypeScript or JavaScript file needs. Each file has a reason (`import`, `embed` or `configuration`) and one shortest chain from the target. The configuration files are the `package.json`, `tsconfig.json` and `jsconfig.json` files the reader read, with their `extends` chain. `set` is `complete` when no stopper is reached. Otherwise it is `unproven`, the stoppers are named, the files are a lower bound and the exit code is 1. A config with `extends` or `references` reads unproven. It does not take `-provider`, and Python is not covered. The [reading](../bench/readings/library-platform/lp2-66a-needed-files.md) has the measured complete share.

## External input inventory

```sh
fathom-lang inventory -root .
```

The provisional JSON report lists Dockerfile base images, Kubernetes and Compose
images, external GitHub Actions uses, Terraform modules and provider requirements,
and Helm chart dependencies. `source` identifies the fact, entity, path and line.
The Go view `view.Inventory` takes the same standalone file results and can run
without opening the tree. Use `fathom-lang schema inventory` for the wire contract.

Pins describe written evidence. Digest and tag parts retain their written spelling.
A Dockerfile ARG default carries the `defaulted` value class. A Terraform version
range or a Helm dependency version carries `pin_class: constraint` and its written
text. The command evaluates no chart, action, provider or module. Local-only uses
and internal Docker stages stay outside the external inventory. A same-line site
whose fact cannot be paired uniquely keeps an `unknown` entry and its anchor.
Terraform module URL credentials, queries and fragments stay withheld. A module
locator with a query or fragment keeps an unknown pin.

For Kustomize, inventory lists remote files, Helm charts and image overrides.
It retains a chart name and withholds remote URLs and replacement values.
An explicit `newTag` can give a `tag` pin. A valid SHA-256 digest takes precedence.
A rename alone, a suffix, an invalid digest or two overrides of the same name on
one line leave the pin unknown. Both `images` and legacy `imageTags` are read.
These pins describe declarations before applying the overlay.

For CloudFormation, `cloudformation-template` entries trace to
`cloudformation.TemplateURL` or `cloudformation.Location` facts. A literal
application ID with a three-part version has pin class `tag`. A plain hosted
path is `unpinned`. Query strings, intrinsics and uncertain forms keep an
unknown pin. These facts record the classification only, and the reference
stays empty. Local template paths are links.

The supervised tree read reports skipped paths in the JSON. A read blocked by a
limit or an unreadable file exits 1 with the partial report. Usage errors exit 2.

## CycloneDX export

```sh
fathom-lang sbom -root . > ../bom.json
```

The export writes CycloneDX 1.6 JSON for the authored external references
observed by inventory. Each component carries its pin class and every source
site. Image versions use the written tag if present, then the written digest.
A digest also appears as a hash when CycloneDX can represent its algorithm.
An omitted package URL carries a reason. Missing registry and namespace
information stays unspecified.

Check `compositions[].aggregate` and `fathom:coverage-stop` before using the
bill to infer absence. An incomplete bill can still contain observed inputs.
The complete scope covers admitted inventory dialects with measured input
coverage. For Helm the evidence covers declared charts in `Chart.yaml`.
Values and templates retain an `input-capability-unproven` stop even when
the reader observes a literal image. Coverage metadata also names skips
and withheld sites. A hard tree-read stop writes the partial bill and exits 1.

The export covers written images, GitHub Actions, Terraform locators and
Helm chart names. Package graphs, image contents and registry resolution are
outside this scope. An unversioned component can still have a written pin
class or constraint. The opt-in replay validates the schema and compares
the scanner support for these types.

## Resource reads

`pkg/lang/iac` keeps what extraction discards: a resource's attributes. It never runs `init`, a plan, a provider or a program, and never expands a module.

```go
set, err := iac.ReadFile(ctx, "infra/main.tf", src)      // one file, routed by path and content
set, err := iac.ReadModule(ctx, os.DirFS(root), "infra") // one Terraform directory: variable defaults and locals resolved
// set.Resources[i].{Tool, Mode, Type, Name, Provider, Span, Attrs, Multiplicity}, set.SyntaxErrors, set.Dropped
```

- **Routing.** `.tf` and `.tofu` read as Terraform or OpenTofu. `.tf.json` and `.tofu.json` are not read (no resource, one syntax error). `Pulumi.yaml` reads as Pulumi YAML. A `.yaml`, `.yml`, `.json` or `.template` file reads as CloudFormation when it names a template format version, or has a `Resources` key and an `AWS::`, `Custom::` or `Alexa::` type. Any other file returns a `*iac.NoReaderError`.
- **Classes.** Each `Attr` has a `Path` (`versioning[*].enabled`: every nested block and list element takes `[*]`), a `Class`, the `Refs` its value reads and a `Span`. `literal` is written as a constant, `defaulted` resolves only through a variable default or a local chain ending in one, `reference` names another resource, data source, module output or parameter, `expression` is computed, and `unknown` could not be classified (a broken expression, or an override file that replaces it). Absence is not a class: "this attribute is unset" comes from comparing a read with a contract.
- **Values.** `Attr.Value` is empty unless the caller passes `iac.WithValues()`. Even then the reader withholds what its source marks secret (a `sensitive` or `ephemeral` variable's default, a `NoEcho` parameter, a Pulumi secret and `fn::secret`), and the attribute still reads `literal` or `defaulted`, so a check learns that a literal or default is there. A value past 1 MiB, or values past 16 MiB in all, refuse the whole input with `iac.ErrLimit`. An error never carries a value from the file.
- **Absence is never silent.** A section the reader cannot walk reads one `unknown` attribute with an empty path and counts in `SyntaxErrors`; a resource entry it does not read is named in `Dropped`.
- **Deadline.** Both reads take a context and return by `iac.DefaultReadDeadline` (30 seconds; `iac.WithDeadline(d)` lowers it, never raises it) with `iac.ErrDeadline`. The reader is abandoned, not stopped. After `GOMAXPROCS` abandoned reads are running a read starts nothing and returns `iac.ErrBusy`. A file over `iac.MaxFileBytes` (2 MiB), a directory over 64 MiB or 4,096 files refuses with `iac.ErrLimit`.
- **Determinism.** Every slice is non-nil and sorted, and equal inputs give byte-equal JSON.

Use `iac.WithTerraformDeclarations()` with `ReadFile` or `ReadModule` to
include variables, outputs, locals, provider requirements, and `moved`,
`removed` and `import` blocks. The CLI flag is `resources -declarations`.
Each declaration carries its name, source span, attribute classes and
written references. Unread forms carry a reason and `decidable_by` in the
read evidence. Declaration reads are value-free and reject a combined
value request.

`fathom-lang resources` prints the reads as JSON (see From a shell): `{"schema_version":1,"files":[{"path":...,"error":...,"result":...}]}`, where `result` has the field names of `iac.ResourceSet`. It reads in the supervised child `extract` uses, with `-deadline`, `-max-memory` and `-in-process`. `-module DIR` reads a Terraform directory as a module and is the first entry. A resource read has no `Incomplete` form, so a file whose child was killed has an `error` that starts `read-killed:` and a null `result`, and the run exits 1. A file no reader reads (a `.go` file) has an `error` too.

The output also has `coverage` (provisional), and so does `facts`. It is `iac.ProjectResourceCoverage` of each read: one `coverage` record per file for the `resources` family, with its `path`, `scope`, `state` and ground codes. Each unknown reason is one ground. A dropped entry, or a gap that names no file, counts against every file of its read. A failed read is `unvouched`. In `facts`, a subtree the walk could not list is one `unvouched` record of scope `tree`, and a resource file the tree read skipped is `unvouched` unless the resource reader read it. A `.json` file with a Kubernetes manifest is `unvouched` with ground `unclassified`, because no resource reader takes it.


### Kubernetes YAML manifests

The resource door admits plain identifying fields on a block mapping.
Competing CloudFormation and Kubernetes root identities are refused.
A flow-style Kubernetes YAML root reports `unsupported-form`. Kubernetes
JSON manifests await a later reader. CloudFormation JSON uses its
established decoder.

Use `fathom-lang resources manifest.yaml` for written resource identities
and attribute evidence. Documents and items in flat `List` or typed List wrappers are separate
occurrences. The type is `apiVersion/kind`. The name is `metadata.name`,
and an omitted namespace stays absent. A missing name, YAML ambiguity or
an unreadable document carries a plain-input reason and source span.

Use `resources -values manifest.yaml` to disclose the checked-in
[Kubernetes value paths](../../internal/iacfacts/kubernetes_values.go).
They include typed policy settings and selected identity and wiring values.
Secret and ConfigMap data, environment values, command arguments and
annotations stay withheld. An image uses the shared registry, repository,
tag, digest, pin class and value class keys with the written slot's span.
Check the source image attribute's class before using its derived parts.
The result describes the authored sources. It performs no schema
validation, admission, rendering or target resolution.

### Contracts

A catalog is a deterministic zip of one provider's major line that an operator builds from a local `tofu providers schema -json` export and installs; nothing here downloads one. `iac.ImportCatalog` builds it with the code `fathom iac import` uses, so a consumer needs no `fathom` binary (see Building a catalog). `iac.OpenCatalog(path)` validates its manifest (format, kind, source, line, a version list that is valid, ascending and inside the line) and reads no schema. Each lookup opens the zip, reads one version index and one blob, and closes it, so a `Catalog` holds no file and no memo.

```go
cat, err := iac.OpenCatalog("aws.v6.iaccat.zip")
ct, err := cat.Contract(cat.Source(), "6.2.0", "aws_s3_bucket") // exact version; a nearest one is never answered
// ct.Attributes[i]: Path (versioning[*].enabled), Type, Required, Optional, Computed, Sensitive, WriteOnly, Deprecated, Replacement, JSONPath
```

`Contract` looks the type up as a resource, then a data source, then an ephemeral resource (`KindContract` asks for one), and `ct.Digest` and `ct.Catalog` with each attribute's `JSONPath` let a reader check an answer against the catalog. A type or version the catalog lacks is a `*iac.CatalogError` that matches `iac.ErrNotFound`. A catalog carries replacement facts (what changing an attribute does to the resource, with the source it came from) only when its manifest says so: a catalog built from exports has none until the Go source scan lands (`ct.ReplacementFacts` is `absent` and every `Replacement` is nil), and a CloudFormation catalog's are the registry schemas' own `createOnlyProperties` and `conditionalCreateOnlyProperties` (`contract`), with a nested pointer such as `/properties/Tags/*/Key` spelled `Tags[*].Key`. A CloudFormation property reads `required` from the schema's required list and `optional` unless it is required or read-only (a read-only property is `computed`). A nested entry reads the same from its own object's required list when the importer resolved that object through definitions and `$ref`. When it could not, the entry has `required` false, `optional` false and `computed` false: the catalog states neither, which is not optional and not unrequired.

```
$ fathom-lang contract -catalog aws.v6.iaccat.zip -version 6.2.0 aws_s3_bucket versioning
```

prints `{"schema_version":1,"contract":{...}}` with the attributes at and under `versioning`. With only `-catalog` it prints the catalog's source, line and versions. A type, version or provider the catalog lacks exits 1 with the reason on standard error.

### Comparing resource declarations

Pass the two resource reads to `iac.DiffResources(before, after)`. Use
repository-relative paths for both reads so the comparison can identify
the same declaration across revisions. A Terraform declaration can move
between files in one module directory and retain its address. Changes
report attribute paths and classes, plus any change to the written instance
kind or class. An incomplete read can leave an addition or removal unknown.
Equal observed classes leave the value change unknown.

For CloudFormation, pass an optional `iac.ResourceSources` with the
`Before` and `After` template bytes keyed by their respective read paths.
The comparison checks the full declaration inventory and value-free
evidence of each supplied document under comparison. It uses the IF-C4
spelling rules for properties. A mismatch leaves the declaration change
unknown, including a possible addition or removal.

### Building a catalog

```go
res, err := iac.ImportCatalog(iac.ImportRequest{
    Dir:     "catalogs",
    Exports: []iac.Export{{Version: "6.2.0", Path: "aws-6.2.0.json"}}, // tofu providers schema -json, one provider
})
cat, err := iac.OpenCatalog(res.Path)
```

```
$ fathom-lang catalog import -dir catalogs -version 6.2.0 aws-6.2.0.json
$ fathom-lang catalog import -dir catalogs -region us-east-1 schemas.zip
```

An export is the output of `tofu providers schema -json` for exactly one provider and one major line, made at the version you assert (it is recorded as given and not checked). A catalog built from exports carries attributes, required, sensitive, deprecated and upgrade-impact facts and no replacement facts, and its manifest says `replacement: absent`; so do `res.ReplacementFacts` and `res.Facts`. A catalog already in `Dir` for the same line is merged, never dropped: the result lists what was added, kept, unchanged and replaced, and a release whose content differs is refused unless `Replace` is set. A CloudFormation registry schema zip you fetched builds that region's catalog (`SchemaZip` with `Region`; source `aws/cloudformation`, one snapshot per region, keyed by a digest that ignores the zip's embedded build time, with `Date` the day it was built). Nothing is downloaded, a URL is refused, and nothing is installed when anything is refused. `catalog import` prints `{"schema_version":1,"catalog":{...}}` with the path, source, line, versions and `replacement_facts`.

The runnable versions are the godoc examples on `iac.ReadFile`, `iac.ReadModule`, `iac.OpenCatalog` and `iac.ImportCatalog`.

---

## Reading hostile input

A parser can hang, allocate without bound or overflow the stack on a file of a few kilobytes, and guards have not ended that: each round of review closed the shapes it named and found new ones. So the library promises two boundaries.

- **In process, a deadline.** `Reader.Extract` returns by `lang.DefaultReadDeadline` (30 seconds; `WithLimits(lang.Limits{ReadDeadline: d})` lowers it). A read that overruns reads `Skipped` `read-deadline` and `Incomplete`, with a `read-deadline:` note and none of its facts. The parser is abandoned, not stopped: it keeps its CPU and memory until it returns. After `GOMAXPROCS` abandoned reads are still running, `Extract` starts nothing and returns `Skipped` `busy`, and recovers when they finish. A fatal stack overflow, a parser that never returns and a read that allocates without bound still take the calling process down or starve it.
- **Across a process, a kill.** `fathom-lang extract` (and `resources`, which runs the same supervisor) is the way to read input you do not trust. It reads in a child process it supervises, and kills and restarts the child when a file takes longer than the deadline plus a margin, when the child dies for any reason, or when it holds more than `-max-memory` (4 GiB by default).

A file the supervisor killed does not stop the batch. Its entry has no error and an `Incomplete` result with one note that says why, and the files around it read as they would have:

```json
{
  "path": "evil.tf",
  "error": "",
  "result": {
    "dialect": "", "language": "", "skipped": "",
    "symbols": [], "references": [], "unresolved": [], "facts": [],
    "level": "", "incomplete": true,
    "notes": ["read-killed: the reader process ended while it read this file (exit status 2: fatal error: stack overflow), so none of its facts are returned"]
  }
}
```

Treat `Incomplete` as "not read". The exit status stays 0 for such a file, as for any `Incomplete` result: read the JSON. `-deadline` lowers the per-file deadline, `-max-memory 512MiB` lowers the memory limit, and `-in-process` turns the supervisor off. A library caller reads in process, so to get the same protection run `Reader.Extract` in a process of your own that you can kill. Output is byte-equal in both modes for a batch that faults nowhere.

During supervised reads, Ctrl-C ends the active child exchange and the command exits 1. `extract`,
`at`, `outline` and `resources` retain completed results and report the active item with
`context canceled`. `links` and `inventory` retain completed reads and mark canceled paths in
`skipped`. An interrupt while preparing an `extract` sibling list ends the run before source
file reading starts. The usual Ctrl-C behavior resumes before the command writes its report.

## Go dependencies across every build

`fathom-lang deps -any-build` and `closure -any-build` (provisional) read all Go builds at once. A file with a build
constraint, a platform name suffix or `import "C"` counts as a package sibling and an import target. Each edge or arc
from or to such a file says `build_tagged`, so it may be absent from the build you run. A file that no build includes,
two package names in one folder, an unparsed file and a `vendor` folder still stop as before. Go callers use
`deps.WithAnyGoBuild()`.

```sh
fathom-lang closure -reverse -any-build util/util.go
```

With or without the flag, an external test file (`package x_test` beside `package x`) reaches its own package folder.

## Maintained

This doc covers: `pkg/lang/iac` (`iac.ReadFile`, `iac.ReadModule`, `iac.WithValues`, `iac.WithTerraformDeclarations`, `iac.DiffResources`, `iac.WithDeadline`, `iac.OpenCatalog`, `Catalog.Contract`, `iac.ImportCatalog`), `pkg/lang` (`lang.New`, `Reader.Extract`, `Reader.Dialects`, `WithDialects`, `WithExtractor`, `WithLimits` and the read deadline, `EnableCompilationCache`, `OpenResultCache`, `WithResultCache`), `pkg/lang/cue`, `pkg/lang/deps`, `pkg/lang/deps/boundaries`, `pkg/lang/export`, `pkg/lang/langtest`, `pkg/lang/view`, `cmd/fathom-lang` (its extract (with -rows, -archive and -validate-archive), rows, schema, outline (with -skeleton), at, window, links, inventory, facts, sbom, treedelta, annotate, find, occurrences, roles, segment, align, splice, closure, cycles, paths, serve, dialects, resources, deps (with -rows), pathfilters, boundaries, contract and catalog import commands, the `-root`, `-siblings`, `-walk`, `-cache`, `-result-cache`, `-pack`, `-deadline`, `-max-memory` and `-in-process` flags, its supervised child and the JSON goldens), and the same extraction as `fathom ingest`. Update it when these change.
