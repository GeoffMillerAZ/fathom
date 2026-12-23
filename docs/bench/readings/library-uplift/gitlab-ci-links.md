# GitLab CI links and job variables graded against GitLab's Ruby

`fathom-lang gitlab` was compared on the 17 pinned projects of [gitlab-ci-check.md](gitlab-ci-check.md), 16 of which have a root `.gitlab-ci.yml`.

## Judge

`calibration/oracles/gitlab-ci-ruby/links.rb` loads GitLab's own `Extendable` and `Tags::Resolver` from gitlab-org/gitlab `800bae94da39de454543824f2d1c61368e5ab494`. It expands `include:local` itself, in the order `External::Processor` merges, so include expansion is graded against that script's reading of GitLab and not against GitLab's code. The script cannot fetch remote, project, template or component includes or evaluate `include:rules`, so 10 of the 16 pipelines are not graded. The reader called none of those 10 complete.

The `resolved_link_sites` evidence is 558/5596 (106 unknown, 4932 ungraded, 0 disagreed).

On the 6 complete pipelines the judge and the reader agree on every file, job and `extends`, `needs` and `dependencies` edge. `!reference` and `trigger` links and every link of the other 10 pipelines are ungraded.

## Counts

- files agree: 6
- jobs: 333
- jobs invented: 0
- jobs missed: 0
- jobs with equal names: 315
- links agreed: 558
- links invented: 0
- links missed: 0
- links wanted: 558
- pipelines complete: 6
- pipelines with unread parts: 10
- sites agreed: 558
- sites ungraded: 4932
- sites unknown: 106
- variable names agreed: 2703
- variable names only in the regexp scan: 8
- variable names only ours: 11
- variable names wanted: 2711

## Variable names

The variable comparison is a regular expression over the same effective job, and it shares its assumptions with the reader. It is a consistency check, not proof, and the `inputs` capability stays unmeasured. The differences are PowerShell `$env:NAME` (the reader reports NAME), and shapes the reader leaves out on purpose: `%NAME%` in a script, `\$NAME`, `$$NAME`, single-quoted shell text and a secret-looking value that is more than one reference. All but `\$NAME` are disclosed in the job's `reasons`.

## Limits of the reader

- A review found that `!reference`-supplied `needs`, `rules:needs`, inherited keys behind a reference, secret fragments and unbounded work were handled wrongly. Each has a hand-written test in `pkg/lang/iac/gitlabci_test.go`. The pinned projects did not show them.
- A variable name written inside a literal password in a script, outside single quotes and under no secret-looking key, is still reported.
- A job with a script is never `complete`: a program can read variables its command line does not name.
- Remote, project, template, component and artifact includes are never fetched.
- Variables set in project, group or instance settings, or by a `dotenv` report, are not in the files.

## Subjects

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

## Capability state

The matrix keeps `links` for gitlab-ci `unmeasured`. Stating `partial` would also raise the `closure`, `cycles` and `paths` views, which do not consume this reader. Capping them needs view debt on an open plan row, which this lane does not create.
