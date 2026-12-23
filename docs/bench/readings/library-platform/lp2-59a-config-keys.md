LP2-59a verdict: FAIL

# LP2-59a: config keys, against rendered objects

Bar: at least 200 native key references, 60 declared in the tree and 20 through a generator, on at least three pinned
projects. Every definite answer is native and at least 0.50 are definite. In 100 copies with the key renamed on one
side, none reads declared and at least 0.90 read undeclared.

Grade: `calibration/oracles/lang-library/lp2-59a` (`grade`).

| Project | Commit |
|---|---|
| argoproj/argo-cd | `1c8139f9d8edf5294a8fa88a7ce31ff4c215494a` |
| kubeflow/pipelines | `15df8b36068bc7d9d46063891d6105273459ce82` |
| kubeflow/katib | `40be3eeff11392f1ad353b29ab6f401c677bb86c` |

| Measure | argo-cd | pipelines | katib | Total | Bar | Met |
|---|---|---|---|---|---|---|
| Native references | 2997 | 114 | 7 | 3118 | 200 | yes |
| Declared in the tree | 73 | 100 | 2 | 175 | 60 | yes |
| Declared through a generator | 0 | 8 | 5 | 13 | 20 | no |
| Definite | 1078 | 2 | 0 | 1080 (0.35) | 0.50 | no |
| Wrong definite | 0 | 0 | 0 | 0 | 0 | yes |

Renamed copies: 33 of the 100 asked, because only that many references read declared. None reads declared and all 33
read undeclared.

## Not proven

- The share of definite answers and the generator count miss the bar on these projects.
- Why the unknown answers are unknown was not counted.
- `links` reported an incomplete tree read on each project.
- `kustomize build` refused 22 roots and rendered 184.
- The run was not repeated to compare bytes.
