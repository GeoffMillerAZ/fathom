# LP2-229: missing links of a generated README

LP2-229 verdict: PASS

`fathom-lang links -broken` in terraform-aws-modules/terraform-aws-vpc at de96717f, built from the commit before the row and from the row's own commit.

| Build | missing references | exit code | files read |
|---|---|---|---|
| before | 1676 | 1 | 111 |
| after | 0 | 0 | 111 |

Both builds skip 4 files and leave 3 references undecided.
