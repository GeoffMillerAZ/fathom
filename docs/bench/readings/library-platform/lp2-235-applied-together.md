LP2-235 verdict: PASS

# Objects applied together

Subject: `GoogleCloudPlatform/microservices-demo` at `097f332bca595d1fa12c1550cf993467bbf5dab3` (Apache-2.0), fetched into a temporary folder. No file of it is in this repository. Renderer: kustomize v5.7.1. One run of `fathom-lang links -family kubernetes`, repeated byte-equal.

| Rows under `kubernetes-manifests` with strategy `applied-together` | candidate | equal to the rendered object |
|---|---|---|
| `selects` | 12 | 12 |
| `service_account` | 11 | 11 |

A target is equal when the object in the target file is the same value as the one object of that kind and name in the render. For a selector, the rendered workloads whose template labels match must be that target alone. For a service account, the rendered workload must name it.

The kustomization there does not list `loadgenerator.yaml`. Its one `service_account` row joins within that file, and it was compared with a `kustomize build` of a scratch kustomization that lists only that file. The other 22 rows were compared with `kustomize build kubernetes-manifests`.

`release/kubernetes-manifests.yaml` is one file and reads the same counts. Those rows were not compared with a render.

The 20 seeded dangling selectors with no candidate are in `TestKubernetesAppliedTogether`. The reading did not check config or secret references on a public project.
