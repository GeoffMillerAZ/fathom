LP2-220 verdict: PASS

# LP2-220: Skaffold builds feed the build arcs

Date: 2026-12-25. Reader: `view.ReadSkaffold`. Native tool: Skaffold v2.26.0, `skaffold diagnose --yaml-only`.

## Projects

| Project | License | Commit |
|---|---|---|
| GoogleCloudPlatform/microservices-demo | Apache-2.0 | 097f332bca595d1fa12c1550cf993467bbf5dab3 |
| GoogleCloudPlatform/cloud-code-samples | Apache-2.0 | 324d7037cf0ab401e941d489d720feb0bd977f60 |
| GoogleContainerTools/skaffold | Apache-2.0 | 49887556a799369da5721cb7e2149de6a7f1cfb3 |

Selection rule: every `skaffold.yaml` and `skaffold.yml` of the first two, and those under `examples/` of the third.

## Context and Dockerfile

Diagnose printed 102 artifacts. An artifact that a required config merges in is compared with the reading of its own file.

| Project | Equal | Unknown, other builder | Unknown, required image | Not matched | Different |
|---|---|---|---|---|---|
| microservices-demo | 12 | 0 | 0 | 0 | 0 |
| cloud-code-samples | 22 | 5 | 0 | 0 | 0 |
| skaffold examples | 33 | 18 | 7 | 5 | 0 |

The 5 not matched come from required configs.
3 are in a remote repository, which the tree does not hold.
2 are in a sibling folder, outside the folders that the comparison searched.

## Reverse answer against a brute join

One seed for each equal artifact: the first file of its context that a `COPY` or `ADD` takes.
The tree is the folder of the Skaffold file.
The brute join takes each equal artifact that copies the seed, then each YAML file with a top-level `kind` and a matching `image:` line.
It compares the set of consumer files with the `image-name` arcs.

62 seeds, 56 with a consumer, 62 equal.

The first run gave 58 equal of 62.
The 4 differences were faults of the brute join.
1 seed was excluded by `.dockerignore`, and 3 matches were lines of Helm values files.
The join was corrected and run again.

## Not proven

The brute join knows only artifacts that read equal and literal `image:` lines.
It does not judge images that a Helm or Kustomize render writes.
An artifact with a required image reads unknown, although its context and Dockerfile are written.
Every walk in this reading was incomplete for other reasons.
