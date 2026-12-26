### Added

- `extract` and `facts` read Compose environment slots, `env_file` paths and the variables each service interpolates, without any value.
- `extract` and `facts` read what Bazel workspaces and Dockerfiles download, with an integrity class and no URL. A Dockerfile download also says whether it is piped to a shell or checked (provisional).
- `extract` reports Dockerfile stages, base image parts, `ARG` and `ENV` scopes and heredocs. A file whose names cannot be told from its values reads incomplete.
- `extract` and `facts` state GitHub Actions triggers, checkout settings, permissions, pin classes and whether each script expression is trusted (provisional). Inputs are checked against local reusable workflows.
- `extract` and `facts` report Kubernetes object identities, images and `env` classes without values. `extract` also reports Kustomize resources, patches and replacements.
- `extract` reports Compose images, builds, dependencies and local includes, with merge and interpolation uncertainty.
- `extract` and `facts` report what Kyverno and Gatekeeper policies match and the resource type a Rego rule is limited to (experimental).
- `extract` and `facts` read GitHub Actions `env` and `with` entries with a value class, and Terraform local module sources.
- `extract` and `facts` report the types, fields and operations of protobuf and OpenAPI files (provisional).
