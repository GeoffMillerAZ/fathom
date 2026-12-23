### Fixed

- `fathom-lang inventory` no longer reports a Terraform input as `unpinned` when the file was not read in full. Its pin class is `unknown`.
- `fathom-lang inventory` lists a Dockerfile `# syntax` frontend and each `COPY --from` or `RUN --mount` source that is not an earlier stage, `scratch` or a stage index, as an image with pin class `unknown`.
- `fathom-lang inventory` lists a Terraform provider block that its file does not require, with pin class `unknown`.
