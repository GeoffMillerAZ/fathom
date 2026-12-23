# LP2-62b: the components of a repository

Measured 2026-12-23 with `calibration/oracles/lang-library/lp2-62b/measure.py` over the 18 pinned repositories of `corpus.tsv`, on darwin arm64. Native listings: `go list`, `npm query .workspace`, `cargo metadata` 1.100.1, compose-go 2.10.1 and the Kubernetes decoder of apimachinery 0.37.0.

## Result

Every line of the bar holds. The candidate line holds through one repository, so read the note under the table.

| Line of the bar | Bar | Measured |
|---|---|---|
| Repositories | 8 or more | 18 |
| Native components | 300 or more | 1520 |
| Cargo, Compose, Go, Kubernetes, npm | 40 or more each | 130, 887, 130, 239, 134 |
| Candidates printed | 30 or more | 718 |
| Kinds not marked partial that differ from the native folder | 0 | 0 |
| Kinds that read partial | 0.20 or less | 6 of 90 (0.067) |
| Components without a source line | 0 | 0 |

714 of the 718 candidates come from the end-to-end test fixtures of `docker/compose`. They are 357 consuming services, each matched to 2 builds of the same image name. This shows the matches are printed. It does not show how often a product repository has them, or that any of them is right. The other 4 come from `kubernetes/kompose` and `dockersamples/wordsmith`. The other 15 repositories print none.

## How the two sides are compared

- Go is compared by folder, the other kinds by folder and name. A name with an expression compares as blank.
- Go follows `./...`: `testdata`, `_` and `.` folders are left out on both sides. A folder outside every module is listed with `GO111MODULE=off`.
- A Go file counts when linux, darwin or windows on amd64 or arm64 compiles it without custom tags.
- npm is compared inside workspaces only. Listed packages outside them are counted apart. Without installed modules `npm query` lists workspaces only from a lock file. In one repository it listed nothing, so its packages are all counted apart.
- A workload in the templates folder of a Helm chart reads unknown, and the Kubernetes kind reads partial there.
- Vendored components are counted apart (3). Generated ones carry their origin and are counted apart (0 in this corpus).

## Limits

- The Kubernetes decoder refuses some files (templates and broken fixtures). Workloads in them are not in the native list.
- `cargo metadata` and `npm query` were run once per manifest. A manifest they refuse adds no native component.
- Go package clauses are read by `dossier` itself, because no other section carries them.
- The corpus was chosen to reach the counts of the bar. It is not a random sample. `docker/compose` was added for the candidate count and is 543 of the 887 Compose services.
- A YAML file that did not parse makes both the Compose and the Kubernetes kind partial.
- Two runs on `docker/compose` at 1 and 4 threads were byte-equal. Other repositories were not checked for this.

## Output of the run

```
GoogleCloudPlatform/microservices-demo 097f332bca595d1fa12c1550cf993467bbf5dab3 candidates=0 native-errors={'go list': 0, 'decoder refused': 13}
  go-main              complete native=4 listed=4 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  kubernetes-workload  partial  native=39 listed=40 missing=0 extra=1 apart=0 generated=0 vendored=0 unread=13
     + helm-chart/templates 
  npm                  complete native=0 listed=0 missing=0 extra=0 apart=2 generated=0 vendored=0 unread=0
docker/awesome-compose 2fee7d3e736cd8a6576bdbc8ac8b85508b5f5959 candidates=0 native-errors={'go list': 0}
  cargo                complete native=3 listed=3 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  compose-service      complete native=81 listed=81 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  go-main              complete native=4 listed=4 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  npm                  complete native=0 listed=0 missing=0 extra=0 apart=10 generated=0 vendored=0 unread=0
kubernetes/examples 22934a040acbb0c0aa103023ccbd871507bf17f6 candidates=0 native-errors={'decoder refused': 5}
  go-main              complete native=2 listed=2 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  kubernetes-workload  partial  native=115 listed=116 missing=0 extra=1 apart=0 generated=0 vendored=0 unread=3
     + _archived/storage/vitess ReplicationController/vtgate
vuejs/core 82ff518935300ae62411c7c9e89ebb648ee3b61f candidates=0 native-errors={}
  npm                  complete native=0 listed=0 missing=0 extra=0 apart=22 generated=0 vendored=0 unread=0
nestjs/nest 4f555bf9f80a5ca229f84780bdea7d0196f8d514 candidates=0 native-errors={}
  compose-service      complete native=16 listed=16 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  npm                  complete native=10 listed=10 missing=0 extra=0 apart=45 generated=0 vendored=0 unread=0
BurntSushi/ripgrep 3e85c6c148fdce38a99ceeb9d2780dc7b03b4a4f candidates=0 native-errors={}
  cargo                complete native=11 listed=11 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
tokio-rs/tokio dd77de25ced8055364479293555b3f9d306463b9 candidates=0 native-errors={}
  cargo                complete native=12 listed=12 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
bevyengine/bevy 83c7de065a30d15dda51580fd612bd0f498b825a candidates=0 native-errors={}
  cargo                complete native=104 listed=104 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  npm                  complete native=0 listed=0 missing=0 extra=0 apart=2 generated=0 vendored=0 unread=0
traefik/traefik 65afa7ef5788e1bbbb4f2185d05ab6d473f06ee5 candidates=0 native-errors={'go list': 0}
  compose-service      complete native=74 listed=74 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  go-main              complete native=7 listed=7 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  kubernetes-workload  partial  native=14 listed=14 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=60
  npm                  complete native=0 listed=0 missing=0 extra=0 apart=1 generated=0 vendored=0 unread=0
helm/helm bf2843abef4710c16ef9550a912b6fa988d64f6a candidates=0 native-errors={'go list': 0, 'decoder refused': 118}
  compose-service      partial  native=0 listed=0 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=1
  go-main              complete native=2 listed=2 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  kubernetes-workload  partial  native=4 listed=42 missing=3 extra=41 apart=0 generated=0 vendored=0 unread=171
     - pkg/cmd/testdata/testcharts/object-order/templates Deployment/fourth
     - pkg/cmd/testdata/testcharts/signtest/templates Pod/signtest
     - pkg/downloader/testdata/signtest/templates Pod/signtest
     + internal/chart/v3/lint/rules/testdata/v3-fail/templates 
     + internal/chart/v3/loader/testdata/frobnitz.v3.reqs/charts/alpine/templates 
     + internal/chart/v3/loader/testdata/frobnitz/charts/alpine/templates 
     + internal/chart/v3/loader/testdata/frobnitz_backslash/charts/alpine/templates 
     + internal/chart/v3/loader/testdata/frobnitz_with_bom/charts/alpine/templates 
dockersamples/example-voting-app 63e9150ca17af4ed05880d4245e486481f73fcb4 candidates=0 native-errors={}
  compose-service      complete native=12 listed=12 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  kubernetes-workload  complete native=5 listed=5 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  npm                  complete native=0 listed=0 missing=0 extra=0 apart=1 generated=0 vendored=0 unread=0
prometheus/prometheus 21d90f7532e3c6e6ad77ef7d89a5fc78af362a83 candidates=0 native-errors={'go list': 0, 'npm query listed nothing': 1}
  go-main              complete native=8 listed=8 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  kubernetes-workload  complete native=1 listed=1 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  npm                  complete native=0 listed=0 missing=0 extra=0 apart=5 generated=0 vendored=0 unread=0
grpc/grpc-go e8ebf478b8ff4def6d594804409418f60e4c2861 candidates=0 native-errors={'go list': 0}
  go-main              complete native=95 listed=95 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
kubernetes/kompose f90c0f540a858977af465b2ddea5d0126eb875c4 candidates=2 native-errors={'go list': 0}
  compose-service      complete native=140 listed=140 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  go-main              complete native=2 listed=2 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  kubernetes-workload  complete native=56 listed=56 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  npm                  complete native=0 listed=0 missing=0 extra=0 apart=1 generated=0 vendored=0 unread=0
dockersamples/wordsmith 23c61bba9a4c163e5011a7072cbdfd07128acec0 candidates=2 native-errors={}
  compose-service      complete native=3 listed=3 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  go-main              complete native=1 listed=1 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  kubernetes-workload  complete native=3 listed=3 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
open-telemetry/opentelemetry-js a1964c49a33c94bad4b89a8639a805c1a8849e7f candidates=0 native-errors={}
  compose-service      complete native=7 listed=7 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  npm                  complete native=49 listed=49 missing=0 extra=0 apart=13 generated=0 vendored=3 unread=0
open-telemetry/opentelemetry-js-contrib 969d7f67a041f8bec06a991a5466678a7766bf0d candidates=0 native-errors={}
  compose-service      complete native=11 listed=11 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  npm                  complete native=75 listed=75 missing=0 extra=0 apart=7 generated=0 vendored=0 unread=0
docker/compose 051fa5e1c71ba3e3e97d99b890c2620ef40b4f0c candidates=714 native-errors={'go list': 0, 'decoder refused': 11}
  compose-service      complete native=543 listed=543 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  go-main              complete native=5 listed=5 missing=0 extra=0 apart=0 generated=0 vendored=0 unread=0
  kubernetes-workload  partial  native=2 listed=3 missing=0 extra=1 apart=0 generated=0 vendored=0 unread=11
     + internal/e2e/fixtures/bridge/expected-helm/templates 
repositories=18 native=1520 cargo=130 compose-service=887 go-main=130 kubernetes-workload=239 npm=134
candidates=718 partial=6/90 differing=0 unlined=0
```
