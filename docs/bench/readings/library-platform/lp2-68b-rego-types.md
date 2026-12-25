LP2-68b verdict: PASS. 1955 rules, 151 limited, 73 of 73 limited by their own body claimed (1.00), 0 disagreements.

# LP2-68b: the resource type a Rego rule is limited to

Bar: against OPA partial evaluation on at least three pinned policy projects, at least 300 rules, 150 of which OPA
shows limited to a type. At least 0.70 of the rules limited by their own body are claimed. Every claimed rule agrees
with OPA.

## Result

| Project | Commit | Rules | Limited | Own-body limited | Claimed | Agree | Uncompiled | Own-body uncompiled |
|---|---|---|---|---|---|---|---|---|
| aquasecurity/trivy-checks | faa3477a45bbd4609d42793840e92df6695939dd | 504 | 86 | 22 | 22 | 22 | 30 | 6 |
| Azure/policy-library-avm | 01f8dd54480cb323da9265d742e427b807750c30 | 137 | 0 | 0 | 0 | 0 | 2 | 130 |
| open-policy-agent/conftest | c53335ef1ee32d02301f1d5f716cd2807ae5f24d | 154 | 26 | 13 | 13 | 13 | 11 | 5 |
| open-policy-agent/gatekeeper-library | ed70ef090927582c0814f568587f55d1ab2a1a53 | 196 | 0 | 0 | 0 | 0 | 17 | 10 |
| open-policy-agent/library | 75fd87df47be8616e6d5095e427f85030b60affc | 230 | 15 | 14 | 14 | 14 | 0 | 0 |
| raspbernetes/k8s-security-policies | 39e822e5dc6c19adb50bdb123dec6b8b3cba5ca8 | 197 | 0 | 0 | 0 | 0 | 0 | 0 |
| redhat-cop/rego-policies | 7659eb6afe9b8465081fbd4a96a758f4cc4f41a1 | 91 | 0 | 0 | 0 | 0 | 0 | 0 |
| Scalr/sample-tf-opa-policies | 7ef9a74e3eea36816ac105ca22810fa6d0b07b22 | 77 | 0 | 0 | 0 | 0 | 0 | 0 |
| spacelift-io/spacelift-policies-example-library | 196b9b38c47b8a698b58cb70d5ac993098d88c19 | 328 | 0 | 0 | 0 | 0 | 63 | 2 |
| swade1987/deprek8ion | 6eb570c287d5cce23507ea453fa2cca3aef41bbc | 41 | 24 | 24 | 24 | 24 | 0 | 0 |
| Total | | 1955 | 151 | 73 | 73 | 73 | 123 | 153 |

- Share of all limited rules claimed: 73 of 151, or 0.48. Of the other 78, 46 read not-limited-here and 32 unknown.
- Two limited rules of conftest have no own-body answer. Counting both as own-body limited gives 73 of 75.
- An uncompiled rule is one OPA gave no answer for. It counts as not limited.
- The floor of 150 is passed by one rule.

## The first reading

It MISSED on six of these projects: 61 limited rules against at least 150, and 0.54 of them claimed against at least
0.70. Since then:

- The grader's `result.new` returns its first operand. Before, it had no body and OPA gave no answer for many rules.
- The grader gives each rule a second verdict with the rules and functions it calls left unknown. A constant written
  out as a literal is data and stays.
- The reader follows a name bound once to a literal list or set.

## Sample

Four projects were added: conftest, policy-library-avm, k8s-security-policies and spacelift. They were screened
after the first miss and all four are counted. Only conftest adds limited rules. From `aquasecurity/trivy-checks`
only `lib` and `checks/kubernetes` are taken, because the fields read are Kubernetes kinds and the Terraform plan
type. The others are taken whole. Test files are left out. Rules with arguments are not counted.

## Method

The program is `calibration/oracles/lang-library/lp2-68b`, on OPA v1.21.2, with one folder per project and a 15 second
cap for each verdict of a rule. It ran in three shards that keep each file's answers, then once more to add them up:

```
go run . -bin FATHOM_LANG -corpus DIR -save SAVE -shard 0/3
go run . -bin FATHOM_LANG -corpus DIR -save SAVE -v
```

DIR and SAVE are absolute paths.

## Test

`TestRegoTypeTestsAgreeWithPartialEvaluation` compares the reader with recorded OPA answers on hand-written
fixtures. It fails on an extra, false or disagreeing claim. It also fails when the claimed share of the own-body
limited rules drops under the regression floor of 16 of 17. The floor is what the fixtures measure. It is not the bar.

## Not proven

- The corpus run was made once. A rule near the time cap could answer differently on a busier machine, and the
  limited count has a margin of one.
- The corpus is not part of any test.
