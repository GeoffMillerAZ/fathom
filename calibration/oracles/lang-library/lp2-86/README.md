# LP2-86: Dockerfile names against BuildKit

`judge.go` prints the stages, `ARG` names and `ENV` names that the parser and instructions packages of
`github.com/moby/buildkit` v0.35.2 (Apache-2.0) read. It reads one path per line on stdin and writes one JSON
line per path. Quote characters are removed from names.

`recorded.jsonl` is its output over `internal/extractor/testdata/lp2-86/`. Those fixtures are hand-written.

To record again, run it from a scratch module that requires buildkit at that version, with the repository root as
the working directory:

    ls internal/extractor/testdata/lp2-86/*.Dockerfile | LC_ALL=C sort | <judge binary>
