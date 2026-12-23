# GitLab CI `check` graded against libyaml

The judge is Ruby 3.3.6, Psych 5.1.2 and libyaml 0.2.5 driven as GitLab's loader drives them (`lib/gitlab/config/loader/yaml.rb` and `multi_doc_yaml.rb` at gitlab-org/gitlab `800bae94da39de454543824f2d1c61368e5ab494`): `safe_load` with aliases on and the `!reference` tag. It judges syntax and alias resolution. It does not judge GitLab's keyword schema, so a `clean` file can still be refused by GitLab.

## Method

`calibration/oracles/gitlab-ci-ruby/check.rb` reads every `.gitlab-ci.yml`, `*.gitlab-ci.yml` and `.gitlab/ci/**` file of the checkouts below, adds up to two sites of each of the four LX-3 edit classes (delimiter deletion, mid-token truncation, stray-token insertion, operator duplication) and compares `fathom-lang check`.

Per-case receipt SHA-256 `8b6af06908b37fcb3ab470dc0c84107e78cc7420be991399f318da261a0f5342`. Count receipt SHA-256 `23c9cc7e3d719dd1213fd1787630ee9d4013419ab8b40d5731ca01ed440c3478`.

<!-- lx3-syntax-table:begin -->
Replay population: 2597 cases, 2597 applicable, 0 with no edit site, 297 accepted originals, 0 rejected originals, 1187 rejected mutants.

| Dialect | Accepted originals | False alarms | Accepted mutants with an error | Raw detected / rejected mutants | Uncovered | State |
|---|---:|---:|---:|---:|---:|---|
| gitlab-ci | 297 | 0 | 0 | 1187 / 1187 | 0 | partial |
<!-- lx3-syntax-table:end -->

## Why the state is partial

The counts meet the proven bar. Hand-written cases outside this population still show two false alarms, both from the Go YAML decoder the reader uses:

- `a: "\/"` is accepted by libyaml and reported as an error.
- `a: [a?b]` is accepted by libyaml and reported as an error.

Neither shape occurred in the 297 originals. A date written bare (`a: 2020-01-01`) parses and reads clean, and GitLab's safe loader then refuses it. That is a load refusal, not a syntax error. Most originals come from GitLab's own repository, so the sample is not spread evenly across authors.

## Subjects

Shallow sparse checkouts from gitlab.com, fetched into a scratch folder. No file is copied into this repository.

- gitlab-org/charts/gitlab 17ea377430bcf2f743bce25b2b25cbe64799e17c
- gitlab-org/cli 857d429008ebce0d4c1f36d1aeb8988ceab967a6
- gitlab-org/container-registry f681c129814a1dca1485d7d1ea9e18f30d94a46f
- libeigen/eigen e03b1aa55e5ee92530d8b81044b7832adbca9d2f
- fdroid/fdroidserver 08c94c9e0062da004b841727164a55301127d07b
- gitlab-org/gitaly 621da505e32f889f4c424fe90f47f3457a87583a
- gitlab-org/cluster-integration/gitlab-agent 7ef089bea1f2fa99d167bf391c157f12e4b42480
- gitlab-org/gitlab-pages 6fa5f412bc95d8461a6abdffbe930fcb8474715f
- gitlab-org/gitlab-runner 48782edb0cecf36f37f2f1c5c5674bdec9e341bb
- gitlab-org/gitlab-ui 8660f9fec8cb516908ea705c6a91d21c74895564
- gitlab-org/gitlab 800bae94da39de454543824f2d1c61368e5ab494
- graphviz/graphviz 7cc6da8434733aaa6274816150e26d1d52f18334
- inkscape/inkscape 595a7ca1761cf3a76dbe271052512316c5e9ac75
- gitlab-org/omnibus-gitlab fb3f17e19de6951616b6211e1f083c754814ea75
- tortoisegit/tortoisegit 3de3614d69206aa86202b72d4e98f3d43a50011e
- veloren/veloren f5c420a3a1342eaba0ac99e1acd19b6d7479bbf1
- wireshark/wireshark 793311c8c7cbf1b70b4b231beb564e6c0e50eb1c
