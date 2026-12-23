### Added

- `fathom-lang delta` (provisional) names the Dockerfile stages, the `ARG` declarations above the first stage and the Compose services that were added, removed or had their lines changed. It compares written lines and prints no digest or text of them. What it cannot decide is counted as a residual with its reason: `merged-configuration`, `unknown-occurrence`, `shared-lines`, `unbounded-block` or `syntax-errors`.
