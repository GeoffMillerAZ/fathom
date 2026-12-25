# LP2-176: key paths of plain YAML

Read on 2026-12-25. Oracle: `calibration/oracles/lang-library/lp2-176/oracle.rb`, which reads node marks with Psych on libyaml 0.2.1.

Rule: every `.yml` and `.yaml` file of each clone, in path order, with no sample. Only files that no dialect claims are graded. A path is equal when its name, first line and last line are equal. List items count as paths.

| Project | Commit | Files compared | libyaml paths | Equal |
|---|---|---|---|---|
| svenfuchs/rails-i18n | bd51df532ff1f9bf023e22fef585d6f0cdac4cc6 | 188 | 29,251 | 29,251 |
| open-telemetry/opentelemetry-collector-contrib | f74d34fe3057a45a4db66d402f8db6a1d4b50786 | 2,624 | 394,778 | 394,778 |
| prometheus/prometheus | a9f5f406aa6be5115dd2ef721a17ce57c5b49c45 | 140 | 21,474 | 21,474 |

Total: 445,503 of 445,503 against a bar of 5,000. No file differs.

Not compared:

- 34 files were refused for a template marker.
- 5 files of the collector repository were answered although libyaml 0.2.1 refuses them with `found unexpected ':'`. Their paths have no oracle.
- 878 files were claimed by a dialect or not read.

To run it again, list the files, pipe the list to the oracle and run `go test ./pkg/lang/view -run PlainYAMLCorpus -v` with `FATHOM_LP176_ROOT` and `FATHOM_LP176_ORACLE` set, one project at a time.
