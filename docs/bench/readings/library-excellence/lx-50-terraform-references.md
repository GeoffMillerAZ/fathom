# LX-50 public development census

2026-12-28. This is a development census, not a product grade, native reference
oracle, graph admission, or LX-50 verdict. It uses the seven public repository
revisions in `calibration/oracles/lang-library/lp2-46d/subjects.json`, independently
of any held cohort. Every tracked `.tf` and `.tofu` file in those checkouts is
considered, including examples and test fixtures. A directory is treated as one
potential module. No provider, Terraform initialization, evaluation, or graph was run.

## Written module declarations

| Public subject | Relative literal | Nonlocal literal | Nonliteral or missing |
|---|---:|---:|---:|
| cloud-foundation-fabric | 184 | 0 | 0 |
| terraform-aws-iam | 55 | 2 | 0 |
| terraform-aws-lambda | 76 | 12 | 0 |
| terraform-aws-rds | 41 | 32 | 0 |
| terraform-aws-s3-bucket | 54 | 16 | 0 |
| terraform-aws-security-group | 112 | 2 | 0 |
| terraform-google-kubernetes-engine | 37 | 93 | 0 |
| Total | 559 | 157 | 0 |

These 716 declaration sites include one relative call in a directory with an
override file, whose effective configuration is unknown. Relative literals are
559/716 (78.1%) of observed written module declarations, or 558/716 (77.9%)
if the override-directory overlap is withheld. Neither number establishes that
the target exists or a native tool accepts it. The separate LP2-46d reading
reports native-manifest agreement for its selected successful offline roots.

## Static reference candidates

These are traversal occurrences, not deduplicated edges. The classifier reads
`var.NAME`, `local.NAME`, `module.NAME`, `data.TYPE.NAME`, and a potential
resource `TYPE.NAME` where TYPE contains an underscore. It looks for declarations
in the same directory and records the written file and position. It does not
resolve HCL scopes or validate provider resource names. The 30,141 excluded
traversals include iterator and built-in roots and other unclassified forms.

| Source block | Resource | Data | Variable | Local | Module | Excluded |
|---|---:|---:|---:|---:|---:|---:|
| resource | 4,982 | 97 | 8,007 | 5,586 | 90 | 11,045 |
| data | 43 | 36 | 566 | 259 | 24 | 310 |
| variable | 0 | 0 | 1,378 | 1 | 0 | 16,058 |
| output | 1,455 | 52 | 298 | 516 | 2,009 | 6 |
| locals | 560 | 152 | 3,967 | 2,541 | 160 | 71 |
| module | 304 | 66 | 3,951 | 1,299 | 511 | 2,651 |
| Total | 7,344 | 403 | 18,167 | 10,202 | 2,794 | 30,141 |

| Expression form | Unique cross-file | Unique same-file | No match | Configuration unknown | Ambiguous |
|---|---:|---:|---:|---:|---:|
| Direct plain | 7,657 | 1,655 | 43 | 13 | 0 |
| Compound | 7,366 | 2,817 | 23 | 11 | 0 |
| Indexed | 6,711 | 3,622 | 42 | 17 | 0 |
| Dynamic block | 4,515 | 854 | 3,564 | 0 | 0 |
| Total | 26,249 | 8,948 | 3,672 | 41 | 0 |

The 7,657 plain cross-file candidates are 19.7% of the 38,910 recognized
candidates. This is a narrow potential-reach measurement on this development
population, not a precision measurement or a governing held-cohort share. It
calls for review before using the 20% escalation rule. The denominator retains
same-file, unmatched, dynamic and configuration-unknown candidates. Excluded
traversals are separately counted above and are not silently assumed safe.

A plain expression is an entire HCL scope traversal with no index. Expressions
containing `[` are conservatively classified indexed, even where the bracket is
not itself the traversal index. A traversal under a dynamic block is dynamic,
including its `for_each`. Other expressions are compound. An override anywhere
in the directory withholds matching for that directory. A duplicate address is
ambiguous even when both declarations are in one file. The table does not prove
that unmatched names are invalid, or that a matching name represents a real
reference. No syntax errors, JSON configuration files, or symlinked config files
were encountered. JSON and symlinked configuration files would be reported as
parse-coverage gaps; calls and traversals in a gap are unknown in number. The
harness does not follow symlinked directories or resolve HCL iterator scope,
`.tf.json`, overrides, provider semantics, or native graphs. The tracked trees contain six symlinks, including `cloud-foundation-fabric/fast/stages/2-networking/datasets/classic`; no symlink target is traversed as an additional input. It counts a
literal source syntax class, not whether a module path is safe or loadable.

## Admission decision

The original census stopped at 19.7 percent. Restricting the denominator
to the 26,249 unique cross-file matches gives 29.2 percent, but then the
reader itself decides which sites enter the count. Neither ratio admits
graph edges. Under [ADR-121 and the shared bars](../../../design/library-use-cases.md#5-rows-all-selected-unless-marked-census)
a low share can ship as partial once precision is established.
[LP2-173](../library-platform/lp2-173-terraform-name-links.md) already
provides same-module name links. Its rename experiment does not establish
graph admission under T20.

## Ordering check

Two missing names on line 31 of
`cloud-foundation-fabric/tests/fixtures/net-lb-app-int-cross-region.tf`
could exchange positions. The two records shared the same source block,
line, status and target directory. The sort omitted the target key.
`TestMissingLinksOrderByTargetName` checks both orders, including the
case where `var.subnet` comes before `var.region`.

On the seven pinned trees, run `fathom-lang links -family terraform
-jobs N -root DIR` at N equal to 1 and 4. Compare stdout byte for byte
and require the same exit status. All seven pairs agreed, with 37,462
links in each run across the trees. Cloud Foundation Fabric, Lambda,
RDS and Kubernetes Engine returned 1 in both runs. No incomplete answer
earns a completeness or precision claim from this check.

## Replay

The pinned sources and revisions are in `calibration/oracles/lang-library/lp2-46d/subjects.json`.
Place a clean checkout of each exact revision under `CHECKOUTS/<subject>`;
the runner checks HEAD and refuses modified, untracked, or ignored files. Use
public repository URLs from that file and retain their repository licenses.
Then from the repository root, with scratch paths under the workspace:

```sh
export GOWORK=off GOMAXPROCS=2
mkdir -p workspace/tmp/standalone-20261228/lx50 workspace/logs/standalone-20261228/lx50
go test -race ./calibration/oracles/lang-library/lx-50
go build -o workspace/tmp/standalone-20261228/lx50/census ./calibration/oracles/lang-library/lx-50
python3 -I calibration/oracles/lang-library/lx-50/run.py \
  workspace/tmp/standalone-20261228/lx50/repos \
  workspace/tmp/standalone-20261228/lx50/census \
  > workspace/logs/standalone-20261228/lx50/census.json
```

The JSON contains each pin, each module declaration, each candidate occurrence
and its classification, and explicit gap paths. Two independent executions over
the same checkouts produced SHA-256
`7f56898097ae41015ab4c9e1ec75ad02045f6cf7945c97110a4435f5027c5a2c`.
The local `go test -race` passed. The fixture tests cover the expression forms,
ambiguous declarations and a parse gap; they do not validate the census against
an independent native reference oracle.
