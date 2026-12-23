### Fixed

- `fathom-lang inventory` no longer returns an empty list for a kustomization that declares remote bases, Helm charts or image overrides. Each is listed with pin class `unknown` (new input kind `kustomize-remote`).
