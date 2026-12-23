# LP2-48e: IAM policy statements in Terraform and OpenTofu

## Method

`calibration/oracles/lang-library/lp2-48e/run.sh` fetches the pinned projects, `tofu` 1.13.13 and the AWS provider 6.75.0 into a
temporary folder, reads the policy blocks offline and grades the reader with `TestTerraformPoliciesAgreeWithTofu`. Native side:
`main.go` finds blocks and plain references with HashiCorp's HCL parser, copies each block alone into an empty root with fake
credentials and the skip flags, puts a marker ARN in place of each plain reference that stands as one resource or principal, and
reads the document `tofu plan` renders. The shape, class and key rules are written apart from the reader's. Run on 2026-12-23.

| Project | Commit |
|---|---|
| aws-samples/serverless-patterns | d6b7ed3ad50f89a72dcb2f922d395b85be749f9b |
| aws-ia/terraform-aws-control_tower_account_factory | 68dd8b18a9e74da220a4a4ea7782872033fd6877 |
| aws-ia/terraform-aws-eks-blueprints-addons | 47c4a913f5a45dc9d43ae537891398814064c9db |
| terraform-aws-modules/terraform-aws-iam | f8a3d656c0922572bfb6efa4a6e2cc6193c01f4b |
| terraform-aws-modules/terraform-aws-lambda | a3aef1392880f02f6b52bbd553c4d12f565541db |
| terraform-aws-modules/terraform-aws-s3-bucket | 65413ddedcd584e8e7601bc72792a827ec773c23 |
| nozaq/terraform-aws-secure-baseline | 8e41fb01fd50bdb041f61c438223cde0f1453e54 |
| trussworks/terraform-aws-logs | ad77783112cd28f3d1567e476024a23a62a27ec5 |
| terraform-aws-modules/terraform-aws-eks | f057d60777dce405957db9afe9a22cac1783a365 |
| cloudposse/terraform-aws-tfstate-backend | 45b0781d0bc328a8415b3aba30de59dae907b00d |
| ministryofjustice/modernisation-platform | 10253405375bd3cdb572a96b95c774c44ad9b94e |
| ministryofjustice/aws-root-account | 36a2fb6e23896bb7d0b1b52804d1126a842f1a2a |
| hashicorp/terraform-provider-aws | e7236ebcc662a9230193c608aac62f8776390171 |

Files: every `.tf` file of each project that parses, except override files. The first six projects held 41 data source statements
and 5 conditions, short of the bar, so the others were added before the grade.

Digest of the native reading (`native.json`, sha256): `4283107d6af2897082d386e69416e4abd7d2a51245f5921c48d68c86fad589f4`.

## Result

| Count | Corpus | Bar |
|---|---|---|
| Native statements | 1380 | 200 |
| In `aws_iam_policy_document` | 439 | 60 |
| In `jsonencode` | 596 | 60 |
| In heredocs | 345 | none |
| With a condition | 23 | 20 |
| In a block with a marker | 157 | 40 |
| Blocks `tofu` cannot evaluate | 1346 | 40 |
| Native statements read complete | 1380 (1.000) | 0.80 |

Every complete statement equals the native one. Lists are compared with their repeats, one entry per value the provider
renders. No block that `tofu` cannot evaluate reads complete.

## Limits

- The reader was written with the fixtures in view, and the corpus was chosen until it met the counts. There is no holdout.
- The share read complete is over blocks `tofu` can evaluate. It says nothing about how often a project's blocks read complete.
- "In a block with a marker" counts every statement of such a block.
- A reference standing alone, outside a list, reads `reference` only when its last name is `arn`, `id` or `name`, alone or as a
  suffix. The name is a convention, not a type.
- One file is read at a time. An override in another file is not seen.
- A policy computed as a whole, such as `policy = var.x`, is not found and the file can still read complete. A function call on
  an attribute whose name ends in `policy` is named in `unread`.
- A heredoc of plain text is read as JSON. A quoted string that holds a policy is named in `unread`. So is an interpolated
  string that holds `Statement` or sits on an attribute whose name ends in `policy`, even when it is not a policy.
- The corpus part of the test is skipped unless `FATHOM_TF_POLICY_CORPUS` is set.
