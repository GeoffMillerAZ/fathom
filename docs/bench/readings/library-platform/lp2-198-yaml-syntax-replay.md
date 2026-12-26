LP2-198 verdict: PASS as a grading row. GitLab CI meets the proven bar, OpenAPI and Ansible are partial.

# `check` for OpenAPI, Ansible and GitLab CI against libyaml

Run on 2026-12-25. The two known false alarms are gone: an escaped slash in a double quoted string and a question mark inside a flow list item. No dialect raised a false alarm. No capability cell changed state, LP2-202 records them.

## Judge

`calibration/oracles/lang-library/lp2-198/yaml_judge.rb` calls `Psych.parse_stream` of Psych 3.3.4 built against libyaml 0.2.5. An alias with no anchor before it is rejected. Tags are not resolved, so `!vault`, `!unsafe` and `!reference` are no error. A `.json` file is judged by Go's `json.Valid`. No source was run.

## Subjects

- Dialect: openapi, Project: APIs-guru/openapi-directory, `APIs/a*`, License: CC0-1.0, Commit: f04b8d0bcd39c52e1cf3ad7a5fe744709832ae49
- Dialect: openapi, Project: twilio/twilio-oai, `spec`, License: MIT, Commit: a3e114330c3a24cf88118553ce9d4c69b7c0b67c
- Dialect: openapi, Project: Azure/azure-rest-api-specs, storage and 2023 network, License: MIT, Commit: 699b1cecd72ba8c3fb61586603b1225b0abfcb20
- Dialect: ansible, Project: ansible/ansible, `test`, License: GPL-3.0, Commit: c27ae0968dfa143a908519e396b89db35d1a12bd
- Dialect: ansible, Project: kubernetes-sigs/kubespray, License: Apache-2.0, Commit: 0483b8a10c56d6b09c08c03a76d43246f28d1b0d
- Dialect: ansible, Project: ceph/ceph-ansible, License: Apache-2.0, Commit: c1d682b08d6b8b8b4f70f72b167e5b5d475ce139
- Dialect: gitlab-ci, Project: gitlab-org/gitlab, CI files, License: MIT and EE, Commit: 800bae94da39de454543824f2d1c61368e5ab494
- Dialect: gitlab-ci, Project: gitlab-org/gitlab-runner, License: MIT, Commit: 48782edb0cecf36f37f2f1c5c5674bdec9e341bb
- Dialect: gitlab-ci, Project: gitlab-org/charts/gitlab, License: MIT, Commit: 17ea377430bcf2f743bce25b2b25cbe64799e17c

No subject text is in this repository.

## Method

The runner is `syntax_replay/replay.rb` of LP2-191 with the same four edit classes and `OBSERVED=1`. The population is the files of at most 200 KiB that the check reads as the dialect when copied alone. A file that needs its tree, such as an Ansible role file, is outside it. The sample is the 256 files with the lowest SHA-256 of `<project folder>/<path>`. GitLab CI has only 212 such files, so all of them are read. A second run from empty work folders gave the same letters and cases.

## Result

<!-- lx3-syntax-table:begin -->
Replay population: 6263 cases, 6263 applicable, 0 with no edit site, 724 accepted originals, 0 rejected originals, 2164 rejected mutants.

| Dialect | Accepted originals | False alarms | Accepted mutants with an error | Raw detected / rejected mutants | Uncovered | State |
|---|---:|---:|---:|---:|---:|---|
| ansible | 256 | 0 | 0 | 742 / 750 | 72 | partial |
| gitlab-ci | 212 | 0 | 0 | 504 / 504 | 0 | proven |
| openapi | 256 | 0 | 0 | 681 / 910 | 232 | partial |
<!-- lx3-syntax-table:end -->

Per-case receipt SHA-256 `a18135edcad3ee9816f848c159181fbbb8e8aed892caf58be0ce96a179ca6aa8`
Count receipt SHA-256 `4271172344d8d05480e547392af11786d3b4888331d1cc643141c15bcf49e9b7`

The counts are in `lp2-198-yaml-syntax-replay-cases.json`.

## Misses

- OpenAPI: a broken `.json` document is no longer recognised as OpenAPI, so it is read as generic JSON. That is 229 of the 232 uncovered cases. It also holds detection at 681 of 910, or 0.748. The other 3 are truncated YAML files that lose their top-level key.
- Ansible: an edit can break the line that marks a file as Ansible, so it is no longer read as Ansible. That is 72 uncovered cases: 35 accepted truncations, 30 accepted stray tokens and 7 rejected truncations.
- Ansible: 1 rejected mutant read clean. It has the escape `\'` in a double quoted string, which the Go decoder accepts and libyaml rejects.

## The GitLab CI hold

`publishSyntaxCheck` still holds GitLab CI at partial. Its published evidence is `../library-uplift/gitlab-ci-check.md`, whose table says partial and whose text still names the two false alarms. Lifting the hold needs that evidence to move here or that table to change. Only the reason of the hold was corrected.

## Not proven

- No sample holds a rejected original.
- Neither repaired shape is known to occur in the sample. Hand-written tests prove the repair.
- A repaired file is clean but incomplete. The reader still takes no facts from it.
