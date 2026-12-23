# Language bring-up: bands, versions, effort and the ladder harness

Status: Accepted for build 2026-12-23. Plan: `docs/plans/language-bringup.md` (LBU- rows). Extends `docs/design/library-vision.md` with C40 (bring-up harness) and C41 (version cohorts). Builds on `docs/design/language-breadth.md` (levels, oracles, the item loop) and `docs/design/library-excellence.md` (rings, the capability matrix).

## 1. What the audit found

| Id | Finding | Evidence |
|---|---|---|
| BU-F1 | Of 174 applicable cells in the ring 1 matrix (17 dialects, 14 facts), 58 are proven, 43 partial, 69 unmeasured and 4 at a written ceiling. Ring 2 has 15 proven of 196. | `pkg/lang/capabilities.json` |
| BU-F2 | `unit` and `unresolved` are unmeasured for almost every dialect. The coverage record (C6), roles (C9), reachability (C26) and the claim checker (C33) all answer unknown where these cells are open. Depth is therefore a condition for the platform's value, not a side track. | the same matrix, vision risk LV-R2 |
| BU-F3 | No dialect records which versions of its language or tool it was proven on. One grammar pin and one oracle version stand for all versions. | `dialect.json` has no version field, `grammars.lock.json` pins one commit per grammar |
| BU-F4 | Most of the deterministic half of a harness exists for levels: `lang-next`, `lang-gap`, `lang-pin`, `lang-draft`, `lang-probe` and `task lang:loop`. Nothing equivalent exists for the 14 facts, and nothing runs a model against the loop. | `cmd/indexbench`, `Taskfile.yml` |

## 2. Decisions

| Id | Decision | Revisit when |
|---|---|---|
| BU-D1 | The bring-up harness and version cohorts enter wave W1. The depth track (C3) runs from the first day beside every wave, in band order, and a wave's use cases read ready per dialect. | Lanes on roadmap rows wait on a machine the harness holds |
| BU-D2 | Work is ordered by band and target profile (section 3), never one language at a time to the end. A batch is named by band, profile and state, for example band B, profile review, open cells. | A band's users ask for one language first |
| BU-D3 | A version is a cohort: a named range of releases that share a syntax. Support is stated per cohort. A file that declares a version newer than the newest proven cohort reads partial with the ground `version-unmeasured`. | A dialect needs semantics per patch release |
| BU-D4 | One runner builds roadmap rows and language cells. It makes no model call of its own, starts the cheapest model that suits the class, grades with commands, and climbs only on failure. | The ledger shows the start rung failing its first grade more than half the time for a class |
| BU-D5 | The runner is repository tooling under `scripts/`. It is not a product surface: fathom still never schedules or places work. | none |

## 3. Bands and profiles

Bands group dialects by the job people do with them. Oracle tiers (A to D) and contract tiers keep their names, so these are called bands.

| Band | Job | Dialects | First target |
|---|---|---|---|
| A | Review and refactor product code | go, python, typescript, javascript, java | full |
| B | Change what is deployed | dockerfile, docker-compose, kubernetes, kustomize, helm, terraform, github-actions | full |
| C | Systems and second languages | rust, csharp, c, cpp, kotlin, php, ruby, swift, bash, sql | review |
| D | Contracts, pipelines and tasks | cloudformation, gitlab-ci, jenkinsfile, openapi, protobuf, ansible, makefile, taskfile, justfile | review |
| E | Policy, platform and observability | rego, kyverno, gatekeeper, argo, flux, crossplane, prometheus, alertmanager, otel-collector, nginx, envoy, traefik and their neighbours | relate |
| F | Everything else that reads today | the remaining dialects | structure |

| Profile | Facts that must be proven or at a written ceiling | What it makes possible |
|---|---|---|
| structure | read, span, refline, module | Outline, search, segmentation |
| relate | structure plus deps or links, unit, unresolved, inputs | Graphs, impact, inventory |
| review | relate plus check, docspan, signature, fingerprint, roles, waivers, version cohorts | Change review, deltas, receipts |
| full | review plus resources or API surface, occurrences, infrastructure values, reverse completeness | Refactoring, policy, claims that say no |

## 4. Versions

Each dialect gains a cohort table as data beside its manifest:

| Field | Meaning |
|---|---|
| `id`, `from`, `to` | The cohort name and its release range, oldest first |
| `constructs` | One small fixture per syntax or schema construct the cohort introduced |
| `oracle` | The native parser or validator release that accepts the fixtures |
| `state` | proven, partial or unmeasured, from the reading |

The deterministic check: every fixture is accepted by its own cohort's native parser, rejected or read differently by the one before it where the tool allows that, and read by fathom with no error node and the expected symbols. That table is recorded once and replayed in the gate, so no toolchain is installed there.

| Dialects | Where a tree declares its version |
|---|---|
| go | `go` and `toolchain` lines in `go.mod` |
| python | `requires-python`, `.python-version`, classifiers |
| typescript, javascript | the pinned `typescript` package, `target` in `tsconfig.json`, `engines` |
| java, kotlin | `maven.compiler.release`, Gradle toolchain and `sourceCompatibility` |
| rust | `rust-version` and `edition` |
| csharp | `TargetFramework` and `LangVersion` |
| c, cpp | the `-std` flag in a compile database or CMake standard properties |
| terraform | `required_version` and the lockfile |
| kubernetes, kustomize, helm | `apiVersion` per document and in `Chart.yaml`, `kubeVersion` |
| docker-compose, dockerfile | the `# syntax=` line, keys that only one Compose format has |
| github-actions, gitlab-ci | none. The service is unversioned, so the cohort is the date of the recorded schema |

A declared version is a fact with a position. An undeclared version is a gap with a reason. Neither is guessed from syntax. Three aids keep the tables current: a drift report that compares each pin with upstream releases, a re-pin command that replays every cohort fixture against a new grammar, and a list of dialects whose newest cohort is unmeasured. Provider schemas, API groups and action versions are data with their own versions and stay with C13.

## 5. Effort per language

A cell is one fact for one dialect. Three classes, by what the work needs:

| Class | Needs | Start rung | Planning value |
|---|---|---|---|
| replay | A pattern and an oracle another dialect already proved | haiku | 23 lane-minutes |
| reader | New reading code for a known question | sonnet | 60 lane-minutes |
| resolver | Name resolution rules of the language | opus | 4.5 lane-hours |

The planning values are model output at the rate measured for the model in use, plus build and test time, times 1.5 for repairs and review. They are not measurements. LBU-9 replaces them with the ledger's numbers after the first ten cells. The new cells are those the roadmap adds: segmentation, addresses, cohorts, waivers, roles, API surface and occurrences for code, and segmentation, cohorts, waivers and values for tools. The open column counts partial cells too.

| Band | Dialect | Level today | Open cells | New cells | Replay / reader / resolver | Lane-hours |
|---|---|---|---|---|---|---|
| A | go | L4 | 3 | 7 | 5 / 5 / 0 | 7 |
| A | python | L4 | 5 | 7 | 7 / 5 / 0 | 8 |
| A | typescript | L4 | 6 | 7 | 7 / 6 / 0 | 9 |
| A | javascript | L4 | 4 | 7 | 6 / 5 / 0 | 7 |
| A | java | L4 | 6 | 7 | 7 / 5 / 1 | 12 |
| B | dockerfile | L2 | 7 | 4 | 6 / 5 / 0 | 7 |
| B | docker-compose | L3 | 7 | 4 | 7 / 4 / 0 | 7 |
| B | kubernetes | L3 | 9 | 4 | 8 / 5 / 0 | 8 |
| B | kustomize | L3 | 7 | 4 | 7 / 4 / 0 | 7 |
| B | helm | L3 | 8 | 4 | 8 / 4 / 0 | 7 |
| B | terraform | L3 | 6 | 4 | 6 / 4 / 0 | 6 |
| B | github-actions | L3 | 7 | 4 | 7 / 4 / 0 | 7 |
| C | rust | L4 | 7 | 7 | 8 / 6 / 0 | 9 |
| C | csharp | L4 | 6 | 7 | 7 / 5 / 1 | 12 |
| C | c | L4 | 8 | 7 | 9 / 5 / 1 | 13 |
| C | cpp | L4 | 8 | 7 | 9 / 5 / 1 | 13 |
| C | kotlin | L3 | 10 | 7 | 9 / 7 / 1 | 15 |
| C | php | L4 | 9 | 7 | 8 / 7 / 1 | 14 |
| C | ruby | L3 | 10 | 7 | 9 / 7 / 1 | 15 |
| C | swift | L2 | 11 | 7 | 10 / 7 / 1 | 15 |
| C | bash | L3 | 9 | 7 | 9 / 6 / 1 | 14 |
| C | sql | L2 | 10 | 7 | 9 / 7 / 1 | 15 |
| D | cloudformation | L3 | 8 | 4 | 7 / 5 / 0 | 8 |
| D | gitlab-ci | L3 | 9 | 4 | 8 / 5 / 0 | 8 |
| D | jenkinsfile | L3 | 8 | 4 | 7 / 5 / 0 | 8 |
| D | openapi | L3 | 9 | 4 | 8 / 5 / 0 | 8 |
| D | protobuf | L3 | 9 | 4 | 8 / 5 / 0 | 8 |
| D | ansible | L3 | 9 | 4 | 8 / 5 / 0 | 8 |
| D | makefile | L2 | 9 | 4 | 8 / 5 / 0 | 8 |
| D | taskfile | L2 | 9 | 4 | 8 / 5 / 0 | 8 |
| D | justfile | none | 10 | 4 | 9 / 5 / 0 | 8 |

| Band | Name | Dialects | Cells | Lane-hours | At four lanes, 70 percent busy | Active days at the past rate |
|---|---|---|---|---|---|---|
| A | Product code | 5 | 59 | 42 | 15 h | 5 |
| B | Deployment | 7 | 79 | 48 | 17 h | 7 |
| C | Systems and second languages | 10 | 158 | 135 | 48 h | 14 |
| D | Contracts, pipelines and tasks | 9 | 116 | 72 | 26 h | 10 |
| All | | 31 | 412 | 298 | 106 h | 36 |

The last column is the pessimistic bound. It divides the cells by 11.3 a day, the rate at which the language program committed level readings (192 readings on 17 active days). The harness is worth building only if it lands well inside that bound. Bands E and F are held at the profile they read today until A to D are done.

## 6. The harness

| Part | What it does | Model |
|---|---|---|
| Queue (`cell-next`) | Lists cells for a band, profile and state from the matrix, sorted by class then band, with the exemplar dialect that already proved the fact | none |
| Brief (`cell-brief`) | Composes at most 6 KB: the fact's recipe, the exemplar's diff, the gap report, the files allowed, the grade command | none |
| Aids | Scaffold for tests and evidence rows, oracle runners, corpus fetch by pin, mutation seeds, cohort fixtures, mismatch classes | none |
| Grader (`cell-grade`) | Runs the oracle comparison and the matrix test. Prints at most 3 KB: pass, or the top mismatch classes with one example each | none |
| Runner (`scripts/ladder.py`) | One process per lane: start rung, grade, repair on the same session, climb, one independent review, commit, ledger line | haiku, sonnet, opus or the matching second subscription's models |
| Lander | Collects ready commits, scans them, puts them on main in small batches through the one gate | none |

Rules:

| Id | Rule | Why |
|---|---|---|
| BU-L1 | The grader decides, never the model. A cell with no oracle fathom does not own is not queued | A model that grades itself passes itself |
| BU-L2 | A failure goes back as the grader's report only | Whole logs are the largest waste in a repair turn |
| BU-L3 | Two failed repairs climb one rung with a fresh session and the same tree. A failure at the top rung stops the cell with its report | Long failing sessions cost more than a fresh start |
| BU-L4 | One review by the top model for each change that adds reading code. None for replay cells whose oracle comparison is exact | Review finds wrong proofs, not wrong counts |
| BU-L5 | A holdout is read by the grader only, after the development subjects pass. Its path never enters a brief | A seen holdout proves nothing |
| BU-L6 | A lane holds files, not languages: one lane per dialect directory, and generated tables are written once per batch by the lander | Merge conflicts came from shared generated files |
| BU-L7 | A session limit pauses the lane and is reported. It never switches accounts | Limits are the owner's budget |

Subscriptions: each backend is one command line that takes a prompt on standard input and returns text, a session id and token counts. Claude Code's print mode and the Codex command line both fit, so the ladder is a table of rungs per backend.

Verdict: viable, and small. The runner is about 250 lines. The queue, brief and grader reuse `cmd/indexbench` and the matrix generator. The first use of the runner is this roadmap's own rows, so its cost is paid before the first language cell.

## 7. Risks

| Id | Risk | Response |
|---|---|---|
| BU-R1 | A cheap model games a weak proof | BU-L1, BU-L4, and a mutation seed in every replay recipe |
| BU-R2 | The planning values are wrong by several times | LBU-9 before any date is promised |
| BU-R3 | Cohort fixtures go stale as tools release | The drift report runs with the scheduled jobs, never in the gate |
| BU-R4 | Subscription limits stop every lane at once | The lane waits and the queue is durable. Nothing is lost but time |

## Decision models

None applies in the library. In the harness the choice of start rung could be asked of a decision model. The deterministic fallback is the class table in section 5, which is used now with provider `none`. The measurement that would justify a model is the first-grade pass rate per class in the ledger: below one half for a class after the table has been corrected once.
