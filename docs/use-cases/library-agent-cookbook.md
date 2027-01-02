# Agent Cookbook for the Language Library

Jobs a coding agent does over source files and configuration, each as one recipe on `fathom-lang`: the exact command, the shape of the output and what unknown means for that job. No store, daemon, index, network or server.

Every command block below marked as a recipe is run by `TestAgentCookbook` in `cmd/fathom-lang`, which builds the binary, runs the exact text against a small tree and validates each JSON output, including the package record written to a file, against the binary's own `fathom-lang schema` output where a schema exists. The tool definitions in [examples/lang/agenttools/tools.json](../../examples/lang/agenttools/tools.json) are run the same way. A recipe that stops running, or whose output stops validating, fails the gate. Each verb of the usage text must also have been invoked by its recipe: the test puts a wrapper named `fathom-lang` first on `PATH` and logs what the recipes actually ran, so a verb named only in a comment, an `echo` or a quoted string has no coverage. LBK-11's cookbook links this chapter when it lands.

## The tree the recipes run on

```
app.py          class Greeter (method hello) and main; imports os and util
util.py         def helper
pkg/a.go        func A calls B; func B
ver/ver.go      func Version, with a two-line doc comment (recipe `window`)
ver/README.md   names Version in a code span (recipe `mentions`)
cmd/app/main.go package main; imports example.com/fixture/pkg (recipe `rollup-dependents`)
svc/svc.go      package svc; imports example.com/fixture/pkg (recipe `rollup-dependents`)
cmd/tool/main.go package main; imports example.com/fixture/svc, so reaches pkg in two hops (recipe `rollup-dependents`)
go.mod          module example.com/fixture
web/index.ts    imports ./lib; function run
web/lib.ts      function add
rules.json      two boundary rules (recipe `boundaries`)
Dockerfile, .github/workflows/ci.yml, coverage.json     an image, an action and a path filter (recipes `inventory` and `pathfilters`)
deploy/         a kustomization naming one file that exists and one that does not (recipe `links`)
infra/main.tf   one Terraform resource (recipe `resources`)
```

It is a git repository with one commit and an uncommitted change (recipe `diff-symbols`). Replace these paths with yours.

---

## Shape of a file before reading it

Read a small file whole. Use the outline for a large one. The crossover is a measurement of size, not of agent benefit: the table "By file size" in [the HLP-2 reading](../bench/readings/library-roadmap/hlp-2-file-outline.md) gives the median of outline bytes over file bytes by line count and dialect.

| Lines | Median outline over file, across Go, JavaScript, Python and TypeScript |
|---|---|
| 1 to 49 | 27% (Go) to 84% (Python) |
| 50 to 199 | 15% (JavaScript) to 27% (Python) |
| 200 to 999 | 9% (JavaScript) to 18% (TypeScript) |
| 1,000 and over | 7% (JavaScript) to 12% (Python) |

Below about 50 lines the outline is a large share of the file, so read the file. From a few hundred lines up the outline is a small share. The reading sets no bar by size, and it does not measure whether an agent does better with an outline. The size bar it did set (median at or under 20% per dialect) was missed for Python (58.31%) and TypeScript (24.17%).

```sh recipe=outline
fathom-lang outline app.py
```

```text sample=outline
# app.py dialect=python level=L4
1-9 module <module>
  4-6 class Greeter
    5-6 function Greeter.hello  def hello(self, name):
  8-9 function main  def main():
# symbols=4 references=4 unresolved=0 facts=0 notes=0
```

One header line, one line per symbol (`START-END kind name  signature`, nested by line span) and one footer with counts. The JSON form validates against `fathom-lang schema outline`, and `-max-nodes N` caps the nodes:

```sh recipe=outline-json
fathom-lang outline -format json -max-nodes 50 app.py web/index.ts
```

**Unknown here.** `END` is `?` when the extractor computed no end line, so that symbol's span and its children are not known. `incomplete` or `skipped=REASON` in the header says the read was partial, and symbols may be missing. `syntax_error_count=N` in the header of a TypeScript, TSX or JavaScript file says its grammar could not fit N places in it: the reader may have missed declarations there, so the outline is what was read, not everything the file holds, and its nesting does not say which symbol is innermost. A footer ending in `omitted=N` says `-max-nodes` dropped N nodes. The outline holds only strings the read carries, never source text, so it cannot show a body: read the lines it names.

## Which function a stack-trace line or a diff hunk belongs to

`at` answers `PATH:LINE` and `PATH:LINE-END`, in argument order, reading each file once.

```sh recipe=at-line
fathom-lang at app.py:6 pkg/a.go:9
```

```json sample-elided=at-line
{"schema_version":1,"queries":[
  {"path":"app.py","start":6,"end":6,"status":"found",
   "enclosing":{"key":"app.Greeter.hello","name":"Greeter.hello",...,"line":5,"end_line":6,...},
   "touched":[...],"complete":true,"error":""},
  ...],"schema":"at","tier":"provisional"}
```

(Abridged, `...` marks what the output has and the sample leaves out, and the output is indented: each symbol carries `key`, `name`, `package`, `kind`, `canonical`, `line`, `end_line`, `signature` and `tier`. The output validates against `fathom-lang schema at`.)

For a range, such as one diff hunk, `enclosing` is the innermost symbol that holds the **whole** range, and `touched` is every symbol the range reaches:

```sh recipe=at-range
fathom-lang at pkg/a.go:7-14
```

Lines 7 to 14 reach both `A` and `B` and no single symbol holds them, so `status` is `none`, `enclosing` is null and `touched` lists `A` and `B`. A range inside one function gives `found`.

**Unknown here.** `status` is `unknown` when the read cannot decide: the file read incomplete or skipped, or a symbol with no end line may hold the line. Then `enclosing` is a hint or null, and `complete` false says `touched` may be missing symbols. `none` means the read was complete and no symbol holds the range, which is a fact about the file, not a failure to look. Act on `found` and `none`. Treat `unknown` as "read the file". Exit 2 is a bad query (a line below 1, an end below the start). Exit 1 is a file that could not be read, with its `error` set.

On Python, JavaScript and TypeScript the reader emits a symbol that spans the whole file, so every line is `found`, often as that module symbol. The exception is a TypeScript, TSX or JavaScript file whose grammar could not fit part of it (`syntax_error_count` above zero in `extract`): the reader may have missed a declaration there, so every line of that file is `unknown`, with the nearest symbol read as the hint. Check `enclosing.canonical` before you treat `found` as inside a function. On Go, `none` is a line outside every declaration (the package clause, imports, top-level comments). Both are measured in [the HLP-1 reading](../bench/readings/library-roadmap/hlp-1-span-lookups.md).

## Which symbols a diff touches

`git diff -U0` prints one hunk header per change, `@@ -OLD +START,COUNT @@`. The script turns each into a `PATH:START-END` query on the working tree and runs one `at`. Pass a base revision, default `HEAD`.

```sh recipe=diff-symbols
base=${1:-HEAD}
case $base in -*) echo "base must be a revision, not an option" >&2; exit 2 ;; esac
git rev-parse --verify --quiet "$base^{commit}" >/dev/null || { echo "base is not a commit in a git work tree: $base" >&2; exit 2; }
top=$(git rev-parse --show-toplevel) && [ -n "$top" ] && cd "$top" || { echo "not in a git work tree" >&2; exit 2; }
diff=$(git -c core.quotePath=false diff -U0 --inter-hunk-context=0 --submodule=short --no-renames --no-color --no-ext-diff --no-textconv --src-prefix=a/ --dst-prefix=b/ "$base" --) || { echo "git diff failed" >&2; exit 2; }
others=$(git -c core.quotePath=false ls-files --others --exclude-standard) || { echo "git ls-files failed" >&2; exit 2; }
parsed=$(printf '%s\n' "$diff" | awk '
/^diff --git / { if (blk != "" && !said) printf "n change with no changed lines: %s: not queried\n", blk; blk = $0; said = 0; inhdr = 1; file = ""; old = ""; next }
inhdr && /^--- / { old = ($0 == "--- /dev/null") ? "" : substr($0, 7); next }
inhdr && /^\+\+\+ / {
  if ($0 == "+++ /dev/null") { file = ""; said = 1; printf "n deleted file %s: not queried\n", old } else file = substr($0, 7)
  next
}
inhdr && /^Binary files / { said = 1; printf "n binary change: %s: not queried\n", $0; next }
/^@@ / {
  inhdr = 0
  if (file == "") next
  split($3, r, ",")
  start = substr(r[1], 2) + 0
  n = (r[2] == "") ? 1 : r[2] + 0
  said = 1
  if (n == 0) { printf "n deletion-only hunk in %s after line %d: not queried\n", file, start; next }
  printf "q %s:%d-%d\n", file, start, start + n - 1
}
END { if (blk != "" && !said) printf "n change with no changed lines: %s: not queried\n", blk }') || { echo "awk failed" >&2; exit 2; }
parsed=$(printf '%s\n' "$parsed"; [ -z "$others" ] || printf '%s\n' "$others" | sed 's/^/n untracked file /; s/$/: not queried/') || { echo "sed failed" >&2; exit 2; }
notes=$(printf '%s\n' "$parsed" | sed -n 's/^n //p') || { echo "sed failed" >&2; exit 2; }
queries=$(printf '%s\n' "$parsed" | sed -n 's/^q //p') || { echo "sed failed" >&2; exit 2; }
[ -z "$notes" ] || printf '%s\n' "$notes" >&2
if [ -z "$queries" ]; then
  [ -z "$notes" ] || { echo "changes exist but none could be queried" >&2; exit 3; }
  echo "no changes against $base" >&2; exit 0
fi
fathom-lang at -- $queries
```

On the tree above it reports `Greeter.hello` in `app.py`, and `A` and `B` in `pkg/a.go`, each `found`, and it prints a note on stderr for the line removed from `util.py`. The output is the `at` document of recipe `at-line`.

**Unknown here.** Everything in recipe `at-line` applies per hunk: a hunk whose `status` is `unknown` or whose `complete` is false may belong to a symbol the read did not place. Some changes cannot be queried at all, and the script names each one on stderr as `not queried`: a deletion-only hunk (it has no new lines, so to place it run `at` on the base revision's file), a deleted file, a binary change, a change with no changed lines (a mode change, or an empty file added or deleted) and an untracked file (`git diff` does not list it). It pins the diff shape with explicit flags (`--no-textconv`, `--submodule=short`, `--inter-hunk-context=0`), so a diff driver or a diff setting cannot shift, merge or hide the queried lines. A changed submodule is queried at its path and reads as a file that could not be read (exit 1), not as no change.

Exit codes say what empty output means:

| Exit | Meaning |
|---|---|
| 0 | The changes were queried, with stdout the `at` document and the notes above on stderr for what was skipped. Or there were no changes at all: stdout is empty and stderr says `no changes`. |
| 2 | The base is an option (starts with a dash), is not a commit, or a tool failed: git outside a work tree or with no commit yet, or awk or sed. Stdout is empty and stderr says which. Never read this as no changes. |
| 3 | Changes exist but none could be queried, such as a diff that only deletes lines or only changes a mode. Stdout is empty and stderr names each change. Which symbols were touched is **unknown**, not none. |
| 126 | The diff was too large for one `at` call (the system's argument-length limit). Nothing was queried. Split the diff by path. |

Other limits: a very large diff can exceed the system's argument-length limit, and then `at` does not run and the exit is 126 (split the diff by path); paths with spaces or newlines break the word splitting, and a renamed file is read as a deleted file at its old path (noted on stderr, not queried) plus a new file at its new path, queried whole, because the diff runs with `--no-renames`. Paths print unquoted and a path that starts with `-` is passed after `--`, so both are queried as paths.

## What a file depends on, and what is unknown

```sh recipe=deps
fathom-lang deps app.py web/index.ts pkg/a.go
```

```json sample-elided=deps
{"schema_version":1,"files":[
  {"path":"app.py","dialect":"python","measured":true,"trusted":false,"complete":false,
   "edges":[{"from":"app.py","kind":"import","raw":"util","to":"util.py","resolution":"file",...,"line":2,...}],
   "unknowns":[{"from":"app.py","code":"outside-tree","raw":"os","line":1,...}, ...]},
  ...],"schema":"deps","tier":"provisional"}
```

Paths are repository-relative with forward slashes, and each is read once. An edge has a `resolution` of `file`, `directory`, `external` or `unknown`, and `to` names the target when there is one. An external edge also carries `package_url` (provisional), read from the pinned version of a Go, npm or Cargo package, or `package_withheld` with one reason: `unpinned`, `ecosystem-unmeasured` or `target-shape`. The URL claims a name and a version, never a registry.

**Unknown here.** A file with any unknown is `complete: false`, and an unmeasured reader (Go today) is always incomplete: the edge list is then a floor, not the whole set. An import with `resolution` `unknown` or a `dynamic-import` unknown is a dependency the reader saw and could not place, not an absent one. An `outside-tree` unknown says no file in the repository view can supply that name, and nothing about what does. `decidable_by` names what would settle it (a config file, a lockfile, a declaration, the toolchain). Read `complete` before skipping work on the strength of an edge list. The full rules are in [dependency-edges](../contracts/dependency-edges.md).

Each file also has a `coverage` list (provisional), and `-rows` has `coverage` rows: one record per edge kind that reads `vouched`, `partial` or `unvouched`, with its `grounds`. Anything but `vouched` means a missing edge of that kind is not proof that there is none. Only `import` can read `vouched` today.

For one reproducible tree export, `deps -tree` inventories the plain repository once and writes a companion beside the transport. The companion binds the exact output bytes, the caller-spelled root, the inventory and skips, plus the reader dialect/kind table. Its commit is unknown unless a caller supplies `-commit`; the command does not inspect Git. Use `-rows` for version-2 rows, where skip rows follow all file rows.

```sh recipe=deps-tree
mkdir -p workspace/tmp
companion=workspace/tmp/deps-tree-companion.json
fathom-lang deps -tree -root . -companion "$companion" >/dev/null
cat "$companion"
rm -f "$companion"
```

The nested `deps` document is unchanged. The companion validates against `fathom-lang schema deps-tree`.

A Dockerfile below the root has no build context in its bytes, so plain `deps` reads its local sources as unknown. `deps -build-context DIR DOCKERFILE` (provisional) takes the context from you, for example from a Compose `build` section, and reads each `COPY`, `ADD` and bind-mount source as tree files or directories. `ignore_file` names the ignore file that applied. A source it cannot read stays an unknown.

## Does a change break a declared boundary

A rule file declares which files may not import what. For example `rules.json`:

```json
{"schema_version":1,"rules":[
  {"id":"app-not-util","from":["app.py"],"deny":["util.py"],"reason":"app reaches util through its package"},
  {"id":"web-isolated","from":["web/**/*.ts"],"deny":["**/*.py"],"reason":"web stays out of the Python tree"}]}
```

```sh recipe=boundaries
fathom-lang boundaries --rules rules.json app.py web/index.ts web/lib.ts
```

Stdout is one JSON document with a verdict per rule (`clean`, `violated` or `unverified`), the violating edges with their line, and the files whose evidence was incomplete. Findings go to stderr as text. Pass the changed files (`git diff --name-only`) to check a change, or no path to check every file a rule governs. Exit 1 means a violation or a file that could not be read. Here `app-not-util` is violated by `app.py:2 -> util.py` and `web-isolated` is clean, so the exit is 1.

**Unknown here.** `unverified` is not `clean`. It means a rule matched no file, or a matched file was incomplete or read by an unmeasured reader, so a violation could be hiding. Exit 0 covers both `clean` and `unverified`: add `--strict` to fail on `unverified` too, which is the setting for a gate. Built-in Go uses measured admission. For an unmeasured reader, `--trust-unmeasured ID` opts in and `trusted` records the choice.

Add `--sarif` (provisional) for SARIF 2.1.0 on stdout: each violating edge is an error and each gap in a rule's evidence is a result of kind `open`, with the provenance header in the run properties. Stderr and exit codes are the same.

## Ad hoc questions over a tree

`extract -rows` prints JSON Lines, one object per line, that SQLite or DuckDB query with no glue code. `-walk` makes every file under the working directory visible as a sibling, which some dialects need to classify a file.

```sh recipe=rows
git ls-files -z -- '*.go' '*.py' '*.ts' | xargs -0 fathom-lang extract -walk -rows
```

`extract` without `-rows` prints one nested JSON document, `{"schema_version":1,"files":[...]}`, with each file's `result` or `error`. It validates against `fathom-lang schema extract`.

```sh recipe=extract-json
fathom-lang extract pkg/a.go util.py
```

`extract -archive` (provisional) reads a tarball without extracting it. The output is JSON Lines with a header, one row per file and a footer that counts the rows and digests every line before it, so a cut stream is detectable. It validates against `fathom-lang schema archive`. With `-out FILE` a rerun resumes a partial FILE to the same bytes. Name several tarballs as `-archive NAME=TAR`.

```sh recipe=extract-archive
tar -cf "${TMPDIR:-/tmp}/cookbook-src.tar" pkg/a.go util.py
fathom-lang extract -archive "${TMPDIR:-/tmp}/cookbook-src.tar"
```

Load each line into a table with one text column, `rows(doc TEXT)`, with any loader that puts one line in one row. For a very large tree `xargs` splits the list into several runs, and each prints its own `header` row, which the views below ignore. The views read the row kinds out of that column with SQLite's JSON functions:

```sql recipe=sql-setup
CREATE VIEW file AS SELECT json_extract(doc, '$.path') AS path, json_extract(doc, '$.dialect') AS dialect, json_extract(doc, '$.level') AS level, json_extract(doc, '$.skipped') AS skipped, json_extract(doc, '$.incomplete') AS incomplete, json_extract(doc, '$.error') AS error FROM rows WHERE json_extract(doc, '$.row') = 'file';
CREATE VIEW symbol AS SELECT json_extract(doc, '$.path') AS path, json_extract(doc, '$.i') AS i, json_extract(doc, '$.name') AS name, json_extract(doc, '$.canonical') AS canonical, json_extract(doc, '$.line') AS line, json_extract(doc, '$.end_line') AS end_line FROM rows WHERE json_extract(doc, '$.row') = 'symbol';
CREATE VIEW reference AS SELECT json_extract(doc, '$.path') AS path, json_extract(doc, '$.i') AS i, json_extract(doc, '$.from') AS src, json_extract(doc, '$.to') AS dst, json_extract(doc, '$.to_key') AS to_key, json_extract(doc, '$.line') AS line FROM rows WHERE json_extract(doc, '$.row') = 'reference';
```

Symbols per canonical kind per file:

```sql recipe=sql-symbols-per-kind
SELECT path, canonical, COUNT(*) FROM symbol GROUP BY path, canonical ORDER BY path, canonical;
```

The five longest symbols, among those with a known span:

```sql recipe=sql-longest-symbols
SELECT path, name, end_line - line + 1 AS lines FROM symbol WHERE line > 0 AND end_line >= line ORDER BY lines DESC, path, name, line LIMIT 5;
```

References whose target is not a symbol of the same file, per file:

```sql recipe=sql-refs-without-target
SELECT r.path, f.dialect, COUNT(*) FROM reference r JOIN file f ON f.path = r.path WHERE r.to_key = '' GROUP BY r.path, f.dialect ORDER BY r.path;
```

```sh recipe=rows-sql-kit
fathom-lang rows -engine sqlite -file rows.jsonl
```

`fathom-lang rows` prints the SQL load script and views for the export (use `-engine duckdb` for DuckDB). It opens no file: it prints SQL for you to run, with `-file` naming the export you saved from the `rows` recipe above. The views carry the same row kinds as the three above, and the script's own comment says that joins are exact only when the `rows_identity_duplicates` view is empty, so run that check first.

**Unknown here.** A symbol with `end_line` 0 has no known span: the longest-symbols query leaves it out, so it never ranks, whatever its real size. A reference with an empty `to_key` has a target that is another file, a library, an ambiguous name or a construct the read did not place. It is not a proof the target does not exist, and nothing here joins across files. A `file` row with `incomplete` 1, a `skipped` reason or an `error` is a file whose rows may be partial or absent: `SELECT path, skipped, incomplete, error FROM file WHERE incomplete = 1 OR skipped != '' OR error != ''` lists them, and a result that matters should be read with that list beside it.

---

## Tool definitions

`examples/lang/agenttools/tools.json` holds one definition per job in the common function-calling form: `name`, `description`, `input_schema` (JSON Schema), a `command` argv template, the `output` format and schema, the `exit_codes` and an `example_input`. A `{name}` element is replaced by the parameter (an array parameter becomes one argument per item), and no shell parses a value. The template puts `--` before user-supplied paths so a value that starts with `-` is a path, not a flag. The diff tool runs the recipe `diff-symbols` script, rejecting a base that starts with `-`. The file is a definition list for your own runner: there is no server and no MCP surface here (ADR-116).

| Job | Tool | Recipe |
|---|---|---|
| 1 | `outline_file` | outline |
| 2 | `enclosing_symbol` | at-line, at-range |
| 3 | `symbols_touched_by_diff` | diff-symbols |
| 4 | `file_dependencies` | deps |
| 5 | `boundary_check` | boundaries |
| 6 | `tree_rows` | rows (the SQL is yours to run) |

## Find a written symbol name

The canonical kind and dialect narrow the name search. A value that no symbol can carry exits 2 and lists the accepted ones.

```sh recipe=find
fathom-lang find -kind function -dialect go -max 10 A
```

Check the last row for skipped paths and truncation. With `-dialect go`, as here, that row never holds `unfit`, because the list names only files the `-dialect` filter admits. Without the filter, or with `-dialect typescript` or `-dialect javascript`, `unfit` lists each TypeScript, TSX or JavaScript file the search read whose grammar could not fit part of it (reason `unfit-syntax`). Its matches are printed, but the reader may have missed declarations in it, so a name not found there is not shown absent, and the run exits 1.

`find` and `links` parse in several child processes, the smaller of 4 and the cores. `-jobs N` sets the number, from 1 to 16, and the output does not depend on it. Each child keeps its own memory limit. A file that ends its child is the only one lost, and it reads `unreadable`.

## Which files depend on this file, and which could not be decided

`deps -rows` (provisional) prints the direct dependencies of [recipe `deps`](#4-what-a-file-depends-on-and-what-is-unknown) as JSON Lines, one `file` row per file with `complete`, `measured` and `trusted`, one `edge` row per edge and one `unknown` row per unknown, so a cross-file question is one SQL join.

```sh recipe=deps-rows
git ls-files -z -- '*.go' '*.py' '*.ts' | xargs -0 fathom-lang deps -rows
```

For a very large tree `xargs` splits the list into several runs, and each prints its own `header` row and sorts only its own files. Load each line into a table with one text column, `rows(doc TEXT)`, then read the three row kinds out of it:

```sql recipe=sql-deps-setup
CREATE VIEW dep_file AS SELECT json_extract(doc, '$.path') AS path, json_extract(doc, '$.dialect') AS dialect, json_extract(doc, '$.complete') AS complete, json_extract(doc, '$.measured') AS measured, json_extract(doc, '$.trusted') AS trusted FROM rows WHERE json_extract(doc, '$.row') = 'file';
CREATE VIEW dep_edge AS SELECT json_extract(doc, '$.path') AS path, json_extract(doc, '$.i') AS i, json_extract(doc, '$.to') AS dst, json_extract(doc, '$.resolution') AS resolution, json_extract(doc, '$.kind') AS kind, json_extract(doc, '$.line') AS line FROM rows WHERE json_extract(doc, '$.row') = 'edge';
CREATE VIEW dep_unknown AS SELECT json_extract(doc, '$.path') AS path, json_extract(doc, '$.i') AS i, json_extract(doc, '$.code') AS code, json_extract(doc, '$.line') AS line, json_extract(doc, '$.decidable_by') AS decidable_by FROM rows WHERE json_extract(doc, '$.row') = 'unknown';
```

Which files depend on `web/lib.ts`, with a third answer for a file the read could not decide:

```sql recipe=sql-deps-dependents
SELECT f.path, CASE WHEN EXISTS (SELECT 1 FROM dep_edge e WHERE e.path = f.path AND e.dst = 'web/lib.ts' AND e.resolution = 'file') THEN 'depends' WHEN f.complete = 1 THEN 'no' ELSE 'undecided' END AS answer FROM dep_file f ORDER BY f.path;
```

The files that could not be decided, with what stopped the read and what would settle it:

```sql recipe=sql-deps-undecided
SELECT f.path, u.code, u.decidable_by FROM dep_file f JOIN dep_unknown u ON u.path = f.path WHERE f.complete = 0 AND NOT EXISTS (SELECT 1 FROM dep_edge e WHERE e.path = f.path AND e.dst = 'web/lib.ts' AND e.resolution = 'file') ORDER BY f.path, u.i;
```

**Unknown here.** No edge row for a file is not "no dependency" unless its `file` row has `complete` 1. A file that is not complete answers `undecided`, never `no`: its edge rows are a floor. In this tree `app.py` is undecided about `web/lib.ts`. Its `import os` names a dependency the tree cannot supply. An `edge` row with `resolution` `unknown` is a dependency the reader saw and could not place, and it matches no target. `-rows` does not combine with `-export`: exit 2.

## Which file points at which, and which pointers are unresolved

`links` joins the local files of the configuration dialects (kustomize, Kubernetes, GitHub Actions, Helm templates and the rest of the link families) and the files shell scripts source or run (family `bash`), and prints one link per pointer found. `-family ID` narrows it.
`links` joins the local files of the configuration dialects (kustomize, Kubernetes, GitHub Actions, Helm templates, Makefiles, Taskfiles and the rest of the link families) and prints one link per pointer found. `-family ID` narrows it.

The `checkov-resource` family is experimental. It joins each custom Checkov check to the resource and data blocks of the types it names. A link says the check examines the block, not that the block passes. A check whose types match no block is `unmatched`. A check of provider blocks has status `provider`, names the provider in `provider` and has no `to`.

```sh recipe=links
fathom-lang links
```

Each link has a `family`, an `edge`, a `from` file and key, a `to` (a path and key, or null), a `line` and a `status`. `linked` and `candidate` name a target. `unknown` and `missing` carry a `reason`, and `missing` also names in `target` the path it looked for. In this tree the kustomization links `deploy/deployment.yaml` and reads `missing.yaml` as `missing` (`target-not-in-tree`), `var.acl` reads `missing` (`name-not-declared`) because no file in `infra` declares it, and the workflow's `actions/checkout` and `x/y` are `remote`. The output validates against `fathom-lang schema links`.

**Off by default.** A `helm-values` link with `off_by_default` true is a read that the chart's default values turn off, so a change to the key renders nothing until another value turns the condition on. A link without it is not proven live: a condition the defaults do not decide marks nothing.

**Missing.** A `missing` link is stated only where the tree was read at `target` and holds nothing there, no `.gitignore` rule matches it and no submodule holds it. Gate broken references on this status.

**Unknown here.** An `unknown` link is a pointer the reader saw and could not place, not a pointer to nothing: `to` is null and `reason` says why. Examples are `remote`, `outside-tree`, `site-route` (a route of a site generator), `runtime-path` (a step action under a directory the tree does not hold) and `target-not-in-tree` (an ignored path, an optional include or a shell path that depends on the working directory). Kubernetes, Helm, image and policy names are never `missing`, because something outside the tree may supply them. The exception is a Kubernetes port name (`target-port`, `backend-port`) that every matching object in the tree was read for and none declares. In a git tree `skipped` names `.git` (`vcs-metadata`) and any file no reader reads (here `notes.xyz`, `unclassified`), and a path in it was not read, so no link for it is not "points at nothing". A family with no reader for a dialect gives no link at all, and `links` does not say so, so check the dialect with recipe `capabilities`.

**Taskfile reads.** A `reads` link goes from a Taskfile task to each file its `sources` entries match from the task's directory, after `exclude`, and from a task or a Taskfile to each `dotenv` file. `closure -reverse -kinds links` then names the Taskfile for a changed source. A literal source that names no file is `unmatched`. There is one link per matched file and task, so a literal whose file an `exclude` drops has no link, and neither does a repeated literal. Absent literals on one line share one link. It is `unknown` for a templated value (`needs-render`), a pattern that leaves the tree (`outside-tree`), an entry that matches more than 500 files (`too-many-matches`), a pattern that is not read, such as a brace list that holds `/` (`not-read`), a folder the tree read skipped, and an absent dotenv file (`target-not-in-tree`), which go-task skips. A file that an unread `exclude` or `use_gitignore` may drop is a `candidate`. `generates` is output and gives no link.

**Go templates.** The `go-template` family joins each `template` and `block` call to the define it reaches. A define in the same file reads `linked`. A define in another file, a template file of that name and a define written in a Go literal read `candidate`, one link each, because the source does not say which files are parsed together. A name nothing defines reads `missing` (`template-not-defined`), with the name in `target.key`. It reads `unknown` (`template-set-not-read`) when a template or Go file was not read, a folder such as `vendor` or an ignored one was skipped, a `.tpl` file is present, or a Go file adds a template by a value built at run time.

**Go template loads.** The family also follows Go code, by syntax and one package at a time. A `loads` link goes from each `ParseFS`, `ParseFiles` or `ParseGlob` call to each file it reads, and `ParseFS` reads through the `//go:embed` lines, `fs.Sub` or `os.DirFS` behind its file system. An `executes` link goes from a literal name in `ExecuteTemplate` to the define or file that wins in that template value, and a `template` call that such a value resolves reads `linked` (`template-set`). A name reads `missing` only when the whole value was read. A value that was not followed reads `unknown` (`receiver-not-traced`), as do a `computed-name`, a `computed-pattern` and a `computed-file-system`. `ParseFiles`, `ParseGlob` and `os.DirFS` paths depend on the working directory: they link only when exactly one of the package folder and the root fits, else `working-directory-not-known`. A loaded file that is not a `.gotmpl`, `.gohtml`, `.tmpl` or `.html` file is linked but its defines are not read, so names in that value stay `candidate` or `unknown`.

**Anchors.** A Markdown link with a fragment, `#section` or `other.md#section`, also gives an `anchor` link whose `to` or `target` has the fragment as `key`. It reads `missing` (`anchor-not-in-file`) only when a `.md` or `.markdown` target was read whole and has neither a heading with that GitHub slug nor that HTML `id` or `<a name>`. It is `unknown` for another file type (`not-markdown`), a line anchor (`line-anchor`), a file that was not read, and a miss under a site generator (`site-route`).

**HTML.** `links -family html` reads one page at a time. `for`, `aria-labelledby`, `aria-describedby`, `aria-controls` and `href="#x"` link to an id of the page, with edge `labels`, `describes`, `controls` or `anchor`, or read `missing`. A repeated id is a `duplicate-id` link. A local `href` or `src` is an `asset` link. A root-relative path, a `base` element, a template action and a URL built at run time are `unknown`. An absent id is `unknown` with `script-may-add-id` when the page runs a script.

**CSS custom properties.** The `css-var` family links each `var(--x)` of a CSS file, `style` block or `style` attribute, with edge `uses`, to the files that define `--x`: a declaration, `@property --x` or a `setProperty("--x", ...)` in a script. A definition in the same file or in a sheet it loads by `link` or `@import` reads `linked`, any other `candidate`. A name nothing defines reads `missing` (`property-not-defined`), with the name in `from.key` and `target.key`. It reads `unknown` for a `fallback`, for a file that was not read (`unreadable`), a file that is not scanned, such as `.scss`, `.less`, `.pcss`, `.styl`, `.vue`, `.astro`, `.tsx` or `.php`, or an SVG with a style or a script (`unread-style-source`), a script that may set any property (`computed-property`), a template action, an escaped name or a stylesheet outside the tree (`outside-sheet`). More than 8 candidates read `too-many-definitions`.

**CSS classes.** `links -family css-class` says which files use a class and which selectors no file uses. Plain `links` and `links -broken` skip the family, because a utility framework gives thousands of links. A use is a `class` attribute, `@apply`, or a literal in `classList`, `className`, `setAttribute("class", ...)`, a `querySelector` string or HTML written in a script. There is one link per using file and class name, with edge `uses`, to each sheet that declares the class: `linked` in the same file or a sheet the page loads, else `candidate`. A class no sheet declares reads `unmatched`, or `unknown` with `utility-or-unknown` when the tree loads Tailwind. A selector with no use is a `declares` link from the sheet. It reads `unmatched` only when no use can have gone unseen. Else it is `unknown`: `computed-name` when a built class name could match it, `external-script` for a remote script or a bare import, `unread-style-source` for `.scss`, `.vue`, `.svelte`, `.jsx` and `.tsx` files, `template-action` or `unreadable`. `closure -kinds links` follows the `linked` uses.
**Server markup.** `css-var` and `css-class` also read `.templ` files and Go templates (`.gotmpl`, `.gohtml`, `.tmpl`, and `.html` of dialect `go-template`). A Go template is read as HTML with its actions cut out, and both branches of an `if` count. A templ expression other than a string or `templ.KV` of one, a `css` component, a spread attribute, `templ.Raw` or an action inside `class` or `style` is a built name and reads `unknown`. A file the parser rejects reads as `unread-style-source`. Class names that Go code writes are not read.

**Gate.** `links -broken` lists only the missing references and counts the undecided ones under `undecided`. It exits 1 when it lists one, 3 when it lists none but some file was not read, and 0 only when every file was read and nothing is missing. A symlink does not count as unread. `-base OLD` lists only what the change broke, and `-sarif` prints SARIF 2.1.0 for code review.

## Which external inputs are unpinned

`inventory` lists the external inputs the config files declare (container images, GitHub Actions, declared packages) with how far each is pinned and the line that declares it.

```sh recipe=inventory
fathom-lang inventory
```

`pin_class` is one of `digest`, `commit`, `tag`, `untagged`, `branch`, `constraint`, `unpinned` or `unknown`, and `source` names the file, entity, fact and line. `digest` and `commit` cannot move. `tag`, `untagged` (an image with no tag), `branch` and `unpinned` can move under you, and the least pinned are `untagged`, `branch` and `unpinned`. A `constraint` moves inside a version range. Filter on all the movable classes, not on `unpinned` alone. Here `golang:1.22` and `example/web:1.0` are `tag`, `alpine` is `untagged`, `x/y@main` is `branch` and `actions/checkout@v4` is `unknown`. The output validates against `fathom-lang schema inventory`.

Flux and Argo CD objects are listed too: the chart version of a HelmRelease, the `spec.ref` of an OCIRepository (`oci-artifact`) and a GitRepository (`git-source`), and the `targetRevision` of each Application and ApplicationSet source. For these, `fact` is the written field path. A chart version reads `constraint`, also when exact. A Git revision that could be a tag or a branch reads `unknown` and keeps its text. No missing value is filled from a base that another file holds, so a patch and its base each have their own entries.

The packages that `package.json`, `pyproject.toml` and `go.mod` declare are listed as `npm-package`, `python-package` and `go-module`, with `group` naming the dependency list. Only the name is printed, never the version text or a URL, so a range reads `constraint` with no `constraint` field. An exact version reads `tag` and a Git commit or Go pseudo-version reads `commit`. A manifest or a form that is not read is one entry with `value_class` `unknown` and a `reason`. `sbom` does not take these entries.

**Unknown here.** `files_read` and `skipped` bound the answer (`.git` is skipped as `vcs-metadata`, `notes.xyz` as `unclassified`): an input in a skipped file, or one built from a variable or template, is not listed, so the list is a floor. Helm chart templates are read by line: a literal `image:` is listed, and a templated one or a helper-built container list is listed as `unknown` with no reference. `unknown` is not unpinned and not pinned: the reader could not classify the reference.

## What changed between two trees, by bytes

`treedelta` compares two directories file by file from bytes and modes, never from text, and prints digests and reason codes. Here the old tree is the last commit and the new one is a copy of the working tree without `.git` (a `.git` directory at a root is skipped, which makes `complete` false).

```sh recipe=treedelta
old=$(mktemp -d) && new=$(mktemp -d) && git archive HEAD | tar -x -C "$old" && tar --exclude=.git -cf - . | tar -x -C "$new" && fathom-lang treedelta "$old" "$new"; code=$?; rm -rf "$old" "$new"; exit $code
```

Each entry has a `path`, a `status` (`added`, `removed`, `changed`, or a `moves` entry) and the `sha256` of each side. Here `app.py`, `pkg/a.go` and `util.py` are `changed` and every other file is `unchanged` (add `-list-unchanged` to list them). It says nothing about what a change means: pair the paths with recipe `diff-symbols` to place them in symbols.

Add `-symbols` (provisional) to read both trees and get a `symbols` section for Go, Python and JavaScript (`.js`, `.mjs`, `.cjs`, `.jsx`). TypeScript is not traced, so a `.ts` symbol is never listed. `moved` pairs a declaration its old file no longer holds with a place in the new tree that has equal body, signature and context tokens, when no other fingerprinted declaration has the same body and signature. A copy without a fingerprint is not seen. It claims equal tokens, never intent. `same`, `changed` and `uncompared` count the declarations still in their file. Every other one is in `unknown` with `no-equal-tokens`, `tie`, `no-body`, `no-fingerprint`, `unread-file`, `outside-name` or `module-system`, and never reads deleted. JSX has no fingerprint. Class fields read through `this` are not compared. A JavaScript declaration reads `outside-name` when it may use an import, a file-level name or an enclosing local, and `module-system` when CommonJS or ESM differs between the two places or a `package.json` was not read. `unread` names what was not read: one unread Go, Python or JavaScript file makes every candidate of that language `unread-file`.

Add `-facts` (provisional) to read both trees and get a `facts` section. `changes` lists each added, removed or changed fact with its `path`, `entity`, `template`, `key` and both lines (0 on the absent side), never a value. Values are compared as a multiset, and one old and one new value under a key is a change. A rename is a removal and an addition. Read `facts.unknown` before saying a fact did not change: it names what was not compared and why.

Add `-locks` (provisional) to get a `locks` section that says what a lockfile change did, so you need not read its lines. `files` has one entry per `package-lock.json`, `npm-shrinkwrap.json` or `Cargo.lock` path whose bytes differ, with `added`, `removed`, `changed` (one old and one new version of a name), `source_changed`, `integrity_removed` and `moved` (npm install paths, not a change). `file` says `new` or `gone`. An entry with `unknown` was refused and has no rows, so it does not say nothing changed. Entries in `uncompared` were left out by position. Read `locks.unread` before saying no other lockfile changed.

Add `-graph` (provisional) to get a `graph` section that compares the dependency graphs `closure` walks by default. `nodes` and `arcs` list what only one tree holds, with a `change` and the `side` that holds it. `added` and `removed` are proven by the other side. `unknown` is not: the other tree was not read well enough to say the row is not there, and `reasons` says why. Removing every row of side `old` and adding every row of side `new` turns the old graph into the new one. An arc that moved to another line is no change, and a rename is a removal and an addition. An external or directory node reads `added` or `removed` only when the whole other tree is vouched for every kind, so in practice it reads `unknown`. `coverage` has one record per edge kind and reads `vouched` only when both trees do. When a root was not read, the section holds only `unknown` with the reason. In Go, call `compose.DiffGraphs`.
The `settings` section (provisional) answers what a settings change reaches. Each changed key of a `values*.yaml`, a `.tfvars` or a variable default gives the lines that read it, never the value. A row with `unknown` may be read by more lines, so do not take its list as whole. An empty list with no `unknown` means no line reads the key.

With `-git DIR` (provisional), `OLD` and `NEW` are revisions of the repository `DIR`: as in `fathom-lang treedelta -git . v1.0 HEAD`. A revision is `HEAD`, a ref name, a full object id or a unique short id of 7 or more digits. Each may be followed by `~N`, the Nth first parent, as in `HEAD~1`. `^` is not read. No git binary runs. Each side of `tree_digests` also carries `git_tree`, the git tree id verified against the bytes read. `extract -git DIR -rev REV PATH...` reads files the same way and adds `tree`. `review -git DIR OLD NEW` (provisional) reviews two revisions without copying trees out. To review uncommitted tracked changes run `fathom-lang review -git . HEAD $(git stash create)`. Untracked files are not in that commit, so they are not reviewed. `git stash create` prints nothing when there is no change. A submodule is never read, so it withholds the digest and keeps `git_tree`.

**Unknown here.** `complete` false (exit 1) says the delta is partial: `residuals` name each path it could not decide and the side and reason (`oversize`, `nested-repo`, `unreadable`, `not-regular`, `under-skip`), a root's `skipped` paths (such as `.git`) also make it false, and a root over the inventory limits is refused with nothing decided. A path in a residual is neither changed nor unchanged. A move is reported only when the identity is unique, so a copy with a changed twin is a `group`, not a move.

## Which attributes of a Terraform resource are literal, and which are not known

`resources` reads Terraform, OpenTofu, CloudFormation and Pulumi YAML files and prints each resource with its attributes, a class for each (`literal`, `defaulted`, `reference`, `expression`, `unknown`) and a source span.

```sh recipe=resources
fathom-lang resources infra/main.tf
```

Here `aws_s3_bucket.logs` has `bucket` as a literal and `acl` as a reference to `var.acl`. No value is printed unless you pass `-values`, and a value the source marks secret never is. A cloud key, a forge token or a password in a URL prints as `[redacted:cloud-key]`, `[redacted:forge-token]` or `[redacted:url-password]`. Every verb but `annotate` does this, with or without `-values`, and only for these known shapes. A high-entropy string can still print.

**Unknown here.** A `reference` or `expression` attribute has a value the file does not state: its value is decided by a variable, a module or a provider, and `resources` does not evaluate it. A file no reader reads has an `error`, not an empty resource list. `evidence.unread` and `evidence.unknowns` name what a read left out. `coverage` (provisional) holds one record per file: state `vouched` means nothing unread can hide a resource, and `partial` or `unvouched` come with ground codes.

`resources -policies` (provisional) lists IAM policy statements of JSON policy documents, CloudFormation or SAM templates and Terraform or OpenTofu files in place of resources. Each has its position, effect, action patterns, resource and principal classes, and condition operators and keys. No condition value is printed. A condition key prints only in the `service:Name` form, with what follows a slash cut, and any other key reads `withheld`. A policy is found by its shape, a `Statement` whose members have an `Effect`, so one computed as a whole (a `Ref` to a parameter) is not found. `complete` false on a statement names the computed member. `complete` false on a file, with `unread`, names a policy that was not read, such as SAM shorthand or a policy given as text. In Terraform it reads the `aws_iam_policy_document` data source, a `jsonencode` object and a heredoc of plain JSON. A plain reference that stands as one resource or principal reads `reference`. Alone, outside a list, it does so only when its last name is `arn`, `id` or `name`, alone or as a suffix, since any other may be a whole list. Interpolation, `for`, a function call, a `dynamic` block or a merged document leaves the statement or the file incomplete with the reason. It reads one file, so it sees no override from another file, and it does not judge what a policy allows.

The policy form reads a policy document without printing condition values.

```sh recipe=resources-policies
d=$(mktemp -d) && printf '{"Statement":[{"Effect":"Allow","Action":"s3:GetObject","Resource":"*"}]}' > "$d/p.json" && fathom-lang resources -policies -root "$d" p.json; code=$?; rm -rf "$d"; exit $code
```

Its output validates against `fathom-lang schema resources-policies`.

## Does a workflow's path filter cover what its entry file needs

`pathfilters` takes a coverage map (which workflow job guards which entry file) and checks the workflow's `on.push.paths` and `on.pull_request.paths` against the entry and the files it imports.

```sh recipe=pathfilters
fathom-lang pathfilters --map coverage.json
```

The map is `coverage.json`: `{"schema_version":1,"coverage":[{"workflow":".github/workflows/ci.yml","job":"web","entries":["web/index.ts"]}]}`. The filter matches `web/index.ts`, and the entry imports `web/lib.ts`, so the verdict is `missed` with `missed` naming `web/lib.ts`: a change to the library would not run the job. Exit 1 means any verdict other than `covered`: `missed` (a file the filter lacks) or `unverified` (an unknown the reader could not decide), and 0 means every entry is `covered`.

**Unknown here.** `covered` holds for the dependencies the reader decided: an `unknowns` entry on a result names an import it could not place, and the verdict is then `unverified`, not `covered`. A read through an unmeasured reader adds an `unmeasured-reader` unknown, so the verdict is `unverified` unless you pass `--trust-unmeasured ID`. `unused_patterns` lists filter patterns that match no file, which is a stale filter, not a covered entry.

## What a provider declares for an attribute

`catalog import` builds a catalog from a provider schema export you made with `tofu providers schema -json`, and `contract` reads it back. The recipe builds one from a tiny export so it needs no provider download.

```sh recipe=catalog-contract
d=$(mktemp -d)
cat > "$d/export.json" <<'EOF'
{"format_version":"1.0","provider_schemas":{"registry.opentofu.org/example/widget":{"provider":{"version":0,"block":{"attributes":{}}},"resource_schemas":{"widget_thing":{"version":1,"block":{"attributes":{"name":{"type":"string","required":true},"old":{"type":"string","optional":true,"deprecated":true}}}}},"data_source_schemas":{}}}}
EOF
fathom-lang catalog import -dir "$d/cat" -version 1.2.0 "$d/export.json" >/dev/null && fathom-lang contract -catalog "$d/cat/registry.opentofu.org_example_widget.v1.iaccat.zip" widget_thing old; code=$?; rm -rf "$d"; exit $code
```

The answer says `widget_thing.old` is optional and deprecated at provider version 1.2.0.

`catalog diff A[@VERSION] B[@VERSION]` (provisional) compares two imported versions of one provider. It lists added and removed types and attributes, and what became required, deprecated or sensitive. A `replacement_unknown` row means the catalog states no replacement fact. It never means the change is made in place. The output validates against `fathom-lang schema catalog-diff`.

```sh recipe=catalog-diff
d=$(mktemp -d)
export_of() { printf '{"format_version":"1.0","provider_schemas":{"registry.opentofu.org/example/widget":{"provider":{"version":0,"block":{"attributes":{}}},"resource_schemas":{"widget_thing":{"version":1,"block":{"attributes":{%s}}}},"data_source_schemas":{}}}}\n' "$1"; }
export_of '"name":{"type":"string","required":true}' > "$d/a.json"
export_of '"name":{"type":"string","required":true},"size":{"type":"number","optional":true}' > "$d/b.json"
cat="$d/cat/registry.opentofu.org_example_widget.v1.iaccat.zip"
fathom-lang catalog import -dir "$d/cat" -version 1.0.0 "$d/a.json" >/dev/null && fathom-lang catalog import -dir "$d/cat" -version 1.1.0 "$d/b.json" >/dev/null && fathom-lang catalog diff "$cat@1.0.0" "$cat@1.1.0"; code=$?; rm -rf "$d"; exit $code
```

**Unknown here.** A catalog built from an export carries attributes, required, sensitive, deprecated and upgrade impact, and `replacement_facts` is `absent`: a deprecated attribute has no named replacement (`replacement` is null), which is not a proof there is none. The contract is for the versions in the catalog only: another version, or a type the export did not include, is an error, not a default.

The import result and catalog inventory have their own schemas. These recipes use a local schema export.

```sh recipe=catalog-import
d=$(mktemp -d)
printf '%s\n' '{"format_version":"1.0","provider_schemas":{"registry.opentofu.org/example/widget":{"provider":{"version":0,"block":{"attributes":{}}},"resource_schemas":{},"data_source_schemas":{}}}}' > "$d/export.json"
fathom-lang catalog import -dir "$d/cat" -version 1.2.0 "$d/export.json"; code=$?; rm -rf "$d"; exit $code
```

```sh recipe=contract-catalog
d=$(mktemp -d)
printf '%s\n' '{"format_version":"1.0","provider_schemas":{"registry.opentofu.org/example/widget":{"provider":{"version":0,"block":{"attributes":{}}},"resource_schemas":{},"data_source_schemas":{}}}}' > "$d/export.json"
fathom-lang catalog import -dir "$d/cat" -version 1.2.0 "$d/export.json" >/dev/null && fathom-lang contract -catalog "$d/cat/registry.opentofu.org_example_widget.v1.iaccat.zip"; code=$?; rm -rf "$d"; exit $code
```

## Which dialects and capabilities can I trust in this tree

`capabilities` is the matrix of what each dialect can do and how well that is shown. Each capability is `proven` (a committed test or reading shows it), `partial`, `unmeasured` (nobody has measured it), `ceiling` (the reader cannot decide it without a tool it does not run) or `not-applicable`. `dialects` adds the level and grade, and the provisional `cohort_state` and `cohorts` say which language releases are measured (`unmeasured` is not support). Join them with the per-file read of the tree and the answer is which of this tree's **tracked** files a dialect reads whole: the recipe selects files with `git ls-files`, so a file Git does not track (a new file, or an ignored one) is not in the count, whether or not a dialect could read it.

```sh recipe=capabilities
fathom-lang capabilities
```

```sh recipe=dialects
fathom-lang dialects
```

```sh recipe=readability-rows
git ls-files -z | xargs -0 fathom-lang extract -walk -rows
```

Load the `readability-rows` output into `rows(doc TEXT)`, the `capabilities` output as one row of `caps(doc TEXT)` and the `dialects` output as one row of `dia(doc TEXT)`. Then the views:

```sql recipe=sql-readability-setup
CREATE VIEW rd_file AS SELECT json_extract(doc, '$.path') AS path, json_extract(doc, '$.dialect') AS dialect, json_extract(doc, '$.skipped') AS skipped, json_extract(doc, '$.incomplete') AS incomplete, json_extract(doc, '$.error') AS error FROM rows WHERE json_extract(doc, '$.row') = 'file';
CREATE VIEW rd_cap AS SELECT json_extract(d.value, '$.id') AS dialect, json_extract(c.value, '$.name') AS capability, json_extract(c.value, '$.state') AS state FROM caps, json_each(caps.doc, '$.dialects') AS d, json_each(d.value, '$.capabilities') AS c;
CREATE VIEW rd_level AS SELECT json_extract(d.value, '$.id') AS dialect, json_extract(d.value, '$.level') AS level, json_extract(d.value, '$.grade') AS grade FROM dia, json_each(dia.doc, '$.dialects') AS d;
```

Per dialect in this tree: the files read whole against the files read incomplete, the dialect's level and grade, and the state of its `read`, `span` and `deps` capabilities:

```sql recipe=sql-readability
SELECT f.dialect, COUNT(*) AS files, SUM(f.whole) AS whole, COUNT(*) - SUM(f.whole) AS incomplete, l.level, l.grade, r.state AS read, s.state AS span, d.state AS deps FROM (SELECT dialect, CASE WHEN incomplete = 0 AND skipped = '' AND error = '' THEN 1 ELSE 0 END AS whole FROM rd_file WHERE dialect <> '') f LEFT JOIN rd_level l ON l.dialect = f.dialect LEFT JOIN rd_cap r ON r.dialect = f.dialect AND r.capability = 'read' LEFT JOIN rd_cap s ON s.dialect = f.dialect AND s.capability = 'span' LEFT JOIN rd_cap d ON d.dialect = f.dialect AND d.capability = 'deps' GROUP BY f.dialect ORDER BY f.dialect;
```

The tracked files no dialect read, so the report does not hide them:

```sql recipe=sql-readability-unread
SELECT skipped, COUNT(*) FROM rd_file WHERE dialect = '' GROUP BY skipped ORDER BY skipped;
```

Trust a dialect for a question when its capability for that question is `proven` **and** its files are `whole`. In this tree `go` reads whole for declarations and its `deps` capability is `partial`. Read the dependency result for each file to decide whether its edges are complete.

**Unknown here.** `proven` is a scoped claim: read the capability's `scope`, `coverage` and `evidence` in the `capabilities` output before you rely on it, because a share such as 66% of symbols is a partial answer. `unmeasured` means nobody measured, and it is not a failure rate. `ceiling` means a tool outside the reader decides it. A file in the unread query has no dialect, so no capability in the matrix speaks for it. A file outside the tracked population is neither counted nor listed as unread: to include one, `git add` it (or pass its path to `extract -walk -rows` yourself). The matrix describes the reader, and `whole` describes this run: neither says the source is right.

## Check an output's shape before parsing it

`schema` prints the JSON Schema of an output (draft 2020-12), embedded in the binary, so an agent can validate what a command printed before it trusts a field.

```sh recipe=schema
fathom-lang schema inventory
```

Run `fathom-lang schema` without a name to list the current schema names on stderr. It exits 2. A command whose JSON no longer validates has changed shape: the schema is the contract, the examples in this cookbook are not. `deps` has a schema for its nested document and `deps -rows`; `boundaries` has its own schema.

Each schema declares its tier as `x-tier`. Native JSON documents name their `schema` and `tier` at the top level. JSON Lines outputs put them in the header where one exists. Foreign formats and headerless streams keep their own formats. `fathom-lang schema -compat DIR` (provisional) compares the embedded schemas with a copy you pinned in DIR. It prints the breaks and exits 1 on a removed or retyped key or a shrunk closed set. A directory with no schema, or a file that does not parse, fails too. The report validates against `fathom-lang schema compat`.

**Unknown here.** The surfaces are provisional, so a schema may gain fields in a minor release: ignore fields you do not know and fail on a missing required one. A document that validates is well formed, which is not a proof the answer is complete: completeness is in `complete`, `incomplete`, `skipped` and `unknown` fields, recipe by recipe.

## Which Go packages depend on this package, and which could not be decided

`rollup` (provisional) rolls the dependency reader's file edges up to unit edges for Go: one `go-package` per directory of non-test files, one `go-test` per directory of `_test.go` files, one `go-module` per `go.mod`, and a `file` unit for a `.go` file outside all of those (a `testdata`, `vendor`, dot or underscore directory, or no `go.mod`). A unit id is `KIND:KEY`, and a package key is its import path. `-dependents UNIT` adds the transitive dependents of one unit. Built-in Go dependencies use measured admission.

```sh recipe=rollup-dependents
fathom-lang rollup -dependents go-package:example.com/fixture/pkg
```

The output is one JSON document with `units`, `edges`, `internal`, `unresolved`, `skipped` and, because of `-dependents`, a `dependents` object. In this tree:

```json
"dependents": { "of": "go-package:example.com/fixture/pkg", "units": ["go-package:example.com/fixture/cmd/app", "go-package:example.com/fixture/cmd/tool", "go-package:example.com/fixture/svc"], "complete": true }
```

`units` is the transitive answer (`cmd/tool` imports `svc`, which imports `pkg`). The `complete` field shows whether all units needed for the answer were decided.

**Unknown here.** `dependents.complete` is true only when every Go unit reads complete and no edge is unresolved, anywhere in the tree, which is wider than the exact reverse rule and sound. When it is false, `units` is a floor: a package missing from it is not shown to be independent, so never answer "no" from an incomplete answer, and read `incomplete_units`, then each unit's `incomplete` list to see why. The causes include `unresolved-edge` (an import the rollup could not place, such as one into a `testdata`, `vendor`, dot or underscore directory, which stops the importer and its module), `build-constraint`, `target-suffix`, `cgo-import` and `package-clause` (a file the Go tool may or may not build), `member-incomplete` (a file the reader did not read whole) and `duplicate-import-path` (two directories derive one import path, so they share an id and the package, its test unit and every module holding either read incomplete). A `go.mod` with no `module` line gives its files `no-module-path`, so they are `file` units and no package depends on them by import path. A `go-module` with no package or test unit reads incomplete. Other `incomplete` causes you may see are `header-unread`, `skipped-member`, `skipped-manifest`, `not-read`, `duplicate-module` and `excluded-directory`: each means the rollup did not read or place something, so treat the unit as undecided. A `go-test` unit is never a dependency, so a test edge never enters the closure. External packages and non-Go targets have no edge out and are not counted. Edges inside one unit are `internal`, not dependencies.

An npm, yarn or pnpm workspace at the root answers too (provisional): one `npm-package:<name>` unit per member package, and one edge of kind `declared` per member that another member names in its `dependencies`, `devDependencies`, `peerDependencies` or `optionalDependencies`. Members come from `pnpm-workspace.yaml`, else from the `workspaces` of the root `package.json`, and the root package is not a unit. By default, imports do not make unit edges, so every such unit and every `-dependents` answer for one is incomplete with `imports-not-read`: the units listed are declared dependents, not all of them. A member with no name, a name two members share, bad JSON and an unread manifest or workspace file are listed in `skipped`.

Each `npm-package` unit also carries `drift` (provisional), from the imports of its JavaScript and TypeScript files, test files included. `undeclared` names what a file imports and no dependency list of the package declares, with the first file and line. `unplaced` holds names that cannot be called undeclared: `declared-at-root` (the root `package.json` declares it), `unknown-alias` (a `tsconfig` or `jsconfig` `paths` or `baseUrl` could match it, or it is no package name) and `root-manifest-unread`. `@types/x` counts as declaring imports of `x`. `unused` lists `dependencies` and `devDependencies` that no file imports. Each is a candidate, never proof: check its `reasons` (`config-file-unread`, `peer`, `script`, `types-package`, or `none-found`) before removing it. `input-unread` means nothing was found but a manifest or configuration file, listed in the entry's `unread`, could not be searched. When `unread` is not empty, such as after a computed import, a parse error or a `.vue` file, `unused` is `null` and `undeclared` may be short. The lockfile at the root says which names each installed package asks for as a peer: such an unused entry or undeclared name reads `peer-of`, with those packages in `peer_of`. Every unused entry reads `peers-unread` when the lockfile was not read or does not hold a declared package. Yarn 1 lockfiles record no peers. Where a `tsconfig` or `jsconfig` extends the config of another package, which is not read, a name that the lockfile does not hold reads `unknown-alias`. An undeclared name imported only for types has `type_only` true. Read `undeclared` as candidates too: on three public workspaces 44 of 71 names were also unlisted for Knip. Fixture files, bundler aliases and modules that a site builder makes up account for most of the rest.

## Which scripts import a file

```sh recipe=rollup-script-edges
fathom-lang rollup -script-edges -dependents file:web/lib.ts
```

The fixture has no workspace manifest. Each script therefore has its own
file unit. The `import` edge from `file:web/index.ts` to `file:web/lib.ts`
counts one import from one source file. The reverse answer includes
`file:web/index.ts` and stays incomplete because package membership is
unknown. A missing importer cannot be ruled out.

In a workspace, use `npm-package:NAME` to ask about a member. The same
command follows both declared dependencies and source edges. A package may
import a dependency it never declared. Inspect `kind` before counting.
External units list distinct versions the reader could establish in `pins`.
An empty list gives no version evidence.

## Which lines to read around a position, doc comment included

`window` (provisional) plans the lines to show around each `PATH:LINE`: the extent of the largest symbol, its doc block included, that holds the line and fits `-size` lines, else `-size` lines centered on the line. It prints positions only, never the file's text, so the agent reads exactly the planned lines next. In `ver/ver.go` line 3 is the first line of the doc comment of `Version` and line 6 is in its body.

```sh recipe=window
fathom-lang window -size 20 ver/ver.go:3 ver/ver.go:6
```

Both queries answer `snap: "symbol"` with `start` 3 and `end` 7: the doc block and the whole function, five lines, under the `-size` of 20. `lines` is the line count of the bytes that were read (7), so a plan never runs past the file. `snapped` names the symbol and carries `doc_line` and `doc_end_line` (3 and 4). The two lines differ in what they are: line 6 is `status: "found"` with `Version` in the `breadcrumb`, while line 3, a doc line outside every symbol body, snaps to the symbol but is `status: "none"` with an empty breadcrumb, because it is no symbol's body. A symbol larger than `-size` is not snapped to: the plan is `centered` on the line, cut at the file's ends.

**Unknown here.** A doc span is only as good as the dialect's `docspan` state: `outline -skeleton` prints it in its header (`docspan=proven` for Go), and for a dialect where it is `unmeasured` a missing doc span is unknown, not absent. A line past the end of the file or an unreadable file has a null `plan` and an `error`, and exits 1. A range is exit 2: `window` takes one line.

A `.yml` or `.yaml` file that no dialect claims, such as an application config file, answers its key paths in `at`, `window` and `outline` (provisional): `server.tls.enabled`, or `jobs[2].name` in a list. A key that holds a dot, a bracket or a space is quoted in brackets. No value is printed. A file with an alias or merge key, a parse error, a template marker, a collection as a key, text that is not UTF-8 or more than 20,000 paths stays `unknown` and carries a `reason`. Every other verb still reads the file as unclassified.

In a `.toml` file the same three views also name each table and array table (provisional), from its header to the last written line before the next header: `dependencies.tokio`, or `bin[1]`. So `at Cargo.toml:8` answers the table of line 8. A line under an inline table answers the table that holds it. A table is left out when a symbol the reader already lists starts on its header line and reaches its end, such as a Cargo `[[bin]]`. A file the parser or its guard refuses stays `unknown` and carries the `reason` `toml-refused` or `toml-unread`. No value is printed, and every other verb reads the file as before.

## What symbols changed between two revisions of a Go file

`delta` (provisional) compares admitted Go and Python symbol fingerprints and Markdown sections in two snapshots of one file and reports additions, removals and changes. In a Dockerfile it names the stages, and the `ARG` declarations above the first stage, whose lines changed. In a Compose file it names the services whose lines changed. These compare the written lines, so a comment inside one counts, and a stage built on a changed stage or argument is not listed for that alone. A service that merges, aliases or extends reads `merged-configuration` in a changed file, never unchanged. Java (provisional) lists the classes and members that were added, removed or changed. Overloads and other repeated names pair by equal signature, and what cannot pair reads `unknown-occurrence`. Java entries carry no signature text. Fields declared together read `no-fingerprint`, and a file with a syntax error reads `partial-input`. TypeScript (provisional, `.tsx` included) lists declarations by the tokens of the syntax tree, so a comment or a reflow changes nothing and a changed parameter or type parameter changes the signature value. Overloads pair as for Java. A declaration with a byte outside every token and comment, or a name bound by a pattern, has no value, and a file with a syntax error reads `syntax-errors`. TypeScript entries carry no signature text. Python entries require unique identities and complete fingerprints. The Python document always carries a `<module>` residual for source outside the admitted symbols. Markdown compares exact `.md` snapshots under one logical path and carries a `<document>` residual for text outside sections. Repeated Markdown names use `heading_path` when the section spans tile the source from the first heading on; a moved path may be an ancestor edit, not a change to the leaf text. One snapshot can come from standard input with `-path` naming its logical path, so the old revision needs no checkout: here it is `HEAD`, and the new one is the working tree.

```sh recipe=delta
git show HEAD:pkg/a.go | fathom-lang delta -path pkg/a.go - pkg/a.go
```

`entries` has one item per symbol whose tokens differ, with its `identity` (`dialect`, `kind`, `name`, `owner` and the `occurrence` among identical identities) and the `before` and `after` symbol records. A repeated Markdown name additionally carries `heading_path`, the reported names from the outermost ancestor through the section; `occurrence` alone no longer identifies it within one document. If an ancestor is renamed or re-levelled, path-tier sections can read as removed and added even when their own text is unchanged. Here `A` and `B` are `changed` and `T` (unchanged) has no entry. A symbol with equal tokens has no entry even when its lines moved, so a reformat is not a change and an edit inside a body is.

In a `.css` file (provisional) it compares selectors, one for each member of a list, custom properties, keyframes blocks and Tailwind theme names. A name with several rules on a side is compared by their ordered list, and its entry counts them in `rules`. A rule with a declaration the grammar cannot read is counted under `residuals`, and the other rules are compared.

**Unknown here.** `residuals` counts what the exact comparison could not cover, with the side counts (`reference`, `fact` and `unresolved` records are `outside-exact-scope`, here 2 references before and 3 after), so a count is an observation and not a claim of change. `partial` true means a snapshot was incomplete or skipped and the symbols were not compared (`partial-input`). Two snapshots in different dialects are `dialect-changed`, with no entries. Other dialects are not measured.

`delta -parameters OLD NEW` (experimental) adds `parameters` for Python, JavaScript and TypeScript: in `functions`, each function or method present on both sides with the parameters `added`, `removed`, `moved`, `kind_changed`, `default_changed`, `annotation_changed`, `made_required` or `made_optional`. It prints names, positions and lines, never a default or an annotation. `absorbed_by` marks a removed parameter that `*args` or `**kwargs` still accepts and `compatible` marks a kind change that keeps earlier calls. `unknown` names what was not compared and why: `overload`, `rebound`, `decorator`, `decorator-changed`, `generated-init`, or a whole file with `functions` null. In JavaScript and TypeScript every parameter is `positional-only` or, for a rest parameter, `var-positional`. A parameter with no default and no `?` counts as required, though JavaScript itself lets a call omit it. A new name in the same place reads `removed` and `added`, both `compatible`. A destructured parameter has an empty name. Module and namespace functions, const bound functions and class members are compared. Functions nested in a function or block are not. Type-only signatures (in interfaces and type aliases), `declare global` contents and re-exports are not compared. A wrapped function, an object of functions and an assigned function read `unread-form`. A constructor of a class that extends another, written on one side only, reads `inherited-constructor`. Added `unknown` reasons are `duplicate-name`, `duplicate-parameter`, `destructured-parameter`, `computed-name`, `static-changed`, `accessor`, `unread-form`, `dialect-changed`, `syntax-error`, `read-limit` and `unreadable`.

`delta -schema` (provisional) compares two GraphQL schema documents instead, and classes each change `breaking`, `dangerous`, `safe` or `unknown` by the rules of graphql-js. Here the old document comes from a temporary file and the new one from standard input.

```sh recipe=delta-graphql
old=$(mktemp) && printf 'type Query { a: Int b: Int }\n' > "$old"
printf 'type Query { a: String }\n' | fathom-lang delta -schema -path schema.graphql "$old" -
```

Each change names its `type` and `field` with `old_line` and `new_line`, and never a default's value. A change that touches a type or a directive its document uses and does not define is `unknown`, because a schema may span files. A syntax error makes `state` unknown with `changes` null and exits 1. Descriptions, applied directives and the schema's root operation types are not compared. The pinned grammar does not read `DIRECTIVE_DEFINITION` as a directive location, so such a file is a syntax error. The output validates against `fathom-lang schema delta-graphql`.

## One document to write a policy check from

`facts` (provisional) composes the source views into one JSON policy input: per-file written facts (image pins, workflow action references, permissions and the class of each expression pasted into a script), the inventory, direct dependencies, the declared language and tool versions, the link sites that stayed unknown and the Terraform and Kubernetes resources. Values of resources are withheld unless `-values` is given. `coverage` says for each resource file whether a missing resource may be stated.

```sh recipe=facts
fathom-lang facts
```

A check reads the section it needs. An unpinned base image is a `Dockerfile` fact `image.pin_class` that is not `digest`: here line 1 is `tag` and line 3 is `untagged`. The workflow's `actions/checkout@v4` on line 10 has `gha.uses.pin_class` `unknown`, and the same line is in that file's `unresolved` list with the reason `tag-or-branch`: a policy must treat it as unknown, and the helper that fails on a movable pin must not read it as a pass. `links` holds the four sites the reader could not place (two remote actions, the kustomize resource `missing.yaml` and the undeclared `var.acl`), and the Terraform bucket carries the classes `literal` for `bucket` and `reference` for `acl` with its value absent.

**Unknown here.** A `declared_versions` row holds a written constraint with its position, or a `reason` for the gap. Two rows that disagree are both listed. A row with a constraint has a `support`. `proven` means every cohort range the value names is proven. `version-unmeasured` means some release it names is not. `no-table` means the dialect has no cohort table. `unknown` means the value cannot be compared, such as a framework moniker, a runtime or SDK version or a compound range. `support` never lowers file coverage. GitHub Actions reads `service-unversioned`, and no version is inferred from syntax. A value under a condition reads `conditional`, and a variable reads `not-a-version-literal`. A `suppressions` row holds a tool, a rule and a position, never the reason text. A row with no `rule` silences every rule. A file with a `reason` was not read, so it may hold markers. `unavailable_sections` names every section the document does not carry. Today it is `checks` (`unmeasured`, `syntax-check-view-not-published`): the document has no syntax-check result, so an absent `checks` is not a clean one, and nothing here proves a file parses. `files_read` and `skipped` bound the whole document (`.git` is `vcs-metadata`, `notes.xyz` is `unclassified`), and each file's `capabilities` array gives the state of every capability for its dialect, so `deps: partial` or `unresolved: unmeasured` says how far to trust the section. A policy that reports "no violation" from a document with a stop is reporting a floor.

The keys a fact can carry are listed by `keys`, each with its dialects. A template names the variable part of a key: `[]` is a list index and `{name...}` is a written name.

```sh recipe=keys
fathom-lang keys
```

The output validates against `fathom-lang schema keys`. A key the catalog does not list comes from a custom dialect pack.

Each key has a `domain` (`set`, `class`, `range`, `span` or `digest`) and an `absent` meaning. `not_present` holds only where the file's coverage record reads vouched. `not_read` cites the coverage grounds under which the reader may pass the key over. `withheld` says the reader may hold it back. `fathom-lang keys -check FILE` (provisional) reads a stored `facts` output and lists violations by path, key and line, never by value. It exits 1 with a violation and 2 when FILE is not a facts output. `unchecked` names the files whose facts were not all there to check, so an empty `violations` list does not cover them.

## Which third-party components does this tree declare

`sbom` (provisional) writes the inventory's external inputs as a CycloneDX 1.6 document: a container image or an action is a component with the line that wrote it, and the document says which files it could not cover. A language package that a source file imports is one component per package URL without its subpath, and its `evidence.occurrences` lists each import's file and line. An external import with no URL is counted in `fathom:import-withheld` by reason. `sbom -statement` wraps the same document in an unsigned in-toto v1 Statement whose subjects are the files read, each with its SHA-256. It prints nothing and names its reason when a subject path is withheld or no file was read. `sbom -crypto` (provisional) adds one `cryptographic-asset` component per algorithm and key size that the Go `crypto` packages and Python `hashlib`, `hmac` and `ssl` calls name, with each call site in `evidence.occurrences`. `fathom:crypto-packages` lists the packages read, so it never says a tree uses no other cryptography. An algorithm or key size that was not read is counted in `fathom:crypto-unknown`, and a file this read skipped is a coverage stop with a `crypto-` reason. It gives no strength or quantum-safety verdict.

```sh recipe=sbom
fathom-lang sbom
```

On this tree: containers `golang` (1.22, `Dockerfile` line 1), `alpine` (`Dockerfile` line 3) and `example/web` (1.0, `deploy/deployment.yaml` line 10), and the actions `checkout` and `y`. Each `evidence.occurrences` entry is a file and a line that names the component. A component has a `version` only when one is written: `alpine`, `checkout` and `y` have none and a `fathom:version-reason` property of `no-exact-written-version`, instead of a guessed one.

**Unknown here.** `compositions` is `incomplete` when any file is a coverage stop: the `fathom:coverage-stop` properties in `metadata` list each file with a reason (`outside-inventory-dialects` for a Python or Go file, `input-capability-unproven` for a dialect whose input read is `partial`, `unclassified` for `notes.xyz`). A dependency file the reader did not finish is a coverage stop with the reader's code. A component list is what was written and read, not the whole bill of materials: transitive packages and anything built from a variable are not in it.

## What does this file load, and what depends on it

`closure` (provisional) walks dependency arcs from a file (or `PATH#KEY`, a symbol, with `~DISAMBIGUATOR` when the file declares the key more than once) and prints the set it reached. `complete` says whether that set is the answer or a floor. A stopper is a node whose arcs the reader could not see, with the code that says why.

```sh recipe=closure
fathom-lang closure web/index.ts
```

`web/index.ts` imports `./lib`, so the closure is `web/index.ts` and `web/lib.ts` (depth 1), `complete` is true and `stoppers` is empty: every file in it was read whole, and membership is exact. To walk several trees at once, name each with a repeated `-root NAME=DIR` and write seeds as `NAME:PATH`. An arc crosses trees only where both manifests of one ecosystem declare the same package name exactly, and it ends at the package directory (provisional). Now `app.py`:

```sh recipe=closure-floor
fathom-lang closure app.py
```

The set is `app.py` and `util.py`, and `complete` is false. The stopper is `app.py` with `outside-tree` on line 1: `import os` names something the tree cannot place, which might load more. Read the set as "at least these". Going the other way, what depends on `web/lib.ts`:

```sh recipe=closure-reverse
fathom-lang closure -reverse web/lib.ts
```

`web/index.ts` is found at depth 1, and `complete` is false. A reverse answer is incomplete while any file outside the set might import the seed, and here that is every file the readers cannot decide: YAML and Terraform files, the `Dockerfile`, and two directory imports (`pkg/` and `svc/`, stopper `directory-dependency`, which end at the directory without reading the files in it). So "only `web/index.ts` imports `web/lib.ts`" is not shown. `-deps-kinds` picks the edge kinds, and `-kinds deps,links` (or `deps,links,order`) adds file links to the import arcs (`-kinds` replaces the default `deps`, so `-kinds links` alone drops the imports). `-format dot` prints Graphviz.

The experimental kinds `build-context` and `image-name` go from a changed source file to the manifests that may run it: `fathom-lang closure -reverse -kinds build-context,image-name PATH`. `build-context` adds arcs from a Compose service to its Dockerfile, ignore file and local inputs. `image-name` adds arcs from a consumer to the service that builds the name, each marked `candidate`. An unresolved source or name is a stopper with its reason. Add `deps` to keep the import arcs.

For the in-module packages of `cmd/tool`, request the forward import-and-embed closure:

```sh recipe=closure-go-package-members
fathom-lang closure -kinds deps -deps-kinds import,embed cmd/tool/main.go
```

`cmd/tool/main.go` imports `svc`, which imports `pkg`. The report reaches
`svc/svc.go` and `pkg/a.go` through `package-member` arcs from their directories.
These packages have unconditional direct members. A conditional package
keeps its directory stopper and does not supply member arcs.

To read the files one Linux amd64 build of the package reaches with cgo off,
name that build explicitly:

```sh recipe=closure-go-config
fathom-lang closure -kinds deps -deps-kinds import,embed -go-config linux/amd64/cgo0 cmd/tool/main.go
```

The report names the requested build in `go_config`. When `complete` is true,
`package-member` arcs name the package files selected for that build, and
the walk follows only the requested kinds. A directory whose membership depends
on a dotted build tag keeps its stopper.

**Unknown here.** Never conclude "nothing depends on this" or "this loads nothing else" from a set with `complete` false. Exit 0 means the question was answered, complete or not. Exit 1 says the tree read was incomplete or a seed was never read.

### Which Go packages a change to a Go file can reach

`closure -reverse -go-packages` (provisional) walks package folders and reads the written imports of every Go file.

```sh recipe=closure-go-packages
fathom-lang closure -reverse -go-packages pkg/a.go
```

`packages` lists `pkg` itself and `cmd/app`, `cmd/tool` and `svc`, and `complete` is true although the tree holds YAML, Terraform and a `Dockerfile`. A package with `test_only` true is reached only in its tests. An arc with `build_tagged` true comes from a file that some builds leave out.

**Unknown here.** When `complete` is false, test everything or read the `stoppers`: each names the Go file, `go.mod`, replace, workspace or vendor folder that could hide a dependent. The answer covers imports. A test that reads a Go file as data, and an external module that imports back into the tree, are outside it.

### The same walk as rows, for recursive SQL

`closure -rows` (provisional) prints the walk as JSON Lines: a header, then node, arc, stopper and coverage rows.

```sh recipe=closure-rows
fathom-lang closure -rows web/index.ts
```

Load each line as one `doc` of `graph_rows (doc TEXT)`. The views below run on SQLite and DuckDB.

```sql recipe=sql-graph-setup
CREATE VIEW graph_node AS SELECT doc->>'$.id' AS id, CAST(doc->>'$.depth' AS INTEGER) AS depth FROM graph_rows WHERE (doc->>'$.row') = 'node';
CREATE VIEW graph_arc AS SELECT doc->>'$.from' AS src, doc->>'$.to' AS dst FROM graph_rows WHERE (doc->>'$.row') = 'arc';
CREATE VIEW graph_coverage AS SELECT doc->>'$.family' AS family, doc->>'$.state' AS state FROM graph_rows WHERE (doc->>'$.row') = 'coverage';
```

Closure: walk the arcs from the seeds, which are the nodes at depth 0.

```sql recipe=sql-graph-closure
WITH RECURSIVE walk(id) AS (
  SELECT id FROM graph_node WHERE depth = 0
  UNION
  SELECT a.dst FROM walk w JOIN graph_arc a ON a.src = w.id
)
SELECT id FROM walk ORDER BY id;
```

Reverse closure, over the rows of `closure -reverse -rows`: walk the arcs backwards.

```sql recipe=sql-graph-reverse
WITH RECURSIVE walk(id) AS (
  SELECT id FROM graph_node WHERE depth = 0
  UNION
  SELECT a.src FROM walk w JOIN graph_arc a ON a.dst = w.id
)
SELECT id FROM walk ORDER BY id;
```

A node id is `f:PATH` for a file. Paths: every node on a shortest path between two files, over the rows of a forward walk from the first one. `step` is its distance from that file. No rows means the export holds no path, which is not proof that none exists.

```sql recipe=sql-graph-path
WITH RECURSIVE
walk(id, step) AS (
  SELECT id, 0 FROM graph_node WHERE id = 'f:web/index.ts'
  UNION
  SELECT a.dst, w.step + 1 FROM walk w JOIN graph_arc a ON a.src = w.id
  WHERE w.step < (SELECT count(*) FROM graph_node)
),
dist AS (SELECT id, MIN(step) AS step FROM walk GROUP BY id),
back(id, step) AS (
  SELECT id, step FROM dist WHERE id = 'f:web/lib.ts'
  UNION
  SELECT d.id, d.step FROM back b JOIN graph_arc a ON a.dst = b.id JOIN dist d ON d.id = a.src AND d.step = b.step - 1
)
SELECT step, id FROM back ORDER BY step, id;
```

A negative answer ("X is not reached") must join the coverage row. Without a vouched row the answer is `unknown`.
The default walk includes `embed` and `build-input`, whose coverage is unmeasured. Even a complete default walk
therefore answers `unknown` for an absent node. For a question limited to imports, run
`fathom-lang closure -rows -deps-kinds import web/index.ts` and check that walk’s coverage row.

```sql recipe=sql-graph-not-reached
SELECT CASE WHEN n.id IS NOT NULL THEN 'reached' WHEN c.state = 'vouched' THEN 'not reached' ELSE 'unknown' END AS answer
FROM (SELECT 'f:pkg/a.go' AS id) AS q
LEFT JOIN graph_node n ON n.id = q.id
LEFT JOIN graph_coverage c ON c.family = 'closure';
```

**Unknown here.** `not reached` covers the followed kinds that the header names, from the seeds of this walk, within the claim `fathom-lang closure -h` states. It is not a claim about other kinds.

## Is there an import cycle

`cycles` (provisional) lists every strongly connected set of files in the dependency graph. The question that matters is whether "none" can be believed, and `complete` is that answer.

```sh recipe=cycles
fathom-lang cycles
```

The whole tree has no cycle named and `complete` is false: files that were not fully read (the stoppers) could hide an arc that closes one. That is "none found", not "none". Narrowing to a directory that reads whole gives the sound answer:

```sh recipe=cycles-subtree
fathom-lang cycles -root web
```

`complete` is true with an empty `components` and no stopper, over two files read: `web/` has no import cycle. And when there is one, each component names its nodes and the arcs between them, with the line of each import. This scratch directory has `a.py` importing `b` and `b.py` importing `a`:

```sh recipe=cycles-found
d=$(mktemp -d) && printf 'import b\n' > "$d/a.py" && printf 'import a\n' > "$d/b.py" && fathom-lang cycles -root "$d"; code=$?; rm -rf "$d"; exit $code
```

One component, `f:a.py` and `f:b.py`, with the arcs `a.py -> b.py` and `b.py -> a.py`, both on line 1.

**Unknown here.** A cycle in the output is a fact. An empty `components` is a fact only with `complete` true. A cycle search ends a directory import at its directory node. Any tree with that edge reads incomplete (`directory-dependency`), so use a narrower `-root` or inspect the stoppers individually.

## How does one file reach another

`paths` (provisional) prints the shortest dependency path from A to B, the one whose node ids sort first among equals. `found` says a path exists and `complete` says nothing unseen could change the answer.

```sh recipe=paths
fathom-lang paths app.py util.py
```

Found, one arc: `app.py` imports `util.py` on line 2. `complete` is false because `app.py` has the same hidden `import os` on line 1, which could in principle give a shorter path. A found path is real, and only its shortness is in doubt. The negative case:

```sh recipe=paths-none
fathom-lang paths web/index.ts util.py
```

`found` is false and `complete` is true: nothing reachable from `web/index.ts` is hidden, so there is no import chain to `util.py`. That is a sound "no".

`reach` (provisional) gives the same question three answers. `yes` has a shortest `witness`. `no` means that every file with no known path to B is vouched for each followed kind. `unknown` lists the files that are not. Only `import` is ever vouched, so ask for `no` with `-deps-kinds import`. A file no reader reads, such as a README or a `go.mod`, keeps the answer `unknown`, also where `complete` is true. With `-kinds deps` it goes through proven Go packages, and an endpoint can be a Go package, written `d:DIR/`.

**Unknown here.** A not-found with `complete` false means only "no path seen": a stopper anywhere reachable from A could hide one. Only a not-found that is complete is an answer. `-kinds deps,links` adds link arcs (a kustomization to its resource) and `-deps-kinds` the opt-in edge kinds. Exit 0 means answered, 1 means the tree read was incomplete or an endpoint was never read.

## What a change between two trees touches, in one document

`review` (provisional, and its own reading, LX-43a, is a MISS: do not gate on it) composes one JSON document for the change between two directory trees from the `treedelta`, `delta`, `inventory` and resource reads. It reads no version control and no network, runs no tool and never says a change is safe. Here the old tree is the last commit, and the new one is a copy of the working tree without `.git`, with one Go file added (`pkg/c.go`) and one removed (`svc/svc.go`) so the answer has all three kinds of file change.

```sh recipe=review
old=$(mktemp -d) && new=$(mktemp -d) && git archive HEAD | tar -x -C "$old" && tar --exclude=.git -cf - . | tar -x -C "$new" && printf 'package pkg\n\nfunc C() {}\n' > "$new/pkg/c.go" && rm "$new/svc/svc.go" && fathom-lang review -old-label HEAD -new-label tree "$old" "$new"; code=$?; rm -rf "$old" "$new"; exit $code
```

The `tests` section of `review` lists tests that were removed or renamed, added skips and lost assertions, for Go, pytest, and Jest or Vitest. A TypeScript or JavaScript test has an empty name, because its title is source text. Read the lists as complete only when `unknown` is empty. The bounds are in the [LP2-50b reading](../bench/readings/library-platform/lp2-50b-script-tests.md).

With `-sarif` (provisional) it prints SARIF 2.1.0 instead: syntax errors and weakened pins are warnings, and what the review could not decide is a result of kind `open`. Other changes stay in the JSON document only.

What it states exactly, each checked against a byte or parser comparison of the two trees:

- `files`: `pkg/c.go` is `added`, `svc/svc.go` is `removed` and `app.py`, `pkg/a.go` and `util.py` are `changed` (bytes and mode, as recipe `treedelta`). `header` carries the labels, the file count of each side and the same refusal, skip and limit fields, all empty here.
- `changed_files`: one row per changed path with its status and, per side, the dialect and `complete`.
- `symbols`: for Go only, one entry per symbol whose tokens differ: `A` and `B` changed, `C` added and `Run` removed, each with its lines. Every other changed file (`app.py`, `util.py`) is listed in `unknown_files` as `dialect-unmeasured` and emits no symbol entry, so none is dropped without a count.

`suppression-added` (provisional) is a finding in `hazards.findings` for a marker that newly silences a checker: `nolint`, `noqa`, `type: ignore`, `eslint-disable`, `@ts-ignore`, `@ts-expect-error` and the Terraform scanner skips (marked `ungraded`). It has `tool`, `rule` and `new_line`. No `rule` means all rules, and an `old_line` with it means the marker lost its rule list. A marker that moved is not added. A file read in part on either side reads `unknown`. The bounds are in the [LP2-50d reading](../bench/readings/library-platform/lp2-50d-suppressions.md).

`hazards.semver` (provisional, class `semver-candidate`) has one entry per changed Go package. `major` means an exported package-level name was removed. `minor` means exported names were added and every declaration an importer can reach kept its fingerprint. `unknown` lists its reasons, `none` means no reachable declaration changed, and commands and `internal` packages read `out-of-scope`. It is read from text, so treat it as a candidate. The bounds are in the [LP2-50f reading](../bench/readings/library-platform/lp2-50f-semver.md). `-sarif` does not carry it.

The output also has a `tests` section, which this recipe does not exercise. A test is a `Test` function, a fuzz target, an example with an output comment, or a suite method (`TYPE.TestX` with no argument or a `*C`). An example that lost its output comment reads `skipped`. Benchmarks and table rows are not tests here. It lists Go tests of the changed `_test.go` files that were `removed`, `renamed` (another test of the change has the same body), newly `skipped` or `weakened` (fewer assertion calls). Bodies are matched with identifiers numbered, so two tests that differ only in names match. The lists are complete only when `tests.unknown` is empty.
The output also has a `tests` section, which this recipe does not exercise. A test is a `Test` function, a fuzz target, an example with an output comment, or a suite method (`TYPE.TestX` with no argument or a `*C`). An example that lost its output comment reads `skipped`. Benchmarks and table rows are not tests here. It lists tests of the changed `_test.go` and Python test files that were `removed`, `renamed` (another test of the change has the same body), newly `skipped` or `weakened` (fewer assertion calls). Go bodies are matched with identifiers numbered, so two tests that differ only in names match. For Python, a test is a function or method pytest collects by its default naming rules (`TestX.test_y` for a method, one test for all parameters), a skip is a `skip`, `skipif` or `xfail` mark or call (also `unittest.skip` and `self.skipTest`), and an assertion is an `assert`, a `pytest.raises` or a `self.assert*` call. Python bodies are matched by body fingerprint, also in unchanged test files of NEW. A config that sets `python_files`, `python_classes` or `python_functions` reads `collection-rules` and no Python test reads removed. A test method that may come from a class in another file reads `base-unread`. A test that gained a decorator or mark imported from a place that was not read reads `skip-unread`. The lists are complete only when `tests.unknown` is empty. For Java, a test is a method with a JUnit 4 or 5 test annotation, a skip is `@Disabled` or `@Ignore` on it or its class, and an assertion is a call named `assert*`, `verify*` or `fail`. A file that does not parse, a JUnit 3 class and a TestNG file read unknown. A class with a superclass and a public void `test*` method without a parameter or test annotation counts as JUnit 3. A changed C#, Kotlin, Ruby, PHP, Swift or Rust test file reads `language-unread`.

For Go, `symbol_set` and `signature_text` use exact symbol identities and the authored context digest. A definite answer describes the written declarations. Unknown evidence stays explicit. For Python, `symbols` lists the changed definitions that `delta` finds, so `symbol_set` and `signature_text` can read `no` and never read `yes`, and the path is also listed as `absence-unmeasured`. Python entries carry no signature text. Java, TypeScript, JavaScript and shell files read the same way. Java imports and package names are not in the compared values. Java, TypeScript and JavaScript entries carry no signature text either. A Markdown file also lists its `delta` entries with `absence-unmeasured`, and they turn neither property. The same holds for Compose services, GitHub Actions jobs, Taskfile tasks, Kubernetes resources and Terraform blocks, which `delta` compares by their lines. A change outside every block is the `outside-blocks` residual, and what `delta` reads unknown names the path in `unknown_files` with that reason. The scoped [LX-43d reading](../bench/readings/library-excellence/lx-43d-review-context.md) passed for those two properties. `dependency_edges`, `new_syntax_error` and `external_inputs` retain their own evidence limits. `new_syntax_error` reads `yes` only when the `syntax` section lists a file, a Go or JavaScript file whose new side has a syntax error its old side did not (LX-43e), and `unknown` otherwise, never `no`. `dependency_edges` never reads `yes` for a non-empty change. `inputs` and `resources` are empty here because no input or resource file changed. The output validates against `fathom-lang schema review` as printed.

With `-graph` (provisional) it also adds `graph`: the dependency arcs and nodes only one tree holds, as `treedelta -graph` prints them. A row is `unknown`, with reasons, when the other tree was not read well enough to say. `graph.unknown` (exit 1) says a graph was not built. It takes OLD and NEW only, without `-sarif`, `-base` or `-diff`.

A resource row lists each attribute path whose class or written value changed, with both classes and never a value. Equal classes mean only the written value or reference changed. Comments, quoting and key order list nothing. `count` and `for_each` are listed under those names. A path that repeats over list elements is compared as one ordered list. Both classes read `unknown` where a value could not be compared: the default of a `NoEcho` CloudFormation parameter, or a file whose values pass the bounds of the reader. Such a row does not say the value changed. A side whose resource read is not complete lists no resource for that file, and `resources_unknown` names it. A Terraform interpolation, function call or local module is enough for that.

**Unknown here.** `header.complete` false (exit 1) says the delta is partial: read `header.refused`, `header.limits_hit`, `header.canceled`, `header.skipped` (each skipped path with its side and reason), `header.failures` and `files.residuals` before trusting a list, since a path in a residual is neither changed nor unchanged. A moved file counts as a change under its path identity for symbols, inputs and resources. `symbols.residual` counts what the exact comparison did not cover, and `inputs_unknown` and `resources_unknown` name the changed paths whose input or resource read was not complete, so an empty `inputs` is a floor when they are not empty. Symbols are exact for Go only: the same change in any other dialect reads `unknown_files`. `header.trust` is empty: no unmeasured reader is trusted.

## Which provider files does a Go consumer need

`needs` (provisional, Go only, LX-67) answers a vendoring question: of the provider directory, which files does the rest of the module need, over every build configuration at once (five platforms, default tags, tests included unless `-no-tests`). Each kept file carries its reason and one shortest chain of file and line that reaches it, and `complete` says whether the set can be trusted as whole. It runs in a supervised child under a memory ceiling and a deadline, and the limits it walked under are in `limits`.

This scratch module has a provider `lib` with two packages, `lib/a` and `lib/b`, and one consumer, `cmd/app/main.go`, which imports `lib/a` on line 3:

```sh recipe=needs
d=$(mktemp -d) && mkdir -p "$d/lib/a" "$d/lib/b" "$d/cmd/app" && printf 'module example.com/m\n\ngo 1.24\n' > "$d/go.mod" && printf 'package a\n\nfunc A() {}\n' > "$d/lib/a/a.go" && printf 'package b\n\nfunc B() {}\n' > "$d/lib/b/b.go" && printf 'package main\n\nimport "example.com/m/lib/a"\n\nfunc main() { a.A() }\n' > "$d/cmd/app/main.go" && fathom-lang needs -root "$d" -provider lib; code=$?; rm -rf "$d"; exit $code
```

`complete` is true with no stopper: `needed_directories` is `lib/a`, and `kept` holds `lib/a/a.go`, a `selected` `unit member` reached by the import on `cmd/app/main.go` line 3. `lib/b` is not needed. `consumer_directories` is `cmd/app` (every package outside the provider) and `outside_modules` is empty. Exit 0.

The same tree read for one named consumer:

```sh recipe=needs-stopper
d=$(mktemp -d) && mkdir -p "$d/lib/a" "$d/lib/b" "$d/cmd/app" && printf 'module example.com/m\n\ngo 1.24\n' > "$d/go.mod" && printf 'package a\n\nfunc A() {}\n' > "$d/lib/a/a.go" && printf 'package b\n\nfunc B() {}\n' > "$d/lib/b/b.go" && printf 'package main\n\nimport "example.com/m/lib/a"\n\nfunc main() { a.A() }\n' > "$d/cmd/app/main.go" && fathom-lang needs -root "$d" -provider lib -consumer cmd/app; code=$?; rm -rf "$d"; exit $code
```

The kept set is the same, but `complete` is false with one stopper, `outside-complete-set`, whose `detail` names the `-consumer` flag: complete is read only for the whole consumer. Exit 1. Both outputs validate against `fathom-lang schema needs` as printed.

`-check` (LX-68) asks the question of a provider that is already reduced: does it hold a file nobody can justify, and does it lack something the consumer reaches. It lists the provider with its own walk, which skips no directory and follows no symbolic link, and calls each file proven (kept by the view), declared (a line of `-declared`: a path, a tab and a reason, reported and not read), or unexplained. `-entry` seeds a package directory of the provider that nothing imports, such as a command a script runs, so its files are proven too. Here `lib/tool` is such a command and imports `lib/c`, and `lib/README.md` is read by people, not by Go:

```sh recipe=needs-check
d=$(mktemp -d) && mkdir -p "$d/lib/a" "$d/lib/c" "$d/lib/tool" "$d/cmd/app" && printf 'module example.com/m\n\ngo 1.24\n' > "$d/go.mod" && printf 'package a\n\nfunc A() {}\n' > "$d/lib/a/a.go" && printf 'package c\n\nfunc C() {}\n' > "$d/lib/c/c.go" && printf 'package main\n\nimport "example.com/m/lib/c"\n\nfunc main() { c.C() }\n' > "$d/lib/tool/main.go" && printf 'r\n' > "$d/lib/README.md" && printf 'package main\n\nimport "example.com/m/lib/a"\n\nfunc main() { a.A() }\n' > "$d/cmd/app/main.go" && printf 'lib/README.md\tread by people\n' > "$d.declared" && fathom-lang needs -root "$d" -provider lib -entry lib/tool -check -declared "$d.declared"; code=$?; rm -rf "$d" "$d.declared"; exit $code
```

`check.verdict` is `pass` with `counts` of 4 files: 3 proven (`lib/a/a.go` by the import, `lib/tool/main.go` as a unit member whose chain starts with a step of kind `entry`, and `lib/c/c.go` through it) and 1 declared, with its reason and line. A stray file would be listed in `check.unexplained` and the verdict would be `fail`; a deleted `lib/c` would be listed in `check.absent` (a pruned target is named as absent, not as an unknown). Exit 0 only on `pass`. A stopper other than an absent target reads `unproven`: the stoppers say why, and nothing is called unexplained. The check cannot see a file removed from a directory that still exists (the unit is the directory as found), nor what a declared file needs, since it is not read.

`-written` (LX-69a) adds the one proof of a non-Go file a reader can check with no toolchain: a file outside the provider names it, written out from the tree root. The view reads every regular file under the root outside the provider and each `-written-exclude PATH`, and keeps a regular non-Go provider file named exactly, with reason `written path` and a chain of one step, the naming file and line. Here `docs/guide.md` names `lib/README.md`, and `lib.keep`, a list of provider files, is excluded:

```sh recipe=needs-written
d=$(mktemp -d) && mkdir -p "$d/lib/a" "$d/lib/b" "$d/cmd/app" "$d/docs" && printf 'module example.com/m\n\ngo 1.24\n' > "$d/go.mod" && printf 'package a\n' > "$d/lib/a/a.go" && printf 'package b\n' > "$d/lib/b/b.go" && printf 'r\n' > "$d/lib/README.md" && printf 'package main\n\nimport _ "example.com/m/lib/a"\n\nfunc main() {}\n' > "$d/cmd/app/main.go" && printf 'Read lib/README.md first; lib/b/b.go is not built.\n' > "$d/docs/guide.md" && printf 'lib/b/b.go\n' > "$d/lib.keep" && fathom-lang needs -root "$d" -provider lib -check -written -written-exclude lib.keep; code=$?; rm -rf "$d"; exit $code
```

`lib/README.md` is kept as `written path` from `docs/guide.md` line 1, and `check.counts.proven_written` is 1: the files proven only by a name, the weaker proof. `lib/b/b.go` is named too, but a Go file is never kept by a written path (it is proven only as a member of a needed directory), so it is listed in `written_go` and stays in `check.unexplained`: the verdict is `fail`, exit 1. A name that holds `*` or `?`, is cut at `[`, `{` or `$`, or has a `..` segment is listed in `written_patterns`, one that names a directory in `written_directories`, nothing in `written_missing`, a path through a symbolic link in `written_links`; none is kept and none is a verdict. A file the walk does not read (over the byte bound, holding a NUL byte) is in `written_unread`, never a stopper. A written path says the file is named, not that it is read or run: a name in a comment or a changelog counts, and a file that lists the provider's files proves all of them, so exclude it. Without `-written` the output is unchanged.

With `-check`, add `-exposure` to count the provider's files and bytes by directory and proof. The report ranks directories by bytes, then declared plus unexplained bytes, then path. It also counts the exported qualified Go names each consumer writes. This example declares a guide and uses `core.Run`.

```sh recipe=needs-exposure
d=$(mktemp -d) && mkdir -p "$d/lib/core" "$d/lib/docs" && printf 'module example.com/m\n\ngo 1.24\n' > "$d/go.mod" && printf 'package core\n\nfunc Run() {}\nfunc Idle() {}\n' > "$d/lib/core/core.go" && printf 'guide\n' > "$d/lib/docs/guide.txt" && printf 'package main\n\nimport "example.com/m/lib/core"\n\nfunc main() { core.Run() }\n' > "$d/main.go" && printf 'lib/docs/guide.txt\tread by people\n' > "$d.declared" && fathom-lang needs -root "$d" -provider lib -check -exposure -declared "$d.declared"; code=$?; rm -rf "$d" "$d.declared"; exit $code
```

The report counts two files and 49 bytes. The first directory, `lib/core`, has an `import` proof with one step from `main.go`. The second, `lib/docs`, has a declared file under the exact reason `read by people`. The Go package row lists `Idle` and `Run` as declared. One consumer file writes `Run`, giving a written share of one half. Refused files make the written list a lower bound. Symbolic links have their own count. An unproven check reports `"withheld": "unproven"`. The recipe prints the JSON and validates it against `fathom-lang schema needs`.

**Unknown here.** Only `complete` true makes the kept set a sufficient one, and it is read only inside a narrowed set: no `-consumer` flag, no native file in a needed directory, no `replace` line in `go.mod`, and no `go.work` file or `vendor/` directory at the root. Anything else is an `outside-complete-set` stopper with its reason in `detail`, next to the other causes (`U1` to `U7`, `no-module-file`, `widen-incomplete`) listed in the schema. Complete covers the tree: a module in `outside_modules` is not read, so a package of it that imports this module back is not seen, and a `go.work` above the root or one named by `GOWORK` is not read either. `-on-unknown widen` keeps the smallest unit that holds every possible target, listed in `kept_without_proof`, never as proof. Exit 0 means complete, 1 means a stopper fired.

### Which tree files one TypeScript or JavaScript file needs

`needs -target` (provisional) lists the files a target needs, each with its reason and one shortest chain.

```sh recipe=needs-target
d=$(mktemp -d) && printf '{"name":"x"}\n' > "$d/package.json" && printf "import './b.js';\n" > "$d/a.js" && printf 'export {};\n' > "$d/b.js" && fathom-lang needs -root "$d" -target a.js; code=$?; rm -rf "$d"; exit $code
```

`set` is `complete`, `files` holds what `a.js` needs, and the output validates against `fathom-lang schema needs-target`.

**Unknown here.** When `set` is `unproven`, `files` is a lower bound and each of the `stoppers` says why. Exit 1.

## Find exact identifier spellings

```sh recipe=occurrences
fathom-lang occurrences A
```

A name with a space, tab or round bracket is refused with exit 2. A dotted name skips Go, CUE, Python, Rust, Java, TypeScript and JavaScript files as `dotted-name`.

Use the exclusive authored byte ranges to locate the identifier tokens in your source.
Comment and string matches count separately. In this tree the rows name the declaration in `pkg/a.go` and the calls in `cmd/app/main.go` and `svc/svc.go`. The summary reports five Go, two Python, two script and two Terraform files read and names each skipped file.

In a Terraform or OpenTofu tree, `fathom-lang occurrences var.region` lists the expressions that read the variable, and `local.NAME`, `module.NAME.OUTPUT`, `data.TYPE.NAME` and `TYPE.NAME` work the same way. A name belongs to the directory of its file. **Unknown here.** A row's `unknown` entries use the whole object, such as `values(module.net)` for `module.net.vpc_id`, so they may read the name, or a computed key such as `local.tags[var.env]`. The addresses in `moved`, `import` and `removed` blocks are not reads.

In a Rust tree the rows list every written use of the name, inside macro calls too, so read them before a rename. It matches spelling and claims no binding. Lifetimes and keywords are not names, and `r#type` answers `type`. A file that does not lex is skipped as `syntax-error`.

In a CUE tree, `fathom-lang occurrences '#Name'` lists the declarations, references and selectors that write the name, such as `pkg.#Name`. It matches spelling and claims no binding. Package clauses and import names are left out. **Unknown here.** For a name without a leading `#`, a computed index such as `x[k]` and a dynamic label may read the field. A file that does not parse is skipped as `unreadable`.

In GitHub Actions workflows and action files, `fathom-lang occurrences secrets.TOKEN` lists the expressions that read a secret, and `vars.NAME`, `inputs.NAME`, `env.NAME`, `matrix.NAME`, `steps.ID.outputs.NAME` and `needs.JOB.outputs.NAME` work the same way, without case. `needs.JOB` also lists the `needs` entries that depend on the job. Shell text that reads a variable without an expression is not a read here. **Unknown here.** `unknown` entries are computed keys such as `secrets[matrix.key]`, whole contexts such as `toJSON(secrets)` and `secrets: inherit`.

In SQL files, read as PostgreSQL, `fathom-lang occurrences public.users` lists where migrations write the name. An unquoted identifier matches without case and a quoted one exactly. It matches spelling and binds nothing. A spelling inside a dollar quoted body is `unknown` as `routine-body`, and a reserved word written unquoted is `keyword-word`. A file of another SQL dialect is a named skip.

To rename one Go package level function, type, variable or constant, use `fathom-lang occurrences -of pkg/a.go#NAME`. It lists only the places that mean that declaration, in its package and in the files that import it under any local name. A method or a field is refused as `not-package-level`. **Unknown here.** `unknown` entries are `dot-import`, `syntax-error`, `composite-key` (a struct field or a map key, which syntax cannot tell apart) and `no-module-path`.

The output validates against `fathom-lang schema occurrences`.

## Read before you change a line

```sh recipe=pack
fathom-lang pack -at pkg/a.go:7
```

Each `span` row is whole lines of one file, in the order to read them: `anchor`, `header`, `body`, `referrer`. A span with `candidate` true was chosen by a name match, which proves nothing about what the name means. `omitted` rows did not fit `-budget` and give their size. An anchored declaration that did not fit also has `anchor` spans with `partial` true. They are the whole lines around the asked line, so read the code there even though the declaration is listed as omitted. A diff entry with no new lines to read (`deleted`, `binary`, `renamed-only`, `no-hunk`) is an `unheld` row on line 0. Read the `unread`, `stop` and `unheld` rows before trusting that nothing else matters.

In Python the declarations searched are those of the same file and of the in-tree files it imports, through one re-export. A decorator and every `@overload` signature are in the header, and a method brings its class header. A dynamic import, a star import that does not resolve and an unread file are `stop` rows. TypeScript and JavaScript search the same way. Two things differ for them. The headers of named declarations start after the doc comment. An anchor that would take the pack past half of `-budget` comes after those headers, so `anchor` is not always first. A TypeScript or JavaScript file with a syntax error still gives the declarations the parser finds, and it is a `stop` row with reason `syntax`.

`-trace FILE` takes the failure itself in place of `-at`: a Go panic, a Python traceback (for pytest, run with `--tb=native`) or a Node stack. A frame matches a tree file by its longest whole-segment suffix, with the file name and one directory at least unless the file sits at the root. `frame` rows come nearest the failure first, and chained Python errors keep their order. A frame two files match is one `unheld` row per file with reason `ambiguous`, and a line past the end of its file reads `stale`. The `trace` row counts the frames read, in the tree, external, ambiguous and stale. Go `created by` lines are not frames. No text of the trace is printed, and a trace with no readable frame is refused.

The output validates against `fathom-lang schema pack`.

## Which symbols contain search hits

Use the file and line prefixes from the search and pipe the hits into
`annotate`. It reads each file once and retains the written hit text.

```sh recipe=annotate-hits
if command -v rg >/dev/null 2>&1; then
    rg --color never --no-heading -n -H 'B[(]' pkg/a.go
else
    grep -nH 'B[(]' pkg/a.go
fi | fathom-lang annotate
```

The two fixture hits are inside `A` and `B`. If a record has more than one
witnessed path and line split, its JSON row preserves the input and reports
an error. Check the per-row status before using an enclosure.

## Which written bytes name a file, for a rename or a move

A rename has to edit every place that names the file, and a line is not enough to edit safely. Each Compose and GitHub Actions link whose target was computed from a written local path carries `operands`: a `role` (`path`, `context` or `dockerfile`) and either the `range` of the path as written (zero-based bytes, between the quotes of a quoted scalar) or the reason it is `withheld`.

```sh recipe=link-operands
fathom-lang links -family github-actions
```

In this tree the workflow's third step is `uses: './.github/actions/setup'`: its link to `.github/actions/setup/action.yml` carries one `path` operand whose range covers `./.github/actions/setup` inside the quotes, and the two remote steps carry none. To plan the rename, keep the links whose `to.path` is the file (or whose operand reads the old path), read the bytes at each range from the `from` file, and write the new path encoded for the form (a single quote doubled inside single quotes); after the edit, read the range again: only those bytes changed. The output validates against `fathom-lang schema links`.

**Unknown here.** A `withheld` operand has no range a rename may edit: `alias` and `property` (the text sits at an anchor or behind a tag), `merge` (inherited through `<<`), `interpolation`, `block-scalar`, `multi-line`, `escape`, and `readback` (a defect). `not-written` is emitted only where the Compose default (`.` or `Dockerfile`) applies and no operand is written. A link with no `operands` (a remote reference, a Kubernetes or Kustomize link) has none measured. The range's `line` counts LF only.

## Is this file free of syntax errors

After an edit, ask `check` for a verdict on each file you touched. `-strict` makes the exit 1 only when a file in a dialect with proven evidence is not clean.

```sh recipe=check-file
fathom-lang check -strict pkg/a.go
```

In this tree `pkg/a.go` reads `checked: true` and `clean: true` in the `go` dialect. A file that is withheld, skipped or unread reads `checked: false` and is never clean. A finding in a dialect that is not proven carries `advisory: true` and does not fail the run. The output validates against `fathom-lang schema check`.

Python has `check_state: "partial"` pending the later population. An annotation such as `x: List[str] == []` now reads clean, as it does in CPython 3.13. A malformed file such as one containing `def f(:` still reports a syntax finding. Python findings are advisory and leave the `-strict` exit status unchanged.

## What a GitLab CI pipeline includes, and which variables a job reads

Before changing a job, ask what it takes from other files and which variables its configuration names. `gitlab` follows local includes, `extends` and `!reference`, fetches nothing and prints no variable value.

```sh recipe=gitlab-pipeline
d=$(mktemp -d) && printf 'include:\n  - project: group/tools\n    file: ci.yml\n  - ci/build.yml\n' > "$d/.gitlab-ci.yml" && mkdir "$d/ci" && printf 'build:\n  script: [make "$TARGET"]\n' > "$d/ci/build.yml" && fathom-lang gitlab -root "$d"; code=$?; rm -rf "$d"; exit $code
```

The local include reads `resolved`. The project include reads `unknown` with `other-project`, so `complete` is false and the `build` job carries `unresolved-include`. A job with a script is never `complete`: a program can read variables its command line does not name.

### Prepare a package record for a local Go module

Supply the Go executable and an output outside the consumer root. The preparer runs strict Go vendoring on a disposable copy. The needs reader verifies the record offline and includes its SHA-256 in a complete report. This example needs no network or module downloads.

```sh recipe=prepare-package-record
d=$(mktemp -d) && d=$(cd "$d" && pwd -P) && mkdir -p "$d/consumer/lib" && printf 'module example.com/app\ngo 1.26\nrequire example.com/lib v0.0.0\nreplace example.com/lib => ./lib\n' > "$d/consumer/go.mod" && printf 'module example.com/lib\ngo 1.26\n' > "$d/consumer/lib/go.mod" && printf 'package lib\n' > "$d/consumer/lib/lib.go" && printf 'package app\nimport _ "example.com/lib"\n' > "$d/consumer/app.go" && GOENV=off GOFLAGS= GOPROXY=off GOSUMDB=off GONOPROXY=none GOAUTH=off fathom-lang prepare-package-record -root "$d/consumer" -provider lib -go "$(command -v go)" -out "$d/package-record.json" && fathom-lang needs -root "$d/consumer" -provider lib -package-record "$d/package-record.json"; code=$?; rm -rf "$d"; exit $code
```

The record itself validates against `fathom-lang schema package-record`.

```sh recipe=package-record
d=$(mktemp -d) && d=$(cd "$d" && pwd -P) && mkdir -p "$d/consumer/lib" && printf 'module example.com/app\ngo 1.26\nrequire example.com/lib v0.0.0\nreplace example.com/lib => ./lib\n' > "$d/consumer/go.mod" && printf 'module example.com/lib\ngo 1.26\n' > "$d/consumer/lib/go.mod" && printf 'package lib\n' > "$d/consumer/lib/lib.go" && printf 'package app\nimport _ "example.com/lib"\n' > "$d/consumer/app.go" && GOENV=off GOFLAGS= GOPROXY=off GOSUMDB=off GONOPROXY=none GOAUTH=off fathom-lang prepare-package-record -root "$d/consumer" -provider lib -go "$(command -v go)" -out "$d/package-record.json" && cat "$d/package-record.json"; code=$?; rm -rf "$d"; exit $code
```

## Ask several questions in one session

`serve` (provisional) reads JSON-RPC 2.0 requests on standard input, one object per line, and answers one line each, over one `-root`. The methods are `at`, `boundaries`, `closure`, `deps`, `extract`, `find`, `mentions`, `outline`, `window` and `describe`. `boundaries`, `deps`, `extract` and `mentions` take only the flags that write nothing and keep every path inside the root.

```sh recipe=serve
printf '{"jsonrpc":"2.0","id":1,"method":"describe"}\n' | fathom-lang serve
```

`describe` returns the tree digest, the method names and the tool table. Every other request names that digest and gives the verb's arguments without `-root`, as `{"jsonrpc":"2.0","id":2,"method":"find","params":{"tree":"<digest>","args":["A"]}}`. The result holds `exit` and `output`, the bytes the one-shot verb prints. Each line validates against `fathom-lang schema serve`.

With `-mcp` the same session speaks MCP over stdio: `initialize`, `ping`, `tools/list` and `tools/call`. The tool list is the table above without the tools that `serve` cannot run, such as `symbols_touched_by_diff`, which runs a shell script. A call needs no digest and runs on the tree the session opened. A call to a tool that is not listed returns `isError` with `tool_not_served`. A missing or unknown argument is refused and `data.argument` names it.

**Unknown here.** A request that names another digest is refused with error code -32001 and `data.reason` `unknown_tree`. A tree that changed since the session opened gives `tree_changed`: start a new session. The tree is not copied, so a change undone while a verb runs is not seen. A path that leaves the tree, a second `-root` and a flag a method does not take are refused with code -32602.

## List what a package lockfile installs

`lockfile` (provisional) lists every entry of a `package-lock.json` or `npm-shrinkwrap.json` of version 2 or 3: install path, package name, version, byte range, line, the dev, optional, peer, link and bundled marks, and whether an integrity field is written. It runs no resolver and needs no `npm`.

```sh recipe=lockfile
d=$(mktemp -d) && printf '{"lockfileVersion":3,"packages":{"":{"name":"demo","version":"1.0.0"},"node_modules/renamed":{"name":"actual","version":"2.0.0","resolved":"https://registry.example.test/actual/-/actual-2.0.0.tgz","dev":true}}}\n' > "$d/package-lock.json" && fathom-lang lockfile "$d/package-lock.json"; code=$?; rm -rf "$d"; exit $code
```

Each entry also gives `licence_state` and, when `listed`, the `licence` npm wrote on it. So dependency licences need no network. The second entry gives both names: `name` is `actual` and `install_name` is `renamed`. `source` is a class (`registry`, `git`, `archive` or `local`), never a URL. The output validates against `fathom-lang schema lockfile`.

**Unknown here.** A version 1 file, a file with a syntax error or a repeated key, and a file over 16 MiB are refused: `refused` names the reason, no `entries` list is printed and the exit is 1. A name, version or source that is not written or does not read as one is absent and has a `_unknown` reason.

A file named `Cargo.lock` of version 3 or 4 is read as Cargo's. Each entry gives name, version, byte range, line, the source class (`registry`, `git` or `in-tree`) and whether a checksum is written. An unused patch has `unused_patch: true`. `dev`, `build` and `optional` are `unknown` with reason `not-in-lockfile`, because Cargo does not write them there. It writes no licence either, so the file reads `licence_unknown: "not-in-lockfile"`. The output says `reading: "measured"`: name, version and source class equalled `cargo metadata` on the graded workspaces. An unknown lock version or a syntax error is refused with no `entries` list.

## What a Terraform module asks for

```sh recipe=interface
fathom-lang interface infra
```

The document lists each input with its type kind and its required, sensitive and nullable flags, and each output with its sensitive flag. No default is printed. A non-empty `partial` names the files that were not fully read, and the command exits 1.

The output validates against `fathom-lang schema interface`.

## Which unread file blocks the most answers

`stoppers` (provisional) runs one closure for each PATH and counts how many of those verdicts each unread or partly read file blocks. Use it to pick what to read or fix first when many closures come back incomplete.

```sh recipe=stoppers
fathom-lang stoppers web/index.ts cmd/app/main.go cmd/tool/main.go
```

`verdicts` is the number of targets and `complete_verdicts` how many are complete now. Each row of `stoppers` has its ground `codes`, `blocks` (the verdicts it is a stopper of) and `unblocks` (the verdicts that nothing else blocks). Rows are sorted by `unblocks`, then `blocks`. Symbols count under their file. `-reverse` asks the same about what depends on each PATH.

**Unknown here.** `unblocks` is what clearing that row's stops completes when the read adds no arc and no stop. A read that finds a new import can bring in another stopper, so run the verb again after it. Two files that block the same verdict both have it in `blocks` and neither has it in `unblocks`. Some codes, such as `outside-tree`, name a gap that reading the file again does not close.

## List the MCP servers a repository asks an agent to start

`agent-config` (provisional) reads `.mcp.json`, `.cursor/mcp.json`, `.vscode/mcp.json` and `.codex/config.toml` under `-root`. Each server gives its name, line, transport (`process` or `remote`) and what starts it: a package runner, a container, a file in the tree or another program. It starts nothing and fetches nothing.

`open_files` lists what runs by itself when the folder is opened: the six lifecycle commands of a devcontainer file, VS Code tasks with `runOn` `folderOpen` and the hooks in `.claude/settings.json`. Each entry gives the event, the line, the number of commands and `host` or `container`. Command text is never printed. Tasks and hooks read `host`, and a folder opened inside a container runs them there. `inherited_unknown` says a devcontainer file names an image or a Feature that can add commands of its own. A task with `dependsOn` reads `commands_unknown`. `hooks_disabled` reports `disableAllHooks`.

`instruction_files` lists `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `.github/copilot-instructions.md` and `.cursor/rules/*.mdc` and the paths each names: link targets, `@path` imports and code spans shaped like a path. Each mention gives its line, its `form` and a `status`: `present`, `missing`, `pattern`, `outside` or `unknown`. A path is looked up from the file's folder and then from the root, and `from` says which. `path` is printed only when it is present. `missing` is a candidate for a stale instruction and not an error. A code span is read as a path when it has no space and is a file name in the tree or has a slash. A span with a slash that is not in the tree needs one more sign: a leading `./`, `../`, `/` or `~`, a trailing slash, a pattern character, a lower case extension or a first folder that is in the tree. An import that is not in the tree has a slash or the extension of a text file. A code span reads `missing` only when it has a lower case extension or a trailing slash and the folder that would hold it is in the tree. Links and code inside fenced blocks are not read.

```sh recipe=agent-config
d=$(mktemp -d) && printf '{"mcpServers":{"demo":{"command":"npx","args":["-y","demo-server@latest"],"env":{"DEMO_TOKEN":"${DEMO_TOKEN}"}}}}\n' > "$d/.mcp.json" && fathom-lang agent-config -root "$d"; code=$?; rm -rf "$d"; exit $code
```

A package is `exact` when one version is written, or a full commit id for a git spec. It is `floating` for no version, a range or a tag such as `latest`. A container image is `exact` only with a digest, because a tag can be moved. An exact class says what is written. It never says that the version is safe. An `env` or `headers` entry gives its name and whether it is written as a `literal` or a `reference`. A value that holds `${...}` reads as a reference, also when text or a default is written beside it. Codex expands nothing in `env` and `http_headers`, so those read as literal. No argument, URL, path, package name or value is printed. A name with the shape of a credential is withheld.

**Unknown here.** A file with a syntax error, a repeated key or more than 1 MiB reads `unknown` with its `reason`, has no `servers` list and makes the exit 1. A command written as a whole line, a flag the reader does not know and a variable in a package or path give `unknown` with a reason. A missing file means the path is not in the tree. It can be a build output. Relative paths are read from `-root` or the written `cwd`. Settings outside these four files are not read. A mention reads `unknown` when it is under a link, a `.git` folder or an empty folder (`skipped-path`), or when a bare file name is only elsewhere in the tree (`name-elsewhere`). A code span that is not in the tree also reads `unknown` without an extension or trailing slash (`no-extension`) or when its folder is not there (`folder-not-found`). Presence is read from the files on disk, so a build output that was built reads present.

## Find a symbol again after the file changed

`resolve` (provisional) takes a symbol address and prints where that symbol is now, for Go, Python, JavaScript, TypeScript, Java and Rust. Use it before an edit, when the file may have changed since the address was read.

```sh recipe=resolve
fathom-lang resolve 'ver/ver.go#ver.Version'
```

`symbol` holds the current `address`, the lines and, where known, the exact byte range in `node`. For Go, Python, JavaScript and Java it also holds a `fingerprint`, except where none could be taken, as for JSX. Give that value back with `-expect` and the symbol is refused as `stale` when its body changed. `precondition` then reads `held` or `refused`. For TypeScript and Rust no fingerprint is proven, so `-expect` is not compared and `precondition` reads `not-applied`.

Every answer but `found` is a refusal with exit 1. `not-found` means the file was read complete and does not declare the address. `ambiguous` lists the `candidates`. An address that ends in an ordinal, such as `~2`, is always ambiguous without a fingerprint, because a twin added above it renumbers the rest. So is `PATH#KEY` when the file declares the key more than once. `stale` also covers a Go, Python, JavaScript or Java address whose signature fingerprint no longer matches.

**Unknown here.** A file that was not read complete, has syntax errors or is in another language reads `unread`, also when the symbol seems to be there. The fingerprint does not cover decorators, directives or comments. `-expect` compares the body only, so a change of parameters, modifiers or what a class extends still reads `held`. When a key is declared more than once, or JavaScript declares one short name in two places, it picks the symbol whose body matches, which may be another one than before. A rename reads `not-found`, and the verb does not guess the new name. Java overloads share a key, so `PATH#KEY` reads `ambiguous` and lists the address of each.

The output validates against `fathom-lang schema resolve`.

## Whether a module change breaks its callers

```sh recipe=interface-diff
fathom-lang interface -base infra-old infra
```

`-base` names the folder that holds the older version. The `class` is `breaking` when an input or output was removed, a required input was added or an input lost its default. It is `compatible` when nothing a caller passes or reads is affected. A changed type, `nullable` or validation is `unknown`, because the answer depends on the value the caller passes. So is a changed `sensitive` output. A partial interface on either side is `unknown` and the command exits 1. A new `configuration_aliases` entry is `breaking`, because every caller must pass it. A removed alias, a new or removed provider block and a changed `required_version` or `required_providers` entry are `unknown`. The contents of a provider block are not compared.

The output validates against `fathom-lang schema interface-diff`.

## Which licence does each file header state

```sh recipe=licences
fathom-lang licences
```

Each file has one row with its `state`: `written`, `none-written` or `unknown`. A written file lists each `SPDX-License-Identifier` tag with its range and, when the value parses and every id is on the SPDX list, the `expression`. Any other value is `custom` and its text is withheld. The last row names the `spdx_list_version`. The answer is what the file states. It is no verdict on use.

**Unknown here.** An unread or binary file is `unknown` with its `reason`. `none-written` never means that the file has no licence. `REUSE.toml`, `.license` files and copyright lines are not read, and regions between `REUSE-IgnoreStart` and `REUSE-IgnoreEnd` are skipped.

A `package.json` row and a `Cargo.toml` row that describes a package also have `manifest`: the declared licence. Its `state` is `listed`, `custom`, `by-file`, `legacy-form`, `none-written` or `unknown`, and only `listed` has an `expression`. An inherited Cargo licence names the workspace manifest in `from_path` and `from_line`. A workspace root outside the tree reads `unknown`.

The output validates against `fathom-lang schema licences`.

## Which symbols a document names

```sh recipe=mentions
fathom-lang mentions
```

Each inline code span of a Markdown file has one row with its `path` and `range`. A `candidate` row lists the `address` and `line` of every Go, Python or TypeScript symbol the span may name. Give an address to `resolve` for the full span of the symbol. The whole text must match: `Name`, `Name()`, `Owner.Name` or `pkg.Name`. Two symbols of one name give two candidates and none is chosen. The text of a span is not printed.

**Unknown here.** A span with no candidate is `unknown`. `not-a-name` means a command, a path or any other text. `no-symbol` means that every code file was read and lists no such name. Go interface methods are not listed as symbols. `unread-code` means that a code file was not read. On a `candidate` row it means that the list may be short. A candidate is a spelling match and proves no binding. Fenced and indented blocks, plain words and `.mdx` files are not read.

The output validates against `fathom-lang schema mentions`.

## Which functions can become coding tasks

```sh recipe=tasks
fathom-lang tasks
```

`tasks` (provisional) lists each Go function whose name a `Test` function of the same package uses. Each has the byte range of its `body`, the names of those `tests` and the `imports` only that body uses, each with the range that removes it. To make a task, put a panic in place of the body and remove those ranges, last first. `fathom-lang` writes nothing. A method is listed by selector name, and only when one type of the package has that name.

**Unknown here.** A use is a candidate and does not prove that the test checks the function. A use in a test helper, a benchmark or `TestMain` does not count. `left_out` names a function with no body, in a generated file or in a package with cgo, and a used function that is build-constrained, is an ambiguous method, has an import whose name the path does not give, may be used by an external test when no `go.mod` in the tree gives the package path, or is in a package with an unread file. The lists are lower bounds when `skipped` is not empty. A tree read in full that holds no Go file is skipped as `no-go-file`.

The output validates against `fathom-lang schema tasks`.

## Which step unpinned an action or an image

```sh recipe=bisect
fathom-lang bisect . .
```

Each directory is one step, in the order given, such as a checkout of each commit. The recipe gives one tree twice. A `site` row names a workflow step or a base image by `path`, `entity`, `name` and `occurrence`. Its `flips` say where the pin changed. `at` equal to `after`+1 is the exact step. A larger `at` is a window: the change lies after step `after` and no later than step `at`.

**Unknown here.** `unknown` lists the steps with no answer and why, such as `expression`, `site-absent` or `incomplete`. A change that was undone inside such a span does not show. A `gap` row names a file or a tree that was not read. The steps of a composite action are not read.

`fathom-lang bisect -git DIR OLD..NEW` takes the steps from git instead of directories. Step 0 is OLD, then each first-parent commit up to NEW. A `commit-site` row names each flip by `after_commit` and `at_commit`. A range that cannot be walked whole, such as in a shallow clone, gives one `refused` row with its reason.

The output validates against `fathom-lang schema bisect`.

## When a public name appeared or went away

```sh
fathom-lang bisect -predicate exported old new
```

Give one directory per step. A `site` row is a Go or Python `path` and `name`, and its `flips` say at which step the name entered or left the public surface of that file. A name moved to another file or renamed flips to `no` here. Each flip says `name-not-followed`.

**Unknown here.** A step with a syntax error or a computed `__all__` is listed in `unknown` and widens a flip to a window. A name that a file only imports is not in its surface, even when `__all__` lists it.

## Which one-line edits weaken a workflow, a Dockerfile or a Go test

```sh recipe=mutants
fathom-lang mutants .github/workflows/ci.yml
```

`mutants` (provisional) lists one edit per site of a workflow, a Dockerfile or a Go `_test.go` file, to seed a check with a known fault. `pin-to-branch` turns a commit pin into a branch, `drop-digest` removes a base image digest and `raise-grant` turns a `read` grant into `write`. Each has a byte range, a replacement that is a constant of `fathom-lang` and the fact changes `treedelta -facts` reports for it. In a `_test.go` file, `add-skip` inserts a skip into a top-level test or a `*testing.T` function literal in it, and `drop-assertion` replaces the callee of a failure call on that test's `testing.T` with `func(...interface{}) {}`. Their expected change is the class `review` reports, `skipped` or `weakened`. A dropped `Fatal` may make the test panic, so only compiling is claimed for it. Fuzz targets and suite methods are not listed and are named in `unknown`. Apply one edit at a time. `fathom-lang` writes nothing.

**Unknown here.** A site with no edit has `refused` and its reason, such as `expression` or `operand-not-on-line`. A file that was not read in whole lists why in `unknown`, such as a workflow with a YAML alias. An empty list means there is no site only when `unknown` is empty.

The output validates against `fathom-lang schema mutants`.

## One document of a tree and its gaps

```sh recipe=dossier
fathom-lang dossier
```

The command (provisional) joins the `facts`, `sbom`, `inventory`, `check` and `cycles` reports. Each of those sections holds its report as that verb prints it. The `components` section lists Go main packages, npm and Cargo packages, Compose services and Kubernetes workloads with the line that declares each, and candidate image matches between them. A kind marked `partial` may lack components. It lists every file as `read`, `skipped` with a reason or `not_applicable`.

**Unknown here.** A section's `coverage.state` is `unvouched` when any file was skipped, and `grounds` says why. A section with `unknown` has no report, and its files are all skipped. The command exits 1 when a read was incomplete.

The output validates against `fathom-lang schema dossier`.

## Who owns a path

`owners` (provisional) reads the CODEOWNERS file under `-root` and answers for each path. The file is the first of `.github/`, the root and `docs/`. A later one is listed in `ignored`. The last matching rule wins, and `line` is its line.

```sh recipe=owners
d=$(mktemp -d) && printf '* @org/core\n/docs/ @writer docs@example.com\n' > "$d/CODEOWNERS" && fathom-lang owners -root "$d" docs/a.md main.go; code=$?; rm -rf "$d"; exit $code
```

A `status` is `owned`, `no-rule`, `rule-without-owner` or `unknown`. Handles are printed. An owner written as an email address reads `email` and is not printed.

**Unknown here.** A line with syntax that is not evaluated, such as `!`, `[...]` or a backslash, makes a path `unknown` unless a later rule matches it. So does a rule that matches and has an owner that is neither a handle nor an address. GitHub does not say whether `src/x*` owns the files under a directory it matches, so those read `unknown`. Any unknown path makes the exit 1. Whether a handle exists or has write access is not checked.

## Whether git ignores a path

`ignored` (provisional) reads every `.gitignore` from `-root` down to each path and says whether one ignores it, with no git binary. Give the repository root as `-root`. A trailing slash says a path is a directory.

```sh recipe=ignored
d=$(mktemp -d) && printf '*.log\n!keep.log\n' > "$d/.gitignore" && fathom-lang ignored -root "$d" a.log keep.log main.go; code=$?; rm -rf "$d"; exit $code
```

A `status` is `ignored`, `not-ignored` or `unknown`. `file` and `line` name the deciding pattern. A `not-ignored` answer with a line was decided by a negation. A path under an ignored directory reads the directory's line.

**Unknown here.** The user's global excludes, `.git/info/exclude`, git's configuration and its index are not read, and `not_read` says so. Matching is with case. Whether git tracks a path is not known. An unreadable ignore file or a pattern that is not evaluated makes the paths it could decide `unknown`. So does a missing path that only one of file or directory would ignore. Paths under a link or inside another repository are `unknown` too. Any unknown path makes the exit 1. The output validates against `fathom-lang schema ignored`.

## Cut a file into pieces that join back

`segment` (provisional) partitions a Go, Python, TypeScript or Markdown file into header, symbol and gap regions, for a caller that indexes or edits a file one piece at a time.

```sh recipe=segment
fathom-lang segment pkg/a.go
```

Each region is whole lines, with byte offsets `start` and `end`, and `end` is exclusive. The regions are in order and cover every byte, so their slices of your file join back to it. A `symbol` region includes its doc block. A container's own lines around its members are a `gap` with the container's name. Symbols that share lines are one region, with the others in `also`. The output validates against `fathom-lang schema segment`.

`lexical.spans` cuts the same bytes into `code`, `comment` and `string` runs, for Go, Python and TypeScript. Quotes and prefixes belong to the string. The expressions inside f-strings and template literals are `code`. A file with a syntax error or another dialect is one `unknown` span, with `lexical.reason`. It is never read as code.

**Unknown here.** `status` `partial` means a region may hide a symbol, and `reasons` says why: `unadmitted-dialect`, `skipped`, `incomplete`, `syntax-errors` or `span-unknown`. A symbol with no known span is a `gap` with its name, never a `symbol` region. One that starts on no line of the file is named in a `span-unplaced:NAME` reason.

## Tell source from tests and generated files

```sh recipe=roles
fathom-lang roles
```

Each row names one file, its role and the rule that decided it. Read `source` rows first. A row with `unknown` has no role. `entry_points` marks where programs start, and `fan_in_rank` 1 marks the files most others reach. When the summary reads `fan_in` `partial`, each count is a lower bound. `test_unit` names the pytest or jest configuration that collects a test file. Run that file from its `dir`. `test_unit_unknown` says why it was not decided. The output validates against `fathom-lang schema roles`.

## Which environment variables the code reads

```sh recipe=callkeys
fathom-lang callkeys -table env
```

Each site has its file, span, table row and class. Only a `literal` site prints its key. `looked_for` names the callees the table matches. The table covers Go, Python, TypeScript and JavaScript. In Go, `os.ExpandEnv` reads each name its literal writes, one site per name, and `syscall.Getenv` and `syscall.Environ` read as their `os` namesakes. `os.Expand` with another function is not read. Assigning or deleting a key in `os.environ` or `process.env` is not a read. Destructuring `process.env` reads each named key, and a rest element or a bare `process.env` reads the whole environment. `import.meta.env` is not read.

The output validates against `fathom-lang schema callkeys`.

A caller can read other callees with its own table. `-tables FILE` takes a JSON array of rows. `dialect` is `go`, `python` or `script`. `form` is `key` or `whole`. A `key` row gives `key_arg`, counted from 0, and Python can add the keyword `key_name`. `family` starts with `x.` and states one `key_form`: `identifier`, `dotted` or `path`. Metric names, topics, SQL tables, feature flags and translation keys fit this shape.

```sh recipe=callkeys-tables
d=$(mktemp -d) && printf '[{"id":"py-logger","family":"x.logger","dialect":"python","module":"logging","member":"getLogger","form":"key","key_arg":0,"key_name":"name","key_form":"dotted"}]' > "$d/table.json" && fathom-lang callkeys -tables "$d/table.json"; code=$?; rm -rf "$d"; exit $code
```

A fault in the file refuses the whole file with exit 2 and names the row and the rule. The results of a caller's table read `measured: false` and carry `table_digest`, the SHA-256 of the file. A table names a module and one member of it. A method on a value is not looked for. In Go a package whose name differs from the last element of its import path, apart from a major version, is found only under an alias. In a script file a callee is found through an import or a `require` of the module. A call without its key argument reads `unresolved`.

**Unknown here.** A key that is absent is not proven unused. A `computed` site reads a key that is not written there, a `whole` site reads every key, a `withheld` site has a literal that is not a safe variable name and an `unresolved` site writes a name the file does not bind, rebinds or may take from a star import. A shadowed `process` and `globalThis.process.env` are also `unresolved`. A Python, TypeScript or JavaScript file with a syntax error keeps its sites and is also in `skipped`. `skipped` names the files that were not read. Reads through other functions or other languages are not looked for.

## Which routes the Go code registers

```sh recipe=callkeys-routes
fathom-lang callkeys -table routes
```

Each site is a `Handle` or `HandleFunc` use in a Go file. A route is registered on the `net/http` package or on a value the file proves to be an `http.ServeMux`. The proof is a parameter, a variable, a local or a struct field whose type is written in the file, or a value taken from `http.NewServeMux()`. A `literal` site prints its pattern in `key`, and `method` when the pattern writes one. The span covers the whole call. The output validates against `fathom-lang schema callkeys`.

**Unknown here.** An `unresolved` site is not a route. It has the same method name on a receiver the file does not prove, so it is another router or a mux that the file does not show. A field or variable of another file, a function result, an interface, an element, a promoted method, `new(http.ServeMux)` and `http.DefaultServeMux` all read `unresolved`. A `computed` site builds its pattern, and a named constant counts as computed. A `withheld` site has a literal that is not a plain pattern or looks like a credential. Other routers and other languages are not read, so a route that is absent is not proven missing.

## Whether your pinned schemas still hold

```sh recipe=schema-compat
d=$(mktemp -d) && fathom-lang schema deps-rows > "$d/deps-rows.schema.json" && fathom-lang schema -compat "$d"; code=$?; rm -rf "$d"; exit $code
```

Pin a copy of the schemas you read, then run this after an upgrade. `breaks` is empty and the exit is 0 when every pinned schema still holds. A removed key, a retyped key or a closed set that lost a value is a break and exits 1. The output validates against `fathom-lang schema compat`.

**Unknown here.** Only the files in your folder are compared, and `schemas_compared` counts them. A schema you did not pin is not checked.
## List the commands a repository declares

```sh recipe=commands
fathom-lang commands
```

Each command names its tool, the file and line that declare it, the file the tool is started on (`entry`), the directory it runs in and whether it can be called from outside. A Taskfile include adds its namespace and directory. A task lists its `aliases`, the other names go-task runs it by, those of an include alias and a namespace default task among them. A Make target is phony, file or pattern. No command text is printed.

The output validates against `fathom-lang schema commands`.

A Make target or `.PHONY` word built with `$(V)` or `${V}` is expanded when `V` is literal and assigned once, outside every condition, with `=`, `:=` or `::=`. A file under a `vendor` directory is marked `vendored`. On pinned public projects 0.84 of native commands outside vendored files lay in files not marked partial ([reading](../bench/readings/library-platform/lp2-74a-commands.md)).

`fathom-lang commands -changed PATH` (repeatable) says which tasks have a changed file in their `sources`, so a runner knows what to run again. It follows go-task: patterns in order with `exclude` entries, from the task's folder, and a deleted path still matches. `changed` has each task that is `affected`, with the path and the pattern's line, or `unknown` with a reason. A task with `sources` that is not in `changed` holds none of the paths. `always_run` has the tasks with no `sources`, though a `status` check can still skip one. No pattern text is printed. Unknown: a templated pattern or folder, a pattern that leaves the root, `use_gitignore`, syntax that is not read and a partial Taskfile. Matching is on the path string, so symbolic links and a file system that ignores case are not followed.

`fathom-lang commands -calls` also reads the `run` steps of GitHub Actions and the scripts of `package.json`. Each call of `make`, `task`, `npm`, `pnpm` or `yarn` is `linked`, `missing` or `unknown` with a reason. `unmatched` lists declared commands that no read call links to, which does not mean they are unused. `call_gaps` names the files and steps whose calls may be missing. No script text is printed.

It reads GitLab CI and Dockerfiles too. Source `gitlab-ci` is the `before_script`, `script` and `after_script` of each job in `*.gitlab-ci.yml`, `.gitlab/ci/` and the local files they include. A script a job takes from `extends`, `default`, an anchor or `!reference` is listed once, where it is written, and `from` names that key. A script after a `before_script` that may come from a source not read is unknown (`before-script-not-in-file`, `extends-not-in-file`). So is a script whose job or parent another file of the pipeline also writes, when that can change the folder it starts in. A source in another file is a gap (`extends-not-in-file`, `reference-not-in-file`, `script-not-in-file`, `include-not-read`). Source `dockerfile` is each shell-form `RUN`. Its folder is a folder of the image, so a call is linked only when a `COPY` of a tree folder fills that folder. Otherwise it reads unknown (`not-copied`, `no-workdir`, `other-copy`, `build-context`, `dockerignore`). On pinned public projects 0.65 of GitLab calls and 0.37 of `RUN` calls read unknown, over the 0.30 bar ([reading](../bench/readings/library-platform/lp2-74c-more-command-calls.md)).

It reads the calls a Taskfile makes too: `deps`, `task:` commands, deferred and `for` calls, and the calls in `cmds`, `preconditions`, `status` and `sh:` variables. Each has source `taskfile` and `from`, the calling task. A linked call gives `target_file` and `target_line`. A `task:` name in an included file stays in its namespace. A leading colon drops one level of it, as go-task does, which is the root for a file included once. A templated name reads unknown (`computed-word`), and a call that two includers answer differently reads unknown (`several-includers`). A template control action such as `{{if}}` is a gap (`template`).

It also reads lefthook and shell scripts. In `lefthook.yml`, `.lefthook.yml` or `.config/lefthook.yml` (or `.yaml`) it reads the `run` of commands, jobs, group jobs, `setup`, `skip` and `only`. These have source `lefthook` and `from`, the hook and name. A call runs at the root or in its `root`, and a placeholder such as `{staged_files}` is a computed word. `extends`, `remotes` or a local file add a `lefthook-merged` gap, since the call list may be incomplete. TOML and JSON configs are not read (`lefthook-format`).

Source `shell` is `*.sh`, `*.bash` and the scripts lefthook names. A file with no extension is read only under `.githooks`, `.husky`, `.lefthook`, `scripts` or `bin` with a `sh` or `bash` shebang, so other extensionless files are not read. A script runs where its caller stands. A call reads `linked` or `missing` only when the root and the folder of the script answer the same, and `run-directory` when they differ.

It also reads `AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `README.md` and `CONTRIBUTING.md` at any depth, `.github/copilot-instructions.md` and `.cursor/rules/*.mdc`. Other Markdown is not read. Source `markdown-fence` is a `sh`, `bash`, `shell` or `zsh` block, or the `$ ` lines of a `console` or `shell-session` block. A block with no tag that looks like commands is a gap (`untagged-fence`) and is not read. Source `markdown-span` is inline code that is one whole `make`, `task` or package manager command with a name. A placeholder such as `<name>` is a computed word. The folder rule is the one for scripts.

A call by an alias is `linked`. A name two tasks share as an alias reads unknown (`ambiguous-alias`), and so does a name an absent optional include could declare (`optional-include`), since that file may exist on another machine. A templated alias makes the file `partial` (`variable-alias`). A step in a job that checks this tree out under a literal `path` is read from that folder. Another repository, an expression or two paths read `checkout-elsewhere`. A name that only a `%:` rule would accept reads `catch-all`. On pinned public projects 0.08 of the calls a reader could resolve read unknown ([reading](../bench/readings/library-platform/lp2-74b-command-calls.md)).

`fathom-lang commands -functions` (experimental) lists the names each shell file calls, so a renamed or unsourced function is seen. It reads `*.sh`, `*.bash` and `sh` or `bash` scripts with no extension in the folders named above. A name in `shell_calls` is `defined` with its file and line when the file or a file it sources declares it, `not-sourced` when only another file does, and `outside` when no read file does. An outside name is a program on PATH or a missing function. Source text cannot tell which, so it is never called missing. Builtins and computed names are left out. The argument of `trap` is a call. The words after `command`, `env` and `exec` name programs and are not listed, nor are those after `time` and `coproc`. The check is static: a call before its definition reads `defined`. A name reads `unknown` when the source chain has a computed source, `eval`, a source inside a `trap` action, a parse error or a file that was not read, and no name reads `outside` while a shell file is unread. `shell_gaps` names those files.

**Unknown here.** A name or directory built from a variable reads unknown with its line. A file is `partial` when an include was not read or a condition or expansion could add a command, and `unknown` when it did not parse, which makes the exit 1. Only `package.json`, Taskfiles and Makefiles are read. `not_read` names other files such as a justfile.
## Did a schema I pinned break

`schema -compat DIR` compares the embedded schemas with the copies in DIR. This recipe pins one schema in a temporary folder and compares it.

```sh recipe=compat
pinned=$(mktemp -d) &&
  fathom-lang schema inventory > "$pinned/inventory.schema.json" &&
  fathom-lang schema -compat "$pinned"
status=$?
rm -rf "$pinned"
exit $status
```

**Unknown here.** Only the schemas present in DIR are compared. `coverage.schemas_compared` says how many that was.
## Which symbols did two branches both change

`align` (provisional) takes the base, ours and theirs of one Go or Python file, so two agents can ask before they merge.

```sh recipe=align
fathom-lang align -path pkg/a.go pkg/a.go pkg/a.go pkg/a.go
```

With git, `git show "$(git merge-base A B):pkg/a.go"` gives the base, and `git show A:pkg/a.go` and `git show B:pkg/a.go` give the two sides. Pass `/dev/null` for a side that does not hold the file.

Each entry is a `symbol` with its address or a `gap` named by the symbol it follows. `class` is `unchanged`, `ours`, `theirs`, `same`, `both` or `removed_changed`, and each side gives byte ranges. `format_only` names a side that changed bytes but no fingerprint: layout or comments only. A rename is a removal and an addition. A type holds its fields, and a class holds its own lines without its methods. Definitions that share an address, such as `@overload` sets, a property with its setter or several `init` functions, are one entry with every member's range. It reads `both` when the two sides changed different members. The output validates against `fathom-lang schema align`.

**Unknown here.** `status` is `unknown`, with `side:reason`, for a syntax error, a Python chained assignment with a target that is not a name, such as `o.x = B = y`, outside functions and classes, or another dialect. Then `entries` says nothing. Two entries that are not `both` can still conflict in behavior or in a text merge.

## Merge one Go or Python file by symbol

`splice` (experimental) takes the base, ours and theirs of one Go or Python file and prints the merged file, or refuses with one reason.

```sh recipe=splice
fathom-lang splice -path pkg/a.go pkg/a.go pkg/a.go pkg/a.go
```

It writes no file. Send stdout to a new file, and use that file only on exit 0. On exit 1 stdout is empty and stderr holds `splice refused: REASON at NAME`. A merged file that holds a cloud key, a forge token or a URL password is refused with `credential_in_output`.

Each symbol, import and gap comes from the side that changed it. Two new functions at one place are both kept, ours first, and so are two new imports. Line endings and the final newline follow the side that changed them.

The reasons are a closed list:

- `not-go`, `absent-side` and `unread`: the file is no Go or Python file, a side is absent, or a side has a syntax error. A `match` statement outside a function is `unread` too.
- `package-changed`: a side changed the package name.
- `changed-twice`, `added-twice` and `removed-and-changed`: both sides touched one symbol or import in different ways.
- `gap-changed`: both sides changed the lines between two symbols, or both removed a symbol and left different comments around it.
- `order-changed`: a side moved symbols past each other.
- `import-conflict`: the merged imports do not fit each other or the code. Examples are one path under two names, one module at two major versions, and an import that one side removed and the other side uses.
- `removed-and-used`: one side removed or replaced a name that the merged code still uses, or removed a type that got a new method.
- `signature-changed`: one side changed the types of a function and the other side added a use of it.
- `renamed-twice`: both sides put a different symbol in the place of one.
- `constant-order`: both sides added a constant at one place under `iota`, so their order sets their values.
- `result-does-not-parse`: the merged bytes do not parse.
- `bound-twice`: two statements of a Python module or class body bind one name. Overloads, property setters and a loop name used twice do.
- `indent-differs`: the Python sides indent differently, or one mixes tabs and spaces.

In a Python file the symbols are functions and classes, with their decorators and the comments that touch them. Every other statement is a gap. A class that both sides changed is merged by its members only when both kept its header and its indent. Two added import lines are both kept when both sides only added whole lines to one import block.

**Unknown here.** `splice` reads one file. It does not see a name or a signature that the other side changed in another file. Build and test the merged tree before you keep it.

### As a git merge driver

Git can call `splice` for every Go file that both sides changed. Save this script as `splice-driver` on `PATH` and make it executable.

```sh driver=script
#!/bin/sh
# git calls: splice-driver %O %A %B %P (base, ours, theirs, path). The result goes into ours.
out=$(mktemp) || exit 255
if fathom-lang splice -path "$4" "$1" "$2" "$3" >"$out" 2>/dev/null; then
	mv "$out" "$2"
else
	rm -f "$out"
	exec git merge-file --diff-algorithm=histogram -L ours -L base -L theirs "$2" "$1" "$3"
fi
```

Then name the driver in one clone:

```sh driver=setup
git config merge.splice.driver 'splice-driver %O %A %B %P'
echo '*.go merge=splice' >>"$(git rev-parse --git-path info/attributes)"
```

The `*.go merge=splice` line also works in a committed `.gitattributes`, but each clone still needs the `git config` line.

On a refusal the script falls back to `git merge-file`, which writes the usual conflict markers. `--diff-algorithm=histogram` is the diff git uses in its own merge. It needs git 2.44 or later. Git calls the driver for a file that has no conflict too, so a clean merge can get other bytes than before. Build and test the result of every merge.

## Which files and tests a change may reach

`affected` (provisional) takes the changed files and prints two lists. `core` is reached only through files that were read whole. `widened` is what the unread or partly read files add. Together they are the superset, so run the tests in both. When every PATH is a Go file the go command builds or a file that `//go:embed` matches, and no kind flag is given, written Go imports and embed patterns answer instead: `go_packages` lists the package folders, a test file reaches only the tests of its folder, and a deleted file is listed in `not_in_tree`. An embedded file seeds the folder that embeds it, only its tests when a test file embeds it. The answer covers every build. `-go-config linux/amd64/cgo0` limits it to one build, names it in `go_config` and lists in `outside_build` the PATHs that reach nothing there. In Go, call `compose.AffectedGoBuild`.

```sh recipe=affected
fathom-lang affected web/lib.ts
```

`core` is `web/index.ts` and `web/lib.ts`. `stoppers` names each file or directory that may hide an arc to the change, with its codes. `widened` holds those files and what reaches them. Each file has its `role`, and a test file reads `test`. A generated or vendored test has that role instead. A widened file with `reached` true is joined to the change by a chain of read arcs, image-name arcs aside, so run its tests first. An unmarked file means no read arc, not that it cannot be reached. The Go answer of written imports marks no file, since its `core` has every chain it reads.

**Unknown here.** The answer covers the followed arcs. `unvouched_kinds` names the followed kinds that could miss an arc with no stopper: only `import` can be vouched. `unfollowed_kinds` names the kinds that were left out and by which a file outside both lists names a file in them, such as `config-ref` for `go.mod`: add them with `-deps-kinds`. `unread_feeders` names the arc sources that `-kinds` did not select, such as `links`. No arc of theirs was read. A test that reads a file at run time leaves no arc unless `-observed DIR` or `-declared FILE` says what the tests read. With either one, `test_inputs.arcs` names each read that hit and its source, a test folder with no record is a stopper, and reads by a started program or outside the tree are still not seen. A changed file that is not in the tree makes the superset every file, with exit 1. For a deleted file, run the verb on the tree before the change too.

`affected -keys -toolchain VALUE` takes no PATH and prints one input key for each folder with a `_test.go` file. Give it `-observed DIR` and `-declared FILE` too. Compare a key with the one of an earlier run: an equal whole key says that nothing it covers changed. `unknown` lists what no key byte stands for, such as `observed` with no record or `reader` for a build that names no release, and such a key is `partial` and never equals a whole one. The key is evidence, not a proof. The verb stores nothing and runs no test, so the skip is your decision. The output validates against `fathom-lang schema affected-keys`. In Go, call `compose.ComputeUnitKeys`.

```sh recipe=affected-keys
fathom-lang affected -keys -toolchain go1
```

## Did an edit stay inside what it declared

```sh recipe=receipt
fathom-lang receipt . .
```

`receipt` (provisional) compares two trees, or a `-base DIR -diff FILE` patch, with the addresses given by `-declare`. `PATH` declares a whole file, `PATH#KEY` a symbol and `PATH##NAME` a gap. `<file>` is the gap name of the lines that belong to no symbol. The answer is `inside`, `outside` or `unknown`. Each region whose bytes differ is listed with its byte counts and whether it was declared. Equal bytes that changed place are under `moved`. Exit 1 means `outside` or `unknown`. The recipe gives one tree twice, so nothing differs.

**Unknown here.** `unknown` names what was not read, such as `no-segment-reader` for a changed file of a language without regions. Declare that file whole to accept it. A file mode change is undeclared unless the file is declared whole. A new symbol adds its blank line to the `<file>` gap, so declare that gap too.

The output validates against `fathom-lang schema receipt`.

## Check what you cite

```sh recipe=cite
fathom-lang cite -defines 'app.py#app.main' -encloses 'app.py#app.main:9' -imports app.py=util.py -imports util.py=app.py
```

`cite` (provisional) answers each claim with `yes`, `no` or `unknown`. `defines` says that a file declares a symbol, `encloses` that a symbol's lines hold a line and `imports` that a file imports a target directly. An address is `PATH#KEY` or `PATH#KEY~DISAMBIGUATOR`. A target is a file or directory in the tree, or `ECOSYSTEM:NAME`. Each answer has its `ground`, the `coverage` record behind it and, for `yes`, the `evidence_line`. Exit 0 says that the claims were answered, not that they hold.

**Unknown here.** `no` needs vouched coverage. Only imports can have it, so a symbol that is not listed reads `unknown` with ground `not-vouched`. A Go import names a directory, so a claim about one file in it reads `directory-arc`. An external package reads `no` only when the file imports nothing. A file that was not read whole reads `misread` or `unread-file`, also when the symbol seems to be there. `no` does not say that the target exists.

The output validates against `fathom-lang schema cite`.

`cite -claims FILE` reads one document that joins claims with `all`, `any`, `not` and `forall` over a named set of files. A set is the files under a folder whose names end with `suffix`. Under `forall`, a claim that names no path is about each file, so `defines` and `encloses` write `#KEY`. There are no variables, and `forall` does not nest. A claim that a requirement, control or policy is met is refused. The answer is three-valued: `leaves` has each claim's answer and ground, and `decided_by` names a smallest set of leaves that gives the answer alone. It is empty when the answer is `unknown`. A set that was not read whole has one more unknown member, so `forall` can fail but never holds. A missing or empty folder is not read whole. `empty` is said only of a set read whole. The output validates against `fathom-lang schema claim-set`.

```sh recipe=claim-set
claims=$(mktemp)
trap 'rm -f "$claims"' EXIT
cat >"$claims" <<'EOF'
{"schema_version":1,
 "sets":{"python":{"under":".","suffix":".py"}},
 "claim":{"forall":{"set":"python","claim":{"kind":"imports","target":"util.py"}}}}
EOF
fathom-lang cite -claims "$claims"
```
## Which environment keys the manifests set and the code reads

```sh recipe=envjoin
fathom-lang envjoin
```

Each key has one outcome and every site. Writers are Kubernetes `env` and `envFrom`, Compose `environment`, Dockerfile `ENV` and the literal `env` names of Helm chart templates (slot `helm-template`). Readers are the sites of `callkeys -table env`. `candidates` pairs each writer with each reader of the name, and each pair says `program`. `same` means that the writer's container runs an image the tree builds and that image holds the reader's file. `other` means that the image is built here and does not hold it. `unknown` means that the tree does not say. A key with no `same` pair is `unknown` with `program-not-linked`.

The only definite outcome is `read-unmatched`. `matched` and `written-unmatched` are withdrawn: a reading found them right less often than their bar. Such a key is `unknown` with `status-withdrawn`. Its sites and pairs stay listed, and `program` is a hint that was wrong in that reading too.

`same` rests on the file list of the image and nothing else. The images are Compose builds, Skaffold artifacts and a Dockerfile at the root. The list holds what `COPY` and `ADD` take from the context, less test files and files only a test imports. A Dockerfile with one resolved `go build` target keeps only the Go packages that target imports. A container joins a build by image name, which is a candidate. A held file may never run. A file mounted or fetched at run time, or taken from a base image the tree builds, is not in the list. `read-unmatched` speaks of this tree and this strategy, never of the running program. The output validates against `fathom-lang schema envjoin`.

**Unknown here.** `gaps` names what was not read. A source gap in a file of the writer's program is a reason on a key that no code reads. When the image is not built here, a source gap anywhere does. The gaps are unread source, a language with no reader, a computed, whole, withheld or unresolved read, or an import of a settings library. So does a writer whose container image the tree does not build, and an image whose file list is not whole (`build-context-unread`). A manifest gap turns a `read-unmatched` key `unknown`. A set that was not read is left out when its containers run only images that are built here and hold no reader. The gaps are an unread manifest or a set that was not read, such as an `env_file`, a missing ConfigMap or an `envFrom` prefix. A chart template is read by line and not rendered. A templated name or image, a list built by a helper and an `envFrom` are `helm-template` gaps with their line.

## Which Python calls no longer fit a changed signature

```sh recipe=callfit
fathom-lang callfit . .
```

The two arguments are the old tree and the new tree. Name two checkouts. One tree twice has no change and lists nothing. A function counts as changed when a module function with the same path and name has another parameter list. `rows` lists each call of the new tree that cannot bind to it: `too-many-positional`, `unknown-keyword`, `missing-argument` or `multiple-values`. `fitted_old` says that the call bound to the old list. The output holds names, lines and reason codes, never argument text. It validates against `fathom-lang schema callfit`.

**Unknown here.** `unknown` lists calls that were not judged: `*args` or `**kwargs` at the call, a decorated, rebound or overloaded function, a receiver that is not an imported module, a name bound twice and an import that does not name one file. Methods and constructors are not judged and `not_judged` counts the changed ones. A changed function reached through another name, such as an assigned alias or a renamed re-export, reads `rebound` or `re-exported`. One passed on as a value, such as in a list or through `partial`, is not found. `complete` false and exit 1 mean that a file of one tree was not read.

**Terraform module calls.** `callfit` also reads each `module` block of the new tree with a `./` or `../` source, and the folder it names. `module_rows` lists `unknown-argument`, `missing-input` and `missing-output`, only where the old tree did not already have the same misfit in the same file. `module_unknown` lists what was not judged: a remote or computed source, a folder that is missing or not wholly read, override and `.tf.json` files, and a module passed on whole after it lost an output. `.git` and `.terraform` folders are not walked. Types and provider requirements are not checked.

## A tree too large for the default limits

A read that stops early keeps its reason under `skipped` and exits 1. The error names the flag that raises the limit. Verbs that read a whole tree take `-max-entries` (200000), `-max-files` (65536), `-max-bytes` (512MiB) and `-deadline` (10m).

```sh
fathom-lang links -root . -max-entries 200000 -max-files 50000 -max-bytes 1GiB -deadline 5m
```

## Would data the old CUE definition accepted still be accepted?

`delta -schema` (provisional) on two `.cue` files answers for each exported definition. The class is `breaking` when the definition is gone or when a counterexample exists, which CUE accepts under the old definition and rejects under the new one. `field` names the path that is rejected. A definition with the same syntax, references included, reads `safe`, as does an added one. A changed definition reads `safe` when its structure proves that every old value is still accepted. The proof reads structs and their field markers, closedness, lists, basic types, bounds, enums and references to definitions of the same file. A changed default does not make it unsafe and is listed as its own change of kind `default-changed`.

```sh recipe=delta-cue
old=$(mktemp) && printf '#X: {a: int}\n' > "$old"
printf '#X: {a: int, b: int}\n' | fathom-lang delta -schema -path schema.cue "$old" -
```

Everything else reads `unknown` with a `reason`: `no_counterexample`, `incomplete_value`, `read_limit`, `unproven-construct` (the definition uses something the proof does not read, such as a call, a comprehension, a pattern constraint or a cycle) or `outside_definition` (a top-level declaration outside the exported definitions differs, or an embedding or comprehension may declare a definition that one side does not write as a field). A file with a `syntax_error` or an import that cannot be loaded (`load_failed`) makes `state` unknown and exits 1. For two files, only builtin imports are loaded. The counterexample holds values and is never printed. The output validates against `fathom-lang schema delta-cue`.

## Did a change to a CUE package of several files break a definition?

Give `delta -schema` (provisional) two folders below `-root`. The files of one package in each folder are read as one instance, with the files of the folders above it up to the module root. Imports inside the module are read from the tree, and nothing is read from the network. Each definition names its `old_file` and `new_file`. One folder beside one file is a usage error.

```sh recipe=delta-cue-folders
root=$(mktemp -d) && mkdir "$root/old" "$root/new"
printf 'package s\n#X: {a: int}\n' > "$root/old/a.cue"
printf 'package s\n#X: {a: int}\n' > "$root/new/a.cue"
printf 'package s\n#X: {b: int}\n' > "$root/new/b.cue"
fathom-lang delta -schema -root "$root" old new
```

A file that could not be read is listed in `unread` with its side and reason: `syntax_error`, `read_limit`, `load_failed` (an import outside the tree, or an entry that is not a regular file), `build_tag` or `package_choice` (two packages in the folder). A definition that could be touched by it reads `unknown`. A file that does not parse can declare any name, so then every definition of its package does.

## Which cryptography the code calls

```sh recipe=callkeys-crypto
fathom-lang callkeys -table crypto
```

Each site is a call, or a function taken as a value, from the Go `crypto` packages or from Python `hashlib`, `hmac` or `ssl`. `packages` lists what is covered. `algorithm` is a name from a closed list, and `key_size` is the written bit size of `rsa.GenerateKey` or `rsa.GenerateMultiPrimeKey`. An `ssl` call reads `tls`. A Python `hmac` site names the digest it is given, and its `row` says it is HMAC. No key, nonce, salt or iteration count is printed. The output validates against `fathom-lang schema callkeys`.

**Unknown here.** An algorithm that is absent is not proven unused. A `computed` site builds its algorithm or key size, a `withheld` site has a literal outside the list, and an `unresolved` site writes a name the file does not bind or gives no such argument. Not looked for: methods on a value such as `PrivateKey.Sign` or `crypto.SHA256.New`, packages outside `packages` such as `golang.org/x/crypto`, `crypto/tls`, `crypto/x509`, `crypto/hpke` or Python `cryptography`, a module reached through `getattr`, and other languages. `skipped` names the files that were not read.

## Which exports of JavaScript and TypeScript modules no file imports

```sh recipe=unused-exports
fathom-lang unused-exports
```

Each candidate is a name a JavaScript or TypeScript ES module exports and no file of the tree imports. It is never a verdict. A package whose manifest names a file that is not in the tree gives every export the reason `package-entry`. `reasons` says why it could still be used: `package-entry`, `dynamic-import`, `test-only`, `unread-importer`, `last-export` or `none-found`. `unread-importer` means a file that was not read may import it: HTML, a component file, a declaration file that imports, a file with a syntax error, or an unresolved `#` or `/` specifier. Such a file marks the exports it may import by a name, package name or alias its bytes hold. It marks every export when it computes an import or its bytes cannot be read. `last-export` means the file may turn into a global script without it. `used_in_file` says the file uses the name outside its declaration. False means the declaration itself is dead. The output validates against `fathom-lang schema unused-exports`.

**Unknown here.** A CommonJS module is named in `unknown` and lists nothing. A declaration file lists nothing. A file that an `export * from` passes on, with no import and no used export, is named in `unknown` with the reason `star-target`, because removing its exports breaks the star. A tree with no module reads `unknown` with the reason `no-javascript-module` and exit 0. When a script file was not read or parsed, `status` is `unknown` and there are no candidates. The same holds when a tree limit stops the read of any file. Generated and vendored files are never candidates. Folders the tree read skips by rule are not read.

## Which workflows a change to a file runs

`pathfilters -changed` (provisional, repeatable) needs no map file. It reads every workflow under `.github/workflows`.

```sh recipe=pathfilters-changed
fathom-lang pathfilters -changed web/lib.ts
```

The workflow's push filter names `web/index.ts` only, so the `push` event reads `skipped`: a change to the library alone does not run it. The output validates against `fathom-lang schema pathfilters-changed`.

**Unknown here.** `skipped` rests on path filters only. `not_evaluated` names the branch, tag, type and job conditions. A workflow that was not read reads `unknown` with its `reason`, and the run exits 1.
## Find what a Terraform rename broke

```
fathom-lang links -broken -family terraform -root .
```

It lists each reference to a variable, local, module, data source, resource or child output that no block declares. `-base OLD` keeps only what the change broke. `undecided` counts what could not be judged, such as outputs of remote modules. It does not check attributes, types or provider names.

## Which answer is short enough to read

`-brief` (provisional) on `closure`, `affected` and `review` gives the same answer without the bulk, as its own document marked `brief`. Each input list is an `input_count` beside the tree digest. Stoppers are one row per code with its count of files and first position. `affected` lists the reached widened files and counts the others in `widened_unreached`. `review` leaves out the row of a file changed on both sides and read complete, and each symbol entry keeps its path, kind, name, owner, heading path, lines and `signature_changed`. Exit codes do not change.

```sh recipe=closure-brief
fathom-lang closure -brief -reverse web/lib.ts
```

```sh recipe=affected-brief
fathom-lang affected -brief web/lib.ts
```

```sh recipe=review-brief
old=$(mktemp -d) && new=$(mktemp -d) && git archive HEAD | tar -x -C "$old" && tar --exclude=.git -cf - . | tar -x -C "$new" && printf 'package pkg\n\nfunc C() {}\n' > "$new/pkg/c.go" && rm "$new/svc/svc.go" && fathom-lang review -brief -old-label HEAD -new-label tree "$old" "$new"; code=$?; rm -rf "$old" "$new"; exit $code
```

**Unknown here.** A count says how much was cut, not what. Run the verb without `-brief` to see every file, stop and record.

## Which search answer is short enough to read

`-brief` (provisional) on `occurrences`, `find`, `pack` and `links` keeps every match, span and link row as the full output writes it. Skipped files become `skipped_counts`: one entry per reason with its count, the first five paths and the count of directories left unread whole. `find` counts unfit files the same way in `unfit_counts`. `pack` lists only the first 20 omitted referrers, adds an `omitted_counts` row per step, and writes `unread_counts`, `stop_counts` and `unheld_counts` rows in place of the gap rows. Exit codes and the error line do not change. `links -brief` has its own schema, `links-brief`, and no SARIF form.

```sh recipe=links-brief
fathom-lang links -brief -root .
```

```sh
fathom-lang occurrences -brief NAME
fathom-lang find -brief PATTERN
fathom-lang pack -brief -budget 8192 -at PATH:LINE
```

**Unknown here.** A skipped file may hold a match. A count does not say it holds none.

## Maintained

This doc covers: `pkg/lang/view`, `pkg/lang/pathrules`, `cmd/fathom-lang` (every verb in its usage text, as the recipes use them; `TestCookbookCoversEveryVerb` fails when a verb has no recipe, and `TestAgentCookbook` fails when a recipe never ran its verb), and `examples/lang/agenttools/tools.json`, with the HLP-4 plan row that `fathom verify` gates on its reading and the LX-7 reading (`docs/bench/readings/library-excellence/lx-7-cookbook.md`). Update it when these change.
