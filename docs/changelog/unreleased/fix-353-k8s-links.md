### Fixed

- A NetworkPolicy peer selector keeps the pods it links when another selected pod sits in a namespace with no Namespace object in the tree, and a namespaceSelector on `kubernetes.io/metadata.name` alone is settled by the namespace name.
