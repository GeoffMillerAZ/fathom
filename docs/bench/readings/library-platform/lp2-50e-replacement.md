# LP2-50e: replacement forecast against cdk diff

**PASS on both sets.** No answer disagrees with `cdk diff`. The verb finds 82 of 98 native replacements with literal values (0.84) on the first set and 10 of 10 on the new set. The new set holds only 10 such replacements, so its share says little. Over all native replacements the verb finds 92 of 715 and 11 of 89. The verb stays experimental.

The first reading missed: 76 of 715 found, 66 of 98 over literal values, and 14 answers that disagreed with `cdk diff`. It read the registry schema alone. The verb now reads the CloudFormation resource specification too.

## What was compared

- Native side: `@aws-cdk/cloudformation-diff` 2.188.0 with `@aws-cdk/aws-service-spec` 0.1.245 and `@aws-cdk/yaml-cfn` 1.97.0.
- Catalog: the us-east-1 registry schemas and resource specification in `cdklabs/awscdk-service-spec` at commit `a0a14b5a9359d8b49be425e131dada57411cf849`. The specification file has SHA-256 `558d1d4c23b759937a7f87ca5691d4f65c317908a4d3fcad42ed8534a9b0bb0a`.
- Records: modified templates in the history of public projects, at the pinned heads in `record.mjs`. Files over 60000 bytes are left out.
- Nothing from the records, schemas or specification is committed. `calibration/oracles/lang-library/lp2-50e/` writes them into a cache with their digests. The conformance test skips without `FATHOM_LP2_50E_ORACLE`.

| Set | Projects | Records SHA-256 | Schema archive SHA-256 |
|---|---|---|---|
| first | the five of the first reading | `79b05d952bb25b7d808376f30807ed7e5d2efb39d2817521165877eb61d03918` | `a135146b77b012383e0dd94763b192c1c839e5f809635113c148ee0a9a858c00` |
| new | four more, three of them under one owner, one with no recorded change | `9c88d038f5ffad297f831e597b188f0cdf339f1190f17e1d4ee6ad33faf9b198` | `3154aaa4465668b7c88babe8305dd2af4825a28cc2c193fcdc68132074f76054` |

## Numbers

| Measure | First | New |
|---|---|---|
| Projects with changes, resource types | 5, 109 | 3, 23 |
| Changed properties (replacing, updated in place) | 2420 (715, 1525) | 675 (89, 415) |
| Rows answered replaces, may-replace or in-place | 820 | 143 |
| Rows unknown | 8330 | 2278 |
| Native replacements found, literal values | 82 of 98 | 10 of 10 |
| Native replacements found, other values | 10 of 617 | 1 of 79 |
| Disagreements with `cdk diff` | 0 | 0 |
| Differences between the two sources | 34 | 9 |

Literal is read from the templates by the test, not from the verb. A property that one side does not write counts as literal when the other side writes only literals.

Where the two sources differ on a property, the stricter one stands. The run lists each difference by type and property. The list stays in the cache because it is derived from both sources.

## What reads unknown

- A value behind an intrinsic, on either side.
- A property that reads a changed resource. Carried-over replacement is not read, so this is the largest group.
- `one-source-only`: the schema lists nothing and the specification does not say the property is mutable.
- `nested-replacement`: the change touches a nested property that the specification does not call mutable, or whose type was not read. Neither set holds such a change, so the invented test fixtures alone prove this.
- A `.template` file has no symbol read, so its mappings and conditions are not compared. Each property that reads one in a changed file reads `lookup-table-unread`, also when the table did not change.

## A gap found on the way

`review` read no resources for a file its symbol reader does not classify, such as a `.template` template. Such a file got no replacement row at all. It now does. The conformance test hands the verb the resources itself, so `TestReviewCatalogGolden` holds the command to this.

## Run it again

```sh
# see record.mjs for the pinned packages and clones
node record.mjs CLONES first > CACHE/records.jsonl
python3 -I schemas.py CACHE
FATHOM_LP2_50E_ORACLE=CACHE go test ./pkg/lang/change -run TestForecastReplacements -v
```

Repeat with `new` and a second cache. Each set passes on its own.
