# LP2-88: Kustomize and Helm links against the tools

Read 2026-12-24.

Judges: `kustomize` library 0.20.1, which is what `kustomize build` 5.7.1 runs. Helm 4.3.0.
Program and records: `calibration/oracles/lang-library/lp2-88/`.

## Subjects

All ten audited projects at these commits, fetched at depth 1. Nothing was sampled.

| project | commit |
|---|---|
| argoproj/argo-cd | `2d664c810985e5976878399e8147b921e2144d50` |
| argoproj/argocd-example-apps | `8088f4c0d970abb09e250248cc97e35623447cb5` |
| cert-manager/cert-manager | `050c92e6c368ae667b395e60dd0c1e300dc01057` |
| kubernetes/examples | `22934a040acbb0c0aa103023ccbd871507bf17f6` |
| fluxcd/flux2 | `9cc17d9339616a8589e1e97108466bbd5dfacfd1` |
| prometheus-community/helm-charts | `a9355cc30d3e3b3b5e32738831a84de4bae5d51b` |
| kubernetes/ingress-nginx | `dbb11b92ddb77bee9c35e462479129354c84f939` |
| prometheus-operator/kube-prometheus | `54a465834112664de359c82a1c5d117a580dc97e` |
| GoogleCloudPlatform/microservices-demo | `097f332bca595d1fa12c1550cf993467bbf5dab3` |
| traefik/traefik-helm-chart | `8f9a2cc94f36c75daaff20480e6d6fc70fcbb0e9` |

`links` read argo-cd with raised limits (`-max-files 100000 -max-bytes 2GiB -max-entries 200000 -deadline 10m`).
Every tree read still reported skipped paths.

## Bar

| measure | before | after |
|---|---|---|
| Linked Kustomize edges | 530 | 521 |
| Linked edges into a refused root | 9 | 0 |
| Generator references of built roots, linked | 0 of 2 | 2 of 2 |

Both parts of the Kustomize bar are met on these projects.

- The 9 removed edges are the whole difference in Kustomize links. Each led into a base with a missing file in ingress-nginx.
- One of the 2 generator references is written by a patch. Its row is in the patch file.
- 4 linked edges still leave a refused root: 3 roots with a missing file and 1 with a symlink that points outside. Their targets load. The bar counts edges into a root.

## What was not judged

- 24 roots use a remote base, 2 need `--enable-helm` and 10 are components built alone. No network was used.
- Only 2 generator references exist in the roots that build, so this part is a small sample.
- Helm: 77 charts render, 7 are refused and 18 have a dependency that is not in the tree. `links` never says `linked` for a Helm value, so no linked edge goes into a refused chart.
- The new subchart rows on the real projects are 62 candidates, all in one vendored subchart. Its parent has remote dependencies, so Helm did not judge them. Helm agrees on the hand-written chart, 10 values of 10.
- No project has an Ingress or route row that the API group rule changed. No project has a cycle, two kustomization files or a written path outside a root among the edges that changed.

## Selectors inside a `List`

A Service inside a `List` now gives the row it gives on its own. A test compares the two forms.
The join reads the selector from the file's bytes. A caller of the Go package that supplies no bytes gets no row for it.
No `links` output on the ten projects changed with this, so the projects do not exercise it.
