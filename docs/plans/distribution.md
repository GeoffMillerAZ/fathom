# Distribution: the plan (owner decision Q1 of 2026-10-16, ADR-070)

Grammar v2 (`docs/plans/README.md`). A row flips to `[x]` only when
`fathom verify --service fathom --plan docs/plans/distribution.md` proves it. Decision: ADR-070 (fathom is one
self-contained module; the kit mirrors are packages of it by a reversible import-path rewrite), amending ADR-019.
Owner and maintainer guide: `docs/distribution.md`.

Goal: a stranger runs `go install github.com/geoffmilleraz/fathom/cmd/fathom@<tag>` and a Go consumer runs
`go get github.com/geoffmilleraz/fathom/pkg/client@<tag>`, with no credentials, no clone and no `replace`.

## Module

- [x] The module is self-contained: go.mod carries no replace or exclude and requires no module under fathom's owner path or a mirror's upstream path, no kit mirror holds its own go.mod, and no Go or templ file outside testdata and nested modules imports a kit by its upstream path; `TestRepositoryIsSelfContained` holds it in the gate and `go run ./cmd/kitrewrite -check` prints it {id: DS-1, symbol: Check, package: internal/kitrewrite}
- [x] The rewrite round trip: forward then `-reverse` is byte-identical on a fixture tree (both mirrors and the consumer's own files, and one kit copy alone), idempotent, and never touches testdata, a nested module, a dot or scratch directory, a non-import string or a lookalike path; `task sync-kit` and `task vendor-check` run it {id: DS-2, symbol: RewriteRepo, package: internal/kitrewrite}
- [x] The app-kit mirror holds only fathom's build closure: `scripts/kit-closure.sh` computes it (the app-kit packages fathom's own packages, tests included, and `cmd/appkit` reach over five GOOS/GOARCH pairs, their non-test files and embeds, every mirror path a non-Go file outside `third_party/` names, the identity files and `fathom-pack/`) into the committed `third_party/app-kit.keep`; `task sync-kit` reduces a fresh copy to it, `task vendor-check` compares only its paths, and `task scripts-check` fails when the manifest differs from the computed closure or the mirror holds another file (ADR-070 decision 8) {id: DS-4, oracle: lexical, path: Taskfile.yml, pattern: "bash scripts/kit-closure.sh --check"}
- [x] The agentic-kit mirror holds only fathom's closure: `scripts/kit-closure.sh --kit agentic-kit` computes it from the same sources as app-kit's (the kit packages fathom's own packages, tests included, and `cmd/release-notes` reach over five GOOS/GOARCH pairs, their non-test files and embeds, every mirror path a non-Go file outside `third_party/` names, the identity files and `fathom-pack/`), plus the kit files fathom's tests read by path, what a kept test file needs to build, vet and run (its package's own files, its `testdata/`, the files of its directory it names, its imports, the kit CUE packages a kept `.cue` file imports) and the committed include list, into `third_party/agentic-kit.keep`; `task sync-kit` reduces a fresh copy to it, `task vendor-check` compares only its paths, and `task scripts-check` fails when the manifest differs from the computed closure, the mirror holds another file, or the reduced mirror fails `go build` or `go vet` (ADR-120) {id: DS-5, oracle: lexical, path: Taskfile.yml, pattern: "bash scripts/kit-closure.sh --kit agentic-kit --check"}
- [x] (op) After the first release carrying ADR-070: from an empty GOPATH and module cache with no credentials, `go install github.com/geoffmilleraz/fathom/cmd/fathom@<tag>` and `go get github.com/geoffmilleraz/fathom/pkg/client@<tag>` in a scratch module both succeed through the public proxy, recorded with the tag, Go version and wall time (the release item records it) {id: DS-M1, oracle: lexical, path: docs/bench/readings/distribution/install-paths.md, pattern: "^DS-M1 reading: go install PASS, go get pkg/client PASS, release archive PASS"}

## Release binaries

- [x] GoReleaser builds the darwin targets with cgo and `MACOSX_DEPLOYMENT_TARGET=14.0` (ADR-066), proven by `goreleaser release --snapshot` on a Mac: four archives, `checksums.txt`, each binary the right architecture, `fathom version` correct {id: DS-3, oracle: lexical, path: .goreleaser.yaml, pattern: "MACOSX_DEPLOYMENT_TARGET=14\.0"}
