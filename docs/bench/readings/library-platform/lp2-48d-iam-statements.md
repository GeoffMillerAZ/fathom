# LP2-48d: IAM policy statements

## Method

`calibration/oracles/lang-library/lp2-48d/run.sh` fetches the pinned projects into a temporary folder, reads them with the native
side and grades the reader with `TestPolicyStatementsAgreeWithCDK`. Native side: `native.js`, aws-cdk-lib 2.279.0
`PolicyStatement.fromJson`, with yaml 2.x for positions. Both sides find a policy by its shape, a `Statement` whose members have an
`Effect`. The script states the shape and key rules apart from the reader. Run on 2026-12-23.

| Project | Commit |
|---|---|
| aws-samples/data-perimeter-policy-examples | 398e6d19f6961dc151cb90aa7f9eb0d1101377ec |
| aws-cloudformation/aws-cloudformation-templates | a0f43bc6d20813052892546f445037cf84c75b54 |
| widdix/aws-cf-templates | ff835c920eb32d0d2026eb2abbd6be3986f17f15 |

Files: every file of each project with the extension .json, .yaml, .yml or .template that holds the text `Statement`.

Digest of the native reading (`native.json`, sha256): `72aec2ace83dad9f3e7a67d75dce13026bd4a3d0ec52a8fe785d21cd06c1a49d`.

## Result

| Count | Corpus | Bar |
|---|---|---|
| Native statements | 971 | 300 |
| In JSON documents | 126 | 100 |
| In templates | 845 | 100 |
| With a condition | 256 | 40 |
| With a key cut or withheld | 72 | 20 |
| With a computed member or under an intrinsic | 390 | 40 |

Every native statement is listed at its line. No statement with a computed member reads complete. Every other statement equals the
native one, apart from 2 that CDK refuses for an action outside its grammar. Lists are compared as sets, as the CDK model drops
repeats.

## Limits

- The reader was written with the corpus in view. There is no holdout.
- A policy is found by its shape. One computed as a whole, such as a `Ref` to a parameter, is not found and the file can still read
  complete. A policy written as text is named in `unread` when the text holds `Statement` and `Effect`.
- A `*` action reads class `all`. An action or condition key outside the `service:Name` form reads `withheld`.
- A key in the `service:Name` form prints as written. No published key list checks it.
- SAM policy templates and resource policy shorthand are not expanded, and are named in `unread`.
- The corpus part of the test is skipped unless `FATHOM_POLICY_CORPUS` is set.
