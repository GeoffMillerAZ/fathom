LP2-162 verdict: MISS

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

For Taskfile, Kustomize and `package.json`, span reads proven, so `at` and `window` read proven.
The line bar is met. The row also asks that `outline` be vouched. It is not, for 3 of 3 dialects.

## Ceiling of `outline`

The construct is the signature of a tool document entry. `outline` needs read, span and signature.
`fathom-lang extract` gives an empty signature for every symbol of the three fixtures, so there is nothing to grade.

| dialect | signature cell | `outline` reads | why |
| --- | --- | --- | --- |
| Kustomize | not-applicable | not-applicable | The door withholds tool text that can carry a value. A view that needs an inapplicable fact is inapplicable. |
| Taskfile | unmeasured | unmeasured | No signature proof is recorded. |
| package.json | unmeasured | unmeasured | No signature proof is recorded. |

The `outline` command still lists the entries of all three with their lines. That listing is not a vouched cell.
Vouching it needs a decision on what `outline` requires of a dialect that has no signature.

Fingerprint reads not-applicable for Taskfile and `package.json`, so proven spans do not turn byte fingerprints on.
