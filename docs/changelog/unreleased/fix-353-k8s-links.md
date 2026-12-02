### Fixed

- A NetworkPolicy peer selector keeps the pods it links when another selected pod sits in a namespace with no Namespace object in the tree, and a namespaceSelector on `kubernetes.io/metadata.name` alone is settled by the namespace name.
- An unmatched Kubernetes reference reports `unreadable` only when a dropped document could name it: a document dropped as templated keeps its literal kind and name in its `k8s.document` unknown (`Raw`, `Kind/name`, a part empty when not literal), and a YAML or JSON file whose read failed before any dialect answered now counts.
- A Kubernetes Service selector over an object with no `metadata.namespace` (the Service's or a selected pod's) reports `needs-render`, as a NetworkPolicy selector does, instead of assuming `default` and linking: the namespace is set at apply time.
