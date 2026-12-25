### Changed

- `fathom-lang closure` with the experimental kinds `build-context` and `image-name` now reads the `build.artifacts` of `skaffold.yaml` and `skaffold.yml`. A reverse walk goes from a source file to the workloads that run its image. `fathom-lang links` lists the same candidate image matches. Go callers get `view.ReadSkaffold`.
