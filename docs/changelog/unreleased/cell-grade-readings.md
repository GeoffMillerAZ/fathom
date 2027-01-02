### Changed

- `indexbench cell-grade` checks reading-derived states against a freshly generated capability table. It reports missing or stale evidence as unknown.
- A level comparison uses the cited reading and pinned subjects. Changed inputs, missing oracles and smaller span samples stay unknown. A wrong end line now counts as a miss even when the overall language grade stays the same.
