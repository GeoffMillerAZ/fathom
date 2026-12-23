# LP2-72a: fact delta against native parsers

Date: 2026-12-23. Result: the bar is met on the recorded scope.

## What was compared

`view.DiffFacts` against two native parsers run on both sides of each recorded change.

- Action references and permission grants: `@actions/workflow-parser` 0.3.61.
- Base images: BuildKit 0.33.1 parser and instruction parser, with global ARG defaults applied.

The pairs are modified files from the history of docker/cli, docker/compose, moby/buildkit,
docker-library/python, docker/build-push-action and actions/setup-go (Apache-2.0 or MIT).
`record.py` writes them to `calibration/oracles/lang-library/lp2-72a/records.jsonl`: project, commit, path, the two blob ids and the native changes. No file text is committed.
The grade fetches the blobs from github.com into a temporary directory, so it needs the network. The row asks for an offline grade. The repository rule against committing third-party files wins.

A file over 40000 bytes is left out.
The recorder takes projects in turns and stops a family near its cap.
This is a development record and not a sealed holdout. Two rules below were chosen after grading it.

## Numbers

| Family | Native changes | Found | Rows | Right |
|---|---|---|---|---|
| Action references | 254 | 254 | 254 | 254 |
| Permission grants | 150 | 150 | 150 | 150 |
| Base images | 134 | 134 | 134 | 134 |

144 changed files have equal native facts. None has a change row. 17 of them have an unknown row.

## Outside recall

The dockerfile dialect reads `Dockerfile` and `*.dockerfile`. It does not read `Dockerfile.<suffix>`.
37 native base image changes sit in such files. Each file reads unknown with no change row. Counting them, image recall is 134 of 171.

## Rules that differ from the plan row

- A syntax error count with no positions does not withhold a file. That is the Dockerfile grammar, which rejects valid text. Applying the count left 111 of 134 image changes unknown.
- A Dockerfile with an unread stage still lists the other stages when both sides have the same number of unread stages. The `image.*` unknown row stays.
- A workflow scope stays in the key, so `contents` and `issues` grants are not one multiset.

## Not proven

- Values that differ only in dropped URL userinfo read equal.
- Only the three families above are graded. Other fact keys share the rule and have no native comparison.
- Composite action files are not in the record.
