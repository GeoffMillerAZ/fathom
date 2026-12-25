### Changed

- The capability matrix reads span proven for GitHub Actions, Docker Compose and Rego. Rego joins the matrix, so the library now gives Rego symbols byte fingerprints and delta compares them.
- The docspan cell reads not-applicable for Dockerfile, Compose, Kubernetes, Kustomize, GitHub Actions, GitLab CI, CloudFormation and Ansible. No native tool binds a documentation comment to an entry there.
