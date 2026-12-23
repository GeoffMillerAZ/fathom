# Library tuning backlog

Status: open list, started 2026-12-23. Not a gated plan: no row here is a claim.

Reviewers of the library platform rows file two lists. What makes an answer wrong is fixed before a row lands. The rest is kept here by row and worked in one pass per wave (ADR-121 LV-D17). An entry leaves this file when it is fixed or judged not worth doing, with the commit that did it.

## Deferred readings

- LP2-66b, LP2-69d and LP2-69f: corpus readings that no build row waits for.
- The Python grammar needs a re-pin for Python 3.15 syntax, with the accuracy reading run again.

## Notes by area

The 356 notes the reviewers left up to 2026-12-23, by the row that was under review. They are copied as written. None has been checked again since, so read the code before acting on one.

Three more from the gate: `TestMutantsChangeOneNativeNode` and `TestSeededSecretsAcrossVerbs` are slow enough to lengthen every publish, and the Python extractor drops the second name of `A = B = x`.

### calibration/oracles

- LP2-45b: calibration/oracles/lang-library/lp2-45b/grade_test.go, the grade checks only the reading's first line, so its tables, unknown counts and label counts can drift from the record unnoticed
- LP2-45b: calibration/oracles/lang-library/lp2-45b/record.go, record.json.gz has no frozen digest and names no binary, and it mixes rows from two builds; record the build per subject or re-read all five with the final build
- LP2-46a: calibration/oracles/deps-docker/main.go:309, a source that fails NormalizePath returns without d.record, so it is missing from the native sources and the 0.80 share; record it with its gap
- LP2-46b: calibration/oracles/lang-library/lp2-46b/main.go:154, the oracle copies the tool's `extends` and override exclusions, so the native pairs cannot test them (the reading says so); add unit cases for an override file without `build`
- LP2-48a: calibration/oracles/lang-library/lp2-48a/main.go:223, rows carry no line, so entry lines (including aliased and merged entries) are proven only by the one fixture; compare lines against a node-position source or say in the reading that they are unproven.
- LP2-48b: calibration/oracles/lang-library/lp2-48b/main.go:294, incomplete, errored or skipped files leave the native count, so a reader that stops reading more files can still pass. Fail on NotReadNative above the measured value.
- LP2-48c: calibration/oracles/lang-library/lp2-48c/entries.mjs, the oracle numbers only top-level steps, so steps inside a `parallel` group are not checked against the native parser
- LP2-49b: calibration/oracles/lang-library/lp2-49b/main.go:npmAnswer, when the owner node lacks the dependency (possibly a deduped `npm ls` node with no children) it takes the root's version, not Node's nearest resolution. Walk the installed ancestors and add a case with two versions.
- LP2-49b: calibration/oracles/lang-library/lp2-49b/main_test.go, goAnswer, npmAnswer and cargoAnswer have no fixture tests, so the import-site rule (two packages pinning two versions) is unproven offline.
- LP2-54a: calibration/oracles/lang-library/lp2-54a/oracle.go judges only the host build, leaving 113 engine sites without a native verdict (87 of them in cli). Load more GOOS values and build tags and merge the native sites.
- LP2-55a: calibration/oracles/lang-library/lp2-55a/main.go (compare), one folded scalar drops line checks for the whole file; drop them only for the sites whose native line is lost
- LP2-56a: calibration/oracles/lang-library/lp2-56a/grade.js:77, a link's own name, version and marks are not compared with npm; only its target's presence is checked
- LP2-56b: calibration/oracles/lang-library/lp2-56b/grade.py: `grade` does not check that record.json covers exactly the pins.json subjects and commits, so a dropped or stale subject goes unnoticed while the totals still pass.
- LP2-56b: calibration/oracles/lang-library/lp2-56b/grade.py: the `git` total counts git package entries (24, all from lapce), not distinct git sources. Count the distinct source URLs in the pinned locks and hold that to at least 5, or state in the reading which meaning the bar uses.
- LP2-56c: calibration/oracles/lang-library/lp2-56c/grade.py, source rows are checked by name only and integrity rows only for some unsigned entry of the name on the new side, so compare both per entry
- LP2-58c: calibration/oracles/lang-library/lp2-58c/record.py:1, the recording took about 76 minutes against the 20 minute measurement limit (the reading says so): tighten the sample rule before anyone records again
- LP2-59a: calibration/oracles/lang-library/lp2-59a: the row's reading `lp2-59a-config-keys.md` is not in the tree, so the pinned projects, counts and definite share are not recorded.
- LP2-60a: calibration/oracles/lang-library/lp2-60a/main.go:145, the grader writes the record and exits 0 whether or not the bar is met. Make it fail below 42 complete, below 30 with five dependents, or on any missed or unexplained dependent.
- LP2-62b: calibration/oracles/lang-library/lp2-62b/measure.py, Go is compared by folder only and names with expressions compare as blank, so Go component names are not checked against any native listing.
- LP2-62b: calibration/oracles/lang-library/lp2-62b/measure.py, when npm query lists nothing every npm package is counted apart and the kind still reads as equal; report that repository's npm as not compared.
- LP2-67b: calibration/oracles/lang-library/lp2-67b/main.go: the full caller skips ephemeral outputs, so it does not read every output as the row says. State this under Not proven in lp2-67b-interface-change.md.
- LP2-74a: calibration/oracles/lang-library/lp2-74a/oracle.py:183-240: `grade` checks no Make target kind over the pinned corpus, so compare it with the database there and say so in the reading.

### cmd/fathom-lang

- LBU-6: cmd/fathom-lang/facts_test.go, the CLI test does not cover package.json, Chart.yaml, a workflow directory or a byte-limited declaring file
- LP2-11: cmd/fathom-lang/deps.go:39, help says a complete file row makes no edge row mean no dependency, but a pack file can be complete:true with partial coverage for syntax-error; tell readers to check the coverage rows too
- LP2-11: cmd/fathom-lang/testdata/golden/deps-rows.jsonl:1, the coverage rows shown here are all vouched with empty grounds; add a rows golden with partial and unvouched records and their grounds
- LP2-12: cmd/fathom-lang/resources_coverage.go (resourceErrorGround), the facts errors such as `resource tree read reached its deadline` and `resource input exceeds its read scope or could not be read` fall to unrecognized instead of read-deadline or a limit ground
- LP2-12: cmd/fathom-lang/resources_coverage_test.go, nothing tests the deadline, busy or limit error grounds, the merging of two records for one path, or a module whose evidence names no file
- LP2-16: cmd/fathom-lang/roles.go:49, a loadGraph error now fails the whole roles command; consider still printing role rows with entries and fan-in marked unknown
- LP2-16: cmd/fathom-lang/roles_test.go:18, no cmdRoles test shows entry_points or entry_unknown, including a workflow job through the real graph read (it worked in a manual run)
- LP2-20: cmd/fathom-lang/graph_nodeid_test.go:7, only `f:` targets are tested, so a broken `s:ADDRESS` branch in Seed would pass; add `s:` cases, including an escaped one
- LP2-23: cmd/fathom-lang/boundaries.go:109, newProvenance runs on the possibly canceled ctx, so an interrupted run may lose the partial SARIF that the JSON path still prints (not run)
- LP2-23: cmd/fathom-lang/provenance.go:108, the boundaries provenance carries no digest of the rules file, so two rule sets outside the root give the same header
- LP2-23: cmd/fathom-lang/sarif.go:447, results with no location (empty scope, limit hit, unknown property) will likely make GitHub code scanning reject the whole upload, so anchor them to a repository-relative file and upload a sample
- LP2-23: cmd/fathom-lang/sarif.go:522, fileclass Unknown and ConflictUnknown on a changed side are stated in the JSON but get no kind "open" result, despite the comment saying each unknown does
- LP2-24: cmd/fathom-lang/closure.go:261, -rows drops `skipped`, and I did not verify that every skip becomes a stop; add a case with a skipped file, forward and reverse, asserting the coverage row is not vouched and `not reached` answers unknown
- LP2-24: cmd/fathom-lang/graph_recipes_test.go:112, DuckDB never ran (not installed, and the test takes any version on PATH, not a pinned one); the reading says it did not run, but the row's DuckDB equality is still unproven
- LP2-24: cmd/fathom-lang/graph_recipes_test.go:19, the negative check is lexical: a `count(*)=0 THEN 'unreached'` recipe with no join passes, and so does one that joins graph_coverage and selects c.state without gating on it; seed both cases and tighten the check
- LP2-24: cmd/fathom-lang/graph_recipes_test.go:196, the path check only requires the verb's arc sources and last row, so extra off-path nodes at lower steps pass; assert the exact rows on a fixture with a unique shortest path and a side branch
- LP2-27: cmd/fathom-lang/paths_test.go, the hidden arc case is a computed import that its own may stop also catches. Add a CLI case where only the missing coverage record blocks the no, such as a README under -deps-kinds import
- LP2-28: cmd/fathom-lang/stoppers_test.go:12, no verb test uses -kinds order or a PATH#KEY target, so grouping symbol stops under their file is only proved on synthetic graphs
- LP2-30: cmd/fathom-lang/secrets_test.go:333, treedelta -graph adds a pinned known leak: an import specifier is printed as an external node ID, the same position closure already leaks, so fix both together
- LP2-30: cmd/fathom-lang/treedelta_graph.go:39, a root skipped during the graph load (time-limit, inventory-limit) gives graph.unknown without naming the side, and the CLI test only covers a root the delta already refused
- LP2-31: cmd/fathom-lang/secrets_test.go:leaks, base64 digests match only at full length, but the reading says the 16-digit prefix was searched in base64 too; search truncated base64 or correct the sentence
- LP2-31: cmd/fathom-lang/secrets_test.go:run loop, only exit 2 fails, so a call that exits 1 with a short error body counts as read; pin the expected exit code for each call
- LP2-31: cmd/fathom-lang/secrets_test.go:secretCorpus, formats without v (such as `"%s"` and the url("") imports) give the same seed in the old and new trees, against the comment that variant changes every seed
- LP2-31: cmd/fathom-lang/secrets_test.go:secretCorpus, the ring 1 dialect list is written by hand and never compared with the internal/langcapgen list its comment cites, so a new dialect does not force a fixture
- LP2-36: cmd/fathom-lang/serve_test.go:72, byte equality is shown on a small hand-picked argument list. Run all five verbs over the shared corpus the row's proof names.
- LP2-37: cmd/fathom-lang/extract_archive_test.go:87, no test kills the parent run mid-shard and resumes it with `-out`; resume is proved only from prefixes cut out of a finished stream
- LP2-38: cmd/fathom-lang/servemcp_test.go:62, the equality test compares only Content[0] and isError, so also assert the typed `verb_failed` content matches serve's `result.error` on a case that produces it
- LP2-43: cmd/fathom-lang/testdata/keys/match.yaml:1, the fixture is Gatekeeper only, so check that TestKeysCatalog covers the Kyverno-only keys (operations, api_groups, api_versions, resources); I did not get a result for it
- LP2-44: cmd/fathom-lang/review_graph_test.go:40, only an added arc and a refused new root are covered, so add a case where an unread file yields a `change: unknown` row through the CLI
- LP2-44: cmd/fathom-lang/review_graph_test.go:55, the schema check only greps for the `graph` $ref, so validate real `-graph` output, both rows and `unknown`, against `Graph`, `GraphNode`, `GraphArc` and `GraphCoverage`
- LP2-44: cmd/fathom-lang/secrets_test.go:333, `review -graph` joins `secretLeaks` at web/index.js:2 like `treedelta -graph`, so confirm the echoed text is meant to be a graph id and track it for both verbs
- LP2-46c: cmd/fathom-lang/graph_buildarcs_test.go:31, the rows output is only schema-validated, so assert it carries `"candidate":true` as the test comment claims
- LP2-47d: cmd/fathom-lang/main.go:253, no CLI-level case reads a .java file through cmdOccurrences, and docs/mcp-tools.md is unchanged (I did not check whether it lists the dialects)
- LP2-47e: cmd/fathom-lang/mentions.go:82, any skip other than unmeasured-dialect goes to treeReadExit, so a symlink to an image or other non-code file may exit 1 although no document or code file was missed. Add a test and limit the exit to relevant skips.
- LP2-48b: cmd/fathom-lang/secrets_test.go: unchanged by this row; confirm the LP2-31 compose fixture plants `environment` values, `${NAME:-secret}` defaults and `env_file`, and add them if not.
- LP2-48d: cmd/fathom-lang/policies.go:865, the os.ReadFile error text probably carries the absolute read path into output. I did not check this against what resources does.
- LP2-48d: cmd/fathom-lang/schemas and docs/schema/fathom-lang, the -policies output has no JSON schema or published copy and no schema-validated golden, and docs/mcp-tools.md does not mention it.
- LP2-48d: cmd/fathom-lang/schemas, docs/schema/fathom-lang and docs/mcp-tools.md are unchanged, so the `-policies` output has no published JSON schema or golden.
- LP2-49c: cmd/fathom-lang/closure.go:324, this second `b.Node` caller was not inspected: confirm that whatever it builds keeps `package_urls` and `package_withheld`, especially since the closure-rows schema changed, and assert it in a test
- LP2-49c: cmd/fathom-lang/cycles.go:29, the row names `cycles` and `paths`, but `NodeOut` appears in no paths or cycles output struct (`cycles` nodes are bare strings), so only `closure` visibly carries the fields: confirm neither verb prints external node objects and say so in the reading and changelog, or add the lists there
- LP2-50e: cmd/fathom-lang/review_catalog_test.go:TestReviewCatalogGolden, add a nested create-only path under a list (`Tags[*].Key`) and a review without -catalog, both of which the CI-run tests should pin because the conformance test skips without the oracle cache.
- LP2-51b: cmd/fathom-lang/boundaries_reach.go:18, a graph limit that reads nothing (webpack) gives unverified without saying the limit was hit; name the limit reason or raise the limit for this verb
- LP2-51b: cmd/fathom-lang/sarif.go:51, a chain whose first step is an implied initializer has Line 0; add a SARIF case for it
- LP2-52: Review limit: the output was truncated within the three-command budget, so the rest of compat.go, compat_test.go and the cmd/fathom-lang Go diffs went unread. The seeded-break proofs and `-compat` exit behaviour are not verified by this review.
- LP2-52: cmd/fathom-lang/rows_test.go:713, the CLI test seeds only a removed key; retyped key and removed enum member are proven only in the pkg/lang/export unit test
- LP2-52: cmd/fathom-lang/schema.go (schemaCompat), tiers are listed only in the `-compat` report; confirm that is what the row's "the catalog carries it" means
- LP2-54c: cmd/fathom-lang/callkeys_test.go:9: m.ts is added but no js row or site is asserted, so assert at least one TypeScript site through the verb.
- LP2-55d: cmd/fathom-lang/facts.go:119: no test seen runs `facts` over a Bazel workspace, so the new admission, the unresolved passthrough and the generated-file case are unproven on that path
- LP2-56c: cmd/fathom-lang/treedelta_locks.go:77, not verified: add a test where one side's lockfile or its directory is skipped as unreadable, to show it never reads as "gone" or "new" with all packages listed
- LP2-6: cmd/fathom-lang/provenance.go:inputRecorder, no test covers empty files, symlinks or the root `.git` entry in the inputs list.
- LP2-6: cmd/fathom-lang/provenance.go:readProvenanceTree, the header re-reads the tree after the verb has answered, so a concurrent edit makes the digests name bytes the answer did not use. Take the digests from the verb's own read, or compare the two and return unknown when they differ.
- LP2-6: cmd/fathom-lang/provenance_test.go, no case covers `closure -root NAME=DIR` tree names and order, or shows that a changed verb flag changes `options_digest` end to end.
- LP2-6: cmd/fathom-lang/provenance_test.go:TestProvenanceHeader, review passes the same root as old and new, so swapped tree names would pass. Use two different trees.
- LP2-62a: cmd/fathom-lang/dossier.go:258, a report that names the symlink-resolved root (not rootAbs) passes the machine path check.
- LP2-62a: cmd/fathom-lang/dossier.go:265, each verb walks and reads the tree again, although the row asks for one read per tree where readers share it.
- LP2-62a: cmd/fathom-lang/dossier.go:309, on a working checkout the walk counts untracked and ignored files and empty directories as entries, unlike git ls-tree. Say so in usage and docs.
- LP2-62b: cmd/fathom-lang/dossier_components.go:476, the last two results of readTreeFilesFrom are dropped; confirm that a deadline or budget stop yields an Err row for every manifest, and test that it makes the kind partial.
- LP2-63a: cmd/fathom-lang/bisect.go:89, the summary row's `steps` echoes the DIR arguments verbatim, so absolute arguments put local paths in the output. Step numbers already index the arguments, so consider dropping the field or emitting only a count.
- LP2-65b: cmd/fathom-lang/sbom.go:222, edges that are not `ResolvedExternal` are dropped with no count of their own; check that every unresolved import also shows up as a file unknown or incomplete read, and add a fixture for it
- LP2-65b: cmd/fathom-lang/sbom.go:78, the tree read and the dependency read share one deadline, so a loaded machine can give different documents on rerun (marked incomplete, and noted in the reading); give the dependency read its own budget
- LP2-65b: cmd/fathom-lang/sbom.go:84, dependency stops are appended after `sbomInput` has deduplicated, although the writer does not merge duplicates, so one path and reason can appear twice; add them through the same set
- LP2-67a: cmd/fathom-lang/interface_test.go:10, no golden pins the verb's full JSON (only the schema golden and a same-process rerun), so add one with a populated input, output and partial entry
- LP2-67a: cmd/fathom-lang/secrets_test.go:274, the seeded corpus gives `interface` only one variable with a default, so plant secrets in description, validation, optional() type defaults and an output value
- LP2-67a: cmd/fathom-lang/testdata/golden/resources-kubernetes.json:228, this golden, graph-closure-depskinds-import.json and graph_depskinds_test.go:343 change output unrelated to LP2-67a, so confirm they repair failures already on the base and say so at landing
- LP2-68a: Not reviewed within the command budget: cmd/fathom-lang/main.go, links_checkov_test.go, checkov_links_test.go and record.py. The conformance test was not run.
- LP2-68b: cmd/fathom-lang: confirm TestKeysCatalog, secretRuns, schema and golden tests pass, including that `rego.type.name[]` matches the emitted `rego.type.name.0`; my run exceeded 120s and I stopped it
- LP2-69e: cmd/fathom-lang/inprocess.go:122, a new in-process child does not reset the package-wide abandon counts (pkg/lang/iac/read.go:116, cmd/fathom-lang/window.go:44), so with GOMAXPROCS=1 on wasip1 one abandoned iac read or acquisition should leave later ones read-busy where the supervised run reads them (from reading the code, not run): state that limit or cover it with a GOMAXPROCS(1) test
- LP2-69e: cmd/fathom-lang/inprocess_test.go:133, the bomb and equality tests run only natively with several threads, so run them at GOMAXPROCS(1) or add a wasip1 smoke run of extract and outline, because deadline and busy behaviour on the real host is not proven
- LP2-71: cmd/fathom-lang/extract_cache_test.go:19, add a CLI case with -pack and -in-process=false to show the supervised child passes the flag and keys on the pack
- LP2-71: cmd/fathom-lang/main.go:559, on a build with no released version -result-cache silently keeps nothing; say so on stderr with the identity's unknown reason
- LP2-71: cmd/fathom-lang/supervise.go:106, a relative or unsafe -result-cache directory is only rejected inside the supervised child; validate it in the parent and test that it is reported as a usage error
- LP2-73: cmd/fathom-lang/gittree.go:61, `walkTree` silently drops submodules and symlinks from the `-walk` sibling list, so an import into one can look absent. Report them as skipped or unknown.
- LP2-75b: cmd/fathom-lang/agent_config.go, no CLI test shows agent-config exiting non-zero when only an open_files entry reads unknown
- LP2-78: cmd/fathom-lang/serve_overlay.go:220, no test kills a sent-source child over an overlay, so nothing proves `sentTask.shown` reports the path rather than the JSON line with its source bytes
- LP2-78: cmd/fathom-lang/serve_overlay_test.go:53, no serve-level case stacks an overlay on an overlay and runs the verbs over the result
- LP2-79: cmd/fathom-lang/cite.go:122, superviseAll returns a partial list and a nil error when the context is cancelled, so an interrupted cite looks able to print unknowns and exit 0. Check ctx.Err() after the reads (from reading, not run)
- LP2-79: cmd/fathom-lang/cite_test.go:101, the end-to-end truth oracle covers Go only. Add seeded false claims for Python, TypeScript, Java and Rust, because symbolDialects trusts their spans too.
- LP2-79: cmd/fathom-lang/cite_test.go:104, the independent oracle covers Go only. Add seeded true and false import claims for Python and TypeScript through the verb
- LP2-79: cmd/fathom-lang/cite_test.go:318, opa is not on PATH here, so the policy answers were checked only against the digest-bound record and not evaluated. Run the test in CI with the pinned opa
- LP2-80: cmd/fathom-lang/parserbomb_test.go:157, the deep.tf memory-cap note was only run here on macOS without -race. The gate runs -race and CI runs Linux, where another limit could be reached first.
- LP2-80: cmd/fathom-lang/parserbomb_test.go:175, the manifest.yaml equality holds even for a reader that ignores every alias, because no fact depends on the storm. A variant with the alias under containers or metadata.name would test the LP2-32 question more directly.
- LP2-80: cmd/fathom-lang/parserbomb_test.go:183, the check only needs a non-empty result, which the identity facts already give. Assert that the fanout.yaml result holds the containers fact, so that losing it on both sides cannot pass.
- LP2-81: cmd/fathom-lang/needs.go:316, facts.go:398, extract_archive.go:133, delta.go:224: still print err.Error(); confirm none can carry an fs.PathError, or wrap them
- LP2-82: cmd/fathom-lang/verb_registry_test.go:40, registerVerbTest has no caller, so the test-side merge of cases, shapes, goldens and schema names never runs and an unused-code linter may flag it.
- LP2-82: cmd/fathom-lang/verb_registry_test.go:83, only one record is registered, so the "after the fixed entries, in name order" rule for usage and schema names is unproven. Register two out of order.
- LP2-9: cmd/fathom-lang/graph.go:156, a mistyped name such as `-root App=dir` given alone is silently read as a plain directory instead of reporting the root-name rule.

### cmd/indexbench

- LBU-2: cmd/indexbench/cellnext_test.go, check the resolver and replay split per band against the design section 5 table (for example java has 1 resolver cell), and make the replay exemplar check fail rather than log when it runs on no cell
- LBU-3: cmd/indexbench/cellbrief.go:89, the brief omits the allowed files and the grade command that design §6 lists for cell-brief. Add the `cell-grade` line.
- LBU-3: cmd/indexbench/cellbrief.go:92, the diff is cut in path order, so large exemplar commits mostly show unrelated cmd/ or internal/core files (go/unit shows Python's module symbol). Restrict or rank the files by the recipe or dialect.
- LBU-3: cmd/indexbench/cellbrief_test.go:53, cited exemplar tests are checked to exist but not to appear in lx-1-evidence.json, as the row's pointers ask.
- LBU-4: cmd/indexbench/cellgrade.go:readLangLoop, any skip line drops a regression that was found, although GradeCell says a known miss wins over an unknown. Keep both, or document why a skip voids the regression.
- LBU-4: cmd/indexbench/cellgrade.go:readLangLoop, the parser is tested only on hand-written text, so feed it real printLoopSummary and printLoopNotes output to catch format drift.
- LBU-4: cmd/indexbench/cellgrade_test.go:TestGradeCellProvenCellsAndSeededFaults, a mutant that does not compile also gives exit 1 and 'miss', so assert that the report names the evidence test and not `build` or `panic`.

### docs

- LP2-30: docs/mcp-tools.md, it names treedelta and the row lists it as touched, but the change does not update it for -graph
- LP2-37: docs/mcp-tools.md, not updated for `extract -archive`, although the row pointers list it for a new verb or field
- LP2-40: docs/mcp-tools.md and the cookbook: the pointers ask for the new `visibility` and `visibility_unknown` fields there, and neither file changed.
- LP2-46a: docs/mcp-tools.md, the row's pointers list it for a new verb or field and it has no -build-context entry
- LP2-56c: docs/mcp-tools.md, the row's pointers name it for a new field and the change does not touch it
- LP2-66a: docs/mcp-tools.md: `needs -target` is not listed there, although the pointers name that file for a new verb or field.
- LP2-68a: docs/mcp-tools.md, not updated for the `checkov-resource` family or the `unmatched` status, although the row pointers list it
- LP2-72a: docs/mcp-tools.md: the row's pointers name it for a new field and it has no `-facts` entry

### docs/bench

- LP2-13: docs/bench/readings/library-platform/lp2-13-coverage.md, all four Terraform JSON mutants read partial with `syntax-error` on input that looks valid, and the cause should be examined.
- LP2-13: docs/bench/readings/library-platform/lp2-13-coverage.md:19, the 13 non-empty `import` comparisons include mutants that removed another kind's arc (only about 9 vouched mutants remove an import), so publish that split or add import-removal mutants
- LP2-13: docs/bench/readings/library-platform/lp2-13-coverage.md:32, the coverage record `closure` computes for itself was not read, so check that it cannot vouch for the families demoted or unmeasured here
- LP2-19: docs/bench/readings/library-platform/lp2-19-address.md:26, no corpus mutation inserts a duplicate, so the 0.28% is the share of ordinal-bearing addresses, not a measured renumbering rate. Add the same-file duplicate mutation and publish its count.
- LP2-21: docs/bench/readings/library-platform/lp2-21-resolve.md:10, the mutation reading leaves out files that are incomplete, skipped or have syntax errors but does not count them. Print the number left out per language
- LP2-22: docs/bench/readings/library-platform/lp2-22-byte-fingerprint.md:12, the LP2-31 claim and the stated limit need rewriting after the fix, since the row does not allow unbound literals to keep a digest.
- LP2-41: docs/bench/readings/library-platform/lp2-41-idl-surface.md:1, the row's bar is unmet (NOT RUN): pin a corpus, record buf and oasdiff listings, and keep the row open until then
- LP2-45b: docs/bench/readings/library-platform/lp2-45b-moves.md (label table), explain the 8 Python 'Not listed' rows and show that none is a symbol gone from its file with neither `moved` nor an unknown reason
- LP2-46c: docs/bench/readings/library-platform/lp2-46c-build-arcs.md: the `extends` and `additional_contexts` limits should say the service still carries a stop (`merged-configuration`, `unresolved-alias`), with a fixture for each
- LP2-46c: docs/bench/readings/library-platform/lp2-46c-build-arcs.md:45, the `additional_contexts` limit says `COPY --from` reads as an external image, but a fixture shows an `unresolved-alias` stop on the service; state what the tool actually reports
- LP2-47c: docs/bench/readings/library-platform/lp2-47c-script-occurrences.md:30, the rules were fitted on the graded subjects, so grade a held-out repository
- LP2-47c: docs/bench/readings/library-platform/lp2-47c-script-occurrences.md:32, revise the stated `typeof this` depth limit once the first must is fixed
- LP2-47c: docs/bench/readings/library-platform/lp2-47c-script-occurrences.md:35, the capability table still reports TypeScript and JavaScript occurrences as unmeasured, so update its input
- LP2-47e: docs/bench/readings/library-platform/lp2-47e-mentions.md:38, the pair rule was tightened after the first grade failed, and the pairs from repositories added later (9, 8 and 14) are too few to pass alone. Add repositories until those pairs meet the bar per language.
- LP2-48c: docs/bench/readings/library-platform/lp2-48c-actions-slots.md, 2012 native entries in 16 skipped-as-generated pytorch files are left out of the absent and unknown-rate bar (counted as unknown they would exceed 0.05); state this against the bar in the result, not only under Not compared
- LP2-49d: docs/bench/readings/library-platform/lp2-49d-root-identity.md: the Go bar holds only after excluding one `unread` pair and rests almost wholly on google-cloud-go (44 of 45), so add subjects that do not use `replace`
- LP2-50e: docs/bench/readings/library-platform/lp2-50e-replacement.md:Native replacements by answer, classify the 210 missing rows by cause, since only one case was read.
- LP2-53b: docs/bench/readings/library-platform/lp2-53b-receipt.md: the row's clause that every line git lists falls in a reported region is missed (46 lines in 7 commits), so the row owner must accept the replacement check or amend the bar before the box is checked.
- LP2-54b: docs/bench/readings/library-platform/lp2-54b-python-env.md: the grade covers literal class and key only, so say that computed and whole classes are not judged against the native record on the subjects.
- LP2-55b: docs/bench/readings/library-platform/lp2-55b-triggers.md: the row's bar 'every checkout Scorecard reports reads fork-head' is unmet (3 base-commit misses). The reading says so, but the grader or the architect has to rule on it before the row counts.
- LP2-56d: docs/bench/readings/library-platform/lp2-56d-licence-headers.md:40, files that reuse does not list are not compared, so report how many native `written` files fall outside the record
- LP2-58c: docs/bench/readings/library-platform/lp2-58c-trace-anchors.md:47, `pack` missed its deadline on 7 of the recorded traces (prometheus, ws), so `pack -trace` is not proven end to end on those trees: find the slow stage and rerun them
- LP2-62b: docs/bench/readings/library-platform/lp2-62b-components.md:14, the partial share 4 of 85 counts kinds a repository does not have; also give the share over the kinds present.
- LP2-62c: docs/bench/readings/library-platform/lp2-62c-masked-tasks.md:5: the row's bar is missed (299 of 300 pass after restore, and the draw rule was fixed after draw 1), so LP2-62c must not be recorded as met.
- LP2-63a: docs/bench/readings/library-platform/lp2-63a-bisect.md, 4 of 189 masked flips get no window, so the row's 'each answer is the window' bar is not met as worded. The reading says so, and whoever accepts the row should accept that limit explicitly.
- LP2-66a: docs/bench/readings/library-platform/lp2-66a-needed-files.md: tally why four subjects have no complete target, and rerun on the pinned Node version.
- LP2-68a: docs/bench/readings/library-platform/lp2-68a-checkov-match.md:49, the 'Not proven' sentence about filters is garbled ('shows no extra pair corpus has a filter narrower than its types'): say that filter values are unread and that only this corpus showed no extra pair
- LP2-75b: docs/bench/readings/library-platform/lp2-75b-open-commands.md, the reading says key names were not checked against the VS Code and Claude Code docs though the row asks for it
- LP2-80: docs/bench/readings/library-platform/lp2-80-bombs.md:20, the end reason in most table rows (grammar 64 MiB, YAML and JSON depth, alias expansion) is not asserted by the test, which checks only Incomplete for them.

### docs/design

- LP2-34: docs/design/library-threat-model.md (No string or comment text), this sits under "What the reader guarantees" but says it does not hold for every output. Move it, or name only the outputs where it holds.
- LP2-34: docs/design/library-threat-model.md (Three ways to read), the table omits `fathom-lang` verbs with no `-in-process` flag (such as `facts`, `links` or `delta`). Check which of them read in process and say they are not safe against hostile input.

### docs/plans

- LBU-2: docs/plans/language-bringup.bands.json profiles, `review` and `full` leave out facts that design section 3 requires (roles, waivers, version cohorts, occurrences, infrastructure values, reverse completeness) because the matrix has no rows for them; state that in the data or the output so `full` is not read as complete
- SPEC-S2: docs/plans/library-platform.md:280, not reviewed within the command limit: LP2-46a to LP2-46e, LP2-66a, LP2-66b, LP2-69a to LP2-69d (their text was mostly cut from the output), the S2.json hints, and every claim about existing code and counts; absence of findings there is not a pass
- SPEC-S3: docs/plans/library-platform.md:306, LP2-72a has no cap on unknowns over the 100 natively equal files or over changed facts beyond recall; state a maximum unknown share per family.
- SPEC-S3: docs/plans/library-platform.md:334, LP2-50c defines `pin-weakened` only for a "written ref" although its bar uses BuildKit; say that dropping a base image digest is weakened and give minimum action and image samples.
- SPEC-S4: docs/plans/library-platform.md:363 and :365 (LP2-48a, LP2-48c), the credential-shaped literal mark has no oracle and no minimum sample, so add fixtures or a bar for it.
- SPEC-S4: docs/plans/library-platform.md:369 (LP2-55), the reason says `extract` already lists package.json scripts by name. I did not confirm this in the code, so cite the file that does it.
- SPEC-S4: docs/plans/library-platform.md:370 (LP2-55a), only the untrusted class is graded, so add fixtures that pin indirect, trusted and unknown.

### docs/use-cases

- LP2-21: docs/use-cases/library-agent-cookbook.md:98, the list of provisional surfaces does not name `resolve`
- LP2-79: docs/use-cases/lang-policy/verdict.rego:9, the older `assess` has the same `violations[0]` hole on a set. Fix it with assess_cited.
- LP2-79: docs/use-cases/library-agent-cookbook.md:231, the list of provisional surfaces does not name `cite`.

### internal/extractor

- LP2-41: internal/extractor/idlsurface.go:165, operations under callbacks, components.pathItems and OpenAPI 3.2 query or additionalOperations are neither listed nor reported as idl.unread
- LP2-41: internal/extractor/idlsurface.go:236, a non-mapping `properties` value, or a `$ref` standing in for the whole paths or schemas map, gets no idl.unread reason
- LP2-43: internal/extractor/matchfacts_test.go:30, add cases for subjects, preconditions, a cleanup policy spec and a non-scalar entry
- LP2-45c: internal/extractor/gofingerprint_shape_test.go, both property subtests `t.Skip` when the subject or python3 is missing (Python also under -short), so the certifying test can pass without proving either language. Make the skip fail in the certifying run.
- LP2-45c: internal/extractor/gofingerprint_shape_test.go, the mutants only rename identifiers, while the row says any other signature token. Also mutate operators and keywords over the real declarations.
- LP2-47d: internal/extractor/javaoccurrences.go:123, in comments a `\\u000a` with an even backslash run is not a Java escape but is still skipped as unicode-escape, so count the backslash parity there and add a case
- LP2-47d: internal/extractor/javaoccurrences.go:72, some forms I believe are valid Java (a `permits` local, an `open:` label, `with`/`to`/`transitive` locals in one method) end as syntax-error skips, so isolate which the grammar rejects and record it as a known limit in the reading
- LP2-48a: internal/extractor/k8s_env.go:13, the 10000-entry cap is per object, so many aliased List items or documents can still multiply facts; bound it per file.
- LP2-48a: internal/extractor/k8s_env.go:45, a container name replaced by `_<index>` carries no name-withheld unknown; emit one.
- LP2-48a: internal/extractor/k8s_env_test.go:1, no case covers CronJob jobTemplate pods or an aliased `valueFrom` or `envFrom` source.
- LP2-48b: internal/extractor/composesemantic.go:74, entries of services merged in through `services: {<<: ...}` get only a `compose.merge` unknown. Add `compose.env` and `compose.envfile` unknowns there.
- LP2-48b: internal/extractor/testdata/composeenv, the fixtures behind the conformance test have no `extends` with `env_file`, `include` or services-level `<<` case.
- LP2-48b: internal/extractor/testdata/composeenv/forms.yaml: the conformance proof rests on one fixture file and cannot show unknown or absent cases against compose-go; add fixtures for merge, alias and extends that assert an unknown covers each native slot.
- LP2-48c: internal/extractor/ghaslots_test.go, the certifying test compares classes only, so hold secret names and the mixed mark for the same fixtures too
- LP2-55a: internal/extractor/ghascript.go (consume), a parent object used only in a comparison or negation, such as github.event.pull_request != null, reads unknown:untrusted-parent although only a boolean is pasted
- LP2-55a: internal/extractor/ghascript.go (readGHAScript line search), the scan is not bounded to the scalar, so an escaped ${{ can take the line of a later step's literal opening
- LP2-55a: internal/extractor/ghascript_test.go, no test covers composite action steps, parallel steps, an aliased step or the expansion-limit unknown
- LP2-55b: internal/extractor/ghatriggers.go:216-222: an expression that `ghaStepTokens` or `ghaExpressionEnd` cannot read is classed `expression`, which implies it is not fork-head. Consider an unknown.
- LP2-55c: internal/extractor/testdata/dockerfetch/run.Dockerfile: add cases for `| sudo -u user sh` and for a non-shell heredoc beside a download.
- LP2-55d: internal/extractor/bazel_fetch_test.go: the certified fixtures have no generated file, `.MODULE.bazel` segment, or `load` shadowing inside the agreement set
- LP2-67c: internal/extractor/pyparams.go:65, `del f`, `match` capture binds and `C.m = wrap(C.m)` are not treated as rebinding
- LP2-68b: internal/extractor/regotypes.go (body): `y := input.kind == "Pod"` followed by `y`, or a type test inside a comprehension, reads not-limited-here; consider unknown `unread-test`
- LP2-68b: internal/extractor/regotypes.go (readRegoTypeTests): lexRego errors and the lenient splitRego fallback are not surfaced; check that a truncated file cannot read limited or not-limited-here

### internal/iacfacts

- LP2-48d: internal/iacfacts/policy.go:547, a policy computed as a whole (PolicyDocument: !Ref X) still reads complete: true. The reading states this limit, but consider a gap where it can be detected without a property list.
- LP2-48e: internal/iacfacts/policy_terraform.go:142, a *policy attribute set to a bare reference (policy = var.x or local.doc) is skipped with no unread entry and the file reads complete. The reading documents this, but naming it as a reference gap would be safer.
- LP2-48e: internal/iacfacts/policy_terraform.go:299, namesOne treats any reference ending in arn, id or name as one string, so a list-typed variable with such a name standing as the whole Resource reads complete. Add a fixture or note it next to the row's whole-list rule.
- LP2-48e: internal/iacfacts/policy_terraform_oracle_test.go:165, the corpus grade is skipped unless FATHOM_TF_POLICY_CORPUS is set, so the certifying test normally proves only the hand-written fixtures. Confirm the grader runs run.sh.

### pkg/depgraph

- LP2-16: pkg/depgraph/compose/fanin_test.go:13, no case asserts that FanInReport.Unknown is non-empty when a file is unread or unparsed, or that roles then prints fan_in partial
- LP2-16: pkg/depgraph/compose/fanin_test.go:13, the fixture is Go imports only, so symbol-node arcs and link arcs are never compared with the brute force, and the brute force repeats FanIn's own directory rule
- LP2-19: pkg/depgraph/compose/graph.go:426, no test covers `symbolNodes` picking a twin by line or fanning out with the `ambiguous-symbol` stop. `address_test.go` has twins with no calls.
- LP2-19: pkg/depgraph/compose/graph.go:445, disambiguators are computed from the symbol list even when the read was capped or partial, so a key with an omitted twin gets a bare address. Check that the node's stop covers this and test it.
- LP2-20: pkg/depgraph/compose/graph.go:669, `d:` and `x:` ids that paths prints are not accepted back as targets; accept them or refuse them by name
- LP2-20: pkg/depgraph/compose/nodeid_test.go:41, the golden collector keeps only `f:`, `d:` and `s:` strings, so an `x:` or rollup id added to a closure golden would be skipped silently
- LP2-27: pkg/depgraph/compose/reach.go:54, from == to returns yes with an empty witness even when the node was never read (paths gone.ts gone.ts, d:gone/ d:gone/), while the doc comment says an unread endpoint is a stopper. Check for an unread endpoint first, or document the exception, and add a case
- LP2-27: pkg/depgraph/compose/reach_test.go:222, no case answers no for a package target: a go.mod is never vouched for import, so any tree that holds one always reads unknown. Give go.mod an import coverage record or a documented exemption, then test a package no
- LP2-27: pkg/depgraph/compose/reach_test.go:75, the seeded hidden-arc proof uses only TypeScript files as endpoints. Add seeded Go package trees and a second dialect so package-member arcs meet the same oracle
- LP2-28: pkg/depgraph/compose/stoppers.go:15, a row drops the stop reason and the may/cannot class, so a gap that rereading cannot close (outside-tree) ranks like an unread file; adding class would separate them
- LP2-28: pkg/depgraph/compose/stoppers.go:46, each target runs a full Closure that rebuilds the graph index, so a large target set pays that cost every time; share one index
- LP2-28: pkg/depgraph/compose/stoppers_test.go:24, seeded graphs are never stitched, so the root-prefixed file id that readUnit builds has no test; add a two-root case
- LP2-30: pkg/depgraph/compose/diff_test.go:159, no case has a root skip at "." in DiffGraphs, so the last step of pathGaps is untested for library callers
- LP2-46c: pkg/depgraph/compose/buildarcs_test.go: `exact` counts every build with equal inputs, not only producers that have a consumer pair in the LP2-46b record; count those for the 20 floor
- LP2-46c: pkg/depgraph/compose/buildarcs_test.go: for a withheld producer, assert that `closure -reverse` from a missing native file answers complete=false
- LP2-49c: pkg/depgraph/compose/packageurl_test.go:20, the native comparison builds edges with `ReadPackageURL` instead of running the readers, and only the small JavaScript seeded test runs the real CLI path: add a seeded Go two-pin case through `closure`
- LP2-49c: pkg/depgraph/compose/stitch.go:123, no test covers the multi-root copy of `packages`, so dropping that loop would pass: add a two-root case with an external node
- LP2-49d: pkg/depgraph/compose/stitch.go MatchRootPackages: with any unread manifest, every unmatched cargo import reads ecosystem-unmeasured, which hides that a manifest was unread
- LP2-49d: pkg/depgraph/compose/stitch.go publishes: `**` inside a pattern (not only as a trailing `/**`) and pnpm-workspace.yaml members read identity-not-member, which costs recall
- LP2-60a: pkg/depgraph/compose/go_reverse.go:195, a symlinked folder that no file imports is only listed in `skipped` and complete stays true, although Go files behind a link that leaves the tree could import the seed package. Stop on it or state the limit in the usage text.
- LP2-60a: pkg/depgraph/compose/go_reverse.go:282, `standard-name` stops every reached module whose first path element has no dot, a stop the row does not list. Stop only when the name can collide with a standard library package.
- LP2-60a: pkg/depgraph/compose/go_reverse.go:471, an import that another tree module takes at a required version is dropped with no trace in the output, only in the usage text. Report such imports as pinned without making the answer incomplete.
- LP2-66a: pkg/depgraph/compose/needed_native_test.go: the committed fixture is all that runs without FATHOM_LP266A, so add an unproven target to it and a case where `embed` or `.js` targets differ from the listing shape.
- LP2-9: pkg/depgraph/compose/stitch.go:625, `not-regular` subtree skips do not set unread. Check whether a symlinked manifest or package directory then drops a provider with no stop.
- LP2-9: pkg/depgraph/compose/stitch.go:632, package.json and Cargo.toml under testdata or fixture directories count as providers and can cause false identity-ambiguous.
- LP2-9: pkg/depgraph/compose/stitch.go:663, go.mod `replace` of a required module with another module still draws an arc to the root declaring the original path. Stop there instead.

### pkg/lang

- LP2-19: pkg/lang/address.go:92, `SymbolAddresses` is called only by tests because compose uses `SymbolDisambiguators` and `FormatSymbolAddress`. Use it in compose or keep just one of the two helpers public.
- LP2-22: pkg/lang/fingerprint_bytes.go:60, an incomplete read or an unusable line range is reported as `no-exact-node`, and no test covers either case.
- LP2-40: pkg/lang/visibility_test.go hand-label loop: a `syntax-error` case passes when no symbol is returned. Require at least one `?…:syntax-error` entry.
- LP2-40: pkg/lang/visibility_test.go pythonOracle and goDocOracle: Python drops listing names the reader never emitted, and Go skips GoField. Report the dropped count and state the field gap in the reading.
- LP2-40: pkg/lang/visibility_test.go tsc-oracle: it skips without FATHOM_TSC and FATHOM_TS_CORPUS, so the normal test run never checks the tsc part of the proof. Say so under Not proven in the reading.
- LP2-52: pkg/lang/api_test.go (`tierRE`): the prefix is optional and the match runs over all `go doc -all` output, so any symbol doc line starting `stable.` or `experimental:` satisfies it. Require the `Tier:` or `Package x is` form within the package doc.
- LP2-52: pkg/lang/api_test.go: the root package `pkg/lang` is exempt from declaring a tier. Add the line to its doc.go and drop the `pkg.dir != "."` exemption.
- LP2-71: pkg/lang/result_cache_test.go:91, `n < len(files)/2` lets half the corpus go unstored unnoticed; assert an entry for every file whose cold read is cacheable and name the expected exceptions
- LP2-81: pkg/lang/readerror.go: ReplaceAll rewrites only the first PathError that errors.As finds, so a joined or multi-%w error keeps the other paths
- LP2-81: pkg/lang/readerror.go: a path outside root prints as a long `../../..` chain (e.g. `extract -root R /nonexist/zz.go`); consider printing the name as the caller typed it
- LP2-81: pkg/lang/readerror.go: only fs.PathError is rewritten; check whether an os.LinkError from the `-out` rename in prepare-package-record can print absolute paths (not verified)

### pkg/lang/change

- LP2-50c: pkg/lang/change/hazards.go file(): a renamed and edited Dockerfile reads as an added file, so a digest-to-tag move gives no finding and no unknown. State that the pins of added files were not compared.
- LP2-50c: pkg/lang/change/hazards.go wider(): `write-all` and `read-all` are one base level for every scope, so an explicit block that already grants every grantable scope (with `id-token` or `models` capped) can read as widened.
- LP2-50c: pkg/lang/change/hazards_native_test.go: an unknown with Job "" excuses any miss in that file and class. Require the job for workflow misses, and assert the reader's answers on the not-hazard cases.
- LP2-50c: pkg/lang/change/hazards_native_test.go: the grade fails without network access to github.com, so the ordinary test gate now depends on it. Gate or skip it the way other fetched-corpus proofs do.
- LP2-53b: pkg/lang/change/receipt_native_test.go: the certified test reads static corpus counts and its live pair passes nil declarations, so add live full-list (inside) and one-left-off (outside and named) assertions.
- LP2-58a: pkg/lang/change/pack.go (address), a span whose symbol the extractor does not read, or whose Extract fails, carries address "" with no reason
- LP2-58a: pkg/lang/change/pack.go (take), a declaration omitted at the header step and matched again as a referrer is listed twice in omitted, which inflates the omitted count
- LP2-58a: pkg/lang/change/pack_test.go (TestPackCoversNeededDeclarations), it uses a small fixture at 8 KiB and 32 KiB, so it likely never exercises the budget limit; add a tight-budget case that checks omitted rows and header-before-body
- LP2-58a: pkg/lang/change/pack_test.go, no test reads record.json or checks its 150 commits, three projects, per-budget means, 0.60 floor, over_budget=0 and reruns_unequal=0, so the bar rests on a hand run
- LP2-58c: pkg/lang/change/trace.go:54, pytest's default `path:line: in func` output matches no frame shape, so a plain failing pytest run is refused as no-frame: add that shape or say in the docs that `--tb=native` is needed
- LP2-58c: pkg/lang/change/trace_conformance_test.go:86, frames are compared as sets, so reversed order or broken chained-traceback order still passes the certifying test: assert the first in-tree frame and the relative order against the native list (I did not check whether trace_test.go covers order)
- LP2-61a: pkg/lang/change/mutants.go:215, `read-all` yields a site only if the reader emits a scope grant for it, so add a fixture that shows it is listed, refused or unknown
- LP2-61a: pkg/lang/change/mutants.go:92, an alias workflow reads unknown with no sites, but the row says alias sites are listed and refused (the reading declares this departure, so the row owner should accept it or the reader should list them)
- LP2-61a: pkg/lang/change/mutants.go:93, only file-wide gaps reach `unknown`, so check that no entity or template gap other than permissions and pin_class can hide a site behind an empty list (not reproduced)
- LP2-61a: pkg/lang/change/mutants_test.go:60, add fixtures for quoted scalars, a trailing version comment, a flow map and an operand repeated on one line (`operand-not-unique`)
- LP2-62c: pkg/lang/change/tasks.go:473 and :617: a function used only by a build-constrained test, or in a directory whose non-test files are all constrained (pkg stays empty), appears in neither tasks nor left_out. Give it a build-constrained reason.
- LP2-62c: pkg/lang/change/tasks.go:601: decls includes names declared only in test files, so an import with an unguessable name that matches one is not flagged import-name-unknown and the masked package would fail to build. Collect decls from non-test files of the same package.
- LP2-63a: pkg/lang/change/flips_native_test.go, the replay gives each step a single reduced file and compares only flips. A test over whole trees should pin the unknown spans, gap rows and reuse across several files.
- LP2-63a: pkg/lang/change/flips_pinned.go (nameless reading) with flips.go `follow`, a site whose written name becomes unreadable (an expression) appears to get a second nameless site, leaving the named one unknown as `site-absent` rather than for the real reason. Not verified by a run, so add a case that pins the reason.

### pkg/lang/claim

- LP2-79: pkg/lang/claim/cite.go:123, SymbolCoverage always adds kind-not-complete, so the verb can never answer no for defines or encloses. This is documented, but add a vouched path when a symbol reading exists

### pkg/lang/coverage

- LP2-41: pkg/lang/coverage/catalog.json:81, TestKeysCatalogCoversEveryEmittedKey fails here on uncatalogued k8s.* keys (no idl.* key is listed missing, and it looks older than this change, though I did not run it on a clean tree)
- LP2-52: pkg/lang/coverage/catalog.json is unchanged. Confirm that the catalog meant by "the catalog carries it" (possibly the verb registry) really carries the tier and that a test checks it.
- LP2-55d: pkg/lang/coverage/catalog.json (bazel.fetch[].name): a literal name that fails `bazelName` is dropped, but the only absent ground is `expression`

### pkg/lang/deps

- LP2-11: pkg/lang/deps/types.go:126, engineGrounds does not survive a JSON or rows round trip, so ProjectFileCoverage or CoverageRows on a decoded FileDeps reads a pack file with a syntax error as vouched; document this or carry the grounds
- LP2-13: pkg/lang/deps/coverage_mutant_test.go, there are no mutants for Java, Rust, TypeScript, ESM, Dockerfile, HCL or Pulumi inputs.
- LP2-13: pkg/lang/deps/coverage_mutant_test.go:85 and pkg/lang/iac/coverage_mutant_test.go (nativeResources), a missing native tool skips the whole test, so the pinned reading can pass without being taken.
- LP2-13: pkg/lang/deps/filecoverage_test.go:65, add one literal expected state and ground per kind, because the `demoted` helper repeats the production switch
- LP2-46a: pkg/lang/deps/dockerfile_build_context_test.go:40, no case covers a glob or a bind mount with `from` under a non-root context, or a context reached through a symlinked directory
- LP2-49a: pkg/lang/deps/package_url.go:56, lower-casing the npm name changes legacy mixed-case names such as JSONStream; note this limit in the reading
- LP2-49a: pkg/lang/deps/package_url_test.go:11, fixture encodings (upper-case npm scope, %21 subpath, upper-case Go path) are not all shown to be in the parser record; add the fixture URLs to record.py so packageurl-python checks them
- LP2-51b: pkg/lang/deps/boundaries/reachable.go (ecosystemOf), a tree path containing ':' is taken as an external name and is neither walked nor listed as a stopper, which can give a false clean; decide from the edge's resolution or treat a known node or member as a path
- LP2-56a: pkg/lang/deps/lockfile.go:232, a link whose target is not listed or is itself a link gets name and version unknowns but dev, optional and peer read as false with no unknown state
- LP2-56a: pkg/lang/deps/lockfile.go:267, any https URL without /-/ and .tgz reads as archive, so a registry with another URL shape is classed wrongly rather than unknown
- LP2-56a: pkg/lang/deps/lockfile.go:37, an empty packages object omits entries, so the output has neither a list nor a refusal; emit [] for a file that was read
- LP2-56b: pkg/lang/deps/lockfile_cargo.go: `cargoCrateName` is ASCII only, so a non-ASCII crate name that Cargo accepts reads as `not-a-package-name`. Add a case or note the limit.
- LP2-56b: pkg/lang/deps/lockfile_cargo_test.go: TestCargoLockAgreesWithCargoMetadata reads only the 5-package fixture, so nothing in `go test` holds the corpus bar or ties `cargoReading = "measured"` to record.json. Add a test that checks the record's totals meet the bar.
- LP2-56c: pkg/lang/deps/lockdelta.go:112, an entry whose version is unreadable on one side only makes its other side read as removed or added, so list that name as uncompared instead of giving it a row
- LP2-60c: pkg/lang/deps/godot.go:175, uid claims held only inside binary .res and .scn files are not read, so a moved binary resource with a surviving file at the written path yields a definite edge that Godot would not follow. Say so in the reading and help, or read the uid entry as unknown when the tree cannot account for it.
- LP2-60c: pkg/lang/deps/godot.go:66, an absolute written path (/home/... or C:/...) is echoed as the unknown's Raw. Blank Raw for absolute paths and add a case.
- LP2-60c: pkg/lang/deps/godot_engine_test.go:112, absent native dependencies are only counted against the file's unknowns. Match each absent target to an unknown's line so an unrelated parse error cannot excuse it.
- LP2-60c: pkg/lang/deps/godot_engine_test.go:75, the replay rebuilds ext_resource lines and takes its present files from the reader's own edges (lp2-60c/main.go:215), so it proves resolution but not parsing of real files. Say that in the test comment and the reading.

### pkg/lang/export

- LP2-52: pkg/lang/export/compat.go:175, `if`, `contains`, `not` and `propertyNames` are not walked, so a key or closed set that shrinks only inside them is not reported; walk them or name the limit in the doc comment and schema description
- LP2-65b: pkg/lang/export/imports_native_test.go:50, the certifying test replays `record.json.gz` through the grouping only, so a regression in `sbomImports` or the reader leaves it green; only the small cmd fixtures cover that path

### pkg/lang/gittree

- LP2-73: pkg/lang/gittree/gittree_test.go and cmd/fathom-lang/gittree_test.go were not read and no tests were run, so this review does not confirm the recorded `ls-tree`/`cat-file`, corruption or truncation proofs.
- LP2-73: pkg/lang/gittree/store.go (`size`), `Lstat` trusts the unverified size in the object header, so a corrupt header can be reported as a size limit rather than as corruption.

### pkg/lang/iac

- LP2-12: pkg/lang/iac/coverage_test.go:20, the closure test parses only types.go, so an UnknownCode declared in another file would escape it
- LP2-13: pkg/lang/iac/coverage_mutant_test.go, Kubernetes objects are compared by identity only, so a lost attribute under a vouched record would not be caught.
- LP2-13: pkg/lang/iac/coverage_mutant_test.go:135, Kubernetes attributes are skipped while the `resources` record can still read vouched, so compare them or add more property-removal mutants for the formats that are compared
- LP2-35: pkg/lang/iac/catalog_diff.go:135, no test reaches the `Unread` path: add a type whose schema is refused and assert its side and code, with no attribute rows.
- LP2-35: pkg/lang/iac/catalog_diff.go:220, `required_unknown` has no test: add an attribute that states none of required, optional or computed.
- LP2-35: pkg/lang/iac/catalog_diff_test.go:104, the corpus test orders each pair's versions as strings, so 9.x against 10.x would run reversed.
- LP2-48d: pkg/lang/iac/policy_test.go, the condition and key bar counts come from the reader's output rather than the native reading, so count them from the native side.
- LP2-48d: pkg/lang/iac/policy_test.go:147, the two statements CDK refuses are only counted. Compare their other members so every complete statement is checked.
- LP2-67a: pkg/lang/iac/interface_test.go:92, symlink-to-nonregular (not-regular gap), .tofu shadowing .tf, and the over-depth or token refusal have no case here
- LP2-67b: pkg/lang/iac/interface_diff.go: DiffModuleInterface with a nil side returns unknown with empty partial lists and so gives no reason. Add a reason, or cover the nil case with a test.
- LP2-67b: pkg/lang/iac/interface_diff.go: `nullable-changed` and `ephemeral-changed` are also emitted when the flag is unknown on both sides and nothing may have changed. A distinct `not-compared` change name would say that more accurately.
- LP2-67b: pkg/lang/iac/interface_diff_test.go: without FATHOM_LP2_67B_CORPUS the certifying test grades only the hand-written pairs and still passes, so the row's release-pair bar (150/40/40/10, at most 0.40 unknown) is not enforced by default. Commit the pinned pairs' digests or positions, or run the corpus in a named calibration step.

### pkg/lang/pathrules

- LP2-57a: pkg/lang/pathrules/owners.go:present, a symlinked `.github` or `docs` directory is followed when looking for CODEOWNERS, unlike a symlinked file, so report it as not read or add a case that fixes the behaviour.
- LP2-57a: pkg/lang/pathrules/owners_test.go:~140, the path, override, no-rule and unknown totals and `disagreements: 0` are trusted from record.json and only a rerun of the oracle proves them, so the reading should say this.
- LP2-57a: pkg/lang/pathrules/owners_test.go:~210, the replay compares only the winning line, so also check that owned versus rule-without-owner agrees with each rule's `owned` flag.
- LP2-57b: pkg/lang/pathrules/ignored.go:answer, when a parent directory cannot be listed its `entries` map is empty, so the symlink and file checks are skipped and a deeper `.gitignore` behind a link could be read and give a definite answer. Return unknown below an unlisted directory.
- LP2-57b: pkg/lang/pathrules/ignored_git_test.go:checkIgnore, git inherits `os.Environ()`, so a `GIT_DIR` or `GIT_WORK_TREE` set by a hook would point `init` and `check-ignore` at the real repository. Strip `GIT_*` before setting the two config variables.

### pkg/lang/supervise

- LP2-36: pkg/lang/supervise/serve.go:135, a request line over 1 MiB ends the session with no JSON-RPC error response. Answer -32600 before closing.
- LP2-37: pkg/lang/supervise/shard.go:692, resume keeps any parseable row with the expected root and path and then digests it into the footer, so a row edited or damaged in the partial file is certified; document this or digest each row
- LP2-37: pkg/lang/supervise/shard.go:858, ValidateArchive is called only by tests, so a CLI user has no way to check that a stream is complete
- LP2-38: pkg/lang/supervise/servemcp.go:129, four of the six listed tools always return `tool_not_served`, so consider running `deps`, `boundaries` and `extract` as served methods, or saying so in their MCP descriptions
- LP2-38: pkg/lang/supervise/servemcp.go:92, `initialize` with `params` omitted is refused as `malformed`, so treat absent params as the default protocol version
- LP2-78: pkg/lang/supervise/overlay.go:91, a path in both `files` (unchanged bytes) and `delete` returns early and is deleted instead of refused as named-twice; check the overlap before writing sections
- LP2-78: pkg/lang/supervise/serve.go (`overlays[digest] = next`), the session keeps every overlay with no count or byte cap; bound it and refuse with a typed reason

### pkg/lang/view

- LBU-6: pkg/lang/view/versions.go (pyproject), Poetry's `tool.poetry.dependencies.python` is not read and yields `undeclared`; read it or emit `unread-form`
- LBU-6: pkg/lang/view/versions.go (undeclared loop), one declaring file suppresses the gap for every other project of the same dialect in a monorepo
- LBU-6: pkg/lang/view/versions_test.go, tool agreement is checked for go only; add it for other tools that print their reading, or record why none does
- LP2-18: pkg/lang/view/lexical.go:74, with CRLF input the \r is classed comment after a Go `//` comment and a TypeScript hashbang, but not after a TypeScript `//` comment. Trim the trailing \r from line comments so line ends agree.
- LP2-18: pkg/lang/view/lexical_test.go:25, the Go oracle ends a token at start+len(lit), but go/scanner drops \r from lit, and no sample has CRLF. Add a CRLF case for all three dialects with expected spans.
- LP2-18: pkg/lang/view/testdata/lexical/record.py:1, the offline proof rests on recorded oracle output and nothing fails when a fixture is edited without re-recording, unless the spans change. Record a digest of each fixture in the JSON and check it in the test.
- LP2-21: pkg/lang/view/resolve_corpus_test.go:128, refusal after a real body edit across the corpus runs only when FATHOM_LP221_REPO is set. Offline tests use an all-zero fingerprint or a removed twin. Add one small edited-body case each for Go and Python
- LP2-21: pkg/lang/view/resolve_test.go:240, check() accepts StaleAsked == 0, so the 1.000 stale share can pass with nothing asked. Require StaleAsked > 0 in the Go history test
- LP2-45b: pkg/lang/view/lineage.go:229, the only stub test is in the calibration package; add one in pkg/lang/view that also covers a .pyi with a read error still blocking and one over the byte limit not blocking
- LP2-46b: pkg/lang/view/links_image.go:149, only per-service `compose.merge` entries are used, so services brought in by a `<<` merge on the `services` map or the root give no producer or consumer and no unknown; add a case and emit unknown
- LP2-46b: pkg/lang/view/links_image_test.go:41, no case covers several containers on one Kubernetes owner sharing a line (`ambiguous`), an invalid reference, or a GitHub Actions expression
- LP2-46e: pkg/lang/view/links_helm.go (helmDefines), a define in an unread helper is reported as target-not-in-tree, and an unread duplicate is not counted as ambiguous. Report unreadable.
- LP2-46e: pkg/lang/view/links_helm.go (helmValuesLinks, case file.Err), byte-limit and file-byte-limit templates are all reported as unreadable. Keep the read reason.
- LP2-46e: pkg/lang/view/links_helm.go (use), reading the whole root object (`toYaml .` or `toYaml $`) emits no unknown site although it reads every value.
- LP2-47b: pkg/lang/view/occurrences_python_test.go:112, without FATHOM_LP247B_PY_INPUT only the two hand-written files are compared, so the pinned-subject bar is not re-proven by the default test run. I did not run it with the staged corpus.
- LP2-47b: pkg/lang/view/occurrences_python_test.go:56, the certifying test compares only names from ScanPythonLexical. Also run it through readPythonOccurrences and check comment_matches and string_matches against native spans, including f-string literal text.
- LP2-47c: pkg/lang/view/occurrences_script_test.go:22, the certifying test skips without FATHOM_LP247C_INPUT, so a default run proves only the hand-written forms
- LP2-47d: pkg/lang/view/occurrences_java_test.go:18, the certifying test skips unless FATHOM_LP247D_INPUT is set, so an ordinary run proves only the hand-written forms and not the JavaParser bar (I did not regenerate the rows or rerun the reading)
- LP2-47e: pkg/lang/view/mentions.go:164, a symbol with no Key is dropped silently, so a span that names it would read `no-symbol`. Give it its own reason or test that no such symbol occurs.
- LP2-47e: pkg/lang/view/mentions_test.go:39, no case covers a code file with a syntax error, so it is not shown that symbols lost in a partial parse read `unread-code` and not `no-symbol`.
- LP2-54a: pkg/lang/view/callkeys.go:182 a random part of 16 or more characters with one or two digits in a single case, or with no digits, is still printed. Tighten the shape rule or state this limit in the reading.
- LP2-54a: pkg/lang/view/callkeys_test.go (`TestGoCallKeysAgreeWithTypeChecker`) compares only the literal flag, not the key text, so a wrong printed key passes the certifying test. Add the key to `envSite`.
- LP2-54b: pkg/lang/view/callkeys_python.go (bind): `nonlocal` is ignored, so a `nonlocal os` rebind makes a new local and leaves the outer binding looking proven.
- LP2-54b: pkg/lang/view/callkeys_python.go (bind, comprehensions): the first `for` iterable runs in the enclosing scope but is resolved in the comprehension scope, so `[x for environ in environ.values()]` loses the outer read.
- LP2-54c: pkg/lang/view/callkeys_script.go process(): `require("process").env.C` and `(await import("node:process")).env.C` yield no site at all, not even `unresolved` (the require form is reproduced). Accept loadsProcess there, or name the gap in the cookbook and reading.
- LP2-56d: pkg/lang/view/licences.go:136, a bare tag inside a string literal gives `written` with a zero-width `custom` entry (seen on a two-line file); confirm reuse counts an empty or unspaced value the same way and add that case to the fixtures
- LP2-56d: pkg/lang/view/licences_reuse_test.go:30, an unknown file is skipped from comparison even when reuse lists values for it, and the 0.02 bound counts only text files, so fail on any non-text unknown that has native values
- LP2-56d: pkg/lang/view/licences_reuse_test.go:36, native values pass through the reader's own ReadLicenceValue, so over-trimming of closers is not judged by reuse (the reading says so); pin each closer with a hand-written expected value if the unit tests do not
- LP2-56e: pkg/lang/view/licences_manifest.go:193, a Cargo.toml using the legacy `[project]` table has no `package` key, so `manifest` is omitted as if it described no package; read `project` or return unknown with a reason
- LP2-56e: pkg/lang/view/licences_manifest.go:250, a `members` pattern using `**` is not matched by path.Match, so such a member reads unknown `not-a-workspace-member`; support it or give a reason that says the pattern was not read
- LP2-56e: pkg/lang/view/licences_native_test.go:57, the Cargo legacy-form check accepts any value containing `/`, including one with an unknown id that should read custom; require every slash part to be a known id
- LP2-59a: pkg/lang/view/config_keys_test.go:31: add fixtures for an inline workload patch, a patch that changes only the key, and a replacement that targets a reference.
- LP2-59a: pkg/lang/view/config_keys_test.go:64: the certified test compares only hand-written fixtures with a 17-row committed answer file. The corpus and 100-rename bar exists only in `lp259a grade`, which I did not run.
- LP2-67c: pkg/lang/view/pyparams.go:57, two misses across files or names are neither found nor unknown; the reading says so, but the output never marks them
- LP2-67c: pkg/lang/view/pyparams_test.go:157, a change in a function griffe did not compare is only logged, so a false change there passes the conformance test; pin the count or the list (83 now)
- LP2-67d: pkg/lang/view/graphqldiff.go:387-407, hand-check the `unknown` `no_rule` change of a directive argument's type in a test if none does already
- LP2-67d: pkg/lang/view/graphqldiff_test.go:146, without `FATHOM_LP2_67D_CORPUS` the certifying test checks only the hand pairs and passes silently, so log that the bar was not run
- LP2-68a: pkg/lang/view/checkov_links.go:165, only an empty ref list reads `computed-types`: add a fixture for a partly computed type list (literal plus variable) to show it cannot leave pairs absent without an unknown
- LP2-72a: pkg/lang/view/factdelta_native_test.go:165: a file with equal native facts only fails on graded-family rows, and ungraded rows are dropped by factFamily; decide and assert what "an equal file has no rows" covers
- LP2-72a: pkg/lang/view/factdelta_native_test.go:45: `withheld` ignores the entity, so an unknown row on one job excuses a miss on another; match the entity to the native unit
- LP2-74a: pkg/lang/view/commands_make.go (makeSuffixRule switch), single-suffix rules such as `.sh:` read as kind file
- LP2-74a: pkg/lang/view/commands_task.go (include), include `aliases` are not read, so alias-qualified names are absent and the report does not say so
- LP2-74a: pkg/lang/view/commands_test.go (TestCommandsAgreeWithNativeListings), add fixtures for a conditional `.PHONY` and a dotfile target with two dots
- LP2-74a: pkg/lang/view/commands_test.go:253: the directory check skips any name missing from `want.Dirs` and asserts no minimum count, so an emptied record passes. Assert a checked count per tool.
- LP2-75a: pkg/lang/view/agentconfig.go:428, a long all-lowercase or all-uppercase secret such as a hex token written as a server or variable name is printed; widen the shape and seed that case
- LP2-75a: pkg/lang/view/agentconfig_start.go:512, a flag that takes a value before `dlx` (`pnpm -C dir dlx pkg`) reads as `program` rather than a runner or unknown
- LP2-75a: pkg/lang/view/agentconfig_test.go:930, the conformance test compares only servers from the tree, not file status, and uses a set; compare file status too and count duplicates
- LP2-75b: pkg/lang/view/agentconfig_open.go (taskHasCommand), only root "command" counts as inherited, so a task that inherits from linux/osx/windows.command reads commands 0 with no unknown
- LP2-75b: pkg/lang/view/agentconfig_open_test.go (TestOpenCommandsAgreeWithNativeReaders), the certifying record has only "read" files, so add a file jsonc-parser refuses to the tree and record so "refused reads unknown" is proven there and not only in TestReadOpenCommandsGaps
- LP2-75c: pkg/lang/view/instruction.go resolve, a code span such as `gone/dir` (no extension, first folder also gone) is dropped rather than listed missing. This departs from the row's 'a slash' shape, so get the row owner to accept it.

### schema/dependency-edges

- LP2-49a: schema/dependency-edges/schema.cue:265, an external edge with neither package_url nor package_withheld still validates, so the schema does not hold the exactly-one rule

### other

- LP2-4: salvaged after a blocked grade: its grader passed, no reviewer has read it
- LP2-45a: salvaged after a blocked grade: its own grader passed, no reviewer has read it
- LP2-53a: salvaged after a blocked grade: its grader passed, no reviewer has read it
- LP2-54b: review limit: the `resolve` and `use` code, parts of the certifying test and grade.py, and the cookbook and changelog edits were truncated or not read, and no tests were run. I also ran four commands, one over the limit of three.
- LP2-75c: lp2-75c-instruction-paths.md:34, line numbers differ from commonmark.js for 219 mentions and only the first cases were inspected. Have oracle.py or native.js recover lines inside code spans so every line is checked.
- LP2-75c: lp2-75c-instruction-paths.md:40, one labeller who wrote the reader, and 52 of the 100 drawn mentions come from one repository. Add a second labeller or report the share per repository.
- LP2-76: examples/usecases/harness_test.go:53, the hand-edit check only flips a `no probe` cell to `yes`; also flip S54's `yes` cell
- SPEC-S3: LP2-50e, a forecaster that reads every in-place property as unknown passes; add a floor for native in-place changes found.
