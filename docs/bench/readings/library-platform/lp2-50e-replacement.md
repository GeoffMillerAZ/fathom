# LP2-50e: replacement forecast against cdk diff

**MISS.** The bar asks for at least 0.80 of native replacements. The verb finds 76 of 715 (0.11), and 66 of 98 (0.67) over the replacements whose values are literal. The verb ships as experimental and the plan box stays open.

## What was compared

- Native side: `@aws-cdk/cloudformation-diff` 2.188.0 with `@aws-cdk/aws-service-spec` 0.1.245 and `@aws-cdk/yaml-cfn` 1.97.0.
- Catalog: the us-east-1 registry schemas in `cdklabs/awscdk-service-spec` at commit `a0a14b5a9359d8b49be425e131dada57411cf849`. The archive holds 108 of the 119 recorded types, SHA-256 `a135146b77b012383e0dd94763b192c1c839e5f809635113c148ee0a9a858c00`.
- Records: modified templates in the history of five public projects, at the pinned heads in `record.mjs`. Files over 60000 bytes are left out. SHA-256 `79b05d952bb25b7d808376f30807ed7e5d2efb39d2817521165877eb61d03918`.
- Neither the records nor the schemas are committed. `calibration/oracles/lang-library/lp2-50e/` writes both into a cache, and the conformance test skips without `FATHOM_LP2_50E_ORACLE`.

## Numbers

| Measure | Value |
|---|---|
| Projects, resource types, changed templates | 5, 109, 1108 |
| Changed properties (replacing, updated in place) | 2420 (715, 1525) |
| Rows answered replaces, may-replace or in-place | 822 |
| Rows unknown | 6461 |
| Native replacements found, all | 76 of 715 |
| Native replacements found, literal values | 66 of 98 |

Literal means that every value written under the property is a literal on both sides. The test reads that from the templates, not from the verb.

Unknown rows by reason: referenced-replacement-not-read 4579, intrinsic 1310, intrinsic-text-changed 352, source-mismatch 114, before-unread 25, type-not-in-catalog 21, unclassified 21, transform-type 12, after-unread 10, property-not-in-schema 8, opaque-property 6, order-changed 2, spelling-only 1.

Most unknown rows are properties `cdk diff` does not list. Every property that reads a changed resource gets one, so the output is noisy.

## Native replacements by answer

| Answer | Count |
|---|---|
| replaces | 76 |
| may-replace | 3 |
| in-place (disagreements below) | 13 |
| unknown, intrinsic | 401 |
| unknown, referenced replacement not read | 168 |
| unknown, intrinsic text changed | 36 |
| unknown, transform type | 12 |
| no property row, the resource or file reads unknown | 6 |

No native replacement goes without a row, and the test fails if one does. Carried-over replacement is not read: a property that references a changed resource reads unknown, also when the catalog calls that change in-place. An intrinsic whose text changed while the change set reads it as equal reads `intrinsic-text-changed`.

## Disagreements

The verb answers what the catalog says and names the field. The test allows exactly these 14 and nothing else. `properties` means the catalog lists the property in neither replacement list. File paths are in `publishedDisagreements` in the test.

| Project, commit | Resource, property | Catalog says | cdk diff says |
|---|---|---|---|
| aws-cloudformation-templates 202242a1527e | `PipelineS3Bucket` `ObjectLockEnabled` | in-place (`properties`) | replaces |
| aws-cloudformation-templates 826918bc2bff, JSON | `EIP1` `Domain` | in-place (`properties`) | replaces |
| aws-cloudformation-templates 826918bc2bff, JSON | `EIP2` `Domain` | in-place (`properties`) | replaces |
| aws-cloudformation-templates 826918bc2bff, YAML | `EIP1` `Domain` | in-place (`properties`) | replaces |
| aws-cloudformation-templates 826918bc2bff, YAML | `EIP2` `Domain` | in-place (`properties`) | replaces |
| aws-cloudformation-templates db9ca0724efb, JSON | `EIP1` `Domain` | in-place (`properties`) | replaces |
| aws-cloudformation-templates db9ca0724efb, JSON | `EIP2` `Domain` | in-place (`properties`) | replaces |
| aws-cloudformation-templates db9ca0724efb, YAML | `EIP1` `Domain` | in-place (`properties`) | replaces |
| aws-cloudformation-templates db9ca0724efb, YAML | `EIP2` `Domain` | in-place (`properties`) | replaces |
| startup-kit-templates 6b85666deb5d | `BastionEIP` `Domain` | in-place (`properties`) | replaces |
| aws-cf-templates 0f2d37ce0411 | `Certificate` `ValidationMethod` | in-place (`properties`) | replaces |
| aws-cf-templates 240deeb31c3d, nat-gateway | `EIP` `Domain` | in-place (`properties`) | replaces |
| aws-cf-templates 240deeb31c3d, nat-instance | `EIP` `Domain` | in-place (`properties`) | replaces |
| aws-cf-templates f3e0c8ffcc51 | `Database` `StorageType` | in-place (`properties`) | may replace |

A boolean respelled from `True` to `true` reads unknown (`spelling-only`), not in-place.

## Regression floor

The test fails on a disagreement outside the list, on a may-replace for a property `cdk diff` does not report as changed, a native replacement with no row, and when the found count drops under 76 of all or 66 of literal. These two numbers are the regression floor, not the bar.

## Run

```sh
# see record.mjs for the pinned packages and clones
node record.mjs CLONES > CACHE/records.jsonl
python3 -I schemas.py CACHE
FATHOM_LP2_50E_ORACLE=CACHE go test ./pkg/lang/change -run TestForecastReplacements -v
```
