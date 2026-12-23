### Fixed

- `fathom-lang links` reads every field of a Kubernetes Pod, workload, CronJob, Ingress or ServiceAccount that names a Secret, ConfigMap or ServiceAccount, such as projected volumes, pull secrets, TLS secrets and everything in a CronJob. Ingress and Gateway API route backends link to their Service (edges `ingress-backend` and `route-backend`).
