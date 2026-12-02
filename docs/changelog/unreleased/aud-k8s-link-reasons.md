### Fixed

- Kubernetes namespace selectors now match the `kubernetes.io/metadata.name` label the API server sets on every Namespace, so a selector on that label links to the Namespace in the tree instead of reporting `target-not-in-tree`.
- A NetworkPolicy peer whose namespaceSelector uses `kubernetes.io/metadata.name` now links the pods in that namespace when its Namespace is in the tree.
