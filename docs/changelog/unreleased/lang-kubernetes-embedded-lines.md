### Fixed

- Kubernetes extraction preserves the relation and source line of references inside embedded Grafana and Alertmanager documents. Repeated object names keep separate reference sites. Folded values without a reliable source line report an unknown location.
