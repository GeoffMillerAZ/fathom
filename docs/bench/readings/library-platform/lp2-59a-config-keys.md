LP2-59a verdict: FAIL

# LP2-59a: config keys, against rendered objects

Bar: at least 200 native key references, 60 declared in the tree and 20 through a generator, on at least three pinned
projects. Every definite answer is native and at least 0.50 are definite. In 100 copies with the key renamed on one
side, none reads declared and at least 0.90 read undeclared.

One count misses: 18 references are declared through a generator against 20. Every other count meets the bar.

Grade: `calibration/oracles/lang-library/lp2-59a` (`grade`).

## Sampling rule

- Per project the first 40 kustomizations by SHA-256 of their path are rendered.
- A reference is graded when a rendered kustomization reaches its file, or when no kustomization reaches it.
- A reference in a file over 2 MiB is past the read limit. It is counted apart and left out of every count, share and
  renamed copy below.
- A definite answer on a reference that is not graded is still compared, with renders of every kustomization that
  reaches its file. It enters no count or share. It does enter the wrong count.
- Renamed copies are taken from the projects in turn, and evenly through each, until there are 100. Each renames the
  key on the reference side.

## Projects

| Project | Commit |
|---|---|
| argoproj/argo-cd | `1c8139f9d8edf5294a8fa88a7ce31ff4c215494a` |
| kubeflow/pipelines | `15df8b36068bc7d9d46063891d6105273459ce82` |
| kubeflow/katib | `40be3eeff11392f1ad353b29ab6f401c677bb86c` |
| kubeflow/manifests | `7a9c3c97d3f8f3d1f86cb0a7247c47a458fd7a89` |
| kubeflow/model-registry | `63f3f0b678fc87b4b1e39f7f51418d828cefe672` |
| kserve/kserve | `cff110d055521ac10dffb8340c5bfb3cca08cedf` |

## Counts

| Project | Native | Declared | Generator | Definite | Wrong | Over the limit | Not sampled |
|---|---|---|---|---|---|---|---|
| argo-cd | 1531 | 63 | 0 | 1075 | 0 | 1401 | 69 |
| pipelines | 112 | 98 | 8 | 0 | 0 | 0 | 7 |
| katib | 7 | 2 | 5 | 0 | 0 | 0 | 0 |
| manifests | 268 | 258 | 2 | 105 | 0 | 0 | 43 |
| model-registry | 8 | 5 | 3 | 5 | 0 | 0 | 0 |
| kserve | 3 | 3 | 0 | 3 | 0 | 0 | 0 |
| Total | 1929 | 429 | 18 | 1188 | 0 | 1401 | 119 |

| Measure | Result | Bar | Met |
|---|---|---|---|
| Native references | 1929 | 200 | yes |
| Declared in the tree | 429 | 60 | yes |
| Declared through a generator | 18 | 20 | no |
| Definite share | 0.62 | 0.50 | yes |
| Wrong definite | 0 | 0 | yes |
| Renamed copies that read declared, of 100 | 0 | 0 | yes |
| Renamed copies that read undeclared, of 100 | 100 | 90 | yes |

All 1193 definite answers were compared and none is wrong: 1188 graded and 5 on references that were not sampled, 3 in
argo-cd and 2 in pipelines.

## Not proven

- The generator count misses the bar with every listed project added.
- The definite share rests on argo-cd. Over the other five projects it is 113 of 398, or 0.28.
- Why the unknown answers are unknown was not counted.
- `links` reported an incomplete tree read during the run. What it skipped was not checked.
- `kustomize build` refused 14 roots and rendered 184.
- The run was made in stages that reuse saved answers, on a machine with a load average from 30 to 90. A run from an
  empty folder was not timed and may take more than 20 minutes. Two runs from the saved answers print equal bytes.
  A second rename was not compared.
- The 5 ungraded answers were compared in a later run of argo-cd and pipelines only. Its graded counts are the same.
  It rendered 35 pipelines roots and refused 5, against 37 and 3 before, so renders do not repeat exactly. The cause
  was not checked. The refused and rendered totals above are from the first run.
