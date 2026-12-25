# LP2-216: readers of changed settings

LP2-216 verdict: PASS

## Helm

30 single-key edits, 10 per chart, with `helm template` v3.19.0.

| Chart | Tag | Commit |
|---|---|---|
| stefanprodan/podinfo `charts/podinfo` | 6.9.2 | e86405a8674ecab990d0a389824c7ebbd82973b5 |
| kubernetes-sigs/metrics-server `charts/metrics-server` | v0.8.0 | d66279c6426c6581d9656fe3d42bc52db7c29597 |
| kubernetes/ingress-nginx `charts/ingress-nginx` | helm-chart-4.13.3 | 468a9c9a3068a066e076fbdda21ee9559f2a4d8a |

The sample is the leaf keys of `values.yaml` in sorted order, ten per chart at even steps.
The oracle is `calibration/oracles/lang-library/lp2-216/oracle.go`.

| Measure | Result |
|---|---|
| Edits | 30 |
| Edits that change some output | 20 |
| Changed templates | 52 |
| Changed templates that no reader names | 0 |
| Readers named over all edits | 96 |
| Keys that read `unknown` | 30 of 30 |

The bar is met by the readers alone. The `unknown` mark does no work here and carries no signal on these charts: every key has one.
It comes from reads such as `tpl`, an `include` with a computed name and `index` with a computed key.
Each of these marks every key of its chart, also where it can reach only one part of the values.

Not compared: three test templates of podinfo differ between two renders of the same values.
The default values turn many templates off, so their reads are not exercised.

## Terraform

`TestReviewSettingReadersMatchHCLWalk` builds 200 seeded modules.
The readers equal those of the HCL variable walk for every variable: 911 of 911, 1.000.
The forms are hand-written, so this does not measure public modules.
