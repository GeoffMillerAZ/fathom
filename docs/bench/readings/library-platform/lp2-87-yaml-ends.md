# LP2-87: where a YAML symbol ends

Question: does every GitHub Actions and Compose symbol end on the line libyaml gives?

Answer: yes on this corpus. 4,965 of 4,965 symbols agree. Before the change 3,666 did.

Oracle: `calibration/oracles/lang-library/lp2-87/oracle.rb` on Ruby 2.6.10, psych 3.1.0, libyaml 0.2.1.

Corpus: every `.yml` and `.yaml` file of nine pinned projects (`subjects.json`). Every symbol of each file read as
GitHub Actions or Compose is graded. No sampling.

| Dialect | Files | Symbols | With a multi-line string | Agree before | Agree after |
|---|---|---|---|---|---|
| GitHub Actions | 353 | 4,476 | 1,763 | 3,177 | 4,476 |
| Compose | 77 | 489 | 28 | 489 | 489 |

Compose already agreed, because its reader extended each service span by indentation.

Other dialects use the same code. On the same corpus 10 ranges changed (CircleCI 1, Envoy 2, Git hooks config 5,
Kong 2). All 10 end on a line libyaml gives. Their unchanged ranges were not graded.

Not proven: YAML that no pinned file holds. Kubernetes symbols keep their one-line ranges by design.
