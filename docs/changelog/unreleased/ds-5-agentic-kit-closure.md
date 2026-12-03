### Changed

- The agentic-kit mirror under `third_party/` now holds only the files fathom builds, tests and cites (244 of its 2,454 files, and one symlink), listed in `third_party/agentic-kit.keep` and computed by `scripts/kit-closure.sh --kit agentic-kit`; the module zip no longer ships the kit's other commands, kits, docs and examples. `task sync-kit` reduces a fresh copy to the list and `task scripts-check` fails when the mirror and the computed closure part, or when either reduced kit mirror fails `go build` or `go vet` (ADR-120).
