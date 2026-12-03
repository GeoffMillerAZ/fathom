### Fixed

- The dependency reader states an abandoned pack read as `read-limit` (decidable by observation), never `parse-error`. `fathom-lang links` and `inventory`, and `view.ReadTree` (so `fathom-lang find`), list an abandoned file under `skipped` with reason `read-deadline` instead of `unreadable`, and the tree read still reads incomplete; a Kubernetes reference whose target may sit in an abandoned YAML file still reads `unknown`, `unreadable`.
