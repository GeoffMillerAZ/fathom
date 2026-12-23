### Fixed

- `fathom-lang links` no longer links `selects` from an ExternalName Service, whose selector the API ignores, from a custom kind named Service, or to a custom kind that has a pod template. The last two read unknown. Argo Rollouts and OpenShift DeploymentConfigs stay linked.
