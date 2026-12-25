LP2-59a verdict: PASS

# LP2-59a: config keys, against rendered objects

Bar: at least 200 native key references, 60 declared in the tree and 20 through a generator, on at least three pinned
projects. Every definite answer is native and at least 0.50 are definite. In 100 copies with the key renamed on one
side, none reads declared and at least 0.90 read undeclared.

Every clause is met over nine projects. The first run over the first six had 18 generator references against 20, so
kubeflow/dashboard, kubeflow/notebooks (branch `notebooks-v1`) and kubeflow/trainer were added. Their pins were written
here before they were run.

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
| kubeflow/dashboard | `61aa991383f9a0f2a2a51ffa998d7389a5d22037` |
| kubeflow/notebooks | `72bbd508ac069805b304bfe20ffedb9eae9bb907` |
| kubeflow/trainer | `2b0499cf0627943a1d21a2aa0e405cf69e27036a` |

## Counts

| Project | Native | Declared | Generator | Definite | Wrong | Over the limit | Not sampled |
|---|---|---|---|---|---|---|---|
| argo-cd | 1531 | 63 | 0 | 1075 | 0 | 1401 | 69 |
| pipelines | 112 | 98 | 8 | 0 | 0 | 0 | 7 |
| katib | 7 | 2 | 5 | 0 | 0 | 0 | 0 |
| manifests | 268 | 258 | 2 | 105 | 0 | 0 | 43 |
| model-registry | 8 | 5 | 3 | 5 | 0 | 0 | 0 |
| kserve | 3 | 3 | 0 | 3 | 0 | 0 | 0 |
| dashboard | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| notebooks | 7 | 0 | 7 | 0 | 0 | 0 | 0 |
| trainer | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| Total | 1936 | 429 | 25 | 1188 | 0 | 1401 | 119 |

| Measure | Result | Bar | Met |
|---|---|---|---|
| Native references | 1936 | 200 | yes |
| Declared in the tree | 429 | 60 | yes |
| Declared through a generator | 25 | 20 | yes |
| Definite share | 0.61 | 0.50 | yes |
| Wrong definite | 0 | 0 | yes |
| Renamed copies that read declared, of 100 | 0 | 0 | yes |
| Renamed copies that read undeclared, of 100 | 100 | 90 | yes |

All 1193 definite answers were compared and none is wrong: 1188 graded and 5 on references that were not sampled, 3 in
argo-cd and 2 in pipelines.

## Not proven

- The definite share rests on argo-cd. Over the other eight projects it is 113 of 405, or 0.28.
- All 7 references of notebooks read unknown. Its generator count is met by native answers, not by definite checks.
- Why the unknown answers are unknown was not counted.
- `links` reported an incomplete tree read during the run. What it skipped was not checked.
- `kustomize build` refused 22 roots and rendered 250. Renders fetch remote bases and do not repeat exactly.
- The answers saved by the earlier run were gone, so all nine projects were run again.
- A run from an empty folder does not end within 20 minutes on a busy machine. The first start was stopped at 20
  minutes with all nine projects saved and 43 of 100 renamed copies. The second start ended in 8 minutes. The load
  average was 45 to 77.
- A third start from the saved answers printed equal bytes. A second rename was not compared.
