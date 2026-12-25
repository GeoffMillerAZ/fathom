### Fixed

- `fathom-lang links` no longer links what `kustomize build` refuses to load: a file outside the kustomization's directory, a directory with two kustomization files, a cycle, or a base with a missing or refused entry.
- `fathom-lang links` reads the backends of an Ingress or route of another API group as `not-read`.
- `fathom-lang links` reads the selector of a Service inside a `List`.
