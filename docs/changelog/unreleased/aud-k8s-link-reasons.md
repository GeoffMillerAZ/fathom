### Fixed

- Kubernetes namespace selectors now match the `kubernetes.io/metadata.name` label the API server sets on every Namespace, so a selector on that label links to the Namespace in the tree instead of reporting `target-not-in-tree`.
