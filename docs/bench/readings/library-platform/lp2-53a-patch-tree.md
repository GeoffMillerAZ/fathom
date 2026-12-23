# LP2-53a: a base tree and a unified diff

## Question

Does `review -base DIR -diff FILE` build the tree that `git apply` builds, and refuse what it refuses when the context is wrong?

## Method

`calibration/oracles/lang-library/lp2-53a/record.py` walks the non-merge commits of the
subjects in `subjects.json` back from their pinned revisions. For each commit it checks out
the parent, takes `git diff -M --binary` and runs `review -base -diff` on it. It then runs
`git apply` and compares the tree digest of the result with the `provenance` digest of the
new side. The script computes its digest from the documented framing, not from the library.
For 40 patches per subject it also changes one context line and runs both again.
`TestPatchTreeAgreesWithGitApply` checks `record.json` against the bar and runs `git apply`
on an authored commit.

## Result

| Measure | Count | Bar |
|---|---|---|
| Patches git applied | 461 | 300 |
| Same tree digest | 458 | |
| Refused as `binary` | 3 | named refusal |
| Differing digest or other refusal | 0 | 0 |
| Patches with an added file | 93 | 30 |
| Patches with a deleted file | 55 | 30 |
| Patches with a renamed file | 46 | 30 |
| Patches with no final newline | 63 | 30 |
| Changed context, refused by both | 120 of 120 | 100 |

git 2.54.0 failed to apply one further patch. `review` refused it as `exists`. It is not counted.

## Limits

The counts are patches, not files. git wrote every diff, so hand-written and `diff -u` forms
rest on fixtures. No subject commit changed a submodule, which is refused as `unsupported`.
A git type change names one path twice, as a deletion then a creation. That pair is accepted.

The run found that `treedelta` and the `provenance` header gave no digest for a directory
holding a symlink. That is fixed in the same change.
