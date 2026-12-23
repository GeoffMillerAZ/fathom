# LP2-48f: scaling bounds of a Kubernetes workload

## Question

Does `resources -values` print the scaling bounds of an autoscaler and a disruption budget the way the Kubernetes typed decoder reads them?

## Method

`calibration/oracles/lang-library/lp2-48f/main.go` decodes each field of the fixture `internal/iacfacts/testdata/scaling/bounds.yaml` into its Kubernetes type with `k8s.io/api` v0.37.0 and writes `internal/iacfacts/testdata/scaling/bounds.json`. `TestScalingBoundsAgreeWithDecoder` reads the same fixture and compares each of the four printed bounds with that record. `TestKubernetesScalingRule` checks the printed values, the expression, the omitted bound and the withheld beta versions.

## Result

| Check | Result |
|---|---|
| Bounds the decoder reads | 8 across 6 resources (4 autoscalers, 2 budgets) |
| Printed values that differ from the decoder | 0 |
| Printed values outside the four bounds | 0 |

## Limits

The fixture is hand-written. It holds 4 autoscalers and 2 budgets across 8 documents, one with a templated bound, one with a percentage and one omitted `minReplicas`. The row's bar of 60 autoscalers and 40 budgets from three pinned projects is not run. No pinned project checkouts are in this change.
