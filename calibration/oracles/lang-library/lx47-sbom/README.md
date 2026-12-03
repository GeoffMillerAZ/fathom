# LX-47 CycloneDX replay

The frozen population and limits are in [preregistration.md](preregistration.md) and
[the BR5 supplement](br5-supplement.md) and the
[Rust cohort supplement](br5-rust-supplement.md).
The subject manifest records each Git revision or the selected paths and
SHA-256 of every file in an already pinned scope. The initial census, expanded
manifest, materialization commands and individual receipts accompany the
reading. Keep the format fixtures outside the corpus totals. The checked
[registration](registered-subjects.json) binds every required subject,
revision, fixture class and selected-file digest before grading. It
includes the two original inventory-limit stops and a separate cold
format control for the written tag, reusable workflow, BLAKE3 and
credential boundary.

Use Python with `jsonschema==4.26.0` and `packageurl-python==0.17.6` and
Node with the LX-26 `@actions/workflow-parser==0.3.61` installation. Set up
the tools before the replay. Use the `osv-scanner` executable from [OSV Scanner
v2.7.1](https://github.com/google/osv-scanner/releases/tag/v2.7.1).
The [vendored schema files](schema/) are unmodified copies from [CycloneDX
v1.6.2](https://github.com/CycloneDX/specification/tree/e833d732337dd33aceb45ff1991f896796f1e5e7/schema)
under [Apache 2.0](schema/LICENSE). The verifier checks the exact schema
and scanner digests. It registers schema resources locally and gives OSV an
empty offline database and local BOMs.

```sh
python -B calibration/oracles/lang-library/lx47-sbom/verify.py \
  --fathom-lang workspace/artifacts/fathom-lang \
  --tools workspace/artifacts/sbom-tools \
  --actions-tools workspace/artifacts/actions-tools \
  --subjects workspace/artifacts/replay-subjects.json \
  --scratch workspace/artifacts/sbom-replay
```

The replay compares each bill with the complete public inventory projection,
validates CycloneDX fields and mutated documents, and verifies every emitted
package URL round-trips through the pinned reference parser. The GitHub
parser separately reports accepted files, rejected files and remote names
from workflow steps, reusable-job declarations and composite action steps.
The name bars grade only GitHub package URLs. OSV scanner version matching
grades GitHub Actions only. Other types are retained in the scanner
acceptance denominator. The empty database makes this an ingestion proof.
