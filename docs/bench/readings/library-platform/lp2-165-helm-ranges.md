# LP2-165: Helm ranges against libyaml

Every values key, chart and dependency now carries its end line. libyaml (Ruby Psych) graded the start and end of
each one, matched by name and first line. The sample is every `Chart.yaml` and `values.yaml` of six pinned public
chart projects. `jenkinsci/helm-charts` and `vmware-tanzu/helm-charts` had not been read in this repository before.
Revisions are in `calibration/oracles/lang-library/lp2-165/subjects.json`.

| Project | Files | Keys | Charts | Dependencies | Misses |
|---|---|---|---|---|---|
| prometheus-community/helm-charts | 92 | 6176 | 46 | 10 | 0 |
| argoproj/argo-helm | 12 | 2293 | 6 | 1 | 0 |
| open-telemetry/opentelemetry-helm-charts | 68 | 2979 | 8 | 11 | 0 |
| jenkinsci/helm-charts | 2 | 415 | 1 | 0 | 0 |
| vmware-tanzu/helm-charts | 2 | 198 | 1 | 0 | 0 |
| bitnami/charts | 230 | 50100 | 115 | 186 | 0 |
| Total | 406 | 62161 | 177 | 208 | 0 |

The bar was 2000 keys and 100 dependencies with every start and end equal. It is met.

Not covered: a templated file stays unread. A chart whose dependencies come from a root merge key keeps no end line.
