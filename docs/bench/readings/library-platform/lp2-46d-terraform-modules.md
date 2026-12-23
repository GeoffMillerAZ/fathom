# LP2-46d Terraform module links

Measured 2026-12-23 on macOS arm64 with OpenTofu 1.13.0. The truth is the
module manifest `tofu get` writes with the network refused. The script is
`calibration/oracles/lang-library/lp2-46d/record.py`, with its pinned subjects
and `record.json` beside it.

A root is a directory with a `.tf` file that starts a line with `module`.
Every such root of each subject ran. No sampling. A root whose native run
fails is counted and left out of the truth. A remote source fails offline, so
this leaves out many roots.

| subject | roots | failed | native local calls | leaving | linked | equal |
|---|---|---|---|---|---|---|
| cloud-foundation-fabric | 33 | 4 | 147 | 147 | 147 | 147 |
| terraform-aws-iam | 16 | 1 | 33 | 33 | 33 | 33 |
| terraform-aws-lambda | 21 | 8 | 48 | 48 | 48 | 48 |
| terraform-aws-rds | 20 | 11 | 17 | 12 | 17 | 17 |
| terraform-aws-s3-bucket | 20 | 10 | 13 | 12 | 13 | 13 |
| terraform-aws-security-group | 108 | 1 | 107 | 107 | 107 | 107 |
| terraform-google-kubernetes-engine | 90 | 88 | 2 | 2 | 2 | 2 |
| total | 308 | 123 | 367 | 361 | 367 | 367 |

The bar is met. 367 local calls from seven projects, 361 of them leave the
calling directory. Every linked directory equals the native one. All native
local calls are linked (1.00, bar 0.95).

## Written source forms of the native local calls

| form | calls |
|---|---|
| `./NAME` | 6 |
| `../NAME` | 28 |
| `../NAME/` | 2 |
| `../` | 4 |
| `../../NAME` | 113 |
| `../../` | 100 |
| `../..` | 1 |
| `../../../NAME` | 110 |
| `../../../../NAME` | 3 |

The forms are read from the checkout, because the manifest cleans a source.
No native local call used `//`. The record holds every native local call, so a
call with no link counts against the 0.95.

## Not proven

- 155 linked calls have no native truth because their root failed. They are not
  graded.
- The corpus has no override file, symlinked module or self call that the
  native run proves. Hand-written tests cover them.
- Calls written in `.tf.json` and `.tofu` files are not read.
- `record.json` holds names, paths and lines only. The offline replay writes
  each tree again from them, so it does not test the original file text.
- LX-50 forms are not considered. The row dropped that need.
