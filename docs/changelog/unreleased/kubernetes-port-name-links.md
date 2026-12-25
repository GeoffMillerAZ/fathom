### Added
- `fathom-lang links` follows a port name from a Service `targetPort` and an Ingress backend to the port that declares it, with edges `target-port` and `backend-port`. A name that no matching object declares reads `missing` (`port-not-declared`), so `links -broken` now exits 1 on it.
