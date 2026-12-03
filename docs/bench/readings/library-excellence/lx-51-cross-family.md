LX-51 verdict: CEILING · 11/92 plain build sites (12.0%) · all eleven in one project's fixtures · two have a different-family consumer

The 19 pinned snapshots contain 92 written builds in the selected strategies.
Eleven have a literal output name, a tracked local Dockerfile and an
independent same-tree use of the exact written name. All eleven are from one
snapshot's end-to-end test fixtures. Two of those producing sites have a
consumer in a different family. The result is below the T18 20 percent
threshold. A joiner has not been built.

The frozen source selection contains 7,208 Git blobs, with 282 Dockerfiles, 152
Compose files, 290 workflow files, 2,607 possible manifest files, 193 chart
values files and 3,684 chart template files. Seven of the possible manifest
files were refused by the syntax parser. Among the chart templates, 393 files
contained a written image key. They require render context and contribute no
independent literal workload endpoints here. Raw Git selections are pinned by
commit, role, mode, blob and selection digest. The independent extractor is a
Ruby Psych syntax-tree census with no runtime work. A replay without Git lazy
fetch reproduced the summarized counts and receipt hashes.

## Written populations

| Build source | Written builds | Tracked Dockerfile | Literal named output sites | Independent plain uses |
| --- | ---: | ---: | ---: | ---: |
| Compose services | 91 | 73 | 24 | 11 |
| GitHub Actions Docker Build Push Action | 1 | 1 | 0 | 0 |
| Total | 92 | 74 | 24 | 11 |

There are 25 authored producer-name sites within those builds, including one
nonplain Compose name. The workflow has no plain output name and no literal
push authorization. The source-defined build denominator includes a build
with no written output name. The strategy recognizes explicit Compose builds
and steps that use the Docker Build Push Action. Shell scripts, other actions
and external build pipelines can publish images, and this census provides no
complete site count for those paths.

| Consumer family | Literal | Expression | Nonplain | Unsupported | Total |
| --- | ---: | ---: | ---: | ---: | ---: |
| Compose | 209 | 2 | 4 | 0 | 215 |
| Kubernetes | 521 | 10 | 3 | 12 | 546 |
| Helm values | 403 | 0 | 20 | 0 | 423 |
| Total | 1,133 | 12 | 27 | 12 | 1,184 |

A pinned Helm render receipt would establish whether a workload uses a written
values entry. An exact written match uses the
same text for registry, repository, tag and digest and supplies no defaults.
A producing Compose service's own image field names the same output. The
pair count requires an independent site. Matching names in unrelated
repositories cannot establish provenance.

The eleven named producers yielded 130 equal written name pairs and
65 distinct consumer sites. Eight pair occurrences, from two producer sites
to four distinct Kubernetes consumer sites, cross families. Nine producing
sites had several consumers. The counts preserve every qualifying occurrence
under the tested syntax forms. Repeated names leave build provenance undecided.
Even before requiring cross-family provenance, the measured share is
11/92 (12.0 percent). Requiring another family gives 2/92 (2.2 percent).

Synthetic controls verify that a repeated YAML key cannot supply an output,
an interpolated image remains an expression, an outside Dockerfile is
unavailable, a checkout path override removes local provenance and a build's
own service is excluded from independent evidence. The control separately
proves a written custom Dockerfile path, a workload image and a split chart
image. It adds no sites to the pinned count.

## Disposition

T34 defers LX-51 at this census. The view remains planned and non-runnable.
LX-R37 registers image provenance from consumer-supplied build and deployment
receipts that identify both the digest and the Dockerfile used. The trigger is
receipts for at least two projects. Grades for any later candidate strategy
follow LU-D5. An equal written image name leaves build provenance undecided.
