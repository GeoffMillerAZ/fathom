### Added

- `fathom-lang links` joins the files and names a tree refers to, across Compose, Markdown, HTML, Ansible, Terraform, Kubernetes, Kustomize, Helm, Go templates, CSS, shell, Makefiles, Taskfiles, manifests, GitHub workflows and Checkov checks. A reference is linked, a candidate, missing or `unknown` with its reason.
- `links -broken` lists only missing references and exits 1, and `-base OLD` lists only what a change broke (provisional). It also writes SARIF, and `-brief` prints counts for skipped rows.
- `links` answers which files use a CSS class or variable, including markup in `.templ` files and Go templates, with `css-class` behind `-family` (provisional).
- Kubernetes links cover selectors, port names, `ConfigMap` and `Secret` keys, routes and Kustomize generators, and leave out what `kubectl` and `kustomize` would refuse. A target that needs rendering or is declared twice reads `needs-render` or `ambiguous`.
- Helm values links are candidates from template reads to `values.yaml`, with `off_by_default` for reads the defaults turn off (experimental).
- `links` also gives the files a Compose file reads and the workloads that use an image a Compose service builds (provisional).
- Compose and GitHub Actions links carry the byte range of each written path, or the reason it is withheld.
- `links` checks Markdown heading anchors and decodes escapes in link targets.
