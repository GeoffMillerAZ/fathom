### Changed

- `fathom-lang review` (provisional) lists the added, removed and changed Compose services, GitHub Actions jobs, Taskfile tasks, Kubernetes resources and Terraform blocks, as `delta` does. Before, these files read `dialect-unmeasured`. Each now reads `absence-unmeasured` and turns no property. A change outside every block is the `outside-blocks` residual.
