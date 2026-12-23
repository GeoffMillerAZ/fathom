# LP2-49d root identity against native workspaces

`main.go` splits each repository of `subjects.json` into one root per workspace
member and records the pairs of importing member directory and target package.
The `reader` pairs are the joins of `compose.MatchRootPackages`. The `native`
pairs are what the ecosystem tool gives. `record.json` holds both, as
directories and package names only.

- A root is a copy of one member without the members below it. For npm it also
  drops every other directory with a `package.json`, which npm does not read as
  part of the workspace.
- Go: `go work init` over the members, then `go list -e -deps -test -json ./...`
  in each, for darwin, linux and windows. A pair is an import of a package whose
  module is another member.
- npm: the members come from `npm query .workspace`. Pairs come from
  `npm ls --workspaces --include-workspace-root --json --package-lock-only`,
  which installs nothing and runs no script. A pair is a declared dependency that
  npm links to another member.
- `modules` limits a large Go workspace to the listed members.

Run it from the repository root. `-checkouts` holds one checkout per subject
name at its pinned revision, and `-scratch` is an empty directory. The run
writes `go.work` into each Go checkout and downloads modules.

    go run ./calibration/oracles/lang-library/lp2-49d -checkouts DIR -scratch DIR
