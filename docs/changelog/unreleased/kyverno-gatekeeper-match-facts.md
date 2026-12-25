### Added

- The Kyverno and Gatekeeper packs write `match.*` facts for what each policy or rule matches. `match.computed` names why the written targets are not the whole answer.
- A namespaced Kyverno policy (`Policy`, `CleanupPolicy`, `Namespaced*`) now writes `match.namespaces` from its own namespace. One that writes no namespace, or whose rule lists namespaces too, reads `match.computed`.
