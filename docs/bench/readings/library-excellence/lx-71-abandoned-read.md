LX-71 reading: inventory of every place in `pkg/lang`, its subpackages and `cmd/fathom-lang` that branches on a
result's skip reason, an empty dialect or level, Incomplete, or the `read-deadline` note, with what each does with
an abandoned read today and after the ruled repair (an abandoned read carries `Skipped: "read-deadline"`).
Committed before any product change.

# LX-71 an abandoned read carries the skip reason read-deadline

Lane brief: issue #422 under the lane protocol (#11). Found by issue #418, points 1 to 3.

## The shape

Today `Reader.Extract` answers a read that passed its deadline with (5 ms deadline shown):

```json
{"dialect":"","language":"unclassified","skipped":"","symbols":[],"references":[],"unresolved":[],"facts":[],"level":"","incomplete":true,"notes":["read-deadline: the read passed its 5ms deadline and was abandoned, so none of its facts are returned"]}
```

After the repair the one change is the skip reason; the note text, Incomplete, and the empty dialect and level stay:

```json
{"dialect":"","language":"unclassified","skipped":"read-deadline","symbols":[],"references":[],"unresolved":[],"facts":[],"level":"","incomplete":true,"notes":["read-deadline: the read passed its 5ms deadline and was abandoned, so none of its facts are returned"]}
```

## Inventory

"Today" is the behavior on an abandoned read at the base of this lane; "after" is the behavior once the reader
sets the skip reason and the rows marked *change* are repaired.

| # | Site | Branches on | Today, abandoned read | After |
|---|---|---|---|---|
| 1 | `pkg/lang/types.go` skip constants | the closed set | no member says abandoned | `SkipDeadline = "read-deadline"` added (*change*) |
| 2 | `pkg/lang/types.go` `Result` field docs | dialect/level empty "when a read passed its deadline" | says `Skipped` is "" when a dialect read the file, and abandoned reads are an exception to "skipped" | docs say an abandoned read is skipped `read-deadline` (*change*) |
| 3 | `pkg/lang/reader.go` `Extract`, `readlimit.DeadlineExceeded` | the deadline outcome | Incomplete + note, `Skipped` "" | Incomplete + same note + `Skipped` `read-deadline` (*change*) |
| 4 | `pkg/lang/reader.go` `Extract`, busy branch | `abandon.Saturated` | `Skipped` `busy` (no abandoned read reaches it) | unchanged (ruling 9: busy meaning untouched) |
| 5 | `pkg/lang/reader.go` `read` | `ex.Skipped`, `res.Dialect == ""` | runs inside the abandoned goroutine; its answer is discarded | unchanged |
| 6 | `pkg/lang/reader.go` `addSiblingNote` | `Skipped` unclassified / not-linked | not reached for an abandoned read (runs only in `read`) | unchanged |
| 7 | `pkg/lang/extend.go` `extractNative` | extractor error → Incomplete | runs inside the abandoned goroutine | unchanged |
| 8 | `pkg/lang/extend.go` `PackError.Error` | `Dialect != ""` | a pack refusal, not a result | unchanged, not a result branch |
| 9 | `pkg/lang/doc.go` package doc | deadline and busy prose | says an overrun reads Incomplete with a note | adds the skip reason (*change*) |
| 10 | `pkg/lang/export_test.go` `Abandoned` (test helper) | Incomplete + note prefix | recognizes by the note | recognizes by `Skipped == SkipDeadline` (ruling 6) |
| 11 | `pkg/lang/langtest` `CheckPack` | `res.Dialect != m.ID` | reports `read by "" (skipped "")`, i.e. as a read by an empty dialect | reports `read by "" (skipped "read-deadline")`: the file is named as abandoned (follows from 3; no test: `CheckPack` builds its own Reader, so no blocking read can be injected) |
| 12 | `pkg/lang/deps/pack.go` `readPackDependencies` | err / binary → parse error; oversize/busy → read limit; Incomplete → parse error; skipped or dialect mismatch → unsupported | **`parse-error`**: a file never parsed is stated as a parse error | **`read-limit`** with `decidable_by: observation`, the code a read limit already has (*change*, ruling 3) |
| 13 | `pkg/lang/deps/reader.go` `validateInput` | caller's `Input.Dialect != ""` | a caller-supplied dialect, not a result | unchanged |
| 14 | `pkg/lang/deps/boundaries/evidence.go` | evidence file `Dialect != ""` | dependency evidence, not a `lang.Result` | unchanged |
| 15 | `pkg/lang/iac/read.go` `ErrDeadline`, `ErrBusy` | its own deadline, returned as an error | the iac reader's own deadline answer | unchanged (ruling 5) |
| 16 | `pkg/lang/view/view.go` `NewIndex` | `Incomplete \|\| Skipped != ""`; `Skipped != ""` → no symbols | incomplete; indexes the empty symbol list | incomplete; early return with no symbols: same answers (test added) |
| 17 | `pkg/lang/view/outline.go` `Outline`, text header | passes `Skipped`, `Incomplete`; prints ` skipped=REASON` | header `# a.row dialect= level= incomplete` | header `... incomplete skipped=read-deadline` (follows from 3; test added) |
| 18 | `pkg/lang/view/rows.go` file row | passes `Skipped` | file row `"skipped":""` | file row `"skipped":"read-deadline"` (follows from 3; test added) |
| 19 | `pkg/lang/view/tree.go` `ReadTree` worker | err/nil → `unreadable`; Incomplete → `unreadable`; else `Skipped` | TreeSkip reason `unreadable`, result kept and counted in `files_read` | TreeSkip reason `read-deadline`, result kept and counted (*change*, ruling 4: with its reason) |
| 20 | `pkg/lang/view/tree.go` `refusedTree(lang.SkipBusy)` | concurrent tree reads | not a file result | unchanged |
| 21 | `pkg/lang/view/inventory.go` `Inventory` / `appendInventory` | `Result.Dialect` switch | dropped by its empty dialect; `Inventory` has no skip channel, the tree read that feeds it (19, 27) accounts for the file | unchanged; the file is accounted by the tree read's skipped list with reason `read-deadline` (tests at 19 and 27) |
| 22 | `pkg/lang/view/links.go` `unreadableLinkFile` / `unreadableLinkParent` | `Err`, Incomplete, `Skipped != ""` | unreadable (via Incomplete) | unreadable (via both) |
| 23 | `pkg/lang/view/links.go` `appendLinks` | `Result.Dialect == family` | not a member of any family; dropped as a source | unchanged; as a target it reads unreadable (22, 24 to 26); accounted by the tree read's skipped list |
| 24 | `pkg/lang/view/kubernetes_links.go` `k8sDroppedDocuments` | `Dialect` "" with `Skipped` in {"", oversize, busy} and a YAML/JSON extension → a dropped document | a dropped document: a reference that could name it reads `unknown`/`unreadable` | **would drop it silently** (reason not in the list): `read-deadline` added to the list, so it stays a dropped document (*change*; test added) |
| 25 | `pkg/lang/view/links_compose.go`, `links.go` `composeIncludeTarget` | `Err`, Incomplete, `Skipped` other than unclassified | unreadable | unreadable (test added) |
| 26 | `pkg/lang/view/kustomize_links.go`, `kustomize_selectors.go`, `links_github_actions.go` | `unreadableLinkFile`, `Dialect` | unreadable | unreadable |
| 27 | `cmd/fathom-lang/links.go` `readLinkResult`, its switch now `linkReadReason` (feeds `links` and `inventory`) | err → `unreadable`; Incomplete → `unreadable`; else `Skipped` | skipped path reason `unreadable` | skipped path reason `read-deadline` (*change*, ruling 4; test added) |
| 28 | `cmd/fathom-lang/links.go` `treeReadExit` | exempt reasons vcs-metadata, binary, generated, unclassified | `unreadable` → exit 1, "tree read incomplete" | `read-deadline` → exit 1, same message |
| 29 | `cmd/fathom-lang/find.go` | `Incomplete \|\| Skipped != ""` → no symbols; dialect filter | not searched; skipped list from `ReadTree` says `unreadable` | not searched; skipped list says `read-deadline` (follows from 19) |
| 30 | `cmd/fathom-lang/supervise.go` `abandoned` | `Skipped == busy` or a `read-deadline:` note → kill the child | kills the child (by the note) | kills the child (by the reason or the note) |
| 31 | `cmd/fathom-lang/supervise.go` `killedResult` | the parent killed the child | Incomplete with a `read-killed:` note, `Skipped` "" | unchanged: a killed read is not a reader deadline, and this lane adds no other member (ruling 2) |
| 32 | `cmd/fathom-lang/resources.go` `resourcesAbandoned` | iac `read-deadline:` / `read-busy:` error text | the iac reader's error | unchanged (ruling 5) |
| 33 | `cmd/fathom-lang/main.go` `extract` exit | `fr.Error != ""` | exit 0, the result printed | exit 0, the result printed with its skip reason |
| 34 | `cmd/fathom-lang/rollup.go` | its own path inventory reasons | reads manifests itself, no `lang.Result` | unchanged |
| 35 | `cmd/fathom-lang/treedelta.go`, `pkg/lang/view/treedelta.go` | its own residual reasons | hashes files, no `lang.Result` | unchanged |
| 36 | `cmd/fathom-lang/schemas/*.schema.json` | `skipped` is a free string | no enumeration | unchanged |

## Reachability at default settings

Rows 19, 27 and 29 hold for a caller of the view package (or of `ReadTree`) that gives its Reader a read deadline
below the tree's own time limit. `fathom-lang links`, `inventory` and `find` do not reach them at default settings:
the tree's own 30 second limit (`linksDeadline`, `TreeOptions.Timeout`'s default) ends before any single file's
30 second read deadline, so a file still being read when the tree stops reads `time-limit`, as before this lane.
Neither limit changes here.

## Enumerations that follow (ruling 8)

`pkg/lang/types.go`, `pkg/lang/doc.go`, `pkg/lang/testdata/api/lang.txt` (regenerated by its test),
`pkg/lang/constants_test.go`, `docs/design/lang-library.md`, `docs/use-cases/lang-library.md`. No CUE or JSON
schema enumerates skip reasons.

## Out of scope

The deadline (30 s, lowerable only), the meaning of `busy`, a killed read's shape (31), the iac reader's own
deadline (15, 32), and the cost of the first Objective-C read (issue #418 point 4).
