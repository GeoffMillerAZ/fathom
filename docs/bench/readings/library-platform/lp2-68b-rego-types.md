LP2-68b verdict: FAIL. The bar was missed: 61 limited rules against at least 150, and 0.54 of them claimed against at least 0.70.

# LP2-68b: the resource type a Rego rule is limited to

Bar: against OPA partial evaluation on at least three pinned policy projects, at least 300 rules, 150 of which OPA
shows limited to a type. At least 0.70 of the limited rules are claimed. Every claimed rule agrees with OPA.

## Result

| Project | Commit | Rules | Limited | Claimed | Agree | Uncompiled |
|---|---|---|---|---|---|---|
| aquasecurity/trivy-checks | faa3477a45bbd4609d42793840e92df6695939dd | 504 | 22 | 3 | 3 | 202 |
| open-policy-agent/gatekeeper-library | ed70ef090927582c0814f568587f55d1ab2a1a53 | 196 | 0 | 0 | 0 | 7 |
| open-policy-agent/library | 75fd87df47be8616e6d5095e427f85030b60affc | 230 | 15 | 14 | 14 | 0 |
| redhat-cop/rego-policies | 7659eb6afe9b8465081fbd4a96a758f4cc4f41a1 | 91 | 0 | 0 | 0 | 0 |
| Scalr/sample-tf-opa-policies | 7ef9a74e3eea36816ac105ca22810fa6d0b07b22 | 77 | 0 | 0 | 0 | 0 |
| swade1987/deprek8ion | 6eb570c287d5cce23507ea453fa2cca3aef41bbc | 41 | 24 | 16 | 16 | 0 |
| Total | | 1139 | 61 | 33 | 33 | 209 |

- Claimed counts only rules OPA also shows limited. No claim disagreed with OPA.
- The 28 limited rules that were not claimed all read unknown.
- An uncompiled rule is one OPA gave no answer for. It counts as not limited, so the limited count is a lower bound.

## Sample

Five projects are taken whole. From `aquasecurity/trivy-checks` only `lib` and `checks/kubernetes` are taken,
because the fields read are Kubernetes kinds and the Terraform plan type. Test files are left out. Rules with
arguments are not counted.

## Method

The program is `calibration/oracles/lang-library/lp2-68b`, on OPA v1.21.2. It runs one project per folder:

```
go run . -bin FATHOM_LANG -corpus DIR -v
```

## Test

`TestRegoTypeTestsAgreeWithPartialEvaluation` compares the reader with recorded OPA answers on hand-written
fixtures. It fails on an extra, false or disagreeing claim. It also fails when the claimed share drops under the
regression floor of 10 of 12 limited rules. The floor is what the fixtures measure. It is not the bar.

## Not proven

- The corpus run was made once. Its output was not compared with a second run.
- The corpus is not part of any test.
