# LP2-35: catalog diff against the provider schema JSON

Date: 2026-12-23. Result: the bar is met on the pairs below, 8394 of 8394 changes.

## What was compared

`iac.DiffCatalog` over two imported versions, against a diff of the two provider schema exports.
The oracle is `exportDiff` in `pkg/lang/iac/catalog_diff_test.go`. It reads the exports with plain maps and shares no code with the catalog.
It compares added and removed types and attributes, newly required, newly deprecated and sensitivity.

## Pins

OpenTofu 1.10.6, darwin arm64, release zip sha256 `6da8ee57f20113c302baeddc1f0c6340589fa1f7af04d41282e406cfa53c0b59`.
Providers are from `registry.opentofu.org`. Each export is `tofu providers schema -json` after `tofu init -backend=false`, one provider per directory with an exact version.
No export is committed.

| Provider | Version | Export bytes | Export sha256 |
|---|---|---|---|
| hashicorp/random | 3.1.0 | 13147 | `39f8f5a71fc597cf4b61f64563d70de8101fa07fd06cd0d9c5535364590fdd70` |
| hashicorp/random | 3.7.2 | 16971 | `4cbe945380903b9250f1d29cacf9457d93ae1d1dfe83f9403727feb61ca07128` |
| hashicorp/local | 2.1.0 | 1557 | `c203d5daa560b37bea1765ace797c07010d9d9afccef0b61b474367f93d86c10` |
| hashicorp/local | 2.5.3 | 10753 | `6551301bf21034baf53d56fb4ca81b8521f87c166ab994e34f7a6f45d6212ff2` |
| hashicorp/tls | 3.4.0 | 25974 | `a4168e9d9c95c0ae2e62d6433e42b24292e9fb6df7f1e311be0a983b732b5997` |
| hashicorp/tls | 4.1.0 | 26135 | `b23a3c57a4e84eaccfbaa6513607644dc2c7b953b9b53ddaa331285842b7764c` |
| hashicorp/aws | 5.100.0 | 13586963 | `624547349bca1ee878d1ce7a2940be35d39981aabd2326a7fa5e1ad0d2652605` |
| hashicorp/aws | 6.72.0 | 20025184 | `bdddfedf6ac8af2dcd5c1a1e867289f11dc4d1aa460a22ae317173bf6c844ba4` |

## Numbers

| Pair | Schema diff | Catalog diff | Agreeing |
|---|---|---|---|
| random 3.1.0 to 3.7.2 | 6 | 6 | 6 |
| local 2.1.0 to 2.5.3 | 15 | 15 | 15 |
| tls 3.4.0 to 4.1.0 | 3 | 3 | 3 |
| aws 5.100.0 to 6.72.0 | 8370 | 8370 | 8370 |

No type was unread. tls and aws cross a major line, so they compare two catalog files.

Every attribute present on both sides read `replacement_unknown`, since an export carries no replacement fact.

## Cost

The AWS pair through the CLI took 8.5 s and 516 MB peak resident memory on darwin arm64 with Go 1.27.4.
It printed 56.8 MB, mostly `replacement_unknown` rows. A second run was byte-equal.

## Rerun

Put each pair in `<corpus>/<provider>/<version>.json`, then:

```sh
FATHOM_CATALOG_DIFF_CORPUS=<corpus> go test ./pkg/lang/iac -run TestDiffCatalogAgreesWithSchemaDiff -v
```

## Not covered

- The provider's own configuration schema.
- Deprecation of a whole type, type changes and write-only changes.
- `replacement_changed` on a real pair. No pinned pair carries a replacement source. `TestDiffCatalogReplacement` holds it on two hand-written CloudFormation catalogs.
