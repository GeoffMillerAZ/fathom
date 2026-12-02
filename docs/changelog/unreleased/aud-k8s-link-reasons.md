### Fixed

- Kubernetes namespace selectors now match the `kubernetes.io/metadata.name` label the API server sets on every Namespace, so a selector on that label links to the Namespace in the tree instead of reporting `target-not-in-tree`.
- A NetworkPolicy peer whose namespaceSelector uses `kubernetes.io/metadata.name` now links the pods in that namespace when its Namespace is in the tree.
- An unmatched Kubernetes reference now reports `unreadable`, not `target-not-in-tree`, when a kubernetes file in the tree could not be fully read (for example a document with an unrendered namespace).
- A Kubernetes reference or pod selector whose only candidate has no namespace now reports `needs-render`, not `target-not-in-tree`.
