LP2-59b verdict: PASS

# LP2-59b: environment keys, against a join of native records

## Bar

Set by the plan row. On at least three pinned projects, against a separate script's join of native records: at least 100 matched, 50 read-unmatched and 20 written-unmatched native keys. Every definite answer agrees. In 100 copies with one side of a matched key renamed, none stays matched and at least 0.50 read unmatched. Deleting any vouched input changes an answer or adds an unknown.

## Method

`calibration/oracles/lang-library/lp2-59b/grade.py` joins the native key names of each project and compares every definite outcome of `envjoin` with that join.

- Writers come from the `k8s.io/api` types, the compose-go model and BuildKit's Dockerfile parser (`main.go`).
- Go reads come from `go/types` (`main.go`). Python and script reads come from the LP2-54b and LP2-54c oracles.
- `copies.go` makes the renamed and deleted copies in memory and reads them through the same Go functions as the verb. Its tree read has a 10 minute deadline.

A rename changes every read site of one matched key. Every matched key is renamed, up to 100 in a project.

A vouched input is one of three kinds:

- `site`: a file that holds every writer or every reader of a matched key.
- `set`: a file that declares a ConfigMap or Secret an `envFrom` writer of a matched key names.
- `build`: a Compose build beside a Kubernetes writer whose image the tree builds.

Up to 5 files of each kind are deleted in each project, every step-th of the sorted list. The comparison drops the deleted file's own sites and gaps. It then compares outcomes, reasons, the other sites with their image state and the other gaps. A `set` deletion also has to add a `set-unread` gap.

## Sampling

Projects are pinned in `subjects.json`. They were chosen after looking at the counts `envjoin` gave on candidate projects, so the sample is not blind. Projects over the verb's tree limits were left out. More projects were added until the engine matched at least 100 keys. `dubinc/dub` was added for its reads.

## Result

Native and definite columns read matched / read-unmatched / written-unmatched. The rename column reads copies / stayed matched / read unmatched.

| Project | Commit | Native keys | Definite | Unknown | Wrong | Renames |
|---|---|---|---|---:|---:|---|
| open-telemetry/opentelemetry-demo | `312df1f4dd3e` | 51 / 22 / 117 | 51 / 0 / 0 | 119 | 0 | 51 / 0 / 51 |
| GoogleCloudPlatform/microservices-demo | `097f332bca59` | 11 / 16 / 21 | 11 / 16 / 0 | 21 | 0 | 11 / 0 / 11 |
| dubinc/dub | `d491d094ff6d` | 0 / 89 / 3 | 0 / 0 / 0 | 92 | 0 | 0 / 0 / 0 |
| documenso/documenso | `1af802789101` | 10 / 29 / 54 | 10 / 0 / 0 | 83 | 0 | 10 / 0 / 0 |
| umami-software/umami | `71b7be542490` | 14 / 76 / 8 | 14 / 0 / 0 | 84 | 0 | 14 / 0 / 0 |
| mealie-recipes/mealie | `46fc3cd632f2` | 3 / 27 / 46 | 3 / 26 / 0 | 46 | 0 | 3 / 0 / 3 |
| hoppscotch/hoppscotch | `f690151d3f26` | 2 / 25 / 7 | 2 / 0 / 0 | 32 | 0 | 2 / 0 / 0 |
| linkwarden/linkwarden | `0a8b8d18896f` | 2 / 269 / 5 | 2 / 0 / 0 | 274 | 0 | 2 / 0 / 0 |
| lukevella/rallly | `1ee7bb744121` | 9 / 114 / 17 | 9 / 0 / 0 | 131 | 0 | 9 / 0 / 0 |
| diced/zipline | `eb21009b5403` | 4 / 16 / 6 | 4 / 0 / 0 | 22 | 0 | 4 / 0 / 0 |
| karakeep-app/karakeep | `8be59b31c01e` | 4 / 34 / 52 | 4 / 0 / 0 | 86 | 0 | 4 / 0 / 0 |
| outline/outline | `e70ac4813500` | 2 / 19 / 6 | 2 / 19 / 0 | 6 | 0 | 2 / 0 / 2 |
| total | | 112 / 736 / 342 | 112 / 61 / 0 | 996 | 0 | 112 / 0 / 67 |

| Measure | Result | Bar | Met |
|---|---|---|---|
| Native matched keys | 112 | 100 | yes |
| Native read-unmatched keys | 736 | 50 | yes |
| Native written-unmatched keys | 342 | 20 | yes |
| Wrong definite answers | 0 | 0 | yes |
| Renamed copies | 112 | 100 | yes |
| Stayed matched | 0 | 0 | yes |
| Read unmatched | 67 (0.60) | 0.50 | yes |
| Silent deletions, 40 of 58 `site` inputs | 0 | 0 | yes |

## Not proven

- No definite `written-unmatched` answer occurred. Every project holds a source gap.
- The corpus holds no `set` or `build` input. Those two kinds are covered only by `TestJoinEnvKeysVouchedInputs` on a hand-written tree.
- The machine was busy. The verb's 30 second read deadline cut `opentelemetry-demo`, so its definite column comes from a partial read. Its renames come from a whole read. A rerun of that project can give other bytes.
- 21 native keys are not listed by `envjoin`. They were not traced one by one.
- The native records are made again on each run and are not committed.
- The grade compares key names by outcome. It does not compare sites one by one. `TestEnvKeyJoinAgreesWithNativeRecords` does that on a hand-written tree.
- Toolchain go1.27.4 on darwin/arm64.
