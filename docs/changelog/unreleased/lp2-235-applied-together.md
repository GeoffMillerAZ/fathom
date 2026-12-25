### Changed

- `fathom-lang links` joins a Service selector, a service account and a ConfigMap or Secret reference to objects that write no namespace, when both sit in one file or one kustomization. The row reads `candidate` with strategy `applied-together`, never `linked`, and no namespace is assumed. It stays `needs-render` for objects in two kustomizations, under a kustomization that patches or relabels either side or sets a namespace over one side alone, and for a selector or name with no match there.
