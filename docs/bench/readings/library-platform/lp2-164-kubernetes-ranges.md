LP2-164 verdict: PASS

# Kubernetes ranges against libyaml

libyaml, read through Ruby's Psych, gives the marks. A resource agrees when libyaml has a document root or an
entry of a root `items` list with the same first and last line. A container agrees when it has a container list
entry of a pod path with the same first and last line. The script and the rows per project are in
`calibration/oracles/lang-library/lp2-164`.

## Subjects

Every `.yml` and `.yaml` file of each checkout was offered to the reader. Those the kubernetes dialect answered
are graded. Nothing was sampled. `rook/rook` was not read by this repository before.

| project | commit |
| --- | --- |
| rook/rook | 0625b6429ccc5efe05985582f8c1a210c67cfe71 |
| kubeflow/manifests | 7a9c3c97d3f8f3d1f86cb0a7247c47a458fd7a89 |
| Azure/azure-service-operator | 918f8b15d610f1aaf3836280fe0989c5656cae37 |
| istio/istio | 126dc3f6c101b12ab9abf9c2111a4cdfadcd83dc |

## Result

| group | bar | symbols | start and end equal |
| --- | --- | --- | --- |
| resources | 500 | 5395 | 5395 |
| containers | 500 | 573 | 573 |

## Not graded

libyaml refused 238 of the 5287 files the dialect answered. The reader gave 80 symbols in those files.
Symbols of embedded documents and telemetry identities are not compared with libyaml.
