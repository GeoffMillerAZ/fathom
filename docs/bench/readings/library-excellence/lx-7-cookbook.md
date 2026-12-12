LX-7 verdict: PASS

# LX-7 cookbook recipes for every verb

## RS-5 item 4 reread on public main `26521f2cda23fc5a679f84b5d7c2329438829c47`

The prior 26-verb reading below is retained as history. This reread uses the current usage text and dispatch switch, which publish 30 verbs. The recipe map has no pending verbs. Each published verb has the listed executed recipe and the guard test verifies the usage-to-dispatch-to-recipe mapping.

| Verb | Recipe | Executed test |
|---|---|---|
| `extract` | `rows` | `TestAgentCookbook/recipe/rows` |
| `at` | `at-line` | `TestAgentCookbook/recipe/at-line` |
| `outline` | `outline` | `TestAgentCookbook/recipe/outline` |
| `links` | `links` | `TestAgentCookbook/recipe/links` |
| `inventory` | `inventory` | `TestAgentCookbook/recipe/inventory` |
| `find` | `find` | `TestAgentCookbook/recipe/find` |
| `occurrences` | `occurrences` | `TestAgentCookbook/recipe/occurrences` |
| `treedelta` | `treedelta` | `TestAgentCookbook/recipe/treedelta` |
| `schema` | `schema` | `TestAgentCookbook/recipe/schema` |
| `rows` | `rows-sql-kit` | `TestAgentCookbook/recipe/rows-sql-kit` |
| `dialects` | `dialects` | `TestAgentCookbook/recipe/dialects` |
| `capabilities` | `capabilities` | `TestAgentCookbook/recipe/capabilities` |
| `resources` | `resources` | `TestAgentCookbook/recipe/resources` |
| `deps` | `deps` | `TestAgentCookbook/recipe/deps` |
| `pathfilters` | `pathfilters` | `TestAgentCookbook/recipe/pathfilters` |
| `boundaries` | `boundaries` | `TestAgentCookbook/recipe/boundaries` |
| `contract` | `catalog-contract` | `TestAgentCookbook/recipe/catalog-contract` |
| `rollup` | `rollup-dependents` | `TestAgentCookbook/recipe/rollup-dependents` |
| `catalog` | `catalog-contract` | `TestAgentCookbook/recipe/catalog-contract` |
| `window` | `window` | `TestAgentCookbook/recipe/window` |
| `delta` | `delta` | `TestAgentCookbook/recipe/delta` |
| `facts` | `facts` | `TestAgentCookbook/recipe/facts` |
| `sbom` | `sbom` | `TestAgentCookbook/recipe/sbom` |
| `closure` | `closure` | `TestAgentCookbook/recipe/closure` |
| `cycles` | `cycles` | `TestAgentCookbook/recipe/cycles` |
| `paths` | `paths` | `TestAgentCookbook/recipe/paths` |
| `review` | `review` | `TestAgentCookbook/recipe/review` |
| `needs` | `needs` | `TestAgentCookbook/recipe/needs` |
| `annotate` | `annotate-hits` | `TestAgentCookbook/recipe/annotate-hits` |
| `check` | `check-file` | `TestAgentCookbook/recipe/check-file` |

`TestCookbookCoversEveryVerb` passes with an empty pending map, and `TestAgentCookbook` passes while executing the listed recipes. The cookbook already has the readability report and the row export: recipe 15 joins `capabilities`, `extract -rows`, and `dialects`; its readability table covers the full tracked fixture population. `TestAgentCookbook/recipe/readability-rows` and `TestAgentCookbook/recipe/sql-readability` check that report and export.

Coverage is 30 of 30 published verbs with executed recipes, so this reread meets the reading's 100% coverage bar. LX-3 and LX-6 remain open plan needs; they are eligibility only and do not alter this reading's verdict.

The focused command `go test ./cmd/fathom-lang -run '^(TestAgentCookbook|TestCookbookCoversEveryVerb)$' -count=1` passed on this pin.

## Earlier 26-verb reading

The plan box stays open: `check` (LX-3) and `annotate` (LX-4b) are not published on this tree, so they cannot have an executed recipe, and the plan row needs them. The second bundle covers every other verb that landed on main since the first: `window` (LX-6 phase 1), `delta` (LX-5a, row [x]), `facts` (LX-46), `sbom` (LX-47, a verb of its own in the usage text and dispatch switch, not an inventory form), `closure`, `cycles` and `paths` (LX-40), and `review` (LX-43a, provisional, its own verdict MISS).

## Verb to recipe to test

Recipes are in [the cookbook](../../../use-cases/library-agent-cookbook.md). Every one is run by `TestAgentCookbook` in `cmd/fathom-lang/cookbook_test.go` (the exact text of the fenced block, in a git tree, with the output validated against the binary's own schema where one exists). `TestCookbookCoversEveryVerb` in `cmd/fathom-lang/cookbook_verbs_test.go` maps each verb of the usage text to its recipe.

| Verb | Recipe | Test (subtest of `TestAgentCookbook`) | Status |
|---|---|---|---|
| outline | 1 `outline`, `outline-json` | `recipe/outline`, `recipe/outline-json` | before this bundle |
| at | 2 `at-line`, `at-range`; 3 `diff-symbols` | `recipe/at-line`, `recipe/at-range`, `recipe/diff-symbols` | before |
| deps | 4 `deps`; 8 `deps-rows` | `recipe/deps`, `recipe/deps-rows`, `recipe/sql-deps` | before |
| boundaries | 5 `boundaries` | `recipe/boundaries` | before |
| extract (-rows, -json) | 6 `rows`, `extract-json` and SQL | `recipe/rows`, `recipe/extract-json`, `recipe/sql` | before |
| find | 7 `find` | `recipe/find` | before |
| links | 9 `links` | `recipe/links` | added |
| inventory | 10 `inventory` | `recipe/inventory` | added |
| treedelta | 11 `treedelta` | `recipe/treedelta` | added |
| resources | 12 `resources` | `recipe/resources` | added |
| pathfilters | 13 `pathfilters` | `recipe/pathfilters` | added |
| contract, catalog | 14 `catalog-contract` | `recipe/catalog-contract` | added |
| capabilities, dialects | 15 `capabilities`, `dialects`, `readability-rows`, `sql-readability*` | `recipe/capabilities`, `recipe/dialects`, `recipe/readability-rows`, `recipe/sql-readability` | added |
| rollup | 17 `rollup-dependents`, `rollup-untrusted` | `recipe/rollup-dependents`, `recipe/rollup-untrusted` | added (LX-41) |
| rows (SQL kit) | 6 `rows-sql-kit` | `recipe/rows-sql-kit`, `recipe/rows-sql-kit-run` | added |
| schema | 16 `schema` | `recipe/schema` | added |
| check | none | none | pending LX-3 |
| annotate | none | none | pending LX-4b |
| window | 18 `window` | `recipe/window` | added (LX-6) |
| delta | 19 `delta` | `recipe/delta` | added (LX-5a) |
| facts | 20 `facts` | `recipe/facts` | added (LX-46) |
| sbom | 21 `sbom` | `recipe/sbom` | added (LX-47) |
| closure | 22 `closure`, `closure-floor`, `closure-reverse` | `recipe/closure`, `recipe/closure-floor`, `recipe/closure-reverse` | added (LX-40) |
| cycles | 23 `cycles`, `cycles-subtree`, `cycles-found` | `recipe/cycles`, `recipe/cycles-subtree`, `recipe/cycles-found` | added (LX-40) |
| paths | 24 `paths`, `paths-none` | `recipe/paths`, `recipe/paths-none` | added (LX-40) |
| review | 25 `review` | `recipe/review` | added (LX-43a, provisional) |

## Coverage bar

Bar: the cookbook test covers every landed verb with a recipe that ran it. Published verbs (in the usage text or the dispatch switch) on this base (commit 67e7858f8, the F77 repair over LX-54b r2 over 6bf7ea974: the F75 kind certification for graph walks, HLP-15 `deps -rows`, LX-43a `review`, HK-8, the fold and LX-67, over main a5b013054): 26 (extract, at, window, outline, links, inventory, facts, sbom, delta, find, treedelta, review, closure, cycles, paths, schema, rows, dialects, capabilities, resources, deps, rollup, pathfilters, boundaries, contract, catalog). 26 of 26 have a recipe that invoked them, 100%. Pending verbs (2) are absent from both the usage text and the dispatch switch, and their rows are open: check (LX-3), annotate (LX-4b). `delta` (LX-5a, row now [x]) and `window` (LX-6) left `cookbookPendingVerbs` because they are published. `facts` and `sbom` are published verbs of their own and are mapped like the others. `review` is published on this base (usage text and dispatch switch) and is mapped to recipe 25. The row stays open for check and annotate. The cookbook holds 25 numbered recipes and 37 `sh` recipe blocks plus 10 `sql` blocks that `TestAgentCookbook` runs.

Before this bundle the guard was red on this base: `TestCookbookCoversEveryVerb` failed for the verbs with no recipe, and for `review` once the rest were mapped (the last red message: `verb "review" is published and has no cookbook recipe`). Green after the eight recipes below.

How the guard counts (`verbGuardProblems`, `cookbook_verbs_test.go`):

1. A verb in the usage text or the dispatch switch is published. A published verb may not be pending, must map to a recipe the cookbook has, and that recipe must have run it.
2. Coverage is executed invocations. `TestAgentCookbook` puts a wrapper named `fathom-lang` first on `PATH`. It appends `RECIPE VERB` to a log and execs the built binary. A comment, an `echo` or a quoted string never reaches the wrapper, so it covers nothing. The subtest `verbs-executed` feeds the log to the guard.
3. A pending entry is allowed only for a verb absent from the usage text and the dispatch switch, and only while its plan row is open.

Controls (`TestCookbookGuardControls`, each drives the guard with synthetic input). Red on the previous guard, green on this one: a published verb still pending (usage and dispatch forms), a verb mapped to a recipe whose only mention is a comment, an `echo`, or a quoted string, a recipe that never ran its verb, the verb run only by another recipe. Also checked: a clean input passes, a dispatched verb missing from the usage text, a published verb with no recipe and no row.

`TestCookbookIntroCountsItsJobs` ties the intro's count (twenty-five jobs) to the numbered recipes.

## Recipes 18 to 25

Every checker compares the verb's answer with an oracle that does not use the verb. The exact values are on the cookbook fixture tree (`ver/ver.go` is the one file added to it, committed in the base). Recipe 25 reads provisional `review` honestly: the test asserts only what the verb's contract makes exact and reads the rest as partial.

| Recipe | Question the agent asks | What the test asserts |
|---|---|---|
| 18 `window` | which lines to read around a doc line and a body line | go/parser gives the doc comment start and the closing brace: both queries snap to symbol `Version` over lines 3 to 7 (under -size 20), `lines` equals the file's newline count, the doc line is status none with an empty breadcrumb, the body line is found with `Version` in the breadcrumb, no source text is printed; output validates against `schema window` |
| 19 `delta` | which Go symbols changed between HEAD and the working tree | go/scanner token streams per func, old from `git show`, new from disk: the differing funcs (A, B) equal the `changed` entries, none added or removed, `partial` false, one `outside-exact-scope` reference residual; a snapshot against itself has no entry |
| 20 `facts` | one document to write a policy check from, and what is missing | `unavailable_sections` is exactly `checks` unmeasured; the Dockerfile `image.pin_class` by line equals a classification of its FROM lines read from disk (line 1 tag, line 3 untagged); `actions/checkout@v4` is pin `unknown` and unresolved `tag-or-branch` on line 10; five inventory references with their classes; three unresolved links; the Terraform bucket classes with its value withheld; validates against `schema facts` |
| 21 `sbom` | which components does the tree declare | CycloneDX 1.6; five components with exact types and versions, a version reason for each without one; every occurrence is a line whose text names the component, read from disk; one `incomplete` aggregate and `notes.xyz` named as an unclassified stop |
| 22 `closure`, `closure-floor`, `closure-reverse` | what does this file load, is the answer complete, what depends on it | a regular-expression import reader over the fixture computes the sets: `web/index.ts` forward is {index.ts, lib.ts}, complete true, no stopper; `app.py` forward is {app.py, util.py}, complete false, stopper `outside-tree` at line 1; reverse of `web/lib.ts` is {index.ts (depth 1), lib.ts}, complete false with a `directory-dependency` stopper (never "no other dependents"); validates against `schema closure` |
| 23 `cycles`, `cycles-subtree`, `cycles-found` | is there an import cycle, and can "none" be believed | the oracle finds no cycle in the fixture: whole tree names none and is incomplete with stoppers; `-root web` names none, complete true, no stopper, 2 files read; a scratch directory with a.py and b.py importing each other gives one component {a.py, b.py} with arcs on line 1, complete true; validates against `schema cycles` |
| 24 `paths`, `paths-none` | how does one file reach another | the oracle reach: `app.py` to `util.py` found, one arc on line 2, complete false (hidden `import os`); `web/index.ts` to `util.py` not found and complete true (a sound no); validates against `schema paths` |
| 25 `review` | what does a change between two trees touch | old is `git archive HEAD`, new is the working tree without `.git` plus `pkg/c.go` added and `svc/svc.go` removed. The oracle builds both trees from `git ls-tree`, `git show` and the files on disk and compares bytes (SHA-256) and the executable bit: `files.added` is `pkg/c.go`, `removed` is `svc/svc.go`, `changed` is `app.py`, `pkg/a.go`, `util.py`, no move, group or residual. `header` carries both labels and the oracle's file count of each side, complete, with no refusal, trust, limit, skip, failure or cancel. `changed_files` has one row per changed path, status and the sides that exist, with the dialect from the extension and `complete`. `symbols` equals go/parser token streams per func with their first and last line: A and B changed, C added, Run removed, no other entry; the non-Go changed files are in `unknown_files` as `dialect-unmeasured`; `inputs` and `resources` are empty. A tree against itself reports no change (control). Output validates against `schema review` as printed (see Product bugs found) |

Graph answers read `complete` and the stoppers honestly in the cookbook text: a reverse closure or a not-found path with `complete` false is a floor and never "no dependents". Exit codes: all thirteen recipe blocks of recipes 18 to 25 (eight verbs) exit 0 (the graph verbs exit 0 on this tree because the only skip is `.git` (`vcs-metadata`), which a tree read tolerates, and both endpoints were read; `notes.xyz` is read and shows as an `unmeasured-reader` stopper, not a skip; `review` exits 0 because neither root holds `.git`, so its delta is complete).

What is not proved here about `review`: its LX-43a verdict is MISS (bar B7 not reached: 7 of 30 Go `yes` values for `symbol_set`, none for `dependency_edges`), so the test grades no `properties` value. It requires only that a `yes` is never false (`symbol_set` cannot read `yes` when the oracle adds C and removes Run, `dependency_edges` never reads `yes` for a non-empty change) and that `new_syntax_error` stays `unknown`. Limits fields the cookbook text tells the reader to check before trusting a list: `header.refused`, `limits_hit`, `canceled`, `skipped`, `failures`, `files.residuals`, `symbols.residual`, `symbols.unknown_files`, `inputs_unknown` and `resources_unknown`. Symbols are exact for Go only. Moves, inputs, resources, a non-Go dialect and a real input or resource change are not exercised by this fixture.

What is not proved here: `sbom` is not validated against the CycloneDX schema in this test (LX-47 proves that with the pinned schema and OSV scanner), `facts` is not graded with Conftest or OPA (LX-46), and the graph verbs are graded against native closures by LX-40, not here. The cookbook asserts what the fixture can show.

## Rollup recipe (17)

`fathom-lang rollup -trust-unmeasured go -dependents go-package:example.com/fixture/pkg` on the cookbook tree (`cmd/app/main.go` and `svc/svc.go` import `pkg`, and `cmd/tool/main.go` imports `svc`, so one dependent is two hops away; the only Go fixtures added, and they change none of recipes 1 to 16). `rollup` has no JSON schema, so the test checks fields: the dependents of `pkg` equal the transitive closure the test computes by parsing the fixture's own `.go` files (independent of the rollup), `complete` is true, the Go package set equals the fixture's, and no Go unit is incomplete. The untrusted run (no flag) returns the same units with `complete` false, `incomplete_units` equal to the count of Go units the test derives (every package, test unit and module) and each of them incomplete. The recipe's "Unknown here" says an incomplete answer is a floor and never a "no", and names the causes: `unresolved-edge`, build constraints, target suffixes, cgo, second package clauses, `member-incomplete`, `duplicate-import-path` (two directories, one import path), `no-module-path`, and a module with no package unit. The rollup's own tests (`rollup_test.go`) cover each cause; the cookbook asserts the two answers a fixture can show.

## Readability report (recipe 15)

Population: the files Git tracks (`git ls-files`), not every file in the tree. The recipe and this reading say so. An untracked or ignored file is not counted and not listed as unread. The subtest `recipe/readability-tracked-population` adds an untracked `scratch/untracked.py` to a fresh copy of the fixture, shows the reader does read it when named, and asserts the recipe's file rows equal exactly the tracked file list and omit it. The unclassified and incomplete disclosure below is unchanged.

The matrix (`capabilities`, states `proven`, `partial`, `unmeasured`, `ceiling`, `not-applicable`) joined with the row export (`extract -rows`, one `file` row per file) and `dialects` (level and grade). The matrix has no `debt` state: a gap is `unmeasured` or `ceiling`, and the debt is the list of unmeasured cells in [lx-2-debt.json](lx-2-debt.json) (81 pairs, each naming the row that closes it). The last column below joins that list for the read, span and deps cells shown. On the cookbook tree (`go test -v -run 'TestAgentCookbook$'`), per dialect, files read whole of files read:

| Dialect | Whole of files | Level, grade | read | span | deps | Debt closes with |
|---|---|---|---|---|---|---|
| dockerfile | 1 of 1 | L2 excellent | proven | proven | partial | none unmeasured |
| generic-json | 2 of 2 | unmeasured | proven | unmeasured | unmeasured | span, deps: not in the debt list |
| github-actions | 1 of 1 | L3 good | proven | unmeasured | not-applicable | span: LX-28 |
| go | 5 of 5 | L4 good | proven | proven | unmeasured | deps: LX-13 |
| go-mod | 1 of 1 | L3 excellent | proven | unmeasured | unmeasured | span, deps: not in the debt list |
| kubernetes | 1 of 1 | L3 good | proven | unmeasured | not-applicable | span: LX-28 |
| kustomize | 1 of 1 | L3 excellent | proven | unmeasured | not-applicable | span: LX-28 |
| python | 2 of 2 | L4 excellent | proven | proven | partial | none unmeasured |
| terraform | 1 of 1 | L3 excellent | proven | proven | unmeasured | deps: LX-31 |
| typescript | 2 of 2 | L4 excellent | proven | partial | partial | none unmeasured |

One file was unread: `notes.xyz`, which no dialect reads (`skipped: unclassified`), so the unread query returns `{"unclassified": 1}` and the test asserts it. No file reads incomplete here (every `incomplete` is 0), so that column is only checked at zero. The test checks every cell against an independent decode of the same JSON in Go. What it does not prove: `proven` is scoped (read the capability's `scope` and `coverage`), and a file that reads whole is not a file whose answer is right. Reading it: Go reads whole and its span is proven, and its deps are `unmeasured`, so recipe 8 answers `undecided` for Go files.

## Product bugs found

1. `review` printed `"limits_hit": null` on a complete read where its schema requires an array. The executed recipe found it (`slices.Sorted` returns nil for an empty set in `pkg/lang/view/review.go`). It was repaired under F77 by the producer commit, and the recipe validates the raw output (F77-R6): no value is rewritten before validation.

## Chain defects

None on this base.

## Deviations

1. Cookbook fixture tree extended (committed base): `cmd/app/main.go`, `svc/svc.go` and `cmd/tool/main.go` (recipe 17), Dockerfile (a tagged and an untagged image), a workflow (a tag and a `refs/heads/` action), `coverage.json`, `deploy/` (two files), `infra/main.tf`, `notes.xyz` (read by no dialect). Recipes 1 to 8 and the tool definitions are unchanged and still pass.
2. `treedelta` over a git tree reports `.git` as skipped (`vcs-metadata`), which makes `complete` false and exits 1. The recipe compares a `git archive HEAD` copy with a copy of the working tree without `.git`. `links` and `inventory` also list `.git` in `skipped` in a git tree. These are disclosed in the recipes, not changed.
3. The recipe tool check now includes `tar`.
4. The fixture gained `ver/ver.go` (a documented func, recipe 18). It is a package of its own that imports nothing and that nothing imports, so recipe 17's dependents are unchanged and no Go file-level cycle appears in recipe 23 (a second file in `pkg` would add a same-package edge pair). The readability table's go row is now 5 of 5 files (it read 2 of 2 before the recipe 17 and 18 fixtures), taken from `go test -v -run 'TestAgentCookbook$'`; every other row is unchanged.
5. `rollup` has no entry in the usage text's provisional list or in `lang-library.md`; the cookbook lists it as provisional because LX-41's plan row is open and only bundle 1 exists. The reference doc is not changed here.

## What the later bundle must add

1. Recipes for `check` when LX-3 lands and `annotate` with LX-4b, each moved from `cookbookPendingVerbs` to `cookbookVerbRecipes` in `cookbook_verbs_test.go` in the same change (the guard fails a pending verb that is in the usage text or the dispatch switch). A doc-span row recipe for `outline`/`at` if LX-6 phase 2 adds them.
2. Tool definitions in `examples/lang/agenttools/tools.json` for the new recipes, if the new verbs are to be agent tools. None were added here.
3. Flip `LX-7 verdict: PASS` and the plan box only when check and annotate are published with recipes.
