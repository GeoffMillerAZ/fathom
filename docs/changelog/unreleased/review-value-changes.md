### Changed

- `fathom-lang review` (provisional) lists a resource attribute whose written value or reference changed while its class stayed the same, such as replicas going from 2 to 0, and a changed `count` or `for_each`. It gives the path and both classes, never a value. A file whose resource read is not complete is still named in `resources_unknown` and lists no resource.
