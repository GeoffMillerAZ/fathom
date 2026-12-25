LP2-59c verdict: MISS

# LP2-59c: what the `envjoin` answers mean

## Second reading

The join is now made per program. This is the second and last reading, on nine new projects. The sheet and its digests were recorded before the first run of the verb on them.

| Measure | Result | Bar | Met |
|---|---|---|---|
| Labelled matched pairs | 47, largest project 15 (0.32) | 150, no project over 0.33 | short |
| Writer configures the program holding the reader | 32 of 47 (0.68) | 0.90 | no |
| Definite `written-unmatched` keys | 25, 17 read by no code (0.68) | 60, 0.90 | no, and short |
| Definite `read-unmatched` keys | 3, all written by no manifest | 60, 0.95 | yes, short |
| Repair commits | 2 new, 9 with the first reading | 20 | short |
| Keys reading matched at the parent | new 0 of 4, all 1 of 20 | 0 | no |
| Keys reading unmatched at the parent | new 1 of 4 (0.25), all 2 of 20 (0.10) | 0.60 | no |

A matched pair is a candidate of a matched key with `program` `same`. 56 more such pairs have no sheet row and are not labelled.

`matched` and `written-unmatched` are below their shares, so both are withdrawn from the verb's output. Such a key now reads `unknown` with `status-withdrawn`. The numbers here are from the engine before the withdrawal, and the grade scripts read its outcomes. The pairs and their `program` answer stay listed. The row stays open.

### Causes

- F1: all 8 wrong `written-unmatched` keys are read by one settings library, `cleanenv`, through struct tags. The verb does not know that library, so no source gap was raised. This is a definite answer where the truth is not known.
- F2: 14 of the 15 wrong pairs are a labelling error. The unit map left out a collector service that the tree does build. Read by hand, those pairs are right, which would give 46 of 47. The sheet was frozen, so the grade does not use this.
- F3: the other wrong pair is a dashboard route file. The server image copies it and never runs it. A file list cannot tell the two apart.
- F4: few keys are definite. Most projects have unread manifests or chart templates, so read-only keys stay `unknown`. Many images are built by a CI step and not by Compose or Skaffold.
- F5: at a parent commit most keys read `unknown`. The one `matched` key is the new name, which the other side already held.

### Pairs by program answer

| `program` | Label yes | Label no | No row |
|---|---:|---:|---:|
| `same` | 32 | 15 | 56 |
| `other` | 10 | 24 | 295 |
| `unknown` | 37 | 90 | 2070 |

These count every pair of every key, `unknown` keys included.

### Unknown share

Keys of the 9 projects: 1298. Unknown: 1239 (0.95). A key can carry several reasons.

| Side | Reason | Keys |
|---|---|---:|
| written only, 181 keys | `source-no-reader` | 140 |
| | `image-not-built` | 115 |
| | `computed-read` | 108 |
| | `source-unread` | 91 |
| | `whole-read` | 80 |
| | `unresolved-read` | 47 |
| | `build-context-unread` | 23 |
| | `settings-library` | 22 |
| read only, 981 keys | `set-unread` | 954 |
| | `helm-template` | 759 |
| | `manifest-unread` | 756 |
| both sides, 77 keys | `program-not-linked` | 77 |

### Projects

Chosen by the rule in `r2/SELECTION.md` under `calibration/oracles/lang-library/lp2-59c`. The candidate list was made from memory, so it is not a random sample. The rule asks for two services that Compose or Skaffold builds, which favors the repaired join.

| Project | Commit | Keys | Matched | Written only | Read only | Unknown |
|---|---|---:|---:|---:|---:|---:|
| ClickHouse/ClickStack | `0a6d5c844bc9` | 119 | 2 | 0 | 0 | 117 |
| benc-uk/dapr-store | `0b85c92d7627` | 6 | 0 | 0 | 0 | 6 |
| delimitrou/DeathStarBench | `6ecb09706140` | 77 | 5 | 0 | 0 | 72 |
| go-micro/demo | `b09ae408195d` | 42 | 0 | 16 | 3 | 23 |
| fastapi/full-stack-fastapi-template | `7578e890e346` | 27 | 2 | 1 | 0 | 24 |
| thangchung/go-coffeeshop | `22d33190a0cf` | 17 | 4 | 8 | 0 | 5 |
| LibreChat-AI/LibreChat | `94707095c46a` | 812 | 9 | 0 | 0 | 803 |
| mem0ai/mem0 | `01e71093f862` | 167 | 9 | 0 | 0 | 158 |
| benc-uk/smilr | `275e6596de40` | 31 | 0 | 0 | 0 | 31 |

### Method

- Both sheets are stored packed, as `sheet.tsv` and `keys.tsv`, to stay small. `pack.py unpack` prints each full sheet with its recorded digest. `grade.py` and `r2/same.py` read it that way.
- `RULES.md` stands. `r2/units.tsv` was written by hand from the build settings. `r2/digests.txt` records the digests.
- `r2/run.py` runs the scripts of the first reading on the `r2` data. `r2/same.py`, written after the run, drops the pairs that are not `same` before `grade.py`.
- The engine was built from the working tree of this change. It is not a commit.
- The history search read all nine clones with 60 seconds for one git command. `r2/repairs.tsv` holds the 2 kept commits. Renames of test-only variables to a name that CI sets were not counted.
- The 7 commits of the first reading were read again at their parents with the new engine.

### Departures and limits

- The row asks to add projects or commits before the grade when a count is short. None were added.
- LibreChat stopped at the 10 minute deadline, so its source was not all read. A rerun can give other bytes there.
- A GitHub Actions step that builds an image is not a program. `buildarcs.go` reads workflows only as users of an image.
- An image whose base is another image of the tree does not hold the base files. No test covers this.
- A file mounted or fetched at run time is not in a program.

## First reading

The join of this reading paired every writer of a name with every reader. Its sheet is `sheet.tsv`.

### Result

| Measure | Result | Bar | Met |
|---|---|---|---|
| Labelled matched pairs | 260, largest project 66 (0.25) | 150, no project over 0.33 | yes |
| Writer configures the program holding the reader | 165 of 260 (0.63) | 0.90 | no |
| Definite `written-unmatched` keys | 0 | 60, 0.90 read by no code | no, not measured |
| Definite `read-unmatched` keys | 2, both written by no manifest | 60, 0.95 | no, count short |
| Repair commits | 7 commits, 8 renames | 20 | no, count short |
| Keys reading matched at the parent | 3 of 16 | 0 | no |
| Keys reading unmatched at the parent | 1 of 16 (0.06) | 0.60 | no |

`matched` is below its share, so the row says to withdraw it. That is **not done**: the verb still gives `matched`. An honest withdrawal needs a new reason, such as `program-not-linked`, in the published `envjoin` schema, and the schema files are outside this row's file list. The other statuses have too few answers to judge.

The numbers above are from the engine at commit `2801480b1`.

### Causes

- F1: the join pairs every writer of a name with every reader of it. A repository with several services repeats names such as ports, addresses and TLS paths. Of the 95 wrong pairs in the sheet's sample, many join one service's manifest to another service's code, or to a test file. A test or `seed-` reader is `no` by rule.
- F2: no `written-unmatched` answer is definite. Unmatched reasons are listed below.
- F3: at a parent commit, another writer or reader can hold the old or new name, and most other keys read `unknown`.

### Unknown share

Keys of the 13 projects: 1621. Unknown: 1464 (0.90). A key can carry several reasons.

| Side | Reason | Keys |
|---|---|---:|
| written only, 634 keys | `source-no-reader` | 634 |
| | `image-not-built` | 521 |
| | `computed-read` | 513 |
| | `whole-read` | 455 |
| | `source-unread` | 424 |
| | `settings-library` | 378 |
| | `unresolved-read` | 264 |
| read only, 830 keys | `manifest-unread` | 800 |
| | `set-unread` | 686 |
| | `helm-template` | 580 |

### Projects

Pinned in `calibration/oracles/lang-library/lp2-59c/subjects.json`. The candidate list was made from memory, so it is not a random sample. LP2-59b graded none of them. Columns: definite matched keys, candidates of those keys, and labelled pairs as yes / no.

| Project | Commit | Matched keys | Candidates | Labelled |
|---|---|---:|---:|---|
| Azure-Samples/aks-store-demo | `1d61b202d1e6` | 21 | 490 | 41 / 8 |
| argoproj/argo-events | `f16685792382` | 0 | 0 | 0 / 0 |
| GoogleCloudPlatform/bank-of-anthos | `f9ae0bf6e63d` | 12 | 195 | 22 / 6 |
| chaos-mesh/chaos-mesh | `9cc9fc9ee4f5` | 2 | 4 | 2 / 2 |
| dockersamples/example-voting-app | `63e9150ca17a` | 1 | 1 | 1 / 0 |
| kubeflow/pipelines | `15df8b36068b` | 28 | 213 | 26 / 16 |
| kserve/kserve | `cff110d05552` | 6 | 65 | 0 / 12 |
| litmuschaos/litmus | `7a7a4ebb9e20` | 28 | 5564 | 18 / 9 |
| aws-containers/retail-store-sample-app | `d7a380b843e0` | 4 | 8 | 3 / 3 |
| instana/robot-shop | `55292e2199f2` | 5 | 6 | 1 / 1 |
| tektoncd/pipeline | `f4c3bd978b84` | 10 | 38 | 12 / 5 |
| triggerdotdev/trigger.dev | `33ff850594f2` | 36 | 578 | 34 / 32 |
| ThreeDotsLabs/wild-workouts-go-ddd-example | `8ecfcdf05b14` | 2 | 11 | 5 / 1 |

### Method

- `RULES.md` holds the label rules. `sheet.py`, `writers.rb` and `label.py` made `sheet.tsv` from the sources. `digests.txt` records their SHA-256 before the first run of the verb. They were not committed before the run.
- `units.tsv` maps each service to its source directories. It was written by hand from the manifests and Dockerfiles.
- The sheet holds at most 3 pairs for one key of one project, picked by the digest of the row. 6913 candidates have no row and were not labelled.
- `grade.py` compares the saved verb answers with the sheet by key, paths and lines.
- Repairs: `history.py` lists commits that rename a key on one side. Each listed diff was read. `repairs.tsv` holds the 7 kept commits. `parents.py` runs the engine on each parent tree.

History clones were read at these heads: Azure-Samples/aks-store-demo `1d61b202d1e6`, GoogleCloudPlatform/bank-of-anthos `f9ae0bf6e63d`, litmuschaos/litmus `7a7a4ebb9e20`, Flagsmith/flagsmith `f83b6cf8ef8f`, argoproj/argo-events `f16685792382`, chaos-mesh/chaos-mesh `1f2600c20ba4`, aws-containers/retail-store-sample-app `d7a380b843e0`, instana/robot-shop `55292e2199f2`, dockersamples/example-voting-app `63e9150ca17a`, ThreeDotsLabs/wild-workouts-go-ddd-example `8ecfcdf05b14`.

### Departures and limits

- The pair labels follow the unit map and the rules. The pairs were not each read by hand.
- The `written` labels are whole-word searches. Any mention in a code file reads `no`. The hits were not each read, as the row asks. No verb answer used these labels.
- No project was added to raise the `written-unmatched` or `read-unmatched` counts. The 13 projects gave 0 and 2 definite answers.
- The history search passed 20 minutes and was stopped. A git command passed 150 seconds in argoproj/argo-workflows, dapr/dapr, kubeflow/pipelines, kserve/kserve, medplum/medplum and knative/serving. supabase/supabase, tektoncd/pipeline, and triggerdotdev/trigger.dev were not finished either. The repair count is short partly for this reason.
- The history filter finds only upper-case names with an underscore whose old and new forms share words.
- The verb's read deadline and tree limits left source unread in some projects. A rerun can give other bytes there.
