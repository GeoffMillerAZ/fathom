### Added

- `fathom-lang review OLD NEW` prints one JSON document on what changed between two trees: files, symbols, pins, resources and yes, no or unknown properties (provisional). A file it could not read is listed, never treated as absent.
- The `tests` section of `review` lists removed, renamed, skipped or weakened tests in Go, Python, TypeScript, JavaScript, Java and C#.
- `review` reports widened workflow permissions, weakened action and image pins and new checker suppressions as hazards. It also suggests a `major` or `minor` release for each changed Go package, or `unknown` with reasons (provisional).
- `review` reports new syntax errors in Go and JavaScript, and lists changed Helm values and Terraform variables with the lines that read them (provisional). No other language is checked for syntax.
- `review -catalog FILE` forecasts whether a changed CloudFormation property replaces its resource (experimental). Every changed property reads `unknown` without a catalog from `catalog import`.
- `review -graph` adds dependency graph changes, and `review -base DIR -diff FILE` reviews a unified diff without a second tree (provisional). A diff that does not apply exactly is refused whole.
- `review -sarif` and `boundaries --sarif` print SARIF 2.1.0, with what was not decided as `open` results (provisional).
