# LP2-163: Dockerfile stage and ARG ranges

Read on 2026-12-24. Test: `TestDockerfileStageRangesAgreeWithBuildKit`.

This reading replaces the range reading in `docs/bench/readings/lang/dockerfile.json`. That file grades
a stage as its `FROM` line and stays as it was.

## Oracle

The parser of `github.com/moby/buildkit` v0.35.2, run by `judge.go` in
`calibration/oracles/lang-library/lp2-163`. A stage runs from its `FROM` to the largest end line of an
instruction before the next `FROM`. The record holds positions and the first 16 hex digits of each
file's SHA-256.

## Corpus and rule

Every tracked file named `Dockerfile`, `Dockerfile.*` or `*.Dockerfile` (any case of the suffix), without
the `md`, `go`, `sh`, `json`, `yaml`, `yml`, `txt`, `template` and `dockerignore` extensions. No symlinks.
Every such file is graded, except in dotnet-docker: there every second path in byte order, from the
first, so that its record stays small. The other 229 files were left out of the sample.

| Project | Repository | Commit |
|---|---|---|
| docker-cli | docker/cli | `d1c06ef6b41d88d76866aea43c246cd7c63d04fa` |
| docker-compose | docker/compose | `a32dc3da722e6b2e4fbfc72e40b1a697c4686460` |
| docker-library-python | docker-library/python | `8f2cb2e1c9cae4d8f772fe61f1427c96acea3257` |
| buildkit | moby/buildkit | `7cbc3e4490e7c2af6ec2d98ed549790687fa11fa` |
| moby | moby/moby | `ca531e74f4bc56829ed940802be727c0991f874f` |
| dotnet-docker | dotnet/dotnet-docker | `d4c70236128d29454150b7c1c32e3abab3f128a7` |

## Result

A file that BuildKit refuses or that fathom reads as incomplete is counted and not graded.

| Project | Files | Refused | Unknown | 2+ stages | Stages equal | ARG equal | Lines in own stage |
|---|---|---|---|---|---|---|---|
| docker-cli | 13 | 0 | 0 | 9 | 70/70 | 65/65 | 379/379 |
| docker-compose | 30 | 0 | 0 | 5 | 60/60 | 67/67 | 272/272 |
| docker-library-python | 42 | 0 | 0 | 0 | 42/42 | 0/0 | 4648/4648 |
| buildkit | 61 | 4 | 8 | 21 | 213/213 | 171/171 | 1571/1571 |
| moby | 29 | 0 | 0 | 17 | 158/158 | 153/153 | 1221/1221 |
| dotnet-docker | 230 | 0 | 21 | 177 | 389/389 | 162/162 | 5028/5028 |
| total | 405 | 4 | 29 | 229 | 932/932 | 618/618 | 13119/13119 |

The span cell counts stages and ARG instructions: 1550 of 1550. The bar of 200 stages and 50 files with
two or more stages is met.

Of the 29 unknown files, 27 have no stage fathom can read or a failed instruction scan. The other 2 have
`ARG` or `ENV` names that cannot be read.

## To run

Fetch each project at its commit into `DIR/<project>`, then:

    LP2163_CORPUS=DIR go test ./internal/extractor -run TestDockerfileStageRangesAgreeWithBuildKit -v

Without `LP2163_CORPUS` only the hand-written fixtures are read.

## Not proven

An `ARG` instruction with several names over several lines keeps one line for each name, so its range would
differ from BuildKit's. No graded file has one. `ENV` ranges were not compared.
