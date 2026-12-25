LP2-74c verdict: MISS

0.65 of the GitLab calls and 0.37 of the `RUN` calls read unknown, over the 0.30 bar for each kind. Most of the
unread GitLab text is a parent job, a `before_script` or a `!reference` target that is not in the file, so its shell
could move the folder a call runs in. Most of the unread `RUN` text is a folder of the image that no literal `COPY`
of a tree folder fills, a `WORKDIR` that is computed, or a build context that the Dockerfile does not settle.

# LP2-74c: command calls in GitLab CI scripts and Dockerfile RUN lines

No definite status was wrong, no call was missed and none was extra. The verb stays provisional.

Grade: `calibration/oracles/lang-library/lp2-74c/oracle.py grade`. `pins.json` holds the pins. GitLab scripts come
from `gopkg.in/yaml.v3` 3.0.1 with GitLab's merge rules written in `main.go`, `RUN` lines and `COPY` from BuildKit
0.33.1, calls from `mvdan.cc/sh` 3.15.0 and command lists from the LP2-74a native listing. A rerun of each project
gave the same bytes. SHA-256 over the per-project output digests, one per line in pin order: `3f433e5682e173aa6df6bc08d4336a4d0b7816ff97138f529ea25d884f3f96cb`.

| Measure | Bar | Result |
|---|---|---|
| Native calls with literal words | 150 | 338 |
| In GitLab jobs, in `RUN` lines | 60, 60 | 192, 146 |
| Through `extends` | 15 | 18 |
| Calls not listed, extra, wrong status | 0 | 0, 0, 0 |
| Linked in GitLab jobs, in `RUN` lines | 40, 20 | 67, 91 |
| Share read unknown, GitLab and `RUN` | at most 0.30 each | 0.65, 0.37 |
| Seeded wrong names that read missing | 20 | 61 of 150 |

No seeded name read linked. The others read unknown.

## The unread before_script

A job's `before_script` and `script` share one shell. When the `before_script` may come from a parent, an include or a
`default` that the reader does not have, it could move the shell, so the script's calls read unknown. An earlier run
read them from the root and gave a GitLab share of 0.21. No status differed from the oracle then, but those answers
rested on text that was not read. The GitLab share is over the bar because of this rule.

GitLab also merges a job or a parent that two files write, key by key. The script reads unknown when another file of
the pipeline writes the same job or parent with `extends` or with a `before_script` that can change the folder. A
`!reference` to a key that two files write is treated the same way. The job's own `before_script` in a file that no
other includes still wins. A review found that these calls read linked before. Every project was graded again after
the fix.

## Why calls read unknown

| Kind | Reason | Calls |
|---|---|---|
| gitlab | extends-not-in-file | 53 |
| gitlab | before-script-not-in-file | 41 |
| docker | not-copied | 20 |
| gitlab | directory-not-in-tree | 12 |
| docker | computed-directory | 11 |
| docker | build-context | 10 |
| gitlab | reference-not-in-file | 9 |
| gitlab | computed-word | 5 |
| docker | workspace-selection | 4 |
| docker | computed-word | 3 |
| docker | other-copy | 3 |
| docker | outside-tree | 2 |
| gitlab | computed-directory | 2 |
| gitlab | may-be-binary | 2 |
| docker | no-workdir | 1 |

`not-copied` means that no `COPY` of a tree folder fills the folder of the call. A `COPY` of single files does not map a
folder, so the row's rule reads it unknown.

## Build context

A Dockerfile in a folder may be built in the root or in that folder. The reader takes the one that holds every
literal `COPY` source when only one does, and reads `build-context` otherwise. The oracle follows the same rule. It
is a rule of this row, not something BuildKit says.

## Projects

60 projects were run. They were picked by hand and are not a random sample. More were added in
steps after the first runs fell short on `RUN` calls and `extends`. The reader and the oracle also changed between
those steps: build context, the folder after `cd` and `--prefix`, the unread `before_script`, a reserved word straight after
a subshell, and three oracle bugs. Every project was then run
again from an empty result folder.

| Project | GitLab | linked | unknown | RUN | linked | unknown |
|---|---|---|---|---|---|---|
| gitlab-org/gitlab-runner | 43 | 1 | 42 | 0 | 0 | 0 |
| gitlab-org/gitaly | 15 | 3 | 12 | 3 | 0 | 3 |
| gitlab-org/cli | 12 | 3 | 9 | 0 | 0 | 0 |
| gitlab-org/container-registry | 11 | 3 | 8 | 2 | 0 | 2 |
| gitlab-org/gitlab-pages | 9 | 1 | 8 | 0 | 0 | 0 |
| gitlab-org/gitlab-shell | 12 | 8 | 4 | 0 | 0 | 0 |
| gitlab-org/cloud-native/gitlab-operator | 23 | 12 | 11 | 1 | 1 | 0 |
| gitlab-org/cluster-integration/gitlab-agent | 40 | 20 | 20 | 2 | 0 | 2 |
| go-gitea/gitea | 0 | 0 | 0 | 6 | 0 | 6 |
| miniflux/v2 | 0 | 0 | 0 | 3 | 0 | 3 |
| argoproj/argo-cd | 0 | 0 | 0 | 2 | 1 | 1 |
| dexidp/dex | 0 | 0 | 0 | 1 | 0 | 1 |
| gitlab-org/gitlab-ui | 14 | 10 | 3 | 0 | 0 | 0 |
| gitlab-org/step-runner | 5 | 4 | 1 | 0 | 0 | 0 |
| gitlab-org/api/client-go | 2 | 2 | 0 | 0 | 0 | 0 |
| gitlab-org/omnibus-gitlab | 3 | 0 | 3 | 0 | 0 | 0 |
| gitlab-org/charts/gitlab | 3 | 0 | 3 | 0 | 0 | 0 |
| kedacore/keda | 0 | 0 | 0 | 3 | 0 | 3 |
| writefreely/writefreely | 0 | 0 | 0 | 4 | 4 | 0 |
| gotify/server | 0 | 0 | 0 | 2 | 0 | 2 |
| navidrome/navidrome | 0 | 0 | 0 | 1 | 1 | 0 |
| apache/answer | 0 | 0 | 0 | 2 | 0 | 2 |
| casdoor/casdoor | 0 | 0 | 0 | 1 | 1 | 0 |
| excalidraw/excalidraw | 0 | 0 | 0 | 1 | 1 | 0 |
| umami-software/umami | 0 | 0 | 0 | 1 | 0 | 1 |
| actualbudget/actual | 0 | 0 | 0 | 1 | 0 | 1 |
| authelia/authelia | 0 | 0 | 0 | 2 | 2 | 0 |
| thanos-io/thanos | 0 | 0 | 0 | 1 | 0 | 1 |
| woodpecker-ci/woodpecker | 0 | 0 | 0 | 5 | 0 | 5 |
| ghostfolio/ghostfolio | 0 | 0 | 0 | 2 | 0 | 2 |
| open-webui/open-webui | 0 | 0 | 0 | 1 | 1 | 0 |
| outline/outline | 0 | 0 | 0 | 1 | 0 | 1 |
| ToolJet/ToolJet | 0 | 0 | 0 | 60 | 49 | 11 |
| logto-io/logto | 0 | 0 | 0 | 3 | 1 | 2 |
| gogs/gogs | 0 | 0 | 0 | 2 | 0 | 2 |
| photoprism/photoprism | 0 | 0 | 0 | 26 | 26 | 0 |
| mastodon/mastodon | 0 | 0 | 0 | 1 | 0 | 1 |
| linkwarden/linkwarden | 0 | 0 | 0 | 2 | 2 | 0 |
| hedgedoc/hedgedoc | 0 | 0 | 0 | 2 | 0 | 1 |
| jaegertracing/jaeger-ui | 0 | 0 | 0 | 1 | 1 | 0 |
| kubernetes-sigs/metrics-server | 0 | 0 | 0 | 1 | 0 | 1 |

No call in either kind: drakkan/sftpgo, kubernetes-sigs/external-dns, kubernetes-sigs/descheduler, go-shiori/shiori, usememos/memos, louislam/uptime-kuma, knadh/listmonk, filebrowser/filebrowser, nocodb/nocodb, wekan/wekan, paperless-ngx/paperless-ngx, portainer/portainer, rqlite/rqlite, coredns/coredns, nats-io/nats-server, ory/hydra, openfga/openfga, fluxcd/flux2, metallb/metallb.

## Limits of the comparison

- `call_gaps` is not graded.
- 1 definite status is not graded: `make` stops while it reads that Makefile, so there is no native list.
- `mvdan/sh` did not parse 45 scripts, mostly PowerShell in one project. Their calls are not in the native list.
- The oracle reads tool options with the LP2-74b code, so it shares those gaps.
- The GitLab merge rules in the oracle are our reading of GitLab's documentation. No GitLab server was run.
- A script two jobs share is listed once, where it is written. `from` names the key that writes it, not the jobs that
  take it.
- A `before_script` in a read file counts against another file only when it has `cd`, `pushd`, `popd` or `!reference`.
