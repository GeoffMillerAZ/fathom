### Added

- `fathom-lang links` has a `container-image` family (provisional). It matches the image name of a Compose service that has `build` to the Kubernetes containers, GitHub Actions job images and Compose services without `build` that name it. Each match has status `candidate` and strategy `written-name` or `default-registry`.
- Link status `candidate` and the unknown reasons `unnamed-build`, `merged-configuration` and `invalid-image-reference`.
