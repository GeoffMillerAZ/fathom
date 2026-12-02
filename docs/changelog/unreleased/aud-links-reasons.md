### Fixed

- A Kustomize root selector over children that apply a namespace transform reports `needs-render` instead of a false `ambiguous` (A5).
- A local GitHub Actions `uses:` directory holding both `action.yml` and `action.yaml` links to `action.yml`, the runner's precedence, instead of `ambiguous`; an unreadable `action.yml` reports `unreadable` (A16).
- A Compose override file's build edge whose context or Dockerfile is left defaulted reports `needs-render` instead of `target-not-in-tree` or a link to the wrong Dockerfile, since Compose merges it over the base file (A17).
