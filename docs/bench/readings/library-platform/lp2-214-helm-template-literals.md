LP2-214 verdict: PASS

`envjoin` and `inventory` on three public Helm charts, each at one pinned commit, with `helm` v3.16.4.

| Chart | Commit | `image:` lines, dropped | env `name:` lines, dropped | Images literal / unknown | Literal env sites | `helm-template` gaps |
|---|---|---|---|---|---|---|
| stefanprodan/podinfo `charts/podinfo` | `8d518d18f69df320d0ef90f6f668aa7c2a6586ba` | 12, 0 | 12, 0 | 1 / 12 | 12 | 15 |
| GoogleCloudPlatform/microservices-demo `helm-chart` | `097f332bca595d1fa12c1550cf993467bbf5dab3` | 14, 0 | 64, 0 | 4 / 12 | 64 | 12 |
| argoproj/argo-helm `charts/argo-cd` | `83cd425b64182c12afa8a0b7ffcb9b2ac4fc38dd` | 14, 0 | 286, 0 | 0 / 40 | 286 | 69 |

Every reported env name is in the output of `helm template`, taken as the union of a default render and a render with conditions on.

The render with conditions on sets every `false` in `values.yaml` to `true` and passes `--kube-version 1.31.0`. It also sets these:

- podinfo: `otel.endpoint`, `ui.message`, `ui.logo`, `backend`.
- microservices-demo: `cartDatabase.type=spanner`.
- argo-cd: `redis-ha.enabled=false`, `redis.tls.secretName`, `controller.metrics.rules.enabled=false`, one `server.extensions.extensionList` entry. The chart dependency was removed from the copy.

Limits:

- The line counts come from a second line scan written for this reading, not from a YAML parser.
- Images were checked for dropped lines only, not against the render.
- Charts are read by line. A scalar that continues on a later line is not joined.
- Unknown sites are counted on the safe side. A value or helper line after a list written at the column of its key, such as `volumeMounts:` or `args:`, is counted even when it only extends that list.
