LP2-162 verdict: PASS

# Tool document ranges against libyaml

libyaml 0.2.1, read through Ruby's Psych, gives the marks. A symbol agrees when libyaml has an entry of its own
section with the same first and last line. A file's root symbol is compared with the root node.
The script and the rows per project are in `calibration/oracles/lang-library/lp2-162`.

## Subjects

Every `.yml`, `.yaml` and `package.json` file of each checkout was offered to the reader. Nothing was sampled.
`backstage/backstage` was not read by this repository before.

| project | commit |
| --- | --- |
| arduino/tooling-project-assets | e7345cd772ae06338f9286783f1fe8aa86e68640 |
| Azure/azure-service-operator | 918f8b15d610f1aaf3836280fe0989c5656cae37 |
| kubernetes-sigs/kustomize | 5fcaa5b4464acc074e681066098c42adbfb3ef99 |
| backstage/backstage | 7506439984100ecc42738081339800d00dcdd84f |
| go-task/task | 8de77aa19d57a0640e9e7117d436d9639f37ba01 |
| kubeflow/manifests | 7a9c3c97d3f8f3d1f86cb0a7247c47a458fd7a89 |

## Result

| group | bar | symbols | start and end equal |
| --- | --- | --- | --- |
| Taskfile tasks | 200 | 664 | 664 |
| Kustomize entries | 200 | 1254 | 1254 |
| package.json scripts, bins and exports | 300 | 2092 | 2092 |
| file roots of the three dialects | none | 890 | 890 |

The corpus gave the same numbers before and after the change. It showed no difference.

One fixture showed a miss. A JSON value written on a line below its key ended on the key's line: 1 miss of the 7
scripts in the fixtures. The JSON reader now ends a value on its own line.

## What is not proven

- libyaml refused 5 Taskfiles (1 in Azure/azure-service-operator, 4 in go-task/task). They are unknown and not counted above.
- Most Taskfile tasks come from go-task/task, which includes its test data. Most Kustomize entries come from kubeflow/manifests.
- A bare `Kustomization` file is not read by the dialect, so it is not graded.
- A symbol reached through a YAML alias of a whole section did not occur in the corpus.

## Cells

For Taskfile, Kustomize and `package.json`, span reads proven and signature reads not-applicable.
So `at`, `window`, `outline`, `find` and `annotate` read proven for all three.

The ruling of 2026-12-24: a Taskfile entry and a `package.json` entry have no signature to print, because extract
gives an empty one by design. Their signature cell reads not-applicable, as for the other tool documents. A view
skips a fact that does not apply, so these views grade over read and span.

A test lists every Taskfile task and every `package.json` script, bin and export of the recorded fixtures
through `outline`, on the libyaml lines.

The delta view of Taskfile, Kustomize and `package.json` stays capped unmeasured.
Fingerprint reads not-applicable for Taskfile and `package.json`, so proven spans do not turn byte fingerprints on.
