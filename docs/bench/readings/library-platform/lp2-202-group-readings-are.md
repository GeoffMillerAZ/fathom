LP2-202 verdict: PASS

# `capabilities` states what the committed readings measured

Recorded on 2026-12-25. Nothing was measured here. Every changed cell of the dialects of bands A to E rests on a
committed reading or on a format rule below. `TestGroupReadingsAreRecorded` ties each one to it. No cell of a
dialect outside the bands changed. `lp2-202-cells.tsv` has one row for each cell of a band profile that was
unmeasured or partial, with the readings that name both and the decision. The search matches the file name and
the first three lines of a reading. A match alone decided nothing.

LP2-179 order names: 159 of 169 native edges

That line adds up the table of `lp2-179-taskfile-order.md`.

## Format rules

- links, Kotlin, PHP and Ruby: not applicable. Cross-file relations of code are dependency edges.
- inputs, Kotlin, PHP and Ruby: not applicable. External inputs of a language are dependency edges with a version.
- module, configuration and pipeline documents: not applicable. There is no code file-level symbol. This covers
  gitlab-ci, openapi, ansible, makefile, taskfile and the band E dialects but rego.
- deps, Kubernetes manifest dialects (kyverno, gatekeeper, argo, flux, crossplane): not applicable. A manifest has
  no file loader.
- signature and fingerprint, gitlab-ci and ansible: not applicable. An entry of a YAML tool document declares no
  typed signature and is no language declaration.

docspan of openapi, makefile and taskfile stays unmeasured. OpenAPI has `description` and the others have
comments, so only a grader is missing.

## Where two readings differ

- java check: `lp2-193` (javac, newer) decides over `lx-3-check.md`.
- gitlab-ci check: `lp2-198` (newer) decides over `library-uplift/gitlab-ci-check.md`. The hold on the older
  reading is gone from the generator.
- java fingerprint: `lp2-182` (newer) decides, `lx-54k-java-fingerprints.md` agrees on other projects.
- csharp fingerprint: `csharp-fingerprint.md` keeps the count. `lp2-184` (newer) found 2 disagreements and stays
  named. The cell stays partial.
- typescript fingerprint: `lp2-209` says it does not claim the cells of LX-54e, so they are unchanged.
- protobuf span: `lp2-244` is newer and wider than `lp2-188`, so the cell stays partial.

## Read and not used

- `lp2-184` missed, so the C# delta view keeps its entry and no C# review entry was added.
- `csharp-project-references.md` grades `.csproj` edges, which are not C# source files.
- `lx-27-inventory.md` has hand-written controls and no count over a dialect, so inputs stay unmeasured.
- `lp2-48a` to `lp2-48c` grade environment and input slots, which are not the inputs inventory.
- LP2-26, 53c, 68a, 72b, 241, 243 and 245 measure no fact of a changed cell.

## Views

Java delta and review now cite `lp2-182`, Kotlin review cites `lp2-192` and PHP review cites `lp2-199`. Java review
reads partial through deps. Kotlin and PHP review stay unmeasured, since review also composes deps and resources.
C#, C and C++ occurrences already cited their readings.

Views that a moved cell lifts with no reading are capped at unmeasured, each with a debt row: ansible and
gitlab-ci delta, kotlin, php and ruby sbom, and java closure, cycles, paths, facts, pathrefs and needs. Outline,
annotate and find of ansible and gitlab-ci read proven, since signature no longer applies and span is proven.
Kotlin and Ruby read partial on those three through signature. Kotlin facts reads ceiling through check.

## Counts

Cells of each band profile. Full has all 14 facts, review has no resources, relate has read, span, refline,
module, deps, links, unit, unresolved and inputs. deps and links are both counted.

| Band | When | proven | partial | not-applicable | ceiling | unmeasured |
|---|---|---:|---:|---:|---:|---:|
| A | before | 28 | 14 | 17 | 1 | 10 |
| A | after | 30 | 13 | 17 | 1 | 9 |
| B | before | 20 | 19 | 34 | 3 | 22 |
| B | after | 20 | 20 | 34 | 3 | 21 |
| C | before | 28 | 20 | 11 | 0 | 71 |
| C | after | 30 | 23 | 17 | 1 | 59 |
| D | before | 15 | 6 | 8 | 0 | 88 |
| D | after | 16 | 8 | 17 | 0 | 76 |
| E | before | 22 | 2 | 0 | 0 | 84 |
| E | after | 22 | 2 | 16 | 0 | 68 |

### Band A, still unmeasured

- go: unresolved
- python: unit, unresolved
- typescript: unit, unresolved
- javascript: unit, unresolved
- java: unit, unresolved

### Band B, still unmeasured

- dockerfile: unit
- docker-compose: unit, unresolved
- kubernetes: unit, unresolved, inputs
- kustomize: unit, unresolved, inputs
- helm: refline, deps, unit, unresolved, inputs, docspan
- terraform: deps, unit, unresolved, docspan
- github-actions: unit, unresolved

### Band C, still unmeasured

- rust: unit, unresolved
- csharp: deps, unit, unresolved
- c: deps, unit, unresolved, check, fingerprint
- cpp: deps, unit, unresolved, check, fingerprint
- kotlin: refline, module, deps, unit, unresolved
- php: refline, module, deps, unit, unresolved
- ruby: refline, module, deps, unit, unresolved, fingerprint
- swift: read, span, refline, module, deps, links, unit, unresolved, inputs, check, docspan, signature, fingerprint
- bash: refline, unit, unresolved, inputs
- sql: refline, module, deps, links, unit, unresolved, inputs, check, docspan, signature, fingerprint

### Band D, still unmeasured

- cloudformation: deps, links, unit, unresolved, inputs
- gitlab-ci: refline, deps, unit, unresolved, inputs
- jenkinsfile: refline, module, deps, links, unit, unresolved, inputs, check, docspan, signature, fingerprint
- openapi: refline, deps, links, unit, unresolved, inputs, docspan, signature, fingerprint
- protobuf: refline, module, deps, links, unit, unresolved, inputs, check, docspan, signature, fingerprint
- ansible: refline, deps, unit, unresolved, inputs
- makefile: refline, deps, links, unit, unresolved, inputs, check, docspan, signature, fingerprint
- taskfile: refline, deps, unit, unresolved, inputs, check, docspan
- justfile: read, span, refline, module, deps, links, unit, unresolved, inputs, check, docspan, signature, fingerprint

### Band E, still unmeasured

- rego: refline, module, deps, links, unit, unresolved, inputs
- kyverno: refline, links, unit, unresolved, inputs
- gatekeeper: refline, links, unit, unresolved, inputs
- argo: refline, links, unit, unresolved, inputs
- flux: refline, links, unit, unresolved, inputs
- crossplane: refline, links, unit, unresolved, inputs
- prometheus: refline, deps, links, unit, unresolved, inputs
- alertmanager: refline, deps, links, unit, unresolved, inputs
- otel-collector: refline, deps, links, unit, unresolved, inputs
- nginx: refline, deps, links, unit, unresolved, inputs
- envoy: refline, deps, links, unit, unresolved, inputs
- traefik: refline, deps, links, unit, unresolved, inputs

## Changed cells

- alertmanager module: unmeasured to not-applicable
- ansible check: unmeasured to partial
- ansible fingerprint: unmeasured to not-applicable
- ansible module: unmeasured to not-applicable
- ansible signature: unmeasured to not-applicable
- argo deps: unmeasured to not-applicable
- argo module: unmeasured to not-applicable
- crossplane deps: unmeasured to not-applicable
- crossplane module: unmeasured to not-applicable
- csharp fingerprint: partial to partial (new reading or number)
- envoy module: unmeasured to not-applicable
- flux deps: unmeasured to not-applicable
- flux module: unmeasured to not-applicable
- gatekeeper deps: unmeasured to not-applicable
- gatekeeper module: unmeasured to not-applicable
- gitlab-ci check: partial to proven
- gitlab-ci fingerprint: unmeasured to not-applicable
- gitlab-ci module: unmeasured to not-applicable
- gitlab-ci signature: unmeasured to not-applicable
- java check: partial to proven
- java deps: unmeasured to partial
- java fingerprint: partial to proven
- kotlin check: unmeasured to ceiling
- kotlin fingerprint: unmeasured to proven
- kotlin inputs: unmeasured to not-applicable
- kotlin links: unmeasured to not-applicable
- kotlin signature: unmeasured to partial
- kyverno deps: unmeasured to not-applicable
- kyverno module: unmeasured to not-applicable
- makefile module: unmeasured to not-applicable
- nginx module: unmeasured to not-applicable
- openapi check: unmeasured to partial
- openapi module: unmeasured to not-applicable
- otel-collector module: unmeasured to not-applicable
- php check: unmeasured to partial
- php fingerprint: proven to proven (new reading or number)
- php inputs: unmeasured to not-applicable
- php links: unmeasured to not-applicable
- prometheus module: unmeasured to not-applicable
- ruby check: unmeasured to proven
- ruby inputs: unmeasured to not-applicable
- ruby links: unmeasured to not-applicable
- ruby signature: unmeasured to partial
- taskfile links: unmeasured to partial
- taskfile module: unmeasured to not-applicable
- terraform links: unmeasured to partial
- traefik module: unmeasured to not-applicable
