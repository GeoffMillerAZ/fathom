# LP2-48a: environment slots of Kubernetes containers

## Question

In every file read whole, do the container, name, class and order of each
environment slot equal what the `k8s.io/api` v0.37.0 typed structs read?

## Method

`calibration/oracles/lang-library/lp2-48a` runs `fathom-lang extract` over every
tracked YAML and JSON file of the subjects in `subjects.json`. It decodes the
same files with `k8s.io/api` and compares both sides file by file.

```
cd calibration/oracles/lang-library/lp2-48a
go run . -v -fathom-lang <binary> -checkouts <dir>
```

A value is an expression when it holds `$(NAME)` after `$$` is removed, which is
the only form Kubernetes expands. `TestK8sEnvironmentAgreesWithDecoder` holds the
fixtures to slots the native side wrote:

```
go run . -record ../../../../internal/extractor/testdata/k8senv
```

## Result

| Subject | Files compared | Entries | Secret refs | Config refs | envFrom | Missing | Extra |
|---|---|---|---|---|---|---|---|
| argoproj/argo-cd | 39 | 1582 | 44 | 1365 | 0 | 0 | 0 |
| kubeflow/manifests | 90 | 761 | 70 | 227 | 36 | 0 | 0 |
| kubernetes/examples | 36 | 100 | 1 | 0 | 0 | 0 | 0 |
| GoogleCloudPlatform/microservices-demo | 24 | 116 | 0 | 0 | 0 | 0 | 0 |
| Total | 189 | 2559 | 115 | 1592 | 36 | 0 | 0 |

The bar of 500 entries, 50 secret references, 50 config references and 30
`envFrom` entries is met. Six names were withheld on both sides.

## Not compared

| Group | Files | Native entries |
|---|---|---|
| Skipped as generated | 9 | 141 |
| Skipped as oversize | 8 | 1475 |
| Incomplete, templated or undecodable | 6 | 374 |
| JSON manifests, read as `generic-json` | 6 | 18 |

- JSON manifests get no environment facts. `extract` and `facts` read them incomplete
  with the unknown `manifest-format-unread`. The in-process Reader does not.
- The native side could not parse 248 files, most of them templates. They have no truth.
- 14 slots or files had no native truth, such as a kind outside the typed scheme.

## Limits

Only the three pod paths and `PodTemplate` are read. A custom resource that
holds containers elsewhere gets no facts and no unknown. The cleartext mark has
no native truth and rests on fixtures. It judges the name only, so a `${NAME}`
placeholder under a credential name is marked too.
