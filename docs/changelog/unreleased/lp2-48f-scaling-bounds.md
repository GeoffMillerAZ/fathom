### Added

- `resources -values` prints the scaling bounds of a Kubernetes workload: `minReplicas` and `maxReplicas` of an `autoscaling/v1` or `autoscaling/v2` HorizontalPodAutoscaler, and `minAvailable` and `maxUnavailable` of a `policy/v1` PodDisruptionBudget. An omitted bound is absent, and a templated bound reads as an expression with no value. Beta versions and every other field stay withheld. Without `-values` the output is unchanged.
